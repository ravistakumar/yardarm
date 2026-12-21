package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"reflect"
	"strings"
	"testing"

	"github.com/ravistakumar/yardarm"
	"github.com/ravistakumar/yardarm/examples/cfgcheck/conf"
	"github.com/ravistakumar/yardarm/yardtest"
)

// answer is one line the server wrote, decoded.
type answer struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *rpcError       `json:"error"`
	line    string
}

// exchange gives a new server the lines as its input and returns what it wrote, one answer per
// line. It fails the test when serve returns an error or a line is not a JSON-RPC answer.
func exchange(t *testing.T, lines ...string) []answer {
	t.Helper()
	return exchangeWith(t, newServer(), lines...)
}

func exchangeWith(t *testing.T, s *server, lines ...string) []answer {
	t.Helper()
	var out strings.Builder
	in := strings.NewReader(strings.Join(lines, "\n") + "\n")
	if err := s.serve(in, &out); err != nil {
		t.Fatalf("serve: %v", err)
	}
	var got []answer
	for _, l := range strings.SplitAfter(out.String(), "\n") {
		if l == "" {
			continue
		}
		if !strings.HasSuffix(l, "\n") || strings.Count(l, "\n") != 1 {
			t.Fatalf("the server wrote a message that is not one line: %q", l)
		}
		var a answer
		dec := json.NewDecoder(strings.NewReader(l))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&a); err != nil {
			t.Fatalf("the server wrote %q: %v", l, err)
		}
		if a.JSONRPC != "2.0" || (a.Result == nil) == (a.Error == nil) {
			t.Fatalf("the server wrote %q: not a JSON-RPC 2.0 answer with one of result and error", l)
		}
		a.line = strings.TrimSuffix(l, "\n")
		got = append(got, a)
	}
	return got
}

// one returns the only answer to lines.
func one(t *testing.T, lines ...string) answer {
	t.Helper()
	got := exchange(t, lines...)
	if len(got) != 1 {
		t.Fatalf("got %d answers, want 1: %v", len(got), got)
	}
	return got[0]
}

// request returns a JSON-RPC request on one line. With meta, params carry the _meta of the
// modern revision.
func request(id any, method string, params map[string]any, meta bool) string {
	p := map[string]any{}
	maps.Copy(p, params)
	if meta {
		p["_meta"] = map[string]any{
			"io.modelcontextprotocol/protocolVersion":    "2026-07-28",
			"io.modelcontextprotocol/clientInfo":         map[string]any{"name": "test-client", "version": "1.0.0"},
			"io.modelcontextprotocol/clientCapabilities": map[string]any{},
		}
	}
	m := map[string]any{"jsonrpc": "2.0", "id": id, "method": method}
	if len(p) > 0 {
		m["params"] = p
	}
	b, err := json.Marshal(m)
	if err != nil {
		panic(err)
	}
	return string(b)
}

// call returns a modern tools/call request of check_config with the arguments.
func call(id int, args map[string]any) string {
	return request(id, "tools/call", map[string]any{"name": "check_config", "arguments": args}, true)
}

// decode decodes the result of a into v, failing the test on an error answer.
func decode(t *testing.T, a answer, v any) {
	t.Helper()
	if a.Error != nil {
		t.Fatalf("got error %d %q, want a result", a.Error.Code, a.Error.Message)
	}
	dec := json.NewDecoder(strings.NewReader(string(a.Result)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		t.Fatalf("result %s: %v", a.Result, err)
	}
}

// wantError checks that a is the error code with an ID equal to id ("" for no ID), and that
// its message holds each of the parts.
func wantError(t *testing.T, a answer, code int, id string, parts ...string) {
	t.Helper()
	if a.Error == nil {
		t.Fatalf("got result %s, want error %d", a.Result, code)
	}
	if a.Error.Code != code {
		t.Errorf("error code = %d (%q), want %d", a.Error.Code, a.Error.Message, code)
	}
	if string(a.ID) != id {
		t.Errorf("id = %s, want %q", a.ID, id)
	}
	for _, p := range parts {
		if !strings.Contains(a.Error.Message, p) {
			t.Errorf("error message %q does not hold %q", a.Error.Message, p)
		}
	}
}

// toolResult is a tools/call result as the modern revision has it.
type toolResult struct {
	ResultType        string               `json:"resultType"`
	Content           []yardarm.MCPContent `json:"content"`
	StructuredContent json.RawMessage      `json:"structuredContent"`
	IsError           *bool                `json:"isError"`
	Meta              map[string]any       `json:"_meta"`
}

// checkResult checks a tool result against the kit's rules and status, and returns the report
// its structured content holds and the lines of its text.
func checkResult(t *testing.T, res toolResult, status yardarm.Status) (*yardarm.Report, []string) {
	t.Helper()
	if len(res.Content) != 1 || res.Content[0].Type != "text" {
		t.Fatalf("content = %+v, want one text item", res.Content)
	}
	if res.IsError == nil {
		t.Fatal("the result has no isError")
	}
	if *res.IsError != (status != yardarm.Done) {
		t.Errorf("isError = %v for status %s", *res.IsError, status)
	}
	text := res.Content[0].Text
	if !strings.HasSuffix(text, "\n") {
		t.Errorf("the text does not end in a newline: %q", text)
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	for _, l := range lines {
		if len(l) > yardarm.HeadBytes {
			t.Errorf("a line of the text has %d bytes, over %d: %q", len(l), yardarm.HeadBytes, l)
		}
	}
	last := lines[len(lines)-1]
	want := fmt.Sprintf("check_config: %s: ", status.Phrase())
	if !strings.HasPrefix(last, want) || !strings.HasSuffix(last, fmt.Sprintf("(exit %d)", status)) {
		t.Errorf("last line = %q, want %q... (exit %d)", last, want, status)
	}
	if err := yardtest.LastLineAgrees(int(status), text); err != nil {
		t.Errorf("last line: %v", err)
	}

	// The structured content is the JSON report: it decodes, its status is the status, its
	// last line is the text's, and it encodes back to the same JSON.
	var r yardarm.Report
	if err := r.UnmarshalJSON(res.StructuredContent); err != nil {
		t.Fatalf("structuredContent does not decode as a report: %v\n%s", err, res.StructuredContent)
	}
	if r.Status() != status {
		t.Errorf("the report's status = %s, want %s", r.Status(), status)
	}
	if r.LastLine() != last {
		t.Errorf("the report's last line = %q, the text's = %q", r.LastLine(), last)
	}
	var fields struct {
		Status   string `json:"status"`
		Exit     int    `json:"exit"`
		LastLine string `json:"last_line"`
	}
	if err := json.Unmarshal(res.StructuredContent, &fields); err != nil {
		t.Fatal(err)
	}
	if fields.Status != status.String() || fields.Exit != int(status) || fields.LastLine != last {
		t.Errorf("structuredContent has status %q, exit %d, last_line %q", fields.Status, fields.Exit, fields.LastLine)
	}
	again, err := r.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	if !sameJSON(t, again, res.StructuredContent) {
		t.Errorf("structuredContent does not round-trip:\n got %s\nwant %s", again, res.StructuredContent)
	}
	return &r, lines
}

func sameJSON(t *testing.T, a, b []byte) bool {
	t.Helper()
	var x, y any
	if err := json.Unmarshal(a, &x); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &y); err != nil {
		t.Fatal(err)
	}
	return reflect.DeepEqual(x, y)
}

// callCheck calls check_config with the arguments in the modern revision and checks the result.
func callCheck(t *testing.T, args map[string]any, status yardarm.Status) (*yardarm.Report, []string) {
	t.Helper()
	var res toolResult
	decode(t, one(t, call(7, args)), &res)
	if res.ResultType != "complete" {
		t.Errorf("resultType = %q, want complete", res.ResultType)
	}
	wantServerInfo(t, res.Meta)
	return checkResult(t, res, status)
}

func wantServerInfo(t *testing.T, meta map[string]any) {
	t.Helper()
	info, _ := meta["io.modelcontextprotocol/serverInfo"].(map[string]any)
	if info["name"] != serverName || info["version"] != serverVersion {
		t.Errorf("_meta = %v, want serverInfo %s %s", meta, serverName, serverVersion)
	}
}

// good is a file that cfgcheck's schema accepts.
const good = "[server]\nhost = \"example.com\"\nport = 8080\n"

// misspelt is good with one key misspelt.
const misspelt = "[server]\nhots = \"example.com\"\nport = 8080\n"

func TestDiscover(t *testing.T) {
	a := one(t, request("d1", "server/discover", nil, true))
	if string(a.ID) != `"d1"` {
		t.Errorf("id = %s, want \"d1\"", a.ID)
	}
	var res struct {
		ResultType        string                     `json:"resultType"`
		SupportedVersions []string                   `json:"supportedVersions"`
		Capabilities      map[string]json.RawMessage `json:"capabilities"`
		TTLMs             *int                       `json:"ttlMs"`
		CacheScope        string                     `json:"cacheScope"`
		Meta              map[string]any             `json:"_meta"`
	}
	decode(t, a, &res)
	if res.ResultType != "complete" {
		t.Errorf("resultType = %q", res.ResultType)
	}
	if want := []string{"2026-07-28", "2025-11-25", "2025-06-18"}; !reflect.DeepEqual(res.SupportedVersions, want) {
		t.Errorf("supportedVersions = %v, want %v", res.SupportedVersions, want)
	}
	if string(res.Capabilities["tools"]) != "{}" || len(res.Capabilities) != 1 {
		t.Errorf("capabilities = %v, want tools only", res.Capabilities)
	}
	if res.TTLMs == nil || *res.TTLMs <= 0 || res.CacheScope != "public" {
		t.Errorf("ttlMs = %v, cacheScope = %q", res.TTLMs, res.CacheScope)
	}
	wantServerInfo(t, res.Meta)
}

func TestToolsList(t *testing.T) {
	var res struct {
		ResultType string           `json:"resultType"`
		Tools      []map[string]any `json:"tools"`
		TTLMs      *int             `json:"ttlMs"`
		CacheScope string           `json:"cacheScope"`
		Meta       map[string]any   `json:"_meta"`
	}
	decode(t, one(t, request(1, "tools/list", nil, true)), &res)
	if res.ResultType != "complete" || res.TTLMs == nil || *res.TTLMs <= 0 || res.CacheScope != "public" {
		t.Errorf("resultType %q, ttlMs %v, cacheScope %q", res.ResultType, res.TTLMs, res.CacheScope)
	}
	wantServerInfo(t, res.Meta)
	if len(res.Tools) != 1 {
		t.Fatalf("tools = %v, want one", res.Tools)
	}
	tool := res.Tools[0]
	if tool["name"] != "check_config" || tool["description"] == "" {
		t.Errorf("tool = %v", tool)
	}
	schema, _ := tool["inputSchema"].(map[string]any)
	if schema["type"] != "object" || !reflect.DeepEqual(schema["required"], []any{"file", "content"}) {
		t.Errorf("inputSchema = %v", schema)
	}
	props, _ := schema["properties"].(map[string]any)
	for _, name := range arguments {
		if _, ok := props[name]; !ok {
			t.Errorf("inputSchema has no property %s", name)
		}
	}
	if len(props) != len(arguments) {
		t.Errorf("inputSchema has %d properties, the tool reads %d", len(props), len(arguments))
	}
	if _, ok := tool["outputSchema"]; ok {
		t.Error("the tool has an outputSchema; docs/mcp.md says it has none")
	}

	// A cursor the server never gave is wrong.
	wantError(t, one(t, request(2, "tools/list", map[string]any{"cursor": "page-2"}, true)), codeInvalidParams, "2", "cursor")
}

func TestCallGood(t *testing.T) {
	r, lines := callCheck(t, map[string]any{"file": "app.conf", "content": good}, yardarm.Done)
	if len(lines) != 1 {
		t.Errorf("text = %q, want the last line only", lines)
	}
	if fs := r.Findings(); len(fs) != 0 {
		t.Errorf("findings = %v, want none", fs)
	}
	if want := "check_config: done: 1 file, 1 section, 2 keys (exit 0)"; lines[len(lines)-1] != want {
		t.Errorf("last line = %q, want %q", lines[len(lines)-1], want)
	}
	var data struct {
		File     string `json:"file"`
		Sections int    `json:"sections"`
		Keys     int    `json:"keys"`
	}
	// A decoded report holds its data as JSON, for the reader to decode into its own type.
	if raw, _ := r.Data.(json.RawMessage); json.Unmarshal(raw, &data) != nil || data.File != "app.conf" || data.Sections != 1 || data.Keys != 2 {
		t.Errorf("data = %s, want app.conf with 1 section and 2 keys", raw)
	}
}

func TestCallMisspeltKey(t *testing.T) {
	r, lines := callCheck(t, map[string]any{"file": "app.conf", "content": misspelt}, yardarm.Refused)
	f := r.Findings()[0]
	if f.Code != "unknown-key" || f.Kind != yardarm.KindInput || f.Write != "host" {
		t.Errorf("first finding = %+v, want unknown-key that writes host", f)
	}
	if f.Place.File != "app.conf" || f.Place.Line != 2 || f.Place.Column != 1 || f.Place.Length != len("hots") {
		t.Errorf("place = %+v, want app.conf:2:1 over 4 bytes", f.Place)
	}
	// The finding's words are conf's; the line's form is the kit's.
	if !strings.HasPrefix(lines[0], "app.conf:2:1: input: ") || !strings.HasSuffix(lines[0], " [unknown-key]") ||
		!strings.Contains(lines[0], "hots") || !strings.Contains(lines[0], "host?") {
		t.Errorf("first line = %q, want app.conf:2:1: input: ... hots ... host? [unknown-key]", lines[0])
	}

	// The advice works: writing it at the place gives a file that passes.
	fixed := strings.Replace(misspelt, "hots", f.Write, 1)
	callCheck(t, map[string]any{"file": "app.conf", "content": fixed}, yardarm.Done)
}

func TestCallSizeLimit(t *testing.T) {
	// The first line is complete within the limit and right; the rest is not read.
	r, lines := callCheck(t, map[string]any{"file": "app.conf", "content": good, "max_bytes": 12}, yardarm.CouldNotTell)
	f := r.Findings()[0]
	if f.Code != "size-limit" || f.Kind != yardarm.KindLimit {
		t.Errorf("first finding = %+v, want size-limit", f)
	}
	if !strings.Contains(lines[len(lines)-1], "size-limit") {
		t.Errorf("last line = %q, want it to name size-limit", lines[len(lines)-1])
	}
	// The advice names the argument that raises the limit, not cfgcheck's flag.
	if f.Fields["flag"] != "max_bytes" || !strings.Contains(f.Advice, "max_bytes") || strings.Contains(f.Advice, "--max-bytes") {
		t.Errorf("advice = %q, fields %v, want it to name max_bytes", f.Advice, f.Fields)
	}

	// A refusal in the part that was read stands beside the limit.
	r, _ = callCheck(t, map[string]any{"file": "app.conf", "content": misspelt, "max_bytes": 30}, yardarm.Refused)
	var codes []string
	for _, f := range r.Findings() {
		codes = append(codes, f.Code)
	}
	if codes[0] != "unknown-key" || codes[len(codes)-1] != "size-limit" {
		t.Errorf("codes = %v, want unknown-key first and size-limit last", codes)
	}
}

func TestCallArguments(t *testing.T) {
	for _, tc := range []struct {
		name  string
		args  map[string]any
		codes []string // the findings' codes, in order
		write string   // the first finding's write
		line  string   // the first line of the text
	}{
		{
			name:  "no arguments",
			args:  nil,
			codes: []string{"missing-argument", "missing-argument"},
			line:  "check_config: usage: missing argument file; add file: the file's name, such as app.conf [missing-argument]",
		},
		{
			name:  "misspelt argument",
			args:  map[string]any{"file": "app.conf", "contents": good},
			codes: []string{"unknown-argument", "missing-argument"},
			write: "content",
			line:  "check_config: usage: unknown argument contents; did you mean content? [unknown-argument]",
		},
		{
			name:  "argument it does not know",
			args:  map[string]any{"file": "app.conf", "content": good, "strict": true},
			codes: []string{"unknown-argument"},
			line:  "check_config: usage: unknown argument strict; the arguments are file, content, max_bytes [unknown-argument]",
		},
		{
			name:  "max_bytes as text",
			args:  map[string]any{"file": "app.conf", "content": good, "max_bytes": "ten"},
			codes: []string{"invalid-argument"},
			line:  `check_config: usage: invalid value "ten" for max_bytes; max_bytes takes a whole number of at least 1 [invalid-argument]`,
		},
		{
			name:  "max_bytes zero",
			args:  map[string]any{"file": "app.conf", "content": good, "max_bytes": 0},
			codes: []string{"invalid-argument"},
		},
		{
			name:  "max_bytes not whole",
			args:  map[string]any{"file": "app.conf", "content": good, "max_bytes": 1.5},
			codes: []string{"invalid-argument"},
		},
		{
			name:  "empty file name",
			args:  map[string]any{"file": "", "content": good},
			codes: []string{"invalid-argument"},
			line:  `check_config: usage: invalid value "" for file; file takes a file name such as app.conf [invalid-argument]`,
		},
		{
			name:  "content as a list",
			args:  map[string]any{"file": "app.conf", "content": []string{"[server]"}},
			codes: []string{"invalid-argument"},
			line:  `check_config: usage: invalid value ["[server]"] for content; content takes text [invalid-argument]`,
		},
		{
			name:  "content null",
			args:  map[string]any{"file": "app.conf", "content": nil},
			codes: []string{"invalid-argument"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, lines := callCheck(t, tc.args, yardarm.Usage)
			var codes []string
			for _, f := range r.Findings() {
				codes = append(codes, f.Code)
				if f.Kind != yardarm.KindUsage || f.Place.Key == "" {
					t.Errorf("finding %+v: want kind usage and a place with a key", f)
				}
			}
			if !reflect.DeepEqual(codes, tc.codes) {
				t.Errorf("codes = %v, want %v", codes, tc.codes)
			}
			if w := r.Findings()[0].Write; w != tc.write {
				t.Errorf("write = %q, want %q", w, tc.write)
			}
			if tc.line != "" && lines[0] != tc.line {
				t.Errorf("first line:\n got %q\nwant %q", lines[0], tc.line)
			}
		})
	}
}

func TestCallPanicIsNotARefusal(t *testing.T) {
	saved := check
	t.Cleanup(func() { check = saved })
	check = func(*yardarm.Report, string, []byte, int) conf.File { panic("index out of range [3] with length 3") }
	r, lines := callCheck(t, map[string]any{"file": "app.conf", "content": good}, yardarm.CouldNotTell)
	if f := r.Findings()[0]; f.Code != "internal-panic" {
		t.Errorf("finding = %+v, want internal-panic", f)
	}
	if !strings.HasPrefix(lines[0], "check_config: internal: ") || !strings.HasSuffix(lines[0], " [internal-panic]") ||
		!strings.Contains(lines[0], "index out of range [3] with length 3") {
		t.Errorf("first line = %q, want check_config: internal: ... the panic ... [internal-panic]", lines[0])
	}
}

func TestUnknownTool(t *testing.T) {
	a := one(t, request(4, "tools/call", map[string]any{"name": "check_conifg", "arguments": map[string]any{}}, true))
	wantError(t, a, codeInvalidParams, "4", "Unknown tool: check_conifg; did you mean check_config?")
	a = one(t, request(5, "tools/call", map[string]any{"name": "lint"}, true))
	wantError(t, a, codeInvalidParams, "5", "Unknown tool: lint")
	if strings.Contains(a.Error.Message, "did you mean") {
		t.Errorf("message %q suggests a tool that is not close", a.Error.Message)
	}
}

func TestProtocolErrors(t *testing.T) {
	modernMeta := `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}`
	for _, tc := range []struct {
		name string
		line string
		code int
		id   string // "" when the answer must have no ID
		part string
	}{
		{"cut JSON", `{"jsonrpc":"2.0","id":1,"method":"tools/list"`, codeParseError, "", "not valid JSON"},
		{"not JSON", `tools/list please`, codeParseError, "", "not valid JSON"},
		{"batch", `[{"jsonrpc":"2.0","id":1,"method":"tools/list"}]`, codeInvalidRequest, "", "batch"},
		{"not an object", `"tools/list"`, codeInvalidRequest, "", "not a JSON object"},
		{"no jsonrpc", `{"id":1,"method":"tools/list"}`, codeInvalidRequest, "1", `"jsonrpc": "2.0"`},
		{"null id", `{"jsonrpc":"2.0","id":null,"method":"tools/list"}`, codeInvalidRequest, "", "string or an integer"},
		{"fraction id", `{"jsonrpc":"2.0","id":1.5,"method":"tools/list"}`, codeInvalidRequest, "", "string or an integer"},
		{"no method", `{"jsonrpc":"2.0","id":"a"}`, codeInvalidRequest, `"a"`, "no method"},
		{"params a list", `{"jsonrpc":"2.0","id":3,"method":"tools/list","params":[1]}`, codeInvalidParams, "3", "params"},
		{"unknown method", `{"jsonrpc":"2.0","id":3,"method":"resources/list","params":{` + modernMeta + `}}`, codeMethodNotFound, "3", "resources/list"},
		{"ping is gone in 2026-07-28", `{"jsonrpc":"2.0","id":3,"method":"ping","params":{` + modernMeta + `}}`, codeMethodNotFound, "3", "ping"},
		{"no capabilities", `{"jsonrpc":"2.0","id":3,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}`, codeInvalidParams, "3", "clientCapabilities"},
		{"no revision and no initialize", `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"check_config"}}`, codeInvalidParams, "3", "protocolVersion"},
		{"discover without _meta", `{"jsonrpc":"2.0","id":3,"method":"server/discover"}`, codeInvalidParams, "3", "protocolVersion"},
		{"arguments not an object", `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"check_config","arguments":"app.conf",` + modernMeta + `}}`, codeInvalidParams, "3", "arguments"},
		{"no tool name", `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{` + modernMeta + `}}`, codeInvalidParams, "3", "params.name"},
		{"initialize without a revision", `{"jsonrpc":"2.0","id":3,"method":"initialize","params":{}}`, codeInvalidParams, "3", "protocolVersion"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wantError(t, one(t, tc.line), tc.code, tc.id, tc.part)
		})
	}
}

func TestUnsupportedVersion(t *testing.T) {
	line := `{"jsonrpc":"2.0","id":9,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"1900-01-01","io.modelcontextprotocol/clientCapabilities":{}}}}`
	a := one(t, line)
	wantError(t, a, codeUnsupportedVersion, "9", "Unsupported protocol version")
	want := map[string]any{"supported": []any{"2026-07-28", "2025-11-25", "2025-06-18"}, "requested": "1900-01-01"}
	if !reflect.DeepEqual(a.Error.Data, want) {
		t.Errorf("data = %v, want %v", a.Error.Data, want)
	}
}

func TestNoAnswer(t *testing.T) {
	got := exchange(t,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":1}}`,
		`{"jsonrpc":"2.0","method":"notifications/made_up"}`,
		`{"jsonrpc":"2.0","id":7,"result":{}}`,
		``,
		`   `,
	)
	if len(got) != 0 {
		t.Errorf("got answers %v to notifications, a response and blank lines, want none", got)
	}
}

func TestLegacySession(t *testing.T) {
	got := exchange(t,
		request(1, "initialize", map[string]any{
			"protocolVersion": "2025-11-25",
			"capabilities":    map[string]any{},
			"clientInfo":      map[string]any{"name": "test-client", "version": "1.0.0"},
		}, false),
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		request(2, "ping", nil, false),
		request(3, "tools/list", nil, false),
		request(4, "tools/call", map[string]any{"name": "check_config", "arguments": map[string]any{"file": "app.conf", "content": misspelt}}, false),
	)
	if len(got) != 4 {
		t.Fatalf("got %d answers, want 4", len(got))
	}
	var init struct {
		ProtocolVersion string                     `json:"protocolVersion"`
		Capabilities    map[string]json.RawMessage `json:"capabilities"`
		ServerInfo      implementation             `json:"serverInfo"`
	}
	decode(t, got[0], &init)
	if init.ProtocolVersion != "2025-11-25" || string(init.Capabilities["tools"]) != "{}" || init.ServerInfo.Name != serverName {
		t.Errorf("initialize result = %+v", init)
	}
	if string(got[1].Result) != "{}" {
		t.Errorf("ping result = %s, want {}", got[1].Result)
	}
	var list struct {
		Tools []toolInfo `json:"tools"`
	}
	decode(t, got[2], &list) // no resultType, ttlMs, cacheScope or _meta in a legacy answer
	if len(list.Tools) != 1 || list.Tools[0].Name != toolName {
		t.Errorf("tools = %+v", list.Tools)
	}
	var res toolResult
	decode(t, got[3], &res)
	if res.ResultType != "" || res.Meta != nil {
		t.Errorf("a legacy tool result has resultType %q and _meta %v", res.ResultType, res.Meta)
	}
	checkResult(t, res, yardarm.Refused)
}

func TestInitializeAgreesOnARevision(t *testing.T) {
	for requested, agreed := range map[string]string{
		"2025-11-25": "2025-11-25",
		"2025-06-18": "2025-06-18",
		"2025-03-26": "2025-11-25", // the client decides whether it can go on
		"2026-07-28": "2025-11-25", // a modern revision is not opened with initialize
	} {
		var res struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		a := one(t, request(1, "initialize", map[string]any{"protocolVersion": requested, "capabilities": map[string]any{}}, false))
		if err := json.Unmarshal(a.Result, &res); err != nil || res.ProtocolVersion != agreed {
			t.Errorf("initialize %s: got %s, want protocolVersion %s", requested, a.line, agreed)
		}
	}
}

func TestBothRevisionsOnOneServer(t *testing.T) {
	got := exchange(t,
		request(1, "initialize", map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{}}, false),
		call(2, map[string]any{"file": "app.conf", "content": good}),
		request(3, "tools/call", map[string]any{"name": "check_config", "arguments": map[string]any{"file": "app.conf", "content": good}}, false),
	)
	if len(got) != 3 {
		t.Fatalf("got %d answers, want 3", len(got))
	}
	var modern, legacy toolResult
	decode(t, got[1], &modern)
	decode(t, got[2], &legacy)
	if modern.ResultType != "complete" || legacy.ResultType != "" {
		t.Errorf("resultType: modern %q, legacy %q", modern.ResultType, legacy.ResultType)
	}
	if !reflect.DeepEqual(modern.Content, legacy.Content) || !sameJSON(t, modern.StructuredContent, legacy.StructuredContent) {
		t.Error("the two revisions give different tool results")
	}
}

func TestMalformedLineDoesNotStopTheServer(t *testing.T) {
	got := exchange(t,
		`{"jsonrpc":"2.0","id":1,"method":"tools/list",`,
		request(2, "tools/list", nil, true),
	)
	if len(got) != 2 {
		t.Fatalf("got %d answers, want 2", len(got))
	}
	wantError(t, got[0], codeParseError, "")
	if got[1].Error != nil || string(got[1].ID) != "2" {
		t.Errorf("second answer = %s", got[1].line)
	}
}

func TestMessageTooLong(t *testing.T) {
	short := request(2, "tools/list", nil, true)
	long := call(1, map[string]any{"file": "app.conf", "content": strings.Repeat("# comment\n", 40)})
	s := &server{maxMessage: len(short)}
	if len(long) <= s.maxMessage {
		t.Fatalf("the long message has %d bytes, the limit is %d", len(long), s.maxMessage)
	}
	got := exchangeWith(t, s, long, short)
	if len(got) != 2 {
		t.Fatalf("got %d answers, want 2", len(got))
	}
	wantError(t, got[0], codeInvalidRequest, "", fmt.Sprintf("longer than %d bytes", s.maxMessage))
	if got[1].Error != nil {
		t.Errorf("the request after the long one got %s", got[1].line)
	}
}

func TestReadLine(t *testing.T) {
	for _, tc := range []struct {
		in    string
		max   int
		lines []string
		long  []bool
	}{
		{"a\nbb\n", 10, []string{"a", "bb"}, []bool{false, false}},
		{"a\r\nbb", 10, []string{"a", "bb"}, []bool{false, false}},
		{"abc\nabcd\n", 3, []string{"abc", ""}, []bool{false, true}},
		{"abcd\nab\n", 3, []string{"", "ab"}, []bool{true, false}},
		{strings.Repeat("x", 40) + "\nok\n", 39, []string{"", "ok"}, []bool{true, false}},
	} {
		// A small buffer makes long lines come in several chunks.
		r := bufio.NewReaderSize(strings.NewReader(tc.in), 16)
		var lines []string
		var long []bool
		for {
			line, tooLong, err := readLine(r, tc.max)
			if err == io.EOF && len(line) == 0 && !tooLong {
				break
			}
			lines = append(lines, string(line))
			long = append(long, tooLong)
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
		}
		if !reflect.DeepEqual(lines, tc.lines) || !reflect.DeepEqual(long, tc.long) {
			t.Errorf("readLine(%q, %d) = %q %v, want %q %v", tc.in, tc.max, lines, long, tc.lines, tc.long)
		}
	}
}

// TestPipe drives the server as a client does: it writes a request, waits for the answer, then
// writes the next; then it closes the server's input, and serve must return.
func TestPipe(t *testing.T) {
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	done := make(chan error, 1)
	go func() {
		err := newServer().serve(inR, outW)
		outW.CloseWithError(err)
		done <- err
	}()
	answers := bufio.NewReader(outR)
	for i, line := range []string{
		request(1, "server/discover", nil, true),
		request(2, "tools/list", nil, true),
		call(3, map[string]any{"file": "app.conf", "content": misspelt}),
	} {
		if _, err := io.WriteString(inW, line+"\n"); err != nil {
			t.Fatal(err)
		}
		got, err := answers.ReadString('\n')
		if err != nil {
			t.Fatalf("answer %d: %v", i+1, err)
		}
		var a answer
		if err := json.Unmarshal([]byte(got), &a); err != nil || string(a.ID) != fmt.Sprint(i+1) {
			t.Fatalf("answer %d = %q", i+1, got)
		}
	}
	if err := inW.Close(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Errorf("serve returned %v at the end of its input, want nil", err)
	}
	if rest, _ := io.ReadAll(answers); len(rest) != 0 {
		t.Errorf("the server wrote %q after its input ended", rest)
	}
}

func TestCodes(t *testing.T) {
	yardtest.CheckCatalog(t, codes)
}
