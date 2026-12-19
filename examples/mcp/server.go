package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"slices"

	"github.com/ravistakumar/yardarm"
)

// The server's name and version, as serverInfo gives them.
const (
	serverName    = "cfgcheck-mcp"
	serverVersion = "0.1.0"
)

// modernVersion is the latest published revision of the Model Context Protocol. In it, every
// request carries its revision and the client's capabilities in _meta, and there is no
// handshake. legacyVersions are earlier revisions, in which a client opens with initialize. The
// server answers both, as the protocol allows, so that clients that have not moved to the latest
// revision can use it too. Both legacy revisions have structuredContent in tool results.
const modernVersion = "2026-07-28"

var legacyVersions = []string{"2025-11-25", "2025-06-18"}

// supportedVersions returns every revision the server answers, the latest first.
func supportedVersions() []string { return append([]string{modernVersion}, legacyVersions...) }

// maxMessage is the most bytes one message may take, newline excluded. A longer line is answered
// with an error and not read, so that a client cannot make the server hold an unbounded line.
const maxMessage = 32 << 20

// cacheTTL is how long, in milliseconds, a modern client may keep the results of server/discover
// and tools/list: the server's tools never change while it runs.
const cacheTTL = 3600000

// The JSON-RPC 2.0 error codes the server sends, and the one code MCP adds.
const (
	codeParseError         = -32700 // the line is not JSON
	codeInvalidRequest     = -32600 // JSON, but not a request or a notification
	codeMethodNotFound     = -32601
	codeInvalidParams      = -32602
	codeUnsupportedVersion = -32022 // MCP's UnsupportedProtocolVersionError
)

// The _meta keys of the modern protocol that the server reads or writes.
const (
	metaProtocolVersion    = "io.modelcontextprotocol/protocolVersion"
	metaClientCapabilities = "io.modelcontextprotocol/clientCapabilities"
)

// server answers MCP requests one at a time. It starts no goroutine.
type server struct {
	// maxMessage is the most bytes one message may take.
	maxMessage int
	// legacy is the revision an initialize request agreed on, or "" before one. Requests
	// without _meta are served only after it, as the legacy revisions say.
	legacy string
}

func newServer() *server { return &server{maxMessage: maxMessage} }

// serve reads messages from in, one per line, and writes the answer to each request on out, one
// per line, until in ends. Every answer is written in one call to out as soon as it is ready. It
// returns nil when in ends, or the first error from reading in or writing out.
func (s *server) serve(in io.Reader, out io.Writer) error {
	r := bufio.NewReader(in)
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	for {
		line, tooLong, err := readLine(r, s.maxMessage)
		var resp *response
		switch {
		case tooLong:
			resp = failure(nil, codeInvalidRequest, fmt.Sprintf("the message is longer than %d bytes; it was not read", s.maxMessage), nil)
		case len(bytes.TrimSpace(line)) > 0:
			resp = s.handle(line)
		}
		if resp != nil {
			if err := enc.Encode(resp); err != nil {
				return err
			}
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// readLine reads one line from r and returns it without its line ending. When the line is longer
// than max bytes, it reads the rest of the line, keeps none of it and reports tooLong. err is
// io.EOF when r ended at the end of this line.
func readLine(r *bufio.Reader, max int) (line []byte, tooLong bool, err error) {
	for {
		chunk, err := r.ReadSlice('\n')
		n := len(line) + len(chunk)
		if bytes.HasSuffix(chunk, []byte("\n")) {
			n--
		}
		if tooLong || n > max {
			tooLong, line = true, nil
		} else {
			line = append(line, chunk...)
		}
		if err == bufio.ErrBufferFull {
			continue
		}
		line = bytes.TrimSuffix(line, []byte("\n"))
		line = bytes.TrimSuffix(line, []byte("\r"))
		return line, tooLong, err
	}
}

// message is one JSON-RPC message as the server reads it. A key that is missing stays nil; a key
// whose value is null holds "null".
type message struct {
	JSONRPC json.RawMessage `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  json.RawMessage `json:"method"`
	Params  json.RawMessage `json:"params"`
	Result  json.RawMessage `json:"result"`
	Error   json.RawMessage `json:"error"`
}

// response is the answer to a request: a result or an error. ID is left out only when the
// request's ID could not be read, as MCP says.
type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func success(id json.RawMessage, result any) *response {
	return &response{JSONRPC: "2.0", ID: id, Result: result}
}

func failure(id json.RawMessage, code int, msg string, data any) *response {
	return &response{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: code, Message: msg, Data: data}}
}

// handle answers one message. It returns nil for a notification, which gets no answer, and for
// a response, since the server sends no requests.
func (s *server) handle(line []byte) *response {
	if !json.Valid(line) {
		return failure(nil, codeParseError, "the message is not valid JSON", nil)
	}
	switch bytes.TrimSpace(line)[0] {
	case '{':
	case '[':
		return failure(nil, codeInvalidRequest, "a batch is not a message in MCP: send one message per line", nil)
	default:
		return failure(nil, codeInvalidRequest, "the message is not a JSON object", nil)
	}
	var m message
	if err := json.Unmarshal(line, &m); err != nil {
		return failure(nil, codeParseError, "the message cannot be read: "+err.Error(), nil)
	}
	id := m.ID
	if id != nil && !validID(id) {
		return failure(nil, codeInvalidRequest, "the id must be a string or an integer", nil)
	}
	var jsonrpc string
	if json.Unmarshal(m.JSONRPC, &jsonrpc) != nil || jsonrpc != "2.0" {
		return failure(id, codeInvalidRequest, `the message must have "jsonrpc": "2.0"`, nil)
	}
	var method string
	if m.Method == nil && (m.Result != nil || m.Error != nil) {
		return nil // a response to nothing: the server sends no requests
	}
	if json.Unmarshal(m.Method, &method) != nil || method == "" {
		return failure(id, codeInvalidRequest, "the message has no method", nil)
	}
	if id == nil {
		// A notification. The server needs none: it does one request at a time, so
		// notifications/cancelled finds nothing in flight, and notifications/initialized
		// confirms an initialize the server has answered already.
		return nil
	}

	var params map[string]json.RawMessage
	if m.Params != nil && string(m.Params) != "null" {
		if err := json.Unmarshal(m.Params, &params); err != nil {
			return failure(id, codeInvalidParams, "params must be a JSON object", nil)
		}
	}
	var meta map[string]json.RawMessage
	if raw := params["_meta"]; raw != nil && string(raw) != "null" {
		if err := json.Unmarshal(raw, &meta); err != nil {
			return failure(id, codeInvalidParams, "params._meta must be a JSON object", nil)
		}
	}

	if method == "initialize" {
		return s.initialize(id, params)
	}
	if raw, modern := meta[metaProtocolVersion]; modern {
		return s.modern(id, method, params, meta, raw)
	}
	return s.legacyRequest(id, method, params)
}

// validID reports whether id is an ID the protocol allows in a request: a string or an integer.
// id is valid JSON.
func validID(id json.RawMessage) bool {
	switch {
	case len(id) == 0:
		return false
	case id[0] == '"':
		return true
	case id[0] == '-' || '0' <= id[0] && id[0] <= '9':
		return !bytes.ContainsAny(id, ".eE")
	}
	return false
}

// modern answers a request that carries its protocol revision in _meta.
func (s *server) modern(id json.RawMessage, method string, params, meta map[string]json.RawMessage, rawVersion json.RawMessage) *response {
	var version string
	if json.Unmarshal(rawVersion, &version) != nil || version == "" {
		return failure(id, codeInvalidParams, "_meta "+metaProtocolVersion+" must be a revision such as "+modernVersion, nil)
	}
	if version != modernVersion {
		return failure(id, codeUnsupportedVersion, "Unsupported protocol version", map[string]any{
			"supported": supportedVersions(),
			"requested": version,
		})
	}
	var caps map[string]json.RawMessage
	if raw := meta[metaClientCapabilities]; raw == nil || json.Unmarshal(raw, &caps) != nil || caps == nil {
		return failure(id, codeInvalidParams, "missing _meta "+metaClientCapabilities+": every request carries it, {} when the client has none", nil)
	}
	switch method {
	case "server/discover":
		return success(id, discoverResult{
			ResultType:        "complete",
			SupportedVersions: supportedVersions(),
			Capabilities:      capabilities{},
			TTLMs:             cacheTTL,
			CacheScope:        "public",
			Meta:              serverMeta(),
		})
	case "tools/list":
		return listTools(id, params, true)
	case "tools/call":
		return callTool(id, params, true)
	}
	return failure(id, codeMethodNotFound, "Method not found: "+method, nil)
}

// initialize answers a legacy client's first request and agrees on a revision: the one the
// client asks for when the server has it, else the latest legacy one.
func (s *server) initialize(id json.RawMessage, params map[string]json.RawMessage) *response {
	var requested string
	if json.Unmarshal(params["protocolVersion"], &requested) != nil || requested == "" {
		return failure(id, codeInvalidParams, "initialize needs params.protocolVersion, a revision such as "+legacyVersions[0], nil)
	}
	agreed := legacyVersions[0]
	if slices.Contains(legacyVersions, requested) {
		agreed = requested
	}
	s.legacy = agreed
	return success(id, initializeResult{
		ProtocolVersion: agreed,
		Capabilities:    capabilities{},
		ServerInfo:      implementation{Name: serverName, Version: serverVersion},
	})
}

// missingVersion is the error message for a request that has no protocol revision in _meta and
// was not preceded by initialize.
const missingVersion = "missing _meta " + metaProtocolVersion + ": send it on every request (" + modernVersion + "), or open with initialize (2025-11-25 and earlier)"

// legacyRequest answers a request without a protocol revision in _meta. Before initialize, the
// modern revision's rule holds: such a request is malformed.
func (s *server) legacyRequest(id json.RawMessage, method string, params map[string]json.RawMessage) *response {
	switch method {
	case "ping":
		return success(id, struct{}{})
	case "server/discover":
		return failure(id, codeInvalidParams, missingVersion, nil)
	case "tools/list", "tools/call":
		if s.legacy == "" {
			return failure(id, codeInvalidParams, missingVersion, nil)
		}
		if method == "tools/list" {
			return listTools(id, params, false)
		}
		return callTool(id, params, false)
	}
	return failure(id, codeMethodNotFound, "Method not found: "+method, nil)
}

// listTools answers tools/list. The list has one page, so a cursor can only be wrong.
func listTools(id json.RawMessage, params map[string]json.RawMessage, modern bool) *response {
	var cursor string
	if raw := params["cursor"]; raw != nil && (json.Unmarshal(raw, &cursor) != nil || cursor != "") {
		return failure(id, codeInvalidParams, "invalid cursor: the list of tools has one page", nil)
	}
	res := listResult{Tools: []toolInfo{checkConfigTool}}
	if modern {
		res.ResultType, res.TTLMs, res.CacheScope, res.Meta = "complete", cacheTTL, "public", serverMeta()
	}
	return success(id, res)
}

// callTool answers tools/call. A call the server cannot route (no such tool, arguments that are
// not an object) is a protocol error. Everything about the arguments' values is the tool's
// to judge, so it comes back as a tool result, with isError set, for the model to act on.
func callTool(id json.RawMessage, params map[string]json.RawMessage, modern bool) *response {
	var name string
	if json.Unmarshal(params["name"], &name) != nil || name == "" {
		return failure(id, codeInvalidParams, "tools/call needs params.name, the name of a tool", nil)
	}
	if name != toolName {
		msg := "Unknown tool: " + name
		if s := yardarm.Suggest(name, []string{toolName}); s != "" {
			msg += "; did you mean " + s + "?"
		}
		return failure(id, codeInvalidParams, msg, nil)
	}
	var args map[string]json.RawMessage
	if raw := params["arguments"]; raw != nil {
		if err := json.Unmarshal(raw, &args); err != nil {
			return failure(id, codeInvalidParams, "params.arguments must be a JSON object", nil)
		}
	}
	res := callResult{MCPResult: checkConfig(args)}
	if modern {
		res.ResultType, res.Meta = "complete", serverMeta()
	}
	return success(id, res)
}

// The results the server sends. The fields that only the modern revision has are left out of
// the answers to legacy requests.

type implementation struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type capabilities struct {
	Tools struct{} `json:"tools"`
}

// resultMeta is the _meta of a modern result: the server says who it is in every result.
type resultMeta struct {
	ServerInfo implementation `json:"io.modelcontextprotocol/serverInfo"`
}

func serverMeta() *resultMeta {
	return &resultMeta{ServerInfo: implementation{Name: serverName, Version: serverVersion}}
}

type discoverResult struct {
	ResultType        string       `json:"resultType"`
	SupportedVersions []string     `json:"supportedVersions"`
	Capabilities      capabilities `json:"capabilities"`
	TTLMs             int          `json:"ttlMs"`
	CacheScope        string       `json:"cacheScope"`
	Meta              *resultMeta  `json:"_meta,omitempty"`
}

type initializeResult struct {
	ProtocolVersion string         `json:"protocolVersion"`
	Capabilities    capabilities   `json:"capabilities"`
	ServerInfo      implementation `json:"serverInfo"`
}

type listResult struct {
	ResultType string      `json:"resultType,omitempty"`
	Tools      []toolInfo  `json:"tools"`
	TTLMs      int         `json:"ttlMs,omitempty"` // cacheTTL is above 0, so a modern answer has it
	CacheScope string      `json:"cacheScope,omitempty"`
	Meta       *resultMeta `json:"_meta,omitempty"`
}

// callResult is the kit's MCPResult with the fields the modern revision adds: resultType,
// which it requires in every result, and _meta. The kit leaves the protocol's framing to the
// server, so that one MCPResult serves every revision.
type callResult struct {
	ResultType string `json:"resultType,omitempty"`
	yardarm.MCPResult
	Meta *resultMeta `json:"_meta,omitempty"`
}
