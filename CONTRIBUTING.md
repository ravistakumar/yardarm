# Contributing to yardarm

Thank you for helping. This guide is for people and for coding agents alike; agents should also
read [AGENTS.md](AGENTS.md), which holds the rules in short form. Everyone taking part follows the
[code of conduct](CODE_OF_CONDUCT.md). Security problems go through private reporting, not
issues: see [SECURITY.md](SECURITY.md).

The most useful contribution is a report of a message that misled an agent: what a tool built with
yardarm printed, what the agent did next, and what the message should have said. The second most
useful is a yardtest check that catches a message an agent would misread.

## Getting set up

You need Go 1.25 or later, on macOS or Linux. The root module has no modules to download.

```sh
git clone https://github.com/ravistakumar/yardarm
cd yardarm
make check
```

`make check` checks formatting, vets the code, runs the tests, builds the example tool as
`bin/cfgcheck` and checks that the generated files are current. The tests include the example's
yardtest checks, which run cfgcheck on every planted slip of its sample input.

`make cobra` builds and tests the Cobra example, a module of its own in `examples/cobra`. Its first
run downloads cobra and its dependencies, so it needs the network.

## Finding your way around

| Path | What it is |
| --- | --- |
| `*.go` at the root | The kit, package `yardarm` |
| `builtin.go` | The kit's own codes |
| `yardtest/` | The test helpers ([docs/testing.md](docs/testing.md)) |
| `examples/cfgcheck/` | The example tool and its tests |
| `examples/mcp/`, `examples/cobra/` | The kit in an MCP server, and beside Cobra |
| `examples/demo/` | The demo and its transcript |
| `docs/` | The format, the design, yardtest, slipcatch, MCP, Cobra, releasing, and the generated codes page |
| `skills/`, `evals/` | The Agent Skills and their trigger queries |

## Reporting a message that misled an agent

Use the "A message that misled an agent" issue form. Include the tool's whole output, its exit
status, the command, what the agent did next and what the message should have said. If the tool is
not cfgcheck, say which tool it is: the words may be in the tool's own codes rather than in the
kit, and the fix then belongs to that tool.

## Adding or changing a code

A code is declared once, with `Catalog.Add`, and everything else is made from it: the finding line,
the JSON, the codes page and the generated skill.

1. **Write the code.** Its ID is lower-case words joined by hyphens, at most 40 bytes. Its finding
   template is one lower-case clause with no full stop that names the kind of error in a word such
   as unknown, missing, invalid, unexpected or unclosed. Its advice says what to write instead, as
   "did you mean {x}?" or "expected '{x}'", and `Write` names the field that holds the literal.
   `Means`, `Fix` and `Example` are required.
2. **Check it.** `make test` runs the catalog checks: the templates, the example, and the sample
   line within 200 bytes. For a refusal with a literal to write, add a case to the tool's advice
   test so the literal is applied and the run comes back clean.
3. **Regenerate.** `make gen`, then `make check`. Commit the generated pages with the code.

Never rename a code, reuse an ID or give a code a new meaning: programs and skills key on it. The
words may improve; the meaning stays.

## Changing the kit or yardtest

1. For anything larger than a small fix, open an issue first and describe the problem. yardarm is
   small on purpose; agreeing on the approach first saves work.
2. Write the test first and watch it fail. For a yardtest check, add a fake tool that breaks the
   rule and a test that the check reports it.
3. Keep the promises in [docs/design.md](docs/design.md) and the format in
   [docs/format.md](docs/format.md). A change to the output changes that page in the same pull
   request, with examples copied from real runs.
4. Run `make check`.
5. Update the docs and `CHANGELOG.md` (under `## [Unreleased]`) in the same pull request.

The root module uses the Go standard library only. Do not add a module to it; `go.sum` must not
exist there.

## Commits

One change per commit, and each commit builds. The subject is `area: lower-case sentence`, where
the area is a folder or a package:

```text
yardarm: cut a long value on a UTF-8 boundary
yardtest: name the seed in the summary line when sampling
```

The body says why, when that is not plain from the subject.

## Using coding agents

You are welcome to use coding agents. You answer for what you submit: read it, run it, and be ready
to explain it. Commits carry no assistant attribution lines (no trailer that names an agent as
co-author, no line saying that a tool wrote the change). Pull requests that are plainly unread
agent output may be closed.

## License

By contributing you agree that your contribution is licensed under the Apache License 2.0, the
project's license.
