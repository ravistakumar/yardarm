# The report format

This page is the contract between a tool built with yardarm and whoever reads its output: an agent,
a person, or a program. It is for you if you write such a tool, or a program that reads one. The
reasons behind each rule are in [design.md](design.md).

Every example on this page is the real output of the example tool,
[cfgcheck](../examples/cfgcheck/README.md), built from this repository with
`go build -trimpath -buildvcs=false` and run in its folder, `examples/cfgcheck`, where its test files
are. Given a file with a misspelled key:

```text
$ cat testdata/typo-key.conf
# planted: a misspelt key, prot for port
[server]
host = "example.com"
prot = 8080
$ cfgcheck check testdata/typo-key.conf
testdata/typo-key.conf:4:1: input: unknown key prot in [server]; did you mean port? [unknown-key]
cfgcheck: refused: 1 finding; first: unknown-key (exit 1)
```

The first line is the finding: where, what kind, what is wrong, what to write instead, and the
code. The last line gives the verdict and the exit status, which is 1. With `--json`, the same
report is one JSON object on stdout ([below](#the-json-form)). The files below that are not in
`testdata` were made for this page, each with the one line its example needs.

## Streams

A run ends with one report, written once by `Report.Finish` (or by `Run`, which calls it):

- **Text form** (the default): the findings, a cut line if anything was cut, and the last line, on
  **stderr**. The kit writes nothing on stdout; a tool writes its own result there before it
  finishes the report.
- **JSON form** (when `Report.JSON` is true, which a tool sets from its own flag, such as
  `--json`): one JSON object on **stdout**, and nothing on stderr.

`Finish` returns the exit status, and the tool exits with it. When the report cannot be written (a
full disk, a closed pipe), a run that would have ended done returns 3 instead: nobody could read
that report, so the run must not count as a pass. A run with any other status keeps it.

## Kinds and exit statuses

Each finding has a kind from a closed list. The kind says who must act, and decides the status.

| Kind | Who must act | Status | Exit |
| --- | --- | --- | --- |
| `usage` | the caller: the call is wrong (a flag, an operand, a command, a file that does not exist) | usage error | 2 |
| `input` | the caller: what the call names or gives is wrong (a file's content, a value) | refused | 1 |
| `conflict` | the caller: the call clashes with the state it meets (a file that exists already) | refused | 1 |
| `limit` | no one is at fault: a limit of time, size or work stopped the tool | could not tell | 3 |
| `unavailable` | no one is at fault: something the tool needs is missing or unreachable | could not tell | 3 |
| `internal` | the tool's authors: a bug, or an error the tool does not classify | could not tell | 3 |
| `note` | no one: information | does not change the status | - |

The run's status is decided by its findings, in this order: any `usage` finding gives exit 2; else
any `input` or `conflict` finding gives exit 1; else any `limit`, `unavailable` or `internal`
finding gives exit 3; else exit 0. So a refusal stands when a limit was also met, or when the tool
panicked after it found the refusal. By themselves, a limit, a missing service, a panic and an error
the tool did not classify give 3, never 1 or 2. A finding built by hand with a kind that is not in
the list is replaced by an `unclassified-error` finding, of kind `internal`, that says so.

| Exit | Status (`status` in JSON) | Phrase (the last line) |
| --- | --- | --- |
| 0 | `done` | `done` |
| 1 | `refused` | `refused` |
| 2 | `usage` | `usage error` |
| 3 | `could-not-tell` | `could not tell` |

## The text form

### The finding line

```text
WHERE: KIND: FINDING; ADVICE [CODE]
```

- **WHERE** is the place: `FILE:LINE:COLUMN`, `FILE:LINE` or `FILE`, with the file named as the
  caller gave it. When the place has no file (an argument, or no place at all), WHERE is the tool's
  name.
- **KIND** is the kind word from the table above.
- **FINDING** says what is wrong, rendered from the code's finding template.
- **ADVICE** says what to write or do instead, rendered from the first advice template whose fields
  are all set. With none, the line has no advice and no `; `.
- **CODE** is the code's ID. It never changes meaning and is never renamed, so a program or a skill
  can key on it; the codes page of the tool has a heading for each.

Findings are sorted by kind, in the order of the table above, and keep the order they were added in
within a kind. The JSON form uses the same order. At most 20 finding lines are written; the rest are
counted in the cut line.

### Values in a line

The finding and the advice are filled with the finding's field values: a string as it is, a
`[]string` joined with `, `, numbers and booleans as Go's `fmt` prints them, and an unset field as
nothing.

Every part of every line is escaped, the values and also the place, the tool's name, the code and
the summary, so that nothing can start a new line or hide text:

- `\n`, `\r` and `\t` for those three;
- `\xNN` for any other control byte and for a byte that is not valid UTF-8;
- `\uNNNN` for the C1 control characters, the line and paragraph separators (U+2028, U+2029) and the
  characters that change the direction of text (U+061C, U+200E, U+200F, U+202A to U+202E, U+2066
  to U+2069).

A backslash is written as it is. The JSON form holds the values unescaped, beyond JSON's own
escaping, with one exception: JSON cannot hold a byte that is not valid UTF-8, so there each such
byte becomes U+FFFD (the replacement character), where the text form shows `\xNN`.

Here line 4 of `esc.conf` holds a key with the escape byte 0x1b and a terminal color code in it,
the key in `bidi.conf` ends with U+202E (which turns the text after it right to left), and the third
file's name holds a new line:

```text
$ cfgcheck check esc.conf
esc.conf:4:1: input: invalid key co\x1b[31mlor; write the key's name with letters, digits, '_' and '-' only [invalid-key]
cfgcheck: refused: 1 finding; first: invalid-key (exit 1)
$ cfgcheck check bidi.conf
bidi.conf:4:1: input: invalid key admin\u202e; write the key's name with letters, digits, '_' and '-' only [invalid-key]
cfgcheck: refused: 1 finding; first: invalid-key (exit 1)
$ cfgcheck check "$(printf 'new\nline.conf')"
new\nline.conf:1:2: input: unknown section [servr]; did you mean server? [unknown-section]
cfgcheck: refused: 1 finding; first: unknown-section (exit 1)
```

### The line budget

Every line of text is at most 200 bytes (`yardarm.HeadBytes`). To keep a finding line within it:

1. A field value whose escaped text is longer than 64 bytes (`yardarm.FieldBytes`) is cut in the
   middle: its first 40 bytes, then `…[cut N bytes]…`, then its last 16 bytes, where N counts the
   bytes of escaped text left out (`…[cut 1 byte]…` for one). A value is cut only when the cut
   makes it shorter, so a value of 65 to 76 bytes stays whole. A cut never splits a character or
   an escape.
2. If the line is still too long, every value is cut again, to its first 8 bytes, the marker and
   its last 8 bytes, again only when that makes it shorter.
3. If it is still too long, the end of the finding clause is replaced by `…`.

The value to write (below) is never cut. Other values in the advice may be cut in steps 1 and 2, but
the advice itself is never shortened, and neither are the place and the code. When those alone
exceed 200 bytes, the finding clause is reduced to `…` and the line goes over the budget: the one
case in which a finding line may. `yardtest.CheckCatalog` reports a code whose example line does
not fit. The cut line and the last line are shortened with `…` in the same way; only a tool name or
a `Tool.Whole` that fills the budget by itself can make them longer.

The key in `pool.conf` has 69 bytes. Cut, it would take 76 (40, the 20-byte marker, 16), so it stays
whole. The key in `shrink.conf` has 102 bytes, and the marker counts the 46 that were left out:

```text
$ cfgcheck check pool.conf
pool.conf:4:1: input: unknown key idle_connections_kept_open_for_each_upstream_host_in_the_pool_at_most in [server]; the keys of [server] are host, port, tags [unknown-key]
cfgcheck: refused: 1 finding; first: unknown-key (exit 1)
$ cfgcheck check shrink.conf
shrink.conf:4:1: input: unknown key idle_connections_kept_open_for_each_upst…[cut 46 bytes]…o_its_first_size in [server]; the keys of [server] are host, port, tags [unknown-key]
cfgcheck: cut: 1 value shortened; rerun with --json for all of it
cfgcheck: refused: 1 finding; first: unknown-key (exit 1)
```

### The cut line

When a value was shortened or a finding line left out, one line says so, before the last line:

```text
TOOL: cut: WHAT; WHOLE
```

WHAT is `1 value shortened`, `N values shortened`, `N findings not shown`, or both joined by
` and `. The values counted are the field values that were cut, and those left out when step 3 cut
the end of a finding clause; a clause cut in step 3 counts as one value when no value of its line
was cut or left out. WHOLE is the tool's `Tool.Whole`, such as `rerun with --json for all of it`, or
`the JSON report has all of it` when the tool sets none. The JSON form is never cut.

`many.conf` has 25 keys that `[server]` does not know. The text shows the first 20; these are the
last three lines it writes:

```text
$ cfgcheck check many.conf 2>&1 | tail -n 3
many.conf:23:1: input: unknown key extra20 in [server]; the keys of [server] are host, port, tags [unknown-key]
cfgcheck: cut: 5 findings not shown; rerun with --json for all of it
cfgcheck: refused: 25 findings; first: unknown-key (exit 1)
```

### The last line

The last line names the status and the exit status, and never disagrees with the exit status:

```text
TOOL: done: SUMMARY (exit 0)
TOOL: refused: N findings; first: CODE (exit 1)
TOOL: usage error: N findings; first: CODE (exit 2)
TOOL: could not tell: CODE; nothing was found wrong (exit 3)
```

- **done**: SUMMARY is the tool's `Report.Summary`, or `no findings`. With notes, it ends in
  `; 1 note` or `; K notes`.
- **refused**: N counts the findings of kind `input` and `conflict` (`1 finding`, `2 findings`), and
  CODE is the first of them.
- **usage error**: N counts the findings of kind `usage`, and CODE is the first of them.
- **could not tell**: CODE is the first finding of kind `limit`, `unavailable` or `internal`; when
  there are more, it reads `CODE and N more; nothing was found wrong`.

The last line holds no input: no file name, no value from the call or the file. A file can be named
`ok` or `done`, and a key can be named `error`, so input in the last line could make it read as the
opposite of its exit status; the first finding line, at the head of the output, has the place.
`Report.Summary` is the tool's own words for the same reason, such as `3 files, 12 keys`, never a
file name or a value.

The summary is cut with `…` so that the whole line fits 200 bytes. The JSON form gives the same line
as `last_line`.

One run of each status:

```text
$ cfgcheck check testdata/good.conf
cfgcheck: done: 1 file, 2 sections, 5 keys (exit 0)
$ cfgcheck check testdata/good.conf testdata/typo-section.conf testdata/no-port.conf
testdata/typo-section.conf:2:2: input: unknown section [servr]; did you mean server? [unknown-section]
testdata/no-port.conf:2:1: input: missing key port in [server]; add a line such as port = 8080 [missing-key]
cfgcheck: refused: 2 findings; first: unknown-section (exit 1)
$ cfgcheck chek testdata/good.conf
cfgcheck: usage: unknown command chek; did you mean check? [unknown-command]
cfgcheck: usage error: 1 finding; first: unknown-command (exit 2)
$ cfgcheck check --max-bytes 16 testdata/good.conf
testdata/good.conf: limit: size limit reached before all of the input was read; raise the limit of 16 bytes with --max-bytes [size-limit]
cfgcheck: could not tell: size-limit; nothing was found wrong (exit 3)
```

## The JSON form

One object, indented by two spaces, ending in a newline. Nothing in it is cut, and nothing is
escaped beyond JSON's own escaping. Its keys, in this order:

| Key | Type | Value |
| --- | --- | --- |
| `schema` | number | `1`, the version of this format |
| `tool` | string | the tool's name |
| `version` | string | the tool's version; left out when empty |
| `command` | string | the subcommand that ran; left out when empty |
| `status` | string | `done`, `refused`, `usage` or `could-not-tell` |
| `exit` | number | the exit status, 0 to 3 |
| `last_line` | string | the last line of the text form |
| `findings` | array | every finding, in the order of the text form; `[]` when there are none |
| `data` | any | the tool's own result (`Report.Data`); left out when it is nil, never written as `null` |

Each finding:

| Key | Type | Value |
| --- | --- | --- |
| `kind` | string | the kind |
| `code` | string | the code's ID |
| `place` | object | `file`, `line`, `column`, `length`, `arg` and `key`, each left out when zero or empty; the whole object left out when all are |
| `finding` | string | what is wrong, whole |
| `advice` | string | what to write or do instead; left out when there is none |
| `write` | string | the literal to write at the place; left out when there is none |
| `fields` | object | the values the templates were filled with, keys sorted; left out when there are none |

The report of the first example, as JSON (`version` is `devel` because the build left out the
version control information; `data` is cfgcheck's own result):

```text
$ cfgcheck check --json testdata/typo-key.conf
{
  "schema": 1,
  "tool": "cfgcheck",
  "version": "devel",
  "command": "check",
  "status": "refused",
  "exit": 1,
  "last_line": "cfgcheck: refused: 1 finding; first: unknown-key (exit 1)",
  "findings": [
    {
      "kind": "input",
      "code": "unknown-key",
      "place": {
        "file": "testdata/typo-key.conf",
        "line": 4,
        "column": 1,
        "length": 4
      },
      "finding": "unknown key prot in [server]",
      "advice": "did you mean port?",
      "write": "port",
      "fields": {
        "key": "prot",
        "keys": [
          "host",
          "port",
          "tags"
        ],
        "section": "server",
        "suggestion": "port"
      }
    }
  ],
  "data": [
    {
      "file": "testdata/typo-key.conf",
      "sections": 1,
      "keys": 2
    }
  ]
}
```

`Report.UnmarshalJSON` reads this form back, and is strict: a missing `schema` or one other than 1,
a `status` that disagrees with `exit` or with the kinds of the findings, a finding with no `code`,
or a kind outside the list above is an error. A decoded report's `Status()` equals its `status`; its
text form is rendered from each finding's `finding` and `advice`; a done report's summary is read
back from `last_line`; and `data` is kept as the JSON it was (`Report.Data` holds a
`json.RawMessage`, for the reader to decode into a type of its own). So encoding a decoded report
gives the same bytes again.

A tool's `Report.Data` that cannot be encoded (a channel, a `MarshalJSON` that fails or panics) is
left out of the JSON report, with an `unclassified-error` finding in its place, so that run never
reads as done. The text form does not read the data.

## Codes and templates

A tool declares each code once, with `Catalog.Add`. This is cfgcheck's `unknown-key`, from
[conf/codes.go](../examples/cfgcheck/conf/codes.go):

```go
UnknownKey = Codes.Add(yardarm.Code{
	ID:      "unknown-key",
	Kind:    yardarm.KindInput,
	Finding: "unknown key {key} in [{section}]",
	Advice:  []string{"did you mean {suggestion}?", "{key} belongs in [{home}]", "the keys of [{section}] are {keys}"},
	Write:   "suggestion",
	Means:   "A key is not one of its section's keys in the schema.",
	Fix:     "Rename the key to the one the advice names, or move it to the section it belongs in.",
	Example: map[string]any{"key": "prot", "section": "server", "suggestion": "port", "home": "log", "keys": []string{"host", "port", "tags"}},
})
```

The finding line uses `ID`, `Kind`, `Finding`, `Advice` and `Write`. `Means`, `Fix` and `Example`
are for the codes page and the skill made from the catalog, and for the catalog's own checks.

The finding and advice are templates. `{name}` stands for the value of the field `name` (lower-case
letters, digits and `_`, starting with a letter); `{{` and `}}` stand for literal braces. Any other
use of a brace is a mistake that `Catalog.Problems` reports, as it reports a template that starts
with a capital letter, ends in a full stop or holds a control character.

A field is set when it is present and is not `""`, nil or an empty slice. An unset field renders as
nothing. A finding uses the **first** advice template whose fields are all set; with none, it has no
advice. The field `tool` is filled with the tool's name when the finding is added to the report and
does not set it.

## Places and the value to write

`write` is the literal text to write at the finding's place. A finding has one only when the code
names a `Write` field and the advice it uses says that field's value, so the text and the JSON
propose the same literal: the text in the forms `did you mean X?` (write X in place of what the
finding names) and `expected 'X'` (insert X at the place). Two cases need care:

- For a flag written `--flag=value`, X is the whole argument, value included: the finding names
  `--max-byts` and the advice says `did you mean --max-bytes=60?`.
- `expected 'X'` reads as an insertion, so use it only with a place of length 0. When the fix
  replaces text, give the place the length of what is replaced and write the advice as
  `did you mean X?`.

- **A place in a file** (`file`, `line`, `column`, `length`): on line `line`, replace the `length`
  bytes that start at byte column `column` with `write`. When `length` is 0, insert `write` there.
  Lines and columns count from 1, and columns count bytes.
- **A place in the command line** (`arg`): replace the argument at index `arg` with `write`. The
  index is the one `os.Args` uses, so 1 is the first argument after the program's name.

After the edit, running the same command again must no longer report that code at that place; for
a single slip in good input, it must give the result the good input gave. yardtest checks this
round trip on every slip it plants ([testing.md](testing.md)).

In the JSON example above, the place is line 4, column 1, length 4 of `testdata/typo-key.conf`, and
`write` is `port`. In a copy of the file, after that edit line 4 reads `port = 8080`, and:

```text
$ cfgcheck check testdata/typo-key.conf
cfgcheck: done: 1 file, 1 section, 2 keys (exit 0)
```

A place in the command line works the same way. Here `--max-byts` is argument 3, after `check` and
`--json`:

```text
$ cfgcheck check --json --max-byts 4096 testdata/good.conf
{
  "schema": 1,
  "tool": "cfgcheck",
  "version": "devel",
  "command": "check",
  "status": "usage",
  "exit": 2,
  "last_line": "cfgcheck: usage error: 1 finding; first: unknown-flag (exit 2)",
  "findings": [
    {
      "kind": "usage",
      "code": "unknown-flag",
      "place": {
        "arg": 3
      },
      "finding": "unknown flag --max-byts",
      "advice": "did you mean --max-bytes?",
      "write": "--max-bytes",
      "fields": {
        "flag": "--max-byts",
        "flags": [
          "--json",
          "--max-bytes"
        ],
        "suggestion": "--max-bytes"
      }
    }
  ]
}
```

This report has no `data`: cfgcheck read no file, so its result is nil and the key is left out. With
argument 3 replaced by `--max-bytes`, and without `--json` to show the text form:

```text
$ cfgcheck check --max-bytes 4096 testdata/good.conf
cfgcheck: done: 1 file, 2 sections, 5 keys (exit 0)
```

## MCP

An MCP server has no exit status and no stderr. `Report.MCPResult` returns the same report as the
result of a tool call: the text form as the content, the JSON form as the structured content, and
`isError` true unless the status is done. [mcp.md](mcp.md) has the details.
