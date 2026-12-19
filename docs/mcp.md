# The report as an MCP tool result

An MCP server has no exit status and no stderr. `Report.MCPResult` returns a report as the result
of a `tools/call`: the text form as the content, the JSON form as the structured content, and
`isError` true unless the status is done.

[examples/mcp](../examples/mcp) is a working server built that way: a stdio MCP server in the root
module, standard library only, with one tool, `check_config`, that checks the text of a `.conf`
file with cfgcheck's rules (the `conf` package of [examples/cfgcheck](../examples/cfgcheck)). This
page says what its results hold, when `isError` is true, how it answers the protocol, where the kit
and the specification differ, and what a real exchange looks like.

## The specification it follows

The latest published revision of the Model Context Protocol is **2026-07-28**, checked on
2026-12-19. The server speaks it: there is no `initialize`, every request carries the client's
revision and capabilities in `_meta`, the server answers `server/discover`, every result has
`resultType`, `tools/list` says how long its answer may be cached, and every result names the
server in `_meta`.

The server is also dual-era, as the versioning page allows: it answers clients of **2025-11-25**
and **2025-06-18**, which open with `initialize`, in the same process. Both revisions have
`structuredContent` in tool results. A request with neither `_meta` nor an `initialize` before it
gets an error that says what to send.

The pages read, in their Markdown form, on 2026-12-19:

- [Specification index (latest)](https://modelcontextprotocol.io/specification/latest), which is
  2026-07-28
- [2026-07-28 changelog](https://modelcontextprotocol.io/specification/2026-07-28/changelog)
- [Base protocol](https://modelcontextprotocol.io/specification/2026-07-28/basic/index): messages,
  error codes, `resultType` and `_meta`
- [Versioning](https://modelcontextprotocol.io/specification/2026-07-28/basic/versioning), with
  backward compatibility for revisions that use `initialize`
- [stdio transport](https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/stdio)
- [server/discover](https://modelcontextprotocol.io/specification/2026-07-28/server/discover)
- [Tools](https://modelcontextprotocol.io/specification/2026-07-28/server/tools)
- [Caching](https://modelcontextprotocol.io/specification/2026-07-28/server/utilities/caching)
- [Schema reference](https://modelcontextprotocol.io/specification/2026-07-28/schema)
- [2025-11-25 lifecycle](https://modelcontextprotocol.io/specification/2025-11-25/basic/lifecycle)
- [2025-11-25 tools](https://modelcontextprotocol.io/specification/2025-11-25/server/tools)
- the site's page index, [llms.txt](https://modelcontextprotocol.io/llms.txt), to find them

## Answering a tool call with the kit

A tool call is a run: make a report, add a finding for each thing wrong, and return
`r.MCPResult()`. From [tool.go](../examples/mcp/tool.go), shortened:

```go
r := yardarm.NewReport(yardarm.Tool{Name: "check_config", Version: serverVersion,
	Whole: "structuredContent has all of it"})
defer func() { // a bug is "could not tell", never a refusal of the input
	if v := recover(); v != nil {
		r.Add(yardarm.InternalPanic.At(yardarm.Place{}, "panic", fmt.Sprint(v)))
		res = r.MCPResult()
	}
}()
file, content, maxBytes := readArguments(r, args) // usage findings for wrong arguments
if r.Status() != yardarm.Done {
	return r.MCPResult()
}
f := checkContent(r, file, content, maxBytes) // conf's findings
r.Summary = fmt.Sprintf("1 file, %s, %s", count(f.Sections, ...), count(f.Keys, ...))
r.Data = f
return r.MCPResult()
```

`MCPResult` has no `MarshalJSON` of its own, so a server can embed it in the result its revision
wants. For 2026-07-28 the server adds `resultType` and `_meta` around it:

```go
type callResult struct {
	ResultType string `json:"resultType,omitempty"` // "complete"; left out for 2025 clients
	yardarm.MCPResult
	Meta *resultMeta `json:"_meta,omitempty"`
}
```

Three things in the example are choices for MCP, not rules of the kit:

- **Places are argument names.** A wrong argument is a usage finding whose place has `Key` set to
  the argument's name (`file`, `content`, `max_bytes`); the text then starts with the tool's name.
  A finding in the content keeps conf's place, `app.conf:2:1`, with the file name the call gave.
- **The advice names the argument that changes the limit.** conf's size-limit finding says to
  raise the limit with `--max-bytes`, cfgcheck's flag. The server says it again with
  `Finding.With("flag", "max_bytes")`, the argument a tool call has instead.
- **The summary holds no input.** It is cfgcheck's, `1 file, 1 section, 2 keys`, without the file
  name: a name such as `errors.conf` would put a word that reads as a failure in the last line of
  a run that passed.

## What the result holds

| Field | What it holds |
|---|---|
| `content` | One `text` item: the report's text form. One line per finding, at most 20, each at most 200 bytes, then a cut line when a value was shortened or a finding left out, then the last line, which names the status: `check_config: refused: 1 finding; first: unknown-key (exit 1)`. |
| `structuredContent` | The JSON report of [format.md](format.md), compact: `schema`, `tool`, `version`, `status`, `exit`, `last_line`, every finding whole (kind, code, place, finding, advice, the literal to `write`, fields) and `data`, here what conf learned about the file. Nothing in it is cut. `Report.UnmarshalJSON` reads it back. |
| `isError` | `true` unless the status is done. |

## When isError is true

| Status | `isError` | In this server |
|---|---|---|
| done | `false` | The content passed. |
| refused | `true` | The content is wrong: a misspelled key, a missing required key, a value out of range. |
| usage error | `true` | The call is wrong: an argument missing, unknown or of the wrong kind. |
| could not tell | `true` | Nothing was found wrong, but the server cannot say the content is right: `max_bytes` cut it, or the tool met a bug. |

The specification sorts a tool's errors in two. Protocol errors are for requests that are wrong in
themselves, such as an unknown tool. Tool execution errors go in the result with `isError: true`,
and the tools page lists input validation errors among them, as feedback a model can act on. A
wrong argument value, a wrong file and a limit are all things the model can act on, so all three
are results, with a finding that says what to write or change.

"Could not tell" is `isError: true` too. A client or a model that reads only `isError` must never
take a run that found nothing wrong, but read only part of the file, for a pass. The text and the
structured content say which status it was and what to change to get an answer.

The text of three more calls, from the same server. A good file:

```text
check_config: done: 1 file, 1 section, 2 keys (exit 0)
```

The same file with `"max_bytes": 12`:

```text
app.conf: limit: size limit reached before all of the input was read; raise the limit of 12 bytes with max_bytes [size-limit]
check_config: could not tell: size-limit; nothing was found wrong (exit 3)
```

`contents` written for `content`:

```text
check_config: usage: unknown argument contents; did you mean content? [unknown-argument]
check_config: usage: missing argument content; add content: the file's whole text [missing-argument]
check_config: usage error: 2 findings; first: unknown-argument (exit 2)
```

## Protocol errors

| The message | The answer |
|---|---|
| A line that is not JSON | `-32700`, and the server reads the next line |
| A JSON array (a batch) | `-32600`: MCP has no batches |
| Not an object, `jsonrpc` not `"2.0"`, no method, or an `id` that is not a string or an integer | `-32600` |
| A method the server does not have, such as `ping` in 2026-07-28 | `-32601`, `Method not found: ping` |
| `params` or `arguments` not an object, no tool name, or a required `_meta` field missing | `-32602`, saying what to send |
| A revision it does not speak | `-32022`, `Unsupported protocol version`, with `data` holding the supported revisions and the requested one |
| An unknown tool | `-32602`, `Unknown tool: NAME`, and `; did you mean check_config?` when the name is close |
| A notification, or a response | no answer |
| A line longer than 32 MiB | `-32600`, and the line is not read |

When the server cannot read a message's `id`, as for a line that is not JSON, its error has no
`id`: MCP's error responses allow that. Plain JSON-RPC 2.0 sends `"id": null` there instead.

## A real exchange

A call with a misspelled key, from the repository's root. The request is one line, and so is the
answer; `python3 -m json.tool` only indents it:

```sh
go run ./examples/mcp <<'EOF' | python3 -m json.tool --indent 2
{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"check_config","arguments":{"file":"app.conf","content":"[server]\nhots = \"example.com\"\nport = 8080\n"},"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}}}
EOF
```

```json
{
  "jsonrpc": "2.0",
  "id": 2,
  "result": {
    "resultType": "complete",
    "content": [
      {
        "type": "text",
        "text": "app.conf:2:1: input: unknown key hots in [server]; did you mean host? [unknown-key]\ncheck_config: refused: 1 finding; first: unknown-key (exit 1)\n"
      }
    ],
    "structuredContent": {
      "schema": 1,
      "tool": "check_config",
      "version": "0.1.0",
      "status": "refused",
      "exit": 1,
      "last_line": "check_config: refused: 1 finding; first: unknown-key (exit 1)",
      "findings": [
        {
          "kind": "input",
          "code": "unknown-key",
          "place": {
            "file": "app.conf",
            "line": 2,
            "column": 1,
            "length": 4
          },
          "finding": "unknown key hots in [server]",
          "advice": "did you mean host?",
          "write": "host",
          "fields": {
            "key": "hots",
            "keys": [
              "host",
              "port",
              "tags"
            ],
            "section": "server",
            "suggestion": "host"
          }
        }
      ],
      "data": {
        "file": "app.conf",
        "sections": 1,
        "keys": 2
      }
    },
    "isError": true,
    "_meta": {
      "io.modelcontextprotocol/serverInfo": {
        "name": "cfgcheck-mcp",
        "version": "0.1.0"
      }
    }
  }
}
```

The text gives an agent what it needs first: the place, the kind, the literal to write (`host`),
the code and the status. The structured content has the same finding whole, with its fields, and
`data`.

Four protocol errors from one run: an unknown tool, a line that is not JSON, a revision the server
does not speak, and a request with neither `_meta` nor an `initialize` before it:

```sh
go run ./examples/mcp <<'EOF'
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"check_conifg","arguments":{},"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}}}
{"jsonrpc":"2.0","id":4,"method":"tools/list",
{"jsonrpc":"2.0","id":5,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-03-01","io.modelcontextprotocol/clientCapabilities":{}}}}
{"jsonrpc":"2.0","id":6,"method":"tools/list"}
EOF
```

```text
{"jsonrpc":"2.0","id":3,"error":{"code":-32602,"message":"Unknown tool: check_conifg; did you mean check_config?"}}
{"jsonrpc":"2.0","error":{"code":-32700,"message":"the message is not valid JSON"}}
{"jsonrpc":"2.0","id":5,"error":{"code":-32022,"message":"Unsupported protocol version","data":{"requested":"2026-03-01","supported":["2026-07-28","2025-11-25","2025-06-18"]}}}
{"jsonrpc":"2.0","id":6,"error":{"code":-32602,"message":"missing _meta io.modelcontextprotocol/protocolVersion: send it on every request (2026-07-28), or open with initialize (2025-11-25 and earlier)"}}
```

## Where the kit and the specification differ

- **`resultType`.** A 2026-07-28 result must have `resultType`, `"complete"` for a finished call.
  `MCPResult` has no such field, since 2025 results have none; the server embeds `MCPResult` and
  adds it. A client treats a result without it as complete, for older servers' sake.
- **The server's name in `_meta`.** A 2026-07-28 server should put
  `io.modelcontextprotocol/serverInfo` in the `_meta` of every result. The kit has no field for
  it; the server adds it.
- **The text content is not the serialized JSON.** The tools page says that, for backward
  compatibility, a tool that returns structured content should also return the serialized JSON in
  a text block. The kit's text content is the text form instead: it is what an agent reads first,
  each line puts the kind, the place and the literal to write within 200 bytes, and the last line
  names the status. The JSON is in `structuredContent`, whole. A client that reads only `content`
  gets every finding it needs to act on, up to 20, but not the JSON.
- **No `outputSchema`.** The kit gives no JSON Schema for its report, so the tool declares none;
  the specification makes it optional. The report's form is fixed (`"schema": 1`, described in
  [format.md](format.md)), so a schema could describe it. A server that declares one must then
  return structured content that conforms, and clients should check it.
- **`(exit N)` in the last line.** MCP has no exit status. The last line is the same as the
  command line's, so that an agent reads the same status in both; N is the status's number,
  0 to 3.

## How it is tested

[server_test.go](../examples/mcp/server_test.go) drives `serve` in the test's process, one line in
and one line out, and checks every field that matters: `server/discover`; `tools/list` in both
eras; `tools/call` on a good file, on a misspelled key (the literal to write, put at its place,
gives a file that passes), over a size limit, with each kind of wrong argument, and with work that
panics; an unknown tool; malformed JSON and every protocol error above; an unsupported revision;
`initialize` for each revision; both eras on one server; a line over the limit; and a client on a
pipe that writes, waits for the answer, then closes the server's input, after which `serve`
returns. For every result, `structuredContent` goes through `Report.UnmarshalJSON` and back to the
same JSON, its status and last line agree with the text, and every line of text fits 200 bytes.
`yardtest.CheckCatalog` checks the server's own codes.

```sh
go test -race ./examples/mcp/
```

## What is not tested or not done

- **No real MCP client has been run against it.** The tests send lines written from the
  specification pages above; no agent host, SDK or inspector has talked to the server.
- Only the stdio transport; no Streamable HTTP.
- No rate limit and no access control. The tools page's security section asks servers for both;
  this server answers one client on stdio, one message at a time.
- No cancellation (a `notifications/cancelled` is read and ignored: the call it names has been
  answered by then), progress, logging, list-changed notifications, subscriptions or input-required
  results. `tools/list` has one page.
- No `outputSchema`, as above.
