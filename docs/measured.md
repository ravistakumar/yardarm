# Measured

What was run, when, on what, and what has not been run yet.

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

## Measured

`make measure` runs yardtest's checks on the example tool, cfgcheck, and prints one summary line per
check ([docs/testing.md](testing.md) explains them). On 2026-12-21, with Go 1.27.0 on macOS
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
  agent host or SDK has talked to it ([docs/mcp.md](mcp.md)).
- **slipcatch on cfgcheck.** yardtest plants slipcatch's kinds of slip and uses its word lists
  ([docs/slipcatch.md](slipcatch.md)), but slipcatch itself has not scored cfgcheck.
- **An agent acting on the output.** The checks follow the advice the way a program would; no
  coding agent has been measured fixing input from these reports, and the skills' trigger evals
  have not run.
