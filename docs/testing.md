# Testing a tool with yardtest

`github.com/ravistakumar/yardarm/yardtest` tests a tool the way an agent meets it. It runs the tool,
plants one small slip at a time in a call or a file that the tool accepts, and holds every run to
the rules of [format.md](format.md): an exit status from 0 to 3, a last line that agrees with it,
lines of at most 200 bytes on stderr, a refusal that names the slip or its place in the first 200
bytes, and advice whose literal to write gives back the good result. Its kinds of slip and its
word lists are those of slipcatch ([slipcatch.md](slipcatch.md) says where the two differ).

The example tool's tests use every check:
[examples/cfgcheck](../examples/cfgcheck/README.md). This page uses its real output.

## Running the tool

A check runs the tool through a `Runner`, a `func(args []string) Result` whose `args` leave out the
program's name. Each call runs the tool **twice**: once with stdout and stderr apart, and once with
both written to one stream, which is what an agent reads. The `Result` has `Args`, `Exit`,
`Stdout`, `Stderr`, `Merged` (the one stream), `Unstable` (set when the two runs disagree: in their
exit status, or in how much they wrote) and `Err` (set when the tool did not run or did not end by
itself).

- **`yardtest.Main(run)`** runs the tool in the test's process. `run` is the function your `main`
  calls, `func(args []string, stdout, stderr io.Writer) int`, whose result `main` passes to
  `os.Exit`. A panic in it is recovered and gives `Exit` -1 with `Err` set.
- **`yardtest.Exec(path, env...)`** runs a built program, for end-to-end tests. It runs in the
  test's working folder with nothing on stdin and a small fixed environment (`PATH=/usr/bin:/bin`,
  `LC_ALL=C`, `LANG=C`, `TERM=dumb`, `NO_COLOR=1`, and `HOME` and `TMPDIR` in a new temporary
  folder), plus the `NAME=value` pairs in `env`. A run that takes more than 20 seconds is killed.

So that `Main` works, keep `main` to one line and put the tool in `run`:

```go
func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }
```

Every check calls the tool many times, and each call is two runs. A tool that changes something as
it runs, such as a file it writes, must start each run from the same state, or its second run reads
as unstable: wrap `run` in a function that puts the state back first.

## The checks

Each check is a pair: `CheckX(t, ...)` reports one test error per problem and then logs one summary
line that starts with `yardtest: `; `XProblems(...)` returns the problems as strings, for tests of
your own that judge them.

| Check | Problems twin | What it does |
| --- | --- | --- |
| `CheckRun(t, r)` | `RunProblems(r)` | Holds one run to the rules of the text and JSON forms |
| `CheckArgSlips(t, run, args, o)` | `ArgSlipProblems` | Plants each slip in the call `args` and judges each run |
| `CheckFileSlips(t, run, args, path, o)` | `FileSlipProblems` | Plants each slip in the file at `path`, which the call reads |
| `CheckAdvice(t, run, args, path, o)` | `AdviceProblems` | Follows the advice from a refused call until the run is done |
| `CheckLimits(t, run, limits)` | `LimitProblems` | Runs a ladder of limits on good input |
| `CheckCatalog(t, c)` | `CatalogProblems` | Checks a tool's codes |

A check that would run nothing is a problem, never a quiet pass: a call with no slips, a control
run that does not exit 0, a missing JSON flag where the check needs the report, an empty ladder.

### One run: `RunProblems`

- the run ended by itself, and its two runs agree;
- the exit status is 0, 1, 2 or 3;
- the last line agrees with the exit status (`LastLineAgrees`): after exit 0 it holds none of the
  `ErrorWords`, and after any other status none of the `SuccessWords`.

In text form (stdout does not start with `{`):

- stderr is not empty: every run ends with a last line there, done or not;
- every line on stderr is at most 200 bytes. The kit itself goes over when a place alone leaves no
  room, such as a long absolute path, so give the tool short relative paths in a test;
- stderr is valid UTF-8 and holds no control character but the tab;
- the last line on stderr has the form `TOOL: STATUS: SUMMARY (exit N)`, with the phrase and the
  number of the exit status, and the merged output ends with it (so the tool writes its result on
  stdout before the report).

In JSON form, stdout is a JSON report whose `exit` and `status` are the exit status, whose
findings' kinds give that status, and whose `last_line` is at most 200 bytes, has the form above
and agrees with the exit status; stderr is empty.

### Slips in the arguments: `CheckArgSlips`

`ArgSlips(args, o)` lists the slips, in a fixed order:

- **flag-typo**: in each `--long` option, two adjacent letters of its name swapped;
- **subcommand-typo**: the same in the subcommand, `o.Subcommand`;
- **missing-value**: the value after an option in `o.TakesValue` dropped, so that the option takes
  the next argument as its value. No slip is made when that argument is protected or there is
  none, or when the option holds its value in one argument (`--max-bytes=4096`);
- **missing-operand**: the last operand dropped;
- **swap**: two adjacent arguments swapped.

A slip that changes nothing is skipped, and a protected token is never changed, dropped or moved.
The check first runs the call as given, the **control**, which must exit 0 and pass `RunProblems`,
and the call with the JSON flag added, which must exit 0 and give a JSON report. Each refused
slip's JSON run must give a JSON report too. Then each slip's
run must pass `RunProblems` and be either:

- **refused**: exit 1 or 2, nothing on stdout (or the control's stdout), and the slipped token in
  the first 200 bytes: the misspelled option or subcommand, the option that lost its value, or
  either swapped token, with or without its dashes and its `=value`. A dropped operand has nothing
  to name; or
- **harmless**: the control's exit status and stdout. An exit 0 with other output is a problem.

Exit 3 is a problem: a slip in the call is never "could not tell". For a refused slip the check
runs the call again with the JSON flag. When the report's first finding has a `write`, the text's
first 200 bytes must hold that finding's whole line as the kit renders it, which also checks that
the text and the JSON agree. When the `write` is at an argument, that must be an argument the slip
changed, and the call with the argument replaced by it must give the control's exit status and
stdout.

### Slips in a file: `CheckFileSlips`

`FileSlips(content)` lists the slips in file order: **drop-close** (a `)`, `]` or `}` dropped),
**drop-open** (`(`, `[` or `{`), **drop-separator** (`,` or `;`), **drop-quote** (a double or
single quote) and **swap-tokens** (two adjacent tokens that one space separates, swapped). Every
occurrence counts, in comments and strings too.

The check writes each slipped copy over the file at `path`, runs the call, and puts the file back
as it was before it returns, also after a failure. Give it a copy in `t.TempDir()`, so that a test
killed halfway leaves nothing behind, and keep the copy's name short: change to that folder with
`t.Chdir` and pass the relative name, because the tool prints the path in every finding and a long
absolute path can take a line past 200 bytes. Each slip's run must be harmless, or refused with **exit 1**
(a slip in a file is not a usage error), nothing on stdout (or the control's), and the place
`PATH:LINE` in the first 200 bytes, where PATH is the path as given or its base name and LINE is at
most `o.Lines` (default 1) from the slip's line. When the first finding of the JSON report has a
`write` at a place in the file, the place must be in that file, the text's first 200 bytes must hold
that finding's whole line, and the file with the literal written there must give the control's
exit status and stdout.

### Advice: `CheckAdvice`

From a call that the tool refuses, the check follows the advice: it reads the first finding of the
JSON report, writes its literal at its place (an argument, or a place in the file at `path`), and
runs again, until the run is done. The first run must be refused; every run must pass
`RunProblems`; after each write the code must be gone from that place; and the run must end at
exit 0 within 20 writes. The file is put back afterwards.

### Limits: `CheckLimits`

`run(limit)` runs the tool on good input with a limit, such as a byte count for `--max-bytes`. The
check runs the ladder from the smallest limit up. Each run must exit 0 or 3, never 1 or 2, because
meeting a limit is not a refusal; a run that exits 3 must hold a finding of kind `limit`; once a
limit gives 0, every larger one must give 0 too, with the same result (stdout, or the JSON `data`)
as the largest limit, so a run that read only part of its input cannot say done. The ladder must hold both an exit 3 and an exit
0, or it tested nothing.

### A catalog: `CheckCatalog`

`CatalogProblems(c)` returns the problems of `c.Problems()` and these:

- a catalog with no codes;
- a tool name that holds one of the `SuccessWords` or `ErrorWords`: the name starts every last line;
- a code, other than a note, whose ID holds one of the `SuccessWords`, such as `not-done`: the last
  line of a run that does not exit 0 names the ID of its first finding;
- a refusal code (kind `usage`, `input` or `conflict`) whose finding template has none of the
  `KindWords`, the words that say what kind of error it is: `unknown`, `invalid`, `unexpected`,
  `expected`, `missing`, `unclosed` and the others in the list. `duplicate` is not one of them, so
  cfgcheck writes `unexpected duplicate key`. A test that accepts another word calls
  `CatalogProblems` and leaves out the lines it accepts;
- a code whose line, rendered from its `Example`, is longer than 200 bytes. The line is rendered
  with no place for the kinds `usage`, `limit`, `unavailable` and `internal`, and at
  `file.conf:10:5` for the others.

## Options

| Field | What it says |
| --- | --- |
| `JSON` | The flag that asks for the JSON report, such as `--json`. The slip and advice checks need it. It goes into the call as one argument, so write a flag that takes a value with it: `--format=json`. |
| `Subcommand` | The subcommand as `args` spells it, such as `check`; `""` for a tool without one. The JSON flag goes right after the subcommand, or first. |
| `TakesValue` | The options that take their value in the next argument, such as `--max-bytes`. Each gives a missing-value slip when another argument follows the value. |
| `Protect` | Tokens that slips never edit, drop or move, besides the built-in ones: `-n`, `--dry-run`, `--check`, `--offline`, every `--no-*` option, `--` and `-i`. |
| `Max`, `Seed` | Run at most `Max` slips, chosen with `Seed`; 0 runs them all. |
| `Lines` | How far the line a refusal names may be from a file slip's line; 0 means 1. |

## Summary lines

Every check logs one line, which `go test -v` shows and `make measure` collects:

```text
yardtest: S argument slips of "ARGS": R refused, H harmless, F fixes applied, P problems
yardtest: S file slips of "PATH": R refused, H harmless, F fixes applied, P problems
yardtest: advice for "ARGS": F fixes applied, ends at exit N, P problems
yardtest: L limits from LO to HI: U could not tell, D done, P problems
yardtest: catalog of "TOOL": C codes, P problems
yardtest: run of "ARGS": exit N, P problems
```

S is the number of slips run, R how many were refused and H how many were harmless (R + H is S
when nothing went wrong). F counts the literals that were written and rerun. When `Max` chose among
the slips, the line starts `yardtest: S of A argument slips of "ARGS", seed N:`. P is the number of
test errors the check reported; a passing check says `0 problems`.

The example's lines, from `make measure`, which runs the example's slip, limit, advice and catalog
checks and prints only these lines (run on 2026-12-21 with Go 1.27.0 on macOS, arm64):

```text
$ make measure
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

## Reading a failure

Each problem is one test error. A problem with one slip starts with the slip, as `Slip.String`
names it: its kind, its index in the arguments (or its line and column in the file), and the text
before and after it. Then it says what was wrong and what the rule is.

Here is a small tool, `lint FILE`, that passes every error from reading its file to
`Report.AddError`, and its test:

```go
func TestArgSlips(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("app.conf", []byte("[server]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	o := yardtest.Options{JSON: "--json"}
	yardtest.CheckArgSlips(t, yardtest.Main(run), []string{"app.conf"}, o)
}
```

`go test -v` prints:

```text
=== RUN   TestArgSlips
    lint_test.go:16: missing-operand 0 "app.conf" → "": exit 3 (could not tell); a slip must be refused, with exit 1 or 2, or be harmless
    lint_test.go:16: yardtest: 1 argument slip of "app.conf": 0 refused, 0 harmless, 0 fixes applied, 1 problem
--- FAIL: TestArgSlips (0.00s)
```

The slip dropped the operand at index 0, `app.conf`, so the tool ran with no arguments. Run that
call yourself to see what an agent would see:

```text
lint: internal: open : no such file or directory [unclassified-error]
lint: could not tell: unclassified-error; nothing was found wrong (exit 3)
```

An error the tool does not classify is "could not tell", but the call was wrong: the caller left
out the file. The fix is to say so with the built-in codes, a missing operand and a file that does
not exist, which are usage errors:

```go
if flags.NArg() == 0 {
	r.Add(yardarm.MissingOperand.At(yardarm.Place{}, "operand", "FILE", "usage", "lint FILE"))
	return
}
name := flags.Arg(0)
if _, err := os.ReadFile(name); errors.Is(err, fs.ErrNotExist) {
	r.Add(yardarm.NoSuchFile.At(yardarm.Arg(len(args)-flags.NArg()+1), "path", name))
	return
} else if err != nil {
	r.AddError(err)
	return
}
```

Now the call with no arguments says
`lint: usage: missing operand FILE; write lint FILE [missing-operand]` and exits 2, and the check
passes:

```text
    lint_test.go:16: yardtest: 1 argument slip of "app.conf": 1 refused, 0 harmless, 0 fixes applied, 0 problems
```

`go test` shows the log lines of a passing test only with `-v`; the problems of a failing one are
always shown.

## Golden files

A generated file, such as a codes page made by `Catalog.Page` or a skill made by `Catalog.Skill`,
is kept current by a test that compares it with the source:

```go
func TestGoldenCodesPage(t *testing.T) {
	yardtest.Golden(t, "docs/codes.md", conf.Codes.Page())
}
```

`Golden(t, path, got)` reports a test error when the file differs from `got`, naming the first line
that differs. With `YARDARM_UPDATE=1` in the environment it writes `got` to the file instead,
making its folder, and logs that it did. In this repository:

```sh
make gen        # rewrite every generated file: YARDARM_UPDATE=1 go test -run Golden ./...
make gen-check  # fail when one is not current; part of make check
```

Put `Golden` in the test's name, as above, so that both targets find it. After `make gen`, read the
diff and commit the files with the change that caused them.

The golden test of a skill also holds its name and description to the rules of the Agent Skills
format, since a loader may turn away a skill that breaks them. `Catalog.Skill` panics when
`SkillInfo.Name` is not 1 to 64 lower-case letters, digits and single hyphens between them, and when
`SkillInfo.Description` is empty or longer than 1024 characters, counted with each run of white
space as one space. Keep the name equal to the name of the skill's folder: the format asks for
that, and the kit cannot see the folder.

## Other helpers

- `Head(s)` returns the first 200 bytes of `s`, cut before a character that would not fit whole.
- `LastLine(s)` returns the last line of `s` that is not blank.
- `LastLineAgrees(exit, merged)` returns an error when the last line reads as the wrong outcome.
- `SuccessWords`, `ErrorWords` and `KindWords` are the regular expressions those checks use,
  copied from slipcatch's `s7 v1` and `j1 v1` rule files.
- `Slip.String()` names a slip as the problem lines do.
