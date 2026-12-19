# cfgcheck

cfgcheck checks `.conf` files against a schema it holds. It is the example tool of the
[yardarm](../../README.md) kit, not a product. It shows what a command-line tool built on the kit
looks like, and how its tests hold it to the kit's rules with [yardtest](../../docs/testing.md).

## Commands

```text
cfgcheck check [--json] [--max-bytes N] FILE...
cfgcheck keys [--json]
cfgcheck version [--json]
cfgcheck help [--json]   (also -h and --help)
```

- `check` checks each file and makes one report for all of them. Flags come after the command,
  before or after the files; `--` ends the flags.
- `--max-bytes N` reads at most N bytes of each file (default 1048576) and checks only the whole
  lines in them. When that finds nothing wrong, the run ends with exit 3 (could not tell) and a
  `size-limit` finding: the rest of the file was not read. A refusal in the part that was read
  stands.
- `keys` lists the schema's keys, one per line on stdout, or in the JSON report's data with
  `--json`.
- `--json`, after any command, writes the report as JSON on stdout instead of text on stderr.
  `version --json` puts the version in the report's data, and `help --json` the help.

The exit status is 0 (done), 1 (refused), 2 (usage error) or 3 (could not tell).

From the repository's root, run it with `go run ./examples/cfgcheck check FILE`, or build it
with `make build`, which writes `bin/cfgcheck`.

## The format

```text
# a comment takes a line of its own
[server]
host = "example.com"
port = 8080
tags = ["web", "api"]

[log]
level = "info"
file = "app.log"
```

- A section header is a name in brackets. A key line is `key = value`. A comment line starts
  with `#`.
- A value is text in double quotes, a whole number, `true`, `false`, or a list of text on one
  line. Text has two escapes: `\"` for a quote and `\\` for a backslash.

| Key | Type | Rule |
|---|---|---|
| server.host | text | required |
| server.port | number | required, 1 to 65535 |
| server.tags | list of text | optional |
| log.level | text | optional, one of debug, info, warn, error |
| log.file | text | optional |

## What it prints

These lines come from real runs in this folder. Each finding is one line on stderr: where, the
kind, what is wrong, then the advice, and the code in brackets. The last line gives the status and
the exit status.

```text
$ cfgcheck check testdata/good.conf
cfgcheck: done: 1 file, 2 sections, 5 keys (exit 0)

$ cfgcheck check testdata/several.conf
testdata/several.conf:2:7: input: unclosed header [servr; expected ']' [unclosed-header]
testdata/several.conf:5:14: input: missing ',' between items of servr.tags; expected ',' [missing-comma]
testdata/several.conf:8:10: input: unknown value "inof" for log.level; did you mean info? [not-one-of]
cfgcheck: refused: 3 findings; first: unclosed-header (exit 1)

$ cfgcheck chek testdata/good.conf
cfgcheck: usage: unknown command chek; did you mean check? [unknown-command]
cfgcheck: usage error: 1 finding; first: unknown-command (exit 2)

$ cfgcheck check --max-bytes 30 testdata/good.conf
testdata/good.conf: limit: size limit reached before all of the input was read; raise the limit of 30 bytes with --max-bytes [size-limit]
cfgcheck: could not tell: size-limit; nothing was found wrong (exit 3)
```

With `--json`, the same report is one JSON object on stdout. A finding with a literal to write
says what and where:

```text
$ cfgcheck check --json testdata/typo-key.conf
...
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
...
```

[docs/codes.md](docs/codes.md) lists every code cfgcheck can report, and
[skills/check-config-files/SKILL.md](skills/check-config-files/SKILL.md) is a skill that teaches an
agent to read them. Both are generated from the catalog in [conf/codes.go](conf/codes.go).

## The code

- [conf/](conf) is the checker: the parser, the schema, the catalog of codes and `Check`, which adds
  the findings for one file to a report. It reports each line that breaks the format once, at the
  byte where it breaks. When one character mends the line, the advice gives it as the literal to
  write, and the place says where.
- [cli.go](cli.go) is the command line: one `flag.FlagSet` per command, `yardarm.FlagError` for a
  wrong flag, `yardarm.Suggest` for a wrong command or file name, and `yardarm.Run` to end every
  run through the report.

## How the tests use yardtest

The tests run cfgcheck in their own process with `yardtest.Main(run)`, the function `main` calls.

| Test | What it checks |
|---|---|
| `TestArgSlips` | Every slip of the call `check --max-bytes 4096 testdata/good.conf`, and of `keys` and `keys --json`: a typo in a flag or the command, a value or a file left out, two arguments swapped. Each is refused with exit 2, its first line names the slipped token (a dropped file leaves none to name), and each literal to write gives back the good result. |
| `TestFileSlips` | Every slip of a copy of `testdata/good.conf`: a bracket, quote or comma dropped, two tokens swapped. Each is refused with exit 1 at its line, or changes nothing. |
| `TestLimits` | `--max-bytes` from 1 byte to past the file's size: never a refusal, exit 3 with a limit finding until the whole file fits, then exit 0. |
| `TestAdvice` | Planted fixtures in `testdata/`: writing the literal of each first finding ends at exit 0. |
| `TestCatalog` | Every code has its text, says what kind of error it reports, and renders a line of at most 200 bytes. |
| `TestTestdata` | Every file in `testdata/`, in text and JSON form, keeps the rules of the report. |
| `TestGolden...` | `docs/codes.md` and the skill match the catalog. `make gen` rewrites them. |

With `-v`, each check logs one summary line. These come from a real run of
`go test -v -run 'Slip|Limit|Advice' ./examples/cfgcheck/`:

```text
yardtest: 15 argument slips of "check --max-bytes 4096 testdata/good.conf": 15 refused, 0 harmless, 10 fixes applied, 0 problems
yardtest: 33 file slips of "testdata/good.conf": 29 refused, 4 harmless, 17 fixes applied, 0 problems
yardtest: 137 limits from 1 to 1048576: 133 could not tell, 4 done, 0 problems
yardtest: advice for "check testdata/several.conf": 5 fixes applied, ends at exit 0, 0 problems
```

The unit tests in [conf/conf_test.go](conf/conf_test.go) pin each code at its exact place, with its
exact line of text.
