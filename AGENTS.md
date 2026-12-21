# AGENTS.md

Instructions for coding agents, and the people working with them, who change **this repository**.
People should also read [CONTRIBUTING.md](CONTRIBUTING.md). To use yardarm in your own tool
instead, start at the [README](README.md).

yardarm is a Go library that gives a command-line tool or an MCP server whose user is an agent its
reporting layer: one report per run, findings as data with stable codes, lines of at most 200
bytes, and four exit statuses that the last line always agrees with. Its value is that an agent
can trust what a tool built with it says. The binding description of the output is
[docs/format.md](docs/format.md); the reasons for each rule are in [docs/design.md](docs/design.md).

## Layout

| Path | What it is |
| --- | --- |
| `*.go` at the root | The kit, package `yardarm`: statuses, kinds and places (`yardarm.go`), codes and catalogs (`code.go`), templates (`template.go`), findings (`finding.go`), the report (`report.go`), its text form (`text.go`) and its JSON form (`json.go`), the MCP result (`mcp.go`), `Suggest` and `FlagError` (`usage.go`), the codes page and the skill (`page.go`) |
| `builtin.go` | The kit's own codes, such as `unknown-flag` and `time-limit` |
| `yardtest/` | The test helpers: planted slips, advice that must work, limits, the rules of the text form |
| `examples/cfgcheck/` | The example tool, a checker for `.conf` files, with its codes in `examples/cfgcheck/conf` |
| `examples/mcp/` | The same report as an MCP tool result |
| `examples/cobra/` | The kit beside Cobra; a module of its own, so the root module needs no Cobra |
| `examples/demo/` | The demo script and its transcript, which CI compares |
| `docs/` | The format, the design, yardtest, slipcatch, MCP, Cobra, releasing, and `codes.md` (generated) |
| `skills/`, `evals/` | Agent Skills for adopting the kit and adding a code, and their trigger queries |
| `scripts/` | `links.sh` (the Markdown links) and the demo scripts |

## Commands

```sh
make check        # gofmt check, go vet, tests, build of bin/cfgcheck, generated files current. Run before finishing.
make test         # Go tests only
make gen          # rewrite the generated files from the source (after a code changes)
make fmt          # gofmt -w .
make measure      # the example's slip, limit, advice and catalog checks, summary lines only
make demo-check   # the demo must print exactly examples/demo/transcript.txt
make links        # every relative link and heading anchor in the Markdown files
make cobra        # the Cobra example; the first run needs the network
```

The Makefile runs Go with `GOTOOLCHAIN=local`, so it never downloads a toolchain, and with Go's own
per-user build cache. In a sandbox that cannot write that cache, set `GOCACHE` to a folder only you
can write, such as one under a per-user `TMPDIR`; never a shared path like `/tmp/gocache`. Run Go by
hand the same way: `GOTOOLCHAIN=local go test ./...`.

## Codes

A code is declared once, in the source, with `Catalog.Add`: its ID, kind, finding and advice
templates, the field to write, what it means, what to do, and an example. The codes page and the
generated skill are made from it.

- **Never rename a code, reuse an ID or give a code a new meaning.** Programs and skills key on the
  ID. Improve the words of the templates, `Means` and `Fix` freely; a new meaning gets a new ID.
- After adding or changing a code, run `make gen` and commit the generated files with the change.
  `make check` fails while they are stale.
- The catalog's checks (`yardtest.CheckCatalog`, `Catalog.Problems`) must pass: lower-case templates
  with no full stop and no control characters, a kind word in every refusal's finding, no word
  that reads as a success in an ID, `Write` used by the first advice, an example for every field,
  and a sample line within 200 bytes.
- Advice that names a literal to write uses the forms "did you mean X?" or "expected 'X'", and puts
  X in `Write`, so a program can apply it and the round trip test can try it.

## Definition of done

- `make check` exits 0.
- For a change to Go code: a test that failed before the change and passes after it. For a change
  to a yardtest check: a fake tool that breaks the rule is reported, and the good fake still passes.
- For a change to the text form, the JSON form or an exit status: [docs/format.md](docs/format.md)
  says the same thing, and `make demo-check` passes.
- Every output pasted into a doc, the README or a skill comes from a real run of the code as it is
  now. When you cannot run it, leave an HTML comment saying what goes there instead of a guess.
- Docs and `CHANGELOG.md` (under `## [Unreleased]`) say what changed.

## Never

- Rename or reuse a code ID, or change what a code means.
- Edit generated files by hand: `docs/codes.md`, `examples/cfgcheck/docs/codes.md` and
  `examples/cfgcheck/skills/check-config-files/SKILL.md` come from `make gen`.
- Add a module to the root module. It uses the Go standard library only, and `go.sum` must not
  exist there. Cobra and other modules belong in an example module of their own.
- Make the kit use the network, write files, read the environment or keep global state beyond the
  `Builtin` catalog.
- Let a limit, a missing service, a panic or an unclassified error give exit status 1 or 2, or
  let the last line disagree with the exit status. The last line holds no input, so keep file names
  and values out of a tool's `Report.Summary` too.
- Raise the 200-byte line budget, skip a test, or weaken a check to get a pass. If a check is
  wrong, fix the check with a test that shows why.
- Paste output you did not get from a run, or type an error text from memory.
- Use marketing words ("seamless", "leverage", "powerful", "robust", "comprehensive", "blazing").
  Write short, plain sentences, in American spelling.
- Put a home path, a user name, an e-mail address or a secret in code, a test, a doc or a commit.
- Push, tag, release, or change repository settings or CI secrets.

## Commits

One change per commit, and each commit builds. The subject is `area: lower-case sentence`, where
the area is a folder or a package, for example:

```text
yardtest: report a refused slip whose head does not name the token
cfgcheck: suggest the closest section for a misspelled header
```

Commits carry no assistant attribution lines: no trailer that names a coding agent as co-author, and
no line saying that a tool wrote the change. The person who submits a change answers for it.

## Where things stand

v0.1 is not released yet: there is no tag. The README's [Status](README.md#status) says what is
verified and what is not.
