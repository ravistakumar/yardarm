# yardarm

**When an agent gets your command wrong, yardarm makes your tool say what to write instead.** A Go library for people who write command-line tools or MCP servers.

<p align="center"><a href="docs/film.mp4"><img src="docs/film.gif" alt="A robot in a boat mistypes a flag, --jsno, and gets a page of help. With yardarm the same mistake gets one line, and three signal flags spell it out: what kind, what is wrong, and what to write. The agent then fixes a misspelled key in a file, and four flags show the exit statuses: 0 done, 1 fix the input, 2 fix the call, 3 could not tell." width="800"></a></p>

<p align="center"><sub>33 seconds, no sound. <a href="docs/film.mp4">Sharper video</a>. The commands and output are real, with the codes and last lines left out.</sub></p>

## Start

A mistake that comes with its fix. Someone types `Mras`, and the tool answers *did you mean Mars?*

```text
greet: input: unknown planet Mras; did you mean Mars? [unknown-planet]
```

You need Go 1.25 or later. Make a small tool:

```sh
mkdir greet && cd greet
go mod init greet
go get github.com/ravistakumar/yardarm
```

Save this as `main.go`:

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

Build it and make a mistake:

```console
$ go build . && ./greet Earth Mras
hello, Earth
greet: input: unknown planet Mras; did you mean Mars? [unknown-planet]
greet: refused: 1 finding; first: unknown-planet (exit 1)
```

`Suggest` found the close name. When nothing is close, the same code lists the planets instead.

## How it works

```mermaid
flowchart TD
    A[An agent calls your tool] --> B[Your code adds what it finds to one report]
    B --> C[Lines of text,<br/>or JSON if you ask]
    B --> E[An exit status<br/>that says what to do next]
```

Every finding is one line, always in the same order:

| Part | In the example |
| --- | --- |
| where: the tool, or a file and line | `greet` |
| kind | `input` |
| what is wrong | `unknown planet Mras` |
| what to write | `did you mean Mars?` |
| code | `[unknown-planet]` |

The exit status keeps a mistake apart from a tool that could not finish:

| Exit | Means | What to do |
| --- | --- | --- |
| 0 | done | nothing |
| 1 | the input is wrong | fix what the findings name and run again |
| 2 | the call is wrong | fix the flag, command or file name |
| 3 | could not tell | nothing was found wrong; raise the limit or try later |

Text goes to stderr. With `r.JSON = true`, the same report goes to stdout as JSON instead, and the word to write and its place are data an agent can
use directly. A crash in your code gives 3, never 1, unless the input was already refused.
[docs/format.md](docs/format.md) has every line and key.

## What else you get

- **Works with what you have.** It parses no flags, so it sits beside `flag`, [Cobra](docs/cobra.md) or
  anything else. It uses only Go's standard library.
- **Typos in flags.** `FlagError` turns the standard flag package's errors into findings with the closest flag.
- **[MCP servers](docs/mcp.md).** The same report as an MCP tool result.
- **[Tests for your messages](docs/testing.md).** The `yardtest` package makes mistakes on purpose, checks that
  each is named, applies the suggested fix and runs again.
- **[A page of your error codes](examples/cfgcheck/docs/codes.md)**, and an Agent Skill, both made from your source.

[examples/cfgcheck](examples/cfgcheck/README.md) is a whole small tool to copy from; see it run from a clone
with `make demo`. There are also examples for [Cobra](examples/cobra) and [MCP](examples/mcp).

## With a coding agent

Two Agent Skills teach an agent to do this in your Go project:
[report-errors-for-agents](skills/report-errors-for-agents/SKILL.md) adopts yardarm, and
[add-an-error-code](skills/add-an-error-code/SKILL.md) adds one code with a test. Copy both folders from
[skills/](skills/) into `.agents/skills/`, or `.claude/skills/` for Claude Code.

## Status

v0.1, not released yet. `go get` fetches the newest commit, and the API may still change before v0.1.0. The tests
pass on macOS and Linux. **No agent or MCP client has used it yet**, so nobody has measured how much it helps one.
[What was run, and what was not](docs/measured.md).

It is not a flag parser, a logger or a checker of other tools' messages:
[what yardarm does not do](docs/design.md#what-yardarm-does-not-do).

## More

[API reference](https://pkg.go.dev/github.com/ravistakumar/yardarm) ·
[Format](docs/format.md) · [Design](docs/design.md) · [Testing](docs/testing.md) · [Codes](docs/codes.md) ·
[MCP](docs/mcp.md) · [Cobra](docs/cobra.md) · [yardarm and slipcatch](docs/slipcatch.md) ·
[Measured](docs/measured.md) · [Releasing](docs/releasing.md)

Contributions are welcome: start with [CONTRIBUTING.md](CONTRIBUTING.md), and agents with
[AGENTS.md](AGENTS.md). [Changes](CHANGELOG.md) · [Security](SECURITY.md) · [Code of conduct](CODE_OF_CONDUCT.md)

[![CI](https://github.com/ravistakumar/yardarm/actions/workflows/ci.yml/badge.svg)](https://github.com/ravistakumar/yardarm/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/ravistakumar/yardarm.svg)](https://pkg.go.dev/github.com/ravistakumar/yardarm)
[![License: Apache-2.0](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)
[![Go](https://img.shields.io/badge/go-1.25%2B-00ADD8.svg)](go.mod)
![Dependencies: none](https://img.shields.io/badge/dependencies-none-brightgreen.svg)

Apache-2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE), which credits the ideas yardarm takes from Rattle and
lists the files adapted from throwline.
