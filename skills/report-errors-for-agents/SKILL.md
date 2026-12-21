---
name: report-errors-for-agents
description: Adopts yardarm, a Go library, in a Go command-line tool or MCP server whose user is an agent, so that every run ends in one report - findings with a stable code, a place and the literal to write, lines of at most 200 bytes, a --json form, and exit statuses 0 done, 1 refused, 2 usage error, 3 could not tell - with yardtest checks that plant slips and try the advice. Use when someone asks to make a Go CLI's errors readable for agents, to give it stable error codes, exit codes or JSON output, to report flag errors with "did you mean", to add yardarm or yardtest, or to generate a codes page or an Agent Skill from a tool's errors. Skip it for one error code in a tool that already uses yardarm (use add-an-error-code), for a tool written in another language, for logging, and for fixing an error that some other tool printed.
license: Apache-2.0
compatibility: Needs Go 1.25 or later and a Go module for the tool. yardarm uses the standard library only. Tried on macOS with a clone of the repository and a replace line; go get from the network was not tried. No network is needed once the module is present.
metadata:
  project: yardarm
  version: "0.1.0"
---

# Report errors for agents with yardarm

yardarm gives a Go tool one report per run. The tool adds findings; the kit writes them as text on
stderr or JSON on stdout, and returns the exit status. Repository paths below are in
`github.com/ravistakumar/yardarm`. Most outputs below come from a real run of `envcheck`, a trial
tool written for this skill that checks `NAME=value` files against the names it knows. envcheck
is not in the repository, so those outputs cannot be rerun from it; the cfgcheck runs further down
can.

## Steps

1. **Add the module.** In the tool's module, `go get github.com/ravistakumar/yardarm`. Before
   the first release (v0.1.0) that gives the newest commit of the main branch, as a
   pseudo-version. The trial did not use the network: it had a clone beside the tool and these
   lines in `go.mod`, then ran `go mod tidy`:

   ```text
   require github.com/ravistakumar/yardarm v0.0.0

   replace github.com/ravistakumar/yardarm => ../yardarm
   ```

2. **Declare the codes once**, in a file of their own. Each code has an ID that never changes, a
   kind, a finding template (what is wrong) and advice templates (what to write instead), the
   field to write, `Means`, `Fix` and an `Example`. Then list the kit's codes the tool reports:

   ```go
   var Codes = yardarm.NewCatalog("envcheck")

   var UnknownVariable = Codes.Add(yardarm.Code{
   	ID:      "unknown-variable",
   	Kind:    yardarm.KindInput,
   	Finding: "unknown variable {name}",
   	Advice:  []string{"did you mean {suggestion}?", "the variables are {names}"},
   	Write:   "suggestion",
   	Means:   "A line sets a variable that the tool does not know.",
   	Fix:     "Rename the variable to the one the advice names.",
   	Example: map[string]any{"name": "PROT", "suggestion": "PORT", "names": []string{"HOST", "LOG_LEVEL", "PORT"}},
   })

   var NotAFile = Codes.Add(yardarm.Code{
   	ID: "not-a-file", Kind: yardarm.KindUsage, Finding: "expected a file, found folder {path}",
   	Advice: []string{"name a file, not a folder"}, Means: "The command line names a folder where a file must be.",
   	Fix: "Name the file to check.", Example: map[string]any{"path": "testdata"},
   })

   var _ = Codes.Use(
   	yardarm.UnknownFlag, yardarm.MissingValue, yardarm.InvalidValue,
   	yardarm.UnknownCommand, yardarm.MissingOperand, yardarm.ExtraOperand, yardarm.NoSuchFile,
   	yardarm.InternalPanic, yardarm.Unclassified,
   )
   ```

   Kinds: `KindUsage` (the call is wrong, exit 2), `KindInput` and `KindConflict` (exit 1),
   `KindLimit`, `KindUnavailable` and `KindInternal` (exit 3), `KindNote` (never changes the exit).
   `Use` lists what the codes page and the skill show, so name every kit code a run can report:
   `InternalPanic` (from `Run`), `Unclassified` (from `AddError`), and `TimeLimit` too when the
   tool passes a context's error to `AddError`. To add more codes later, follow the
   add-an-error-code skill.

3. **End every run through the report.** Keep `main` to one line, so tests can call `run`:

   ```go
   func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

   func run(args []string, stdout, stderr io.Writer) int {
   	tool := yardarm.Tool{Name: "envcheck", Whole: "rerun with --json for all of it"}
   	return yardarm.Run(tool, stdout, stderr, func(r *yardarm.Report) {
   		r.JSON = slices.Contains(args, "--json") // so a run that stops early still answers as JSON
   		// read the command, parse flags, do the work, r.Add(...)
   	})
   }
   ```

   `slices.Contains` misses `--json=true` and `-json`; cfgcheck's `wantsJSON` in
   `examples/cfgcheck/cli.go` reads them all. `Run` turns a panic into `internal-panic` (exit 3).
   Help and version end through the report too: their text on stdout, the last line on stderr.

4. **Turn flag errors into findings.** Give the flag set `flag.ContinueOnError` and
   `io.Discard`, and pass its error to `FlagError` with the index in `os.Args` of the first
   argument you parsed (2 after a subcommand). Look for `flag.ErrHelp` first: `-h` is a done
   run, not an error:

   ```go
   set := flag.NewFlagSet("check", flag.ContinueOnError)
   set.SetOutput(io.Discard)
   jsonOut := set.Bool("json", false, "write the report as JSON on stdout")
   if err := set.Parse(args[1:]); err != nil {
   	if errors.Is(err, flag.ErrHelp) {
   		var help strings.Builder
   		set.SetOutput(&help)
   		set.PrintDefaults()
   		if r.JSON {
   			r.Data = help.String() // a JSON caller reads the help in the report's data
   		} else {
   			io.WriteString(stdout, help.String())
   		}
   		r.Summary = "printed help"
   	} else if f, ok := yardarm.FlagError(set, args[1:], 2, err); ok {
   		r.Add(f)
   	} else {
   		r.AddError(err)
   	}
   	return
   }
   r.JSON = r.JSON || *jsonOut
   ```

   The `flag` package stops at the first operand, so in `check FILE --json` the flag is an
   operand and `*jsonOut` is false. Keeping what step 3 read (`r.JSON || *jsonOut`) still
   answers that caller in JSON; cfgcheck's `parse` goes further and takes flags after operands.

   For a wrong command use `UnknownCommand` with `yardarm.Suggest(cmd, commands)`; for operands,
   `MissingOperand` or `ExtraOperand` with a short `usage`; for a path that does not exist,
   `NoSuchFile`; for a folder where a file must be, a usage code of your own (the trial's
   `not-a-file`, like cfgcheck's). Cobra: copy `glue.go` as
   [docs/cobra.md](https://github.com/ravistakumar/yardarm/blob/main/docs/cobra.md) says. An MCP
   server returns `r.MCPResult()` instead of calling `Finish`:
   [docs/mcp.md](https://github.com/ravistakumar/yardarm/blob/main/docs/mcp.md).

5. **Add findings with places.** `code.At(place, "field", value, ...)`. A place in a file is
   `yardarm.At(path, line, column).Span(length)`, the bytes that `write` replaces; an argument is
   `yardarm.Arg(i)`, its index in `os.Args`. Give the path as the caller wrote it.

   ```go
   r.Add(UnknownVariable.At(yardarm.At(path, i+1, 1).Span(len(name)),
   	"name", name, "suggestion", yardarm.Suggest(name, names), "names", names))
   ```

   Classify every wrong call you can foresee (a missing file, a folder) as a usage finding first.
   An error you still have not classified goes to `r.AddError(err)`: it becomes
   `unclassified-error`, exit 3, because the kit cannot know the caller was at fault. A size or time limit is `SizeLimit` or `TimeLimit`, exit 3, never 1.

6. **Set the summary** in the tool's own words, with no input in it: `r.Summary =
   fmt.Sprintf("%d variables", n)`. A file name can hold any word, such as "failed".

7. **Add the checks** of `yardtest` (see
   [docs/testing.md](https://github.com/ravistakumar/yardarm/blob/main/docs/testing.md)):

   ```go
   var envcheck = yardtest.Main(run)

   var opts = yardtest.Options{JSON: "--json", Subcommand: "check"}

   func TestArgSlips(t *testing.T) {
   	yardtest.CheckArgSlips(t, envcheck, []string{"check", "testdata/good.env"}, opts)
   }

   func TestAdvice(t *testing.T) {
   	yardtest.CheckAdvice(t, envcheck, []string{"check", "testdata/typo.env"}, "testdata/typo.env", opts)
   }

   func TestCatalog(t *testing.T) { yardtest.CheckCatalog(t, Codes) }

   func TestGoldenCodesPage(t *testing.T) { yardtest.Golden(t, "docs/codes.md", Codes.Page()) }

   func TestGoldenSkill(t *testing.T) {
   	yardtest.Golden(t, "skills/check-env-files/SKILL.md", Codes.Skill(yardarm.SkillInfo{
   		Name:        "check-env-files",
   		Description: "Checks NAME=value files with envcheck and reads its findings to fix them. Use when envcheck refused a file.",
   		License:     "Apache-2.0",
   		Title:       "Check NAME=value files with envcheck",
   		Intro:       "`envcheck check FILE` checks that each line sets a variable envcheck knows.",
   		JSON:        "add --json after the command",
   	}))
   }
   ```

   Add `CheckFileSlips` when the input format has brackets, separators or quotes to drop (the
   trial's `NAME=value` files have none, and the check said so:
   `testdata/good.env has no file slips, so nothing was checked`). Add `CheckLimits` with a
   ladder of limits when the tool has one. Name in `TakesValue` the flags that take a value.
   `TestGoldenSkill` writes an Agent Skill that teaches agents your tool, with its error table.
   The Agent Skills format takes a `Name` of 1 to 64 lower-case letters, digits and single
   hyphens, equal to the folder's name, and a `Description` of 1 to 1024 characters. `Skill`
   panics on any other, so this test fails instead of writing a skill a loader turns away.

8. **Generate the codes page and the skill**, then run every test:

   ```sh
   YARDARM_UPDATE=1 go test -count=1 -run Golden ./...
   go test -count=1 -v ./... 2>&1 | grep 'yardtest:'
   ```

   The trial printed:

   ```text
       envcheck_test.go:15: yardtest: 6 argument slips of "check testdata/good.env": 6 refused, 0 harmless, 4 fixes applied, 0 problems
       envcheck_test.go:19: yardtest: advice for "check testdata/typo.env": 1 fix applied, ends at exit 0, 0 problems
       envcheck_test.go:22: yardtest: catalog of "envcheck": 11 codes, 0 problems
   ```

Done when `go vet ./...` and `go test ./...` pass, and each check's summary line says
`0 problems`.

## What the tool says now

From the trial, each followed by `echo "exit $?"`. `locked.env` is a copy of `good.env` after
`chmod 000`: envcheck has no code for a file it may not read, so that error is unclassified:

```text
$ envcheck check testdata/typo.env
testdata/typo.env:2:1: input: unknown variable PROT; did you mean PORT? [unknown-variable]
envcheck: refused: 1 finding; first: unknown-variable (exit 1)
exit 1
$ envcheck check --jsno testdata/good.env
envcheck: usage: unknown flag --jsno; did you mean --json? [unknown-flag]
envcheck: usage error: 1 finding; first: unknown-flag (exit 2)
exit 2
$ envcheck check testdata
envcheck: usage: expected a file, found folder testdata; name a file, not a folder [not-a-file]
envcheck: usage error: 1 finding; first: not-a-file (exit 2)
exit 2
$ envcheck check locked.env
envcheck: internal: open locked.env: permission denied [unclassified-error]
envcheck: could not tell: unclassified-error; nothing was found wrong (exit 3)
exit 3
$ envcheck check testdata/good.env
envcheck: done: 3 variables (exit 0)
exit 0
```

`envcheck check --json testdata/typo.env` wrote the same finding on stdout as JSON, with
`"status": "refused"`, `"exit": 1`, the place `{"file": "testdata/typo.env", "line": 2, "column":
1, "length": 4}` and `"write": "PORT"`, and nothing on stderr. `envcheck check -h` printed the
flag list on stdout and ended with `envcheck: done: printed help (exit 0)`.

## The worked example: cfgcheck

`examples/cfgcheck` in the repository uses every part. Read, in this order:
`examples/cfgcheck/conf/codes.go` (its catalog), `examples/cfgcheck/cli.go` (`run`, `parse`
with `FlagError`, `wantsJSON`, the summary), `examples/cfgcheck/yardtest_test.go` (every check,
the golden page and skill). From the repository root, after `make build`:

```text
$ bin/cfgcheck check examples/cfgcheck/testdata/typo-key.conf
examples/cfgcheck/testdata/typo-key.conf:4:1: input: unknown key prot in [server]; did you mean port? [unknown-key]
cfgcheck: refused: 1 finding; first: unknown-key (exit 1)
```

In `examples/cfgcheck`, `../../bin/cfgcheck check --max-bytes 20 testdata/good.conf` printed:

```text
testdata/good.conf: limit: size limit reached before all of the input was read; raise the limit of 20 bytes with --max-bytes [size-limit]
cfgcheck: could not tell: size-limit; nothing was found wrong (exit 3)
```

## Mistakes to avoid

- **Reporting an error you have not classified as a refusal.** Exit 1 tells the agent to change
  its input. An error you cannot explain goes to `r.AddError`: "could not tell", exit 3.
- **Printing the whole usage on an error.** One finding names what is wrong and what to write;
  `MissingOperand` takes a one-line `usage`, such as `envcheck check FILE`. Help is a command.
- **Setting `r.JSON` only after the flags parse.** A run that stops at a wrong command then
  answers in text to a caller who asked for JSON. In the trial, `CheckArgSlips` reported
  `subcommand-typo 0 "check" → "hceck": JSON run: stdout is not a JSON report: ""` until `run`
  read `--json` from the arguments first.
- **Renaming a code or reusing its ID.** Programs and skills key on it. Improve the words; a new
  meaning gets a new ID.
- **Writing to stdout or stderr around the report.** The tool's own result goes on stdout before
  the report ends; nothing goes on stderr but the report.
- **Input in the summary.** No file names or values in `r.Summary`.
- **A flag set that prints.** Without `set.SetOutput(io.Discard)`, the trial printed the flag
  package's `flag provided but not defined: -jsno` and its whole usage above the finding.
- **Help as an error.** Without the `flag.ErrHelp` branch of step 4, `envcheck check -h` ended
  with `envcheck: internal: flag: help requested [unclassified-error]` and exit 3.
- **Losing `--json` after the flags parse.** With `r.JSON = *jsonOut`, `envcheck check nope.env
  --json` answered in text, because `flag` had stopped at `nope.env`.

## Untested

`go get` of the module from the network (the trial used a clone and a `replace` line); Linux and
Windows for this trial; a real agent reading the output of a tool adopted this way. Cobra and MCP
have examples in the repository (`examples/cobra`, `examples/mcp`); this trial did not use them.
