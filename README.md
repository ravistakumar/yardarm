# yardarm

[![CI](https://github.com/ravistakumar/yardarm/actions/workflows/ci.yml/badge.svg)](https://github.com/ravistakumar/yardarm/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/ravistakumar/yardarm.svg)](https://pkg.go.dev/github.com/ravistakumar/yardarm)
[![License: Apache-2.0](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)
[![Go](https://img.shields.io/badge/go-1.25%2B-00ADD8.svg)](go.mod)
![Dependencies: none](https://img.shields.io/badge/dependencies-none-brightgreen.svg)

**A Go library for tools whose user is an agent: each error says its kind, its place and what to write
instead within 200 bytes, and the exit status tells wrong input from a run that could not decide.**

The same slip, `--jsno` for `--json`, as a tool built on the standard flag package's defaults
reports it, and as the example tool built with yardarm reports it (both from
[the demo's transcript](examples/demo/transcript.txt), which CI checks):

```console
$ stdcheck check --jsno app.conf
flag provided but not defined: -jsno
Usage of check:
  -json
    	print the report as JSON
  -max-bytes N
    	read at most N bytes of each file (default 1048576)
(exit 2)

$ cfgcheck check --jsno app.conf
cfgcheck: usage: unknown flag --jsno; did you mean --json? [unknown-flag]
cfgcheck: usage error: 1 finding; first: unknown-flag (exit 2)
(exit 2)
```

A slip in the file is named by its place, with what to write instead; the last line agrees with
the exit status:

```console
$ cfgcheck check app.conf
app.conf:4:1: input: unknown key prot in [server]; did you mean port? [unknown-key]
cfgcheck: refused: 1 finding; first: unknown-key (exit 1)
(exit 1)
```

![The demo: a slip on the command line and in a file, before and after](docs/demo.gif)

```sh
go get github.com/ravistakumar/yardarm
```

yardarm is the reporting layer of a command-line tool or an MCP server. A run collects findings
into one report; at the end the report is written as text on stderr for a reader, or as JSON on
stdout for a program, and its status is the exit status. It uses only the standard library and
parses no flags itself, so it works beside `flag`, Cobra or anything else. It is not a flag parser,
a logging framework or a checker of other tools' messages:
[what yardarm does not do](docs/design.md#what-yardarm-does-not-do) has the list.

> Status: v0.1, not released yet. It is tested on macOS by hand and on
> macOS and Linux in CI; no agent or MCP client has used it. See [Status](#status) for what is verified and what is not.

## A tool with one code

```go
// Command greet says hello to the planets it knows and refuses the others.
package main

import (
	"fmt"
	"os"
	"slices"

	"github.com/ravistakumar/yardarm"
)

var codes = yardarm.NewCatalog("greet")

var unknownPlanet = codes.Add(yardarm.Code{
	ID:      "unknown-planet",
	Kind:    yardarm.KindInput,
	Finding: "unknown planet {planet}",
	Advice:  []string{"did you mean {suggestion}?", "the planets are {planets}"},
	Write:   "suggestion",
	Means:   "The argument is not a planet that greet knows.",
	Fix:     "Write the planet the advice names.",
	Example: map[string]any{"planet": "Mras", "suggestion": "Mars", "planets": []string{"Earth", "Mars"}},
})

var planets = []string{"Mercury", "Venus", "Earth", "Mars"}

func main() {
	tool := yardarm.Tool{Name: "greet"}
	os.Exit(yardarm.Run(tool, os.Stdout, os.Stderr, func(r *yardarm.Report) {
		for i, arg := range os.Args[1:] {
			if !slices.Contains(planets, arg) {
				r.Add(unknownPlanet.At(yardarm.Arg(i+1), "planet", arg,
					"suggestion", yardarm.Suggest(arg, planets), "planets", planets))
				continue
			}
			fmt.Println("hello,", arg)
		}
	}))
}
```

```console
$ greet Earth Mras
hello, Earth
greet: input: unknown planet Mras; did you mean Mars? [unknown-planet]
greet: refused: 1 finding; first: unknown-planet (exit 1)
$ greet Pluto
greet: input: unknown planet Pluto; the planets are Mercury, Venus, Earth, Mars [unknown-planet]
greet: refused: 1 finding; first: unknown-planet (exit 1)
$ greet Earth Mars
hello, Earth
hello, Mars
greet: done: no findings (exit 0)
```

Each finding line reads `WHERE: KIND: FINDING; ADVICE [CODE]`. The advice is the first template
whose fields are set, so `did you mean Mars?` when `Suggest` found a close name, and the list of
planets when it did not. With `r.JSON = true` (from the tool's own `--json` flag), the same report
is written as JSON on stdout, where the literal to write, `Mars`, and its place, argument 2, are
data. A panic in the function becomes an `internal-panic` finding, so a bug reads as "could not tell"
(exit 3), never as a refusal of the input; a refusal found before the panic still stands (exit 1). The catalog
`codes` is what the codes page, the generated skill and the catalog test are made from;
`codes.Use(yardarm.InternalPanic)` adds a code of the kit to it.

## Exit statuses

| Exit | Status | Means | Kinds of finding that give it |
| --- | --- | --- | --- |
| 0 | done | The tool did what it was asked. | none, or notes only |
| 1 | refused | The input is wrong: mend what the findings name and run again. | `input`, `conflict` |
| 2 | usage error | The call is wrong: a flag, an operand, a command, a file that does not exist. | `usage` |
| 3 | could not tell | A limit, a missing service or a bug stopped the run. Nothing was found wrong. | `limit`, `unavailable`, `internal` |

The last line always names the status and the exit status, so it never reads as a pass when the
run did not pass, and an error the tool does not classify gives 3, never 1.
[docs/format.md](docs/format.md) has every line and every key.

## What else is in the kit

- **`FlagError` and `Suggest`:** the standard flag package's errors as usage findings, with the
  argument's place and the closest flag.
- **Built-in codes** for a wrong call, a limit and a bug, listed in [docs/codes.md](docs/codes.md).
- **`Catalog.Page` and `Catalog.Skill`:** a tool's codes page and an Agent Skill with its error
  table, generated from the source; a golden test keeps the committed copies current.
- **`Report.MCPResult`:** the same report as an MCP tool result ([docs/mcp.md](docs/mcp.md)).
- **yardtest,** the test package: it plants slips in a tool's arguments and input files, checks
  that each is refused with the right status and named within the first 200 bytes, applies each
  literal to write and reruns, climbs a ladder of limits, and checks the catalog
  ([docs/testing.md](docs/testing.md)).

## The example

[examples/cfgcheck](examples/cfgcheck/README.md) is a small checker for `.conf` files, built with the
standard flag package and the kit. Its tests run every yardtest check on it, and its
[codes page](examples/cfgcheck/docs/codes.md) and
[skill](examples/cfgcheck/skills/check-config-files/SKILL.md) are generated.

Run in its folder, on a file with a misspelled key and on a good file with a size limit too small
to read it:

```text
$ cfgcheck check testdata/typo-key.conf
testdata/typo-key.conf:4:1: input: unknown key prot in [server]; did you mean port? [unknown-key]
cfgcheck: refused: 1 finding; first: unknown-key (exit 1)
$ cfgcheck check --max-bytes 16 testdata/good.conf
testdata/good.conf: limit: size limit reached before all of the input was read; raise the limit of 16 bytes with --max-bytes [size-limit]
cfgcheck: could not tell: size-limit; nothing was found wrong (exit 3)
```

The first is wrong input, exit 1, with the literal to write. The second found nothing wrong and
says so, exit 3, with what to change to get an answer.

The Cobra example ([docs/cobra.md](docs/cobra.md)) shows the kit beside Cobra, in a module of its
own so the root module keeps no dependencies.

## Skills

[skills/](skills/) holds Agent Skills for coding agents that work on a Go tool: one to adopt the kit
in a command-line tool or an MCP server, one to add an error code.

| Skill | When an agent uses it | Needs |
| --- | --- | --- |
| [report-errors-for-agents](skills/report-errors-for-agents/SKILL.md) | To adopt yardarm in a Go command-line tool or MCP server: codes, `Run`, `FlagError`, `--json`, the yardtest checks, the generated page and skill | Go 1.25 or later |
| [add-an-error-code](skills/add-an-error-code/SKILL.md) | To add or change one code in a tool that uses yardarm, with a planted-slip test that proves its advice | Go 1.25 or later, a tool that uses yardarm |

To add them to a project by hand, copy the two folders under `skills/` into `.agents/skills/` of
that project, or into `.claude/skills/` for Claude Code. The installer of the open skills
ecosystem should do the same from the public repository; it needs Node.js, and it has not been
tried on this repository:

```sh
npx skills add ravistakumar/yardarm --skill report-errors-for-agents --skill add-an-error-code
```

## Documentation

- The API reference, with runnable examples: [yardarm](https://pkg.go.dev/github.com/ravistakumar/yardarm)
  and [yardtest](https://pkg.go.dev/github.com/ravistakumar/yardarm/yardtest) on pkg.go.dev, or
  `go doc -all .` and `go doc -all ./yardtest` in a clone
- [docs/format.md](docs/format.md): the finding line, the cut line, the last line, the JSON form,
  kinds and statuses, templates, places and the round trip
- [docs/design.md](docs/design.md): the rules, why each exists, and what yardarm does not do
- [docs/testing.md](docs/testing.md): yardtest, its checks and their summary lines
- [docs/codes.md](docs/codes.md): the kit's own codes (generated)
- [docs/mcp.md](docs/mcp.md): the report as an MCP tool result
- [docs/cobra.md](docs/cobra.md): the kit beside Cobra
- [docs/slipcatch.md](docs/slipcatch.md): what yardtest shares with
  [slipcatch](https://github.com/ravistakumar/slipcatch), a message lab by the same author, and
  where it differs
- [docs/releasing.md](docs/releasing.md): how a release is made

## Status

v0.1 is not released yet: there is no tag, so the `go get` line above fetches the newest commit of
the main branch as a pseudo-version (`v0.0.0-<date>-<commit>`), and the API may still change before
v0.1.0.

Checked on 2026-12-21 with Go 1.27.0 on macOS (arm64):

- `make check` passes: formatting, `go vet`, the tests of the kit, of yardtest and of the examples,
  the build, and the generated files;
- `go test -race ./...` passes;
- the tests also pass with Go 1.26.5, and with `GOEXPERIMENT=nojsonv2`, which builds the older
  `encoding/json` code that Go 1.25 and 1.26 use;
- the kit, yardtest, the examples and their tests compile for Linux (amd64 and arm64), and
  `go vet` passes there;
- the outputs on these pages were pasted from runs of the code as it is, and run again to compare;
- `make demo-check` passes: the demo prints its transcript byte for byte;
- `make cobra` passes offline: the Cobra example's vet, tests and build (with pflag 1.0.9 then; it
  passed again with 1.1.0 on 2026-12-25);
- `make links` finds no broken link or anchor in the Markdown files.

CI, first green on 2026-12-21 ([run](https://github.com/ravistakumar/yardarm/actions/runs/50916014919)), runs `make check`, the demo
transcript and the link check on Linux and macOS; the tests with the race detector under Go 1.25.0,
the oldest Go that `go.mod` allows, on Linux; the Cobra example; and `make vulncheck`'s two
govulncheck commands. On 2026-12-25 `go get github.com/ravistakumar/yardarm` fetched the module
into an empty one, and a program that imports it ran.

What has not been run is under [Not run yet](#not-run-yet).

## Measured

`make measure` runs yardtest's checks on the example tool, cfgcheck, and prints one summary line per
check ([docs/testing.md](docs/testing.md) explains them). On 2026-12-21, with Go 1.27.0 on macOS
(arm64):

```text
yardtest: 15 argument slips of "check --max-bytes 4096 testdata/good.conf": 15 refused, 0 harmless, 10 fixes applied, 0 problems
yardtest: 3 argument slips of "keys": 3 refused, 0 harmless, 3 fixes applied, 0 problems
yardtest: 7 argument slips of "keys --json": 7 refused, 0 harmless, 6 fixes applied, 0 problems
yardtest: 33 file slips of "testdata/good.conf": 29 refused, 4 harmless, 17 fixes applied, 0 problems
yardtest: 137 limits from 1 to 1048576: 133 could not tell, 4 done, 0 problems
yardtest: advice for "check testdata/typo-key.conf": 1 fix applied, ends at exit 0, 0 problems
yardtest: advice for "check testdata/typo-section.conf": 1 fix applied, ends at exit 0, 0 problems
yardtest: advice for "check testdata/open-header.conf": 1 fix applied, ends at exit 0, 0 problems
yardtest: advice for "check testdata/list-comma.conf": 1 fix applied, ends at exit 0, 0 problems
yardtest: advice for "check testdata/string-quote.conf": 1 fix applied, ends at exit 0, 0 problems
yardtest: advice for "check testdata/level-typo.conf": 1 fix applied, ends at exit 0, 0 problems
yardtest: advice for "check testdata/port-text.conf": 1 fix applied, ends at exit 0, 0 problems
yardtest: advice for "check testdata/bare-host.conf": 1 fix applied, ends at exit 0, 0 problems
yardtest: advice for "check testdata/several.conf": 5 fixes applied, ends at exit 0, 0 problems
yardtest: catalog of "cfgcheck": 34 codes, 0 problems
```

"Refused" means the slip got exit 1 or 2 and the head of the output named it; "harmless" means
the run gave the same exit status and output as without the slip; "fixes applied" counts slips
whose `write` value, put back in place, gave the result of the run without the slip. These are
one tool's numbers on its own test files, not a benchmark.

## Not run yet

- **The release workflow.** There is no tag yet, so it has never run.
- **The skills' install line.** `npx skills add` was not tried. The skills' trial tool used a clone
  and a `replace` line.
- **A real MCP client.** The MCP example is tested with lines written from the specification; no
  agent host or SDK has talked to it ([docs/mcp.md](docs/mcp.md)).
- **slipcatch on cfgcheck.** yardtest plants slipcatch's kinds of slip and uses its word lists
  ([docs/slipcatch.md](docs/slipcatch.md)), but slipcatch itself has not scored cfgcheck.
- **An agent acting on the output.** The checks follow the advice the way a program would; no
  coding agent has been measured fixing input from these reports, and the skills' trigger evals
  have not run.

## Contributing

Contributions are welcome, from people and from people working with coding agents. Start with
[CONTRIBUTING.md](CONTRIBUTING.md); agents should also read [AGENTS.md](AGENTS.md). Please follow
the [code of conduct](CODE_OF_CONDUCT.md), and report security problems privately as
[SECURITY.md](SECURITY.md) describes. Changes are listed in [CHANGELOG.md](CHANGELOG.md).

## License

Apache-2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE), which credits the ideas yardarm takes from
Rattle and lists the files adapted from throwline.
