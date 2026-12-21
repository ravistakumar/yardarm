# The kit beside Cobra

[examples/cobra](../examples/cobra) is cfgcheck's `check` and `keys` commands built on
[Cobra](https://github.com/spf13/cobra) v1.10.2, reusing cfgcheck's `conf` package. It is a module
of its own, so the root module keeps to the standard library. Every run ends through one report,
as in cfgcheck: a wrong flag, a wrong command, a wrong file, a limit and help.

The part to copy is one file, [glue.go](../examples/cobra/glue.go): `execute` sets up the root
command and runs it inside `yardarm.Run`, and the rest turns what Cobra and pflag report into
findings. [main.go](../examples/cobra/main.go) is the program.

```go
func run(args []string, stdout, stderr io.Writer) int {
	tool := yardarm.Tool{Name: "cfgcheck", Whole: "rerun with --json for all of it"}
	return execute(tool, args, stdout, stderr, func(r *yardarm.Report) *cobra.Command {
		return newRoot(r, args, stdout)
	})
}
```

Each command sets `Args` to a validator from the glue (`commandArgs` for the root, `operands` for
the others) and does its work in `RunE`, adding findings to the report.

## Cobra's hooks and what the glue does with them

| Cobra hook | What it gives | What the glue and the kit do with it |
|---|---|---|
| `SilenceErrors`, `SilenceUsage` | Cobra's own `Error: ...` line and usage text on a failed run | Both set: the report says what went wrong, and its advice what to write instead. |
| `CompletionOptions.DisableDefaultCmd` | The `completion` command | Set, so `completion` is an unknown command. The hidden `__complete` stays, as Cobra needs it. |
| `SetArgs` | The arguments to parse | Always a non-nil slice: with nil, Cobra reads `os.Args` itself. |
| `SetOut`, `SetErr` | Where help and Cobra's messages go | The writers `run` was given, so tests run the program in their own process. |
| `SetFlagErrorFunc` | pflag's parse error, and the command it was parsing | `flagError` turns it into `unknown-flag`, `missing-value` or `invalid-value`, at the argument's place, with the closest flag. A word before the bad flag that names no command is reported as an unknown command instead: it is the first mistake. |
| `Args` | The command's operands, after Cobra found the command | `commandArgs`: `unknown-command` with the closest command. `operands`: `missing-operand` or `extra-operand`. |
| `SetHelpCommand` | The `help` command | A help command that refuses a topic it does not know. Cobra's own prints the root's help for it, and the run passes. |
| `SetHelpFunc` | Help, for `--help` and `help` | Help is printed as Cobra prints it, and the run is done with the summary `printed help`. With `--json`, the help goes in the report's `data`, so stdout holds the JSON alone. |
| `RunE` | The command's work | Adds findings to the report, or returns one. |
| `ExecuteC` | The command that ran, and the error | The command's name goes in the report; the error goes to `Report.AddError`. A finding is added as it is; any other error is unclassified, exit 3. |
| none | `--json` before pflag reaches it | `wantsJSON` reads the arguments first, so a run that stops at a wrong flag or command still answers as JSON when asked. |
| none | The place of each argument | `scan` reads the arguments as pflag does, so a finding names the argument's index in `os.Args`. |

The exit status comes from the report, never from Cobra.

## pflag's messages and the findings they become

pflag v1.0.9 reports a parse error as a typed error. These messages are pinned by
`TestPflagMessages` and `TestShorthands` against the real pflag, so a change in pflag fails the
tests. Each finding below comes from a run of the program in [examples/cobra](../examples/cobra),
built as `cfgcheck`.

| pflag's message | The finding |
|---|---|
| `unknown flag: --max-bites` | `unknown-flag`, with the closest flag |
| `unknown shorthand flag: 'x' in -x` (also for `-hx`) | `unknown-flag`, with the flags |
| `flag needs an argument: --max-bytes` | `missing-value` |
| `flag needs an argument: 'n' in -n` | `missing-value` |
| `invalid argument "ten" for "--max-bytes" flag: strconv.ParseInt: parsing "ten": invalid syntax` | `invalid-value`, with the kind of value the flag takes |
| `invalid argument "--json" for "--max-bytes" flag: ...` | `missing-value`: pflag took the next flag as the value |
| `invalid argument "" for "--max-bytes" flag: ...` | `missing-value` |
| `invalid argument "maybe" for "-h, --help" flag: strconv.ParseBool: parsing "maybe": invalid syntax` | `invalid-value`, `true or false` |
| `bad flag syntax: ---x` | `unknown-flag`, with the flags |

From a run, in `examples/cobra`:

```text
$ cfgcheck check --max-bites 4096 ../cfgcheck/testdata/good.conf
cfgcheck: usage: unknown flag --max-bites; did you mean --max-bytes? [unknown-flag]
cfgcheck: usage error: 1 finding; first: unknown-flag (exit 2)
$ cfgcheck check ../cfgcheck/testdata/good.conf --max-bites=4096
cfgcheck: usage: unknown flag --max-bites; did you mean --max-bytes=4096? [unknown-flag]
cfgcheck: usage error: 1 finding; first: unknown-flag (exit 2)
$ cfgcheck check -x ../cfgcheck/testdata/good.conf
cfgcheck: usage: unknown flag -x; the flags are --help, --json, --max-bytes [unknown-flag]
cfgcheck: usage error: 1 finding; first: unknown-flag (exit 2)
$ cfgcheck check ../cfgcheck/testdata/good.conf --max-bytes
cfgcheck: usage: missing value for --max-bytes; write --max-bytes N [missing-value]
cfgcheck: usage error: 1 finding; first: missing-value (exit 2)
$ cfgcheck check --max-bytes ten ../cfgcheck/testdata/good.conf
cfgcheck: usage: invalid value ten for --max-bytes; --max-bytes takes a whole number [invalid-value]
cfgcheck: usage error: 1 finding; first: invalid-value (exit 2)
$ cfgcheck check --help=maybe ../cfgcheck/testdata/good.conf
cfgcheck: usage: invalid value maybe for --help; --help takes true or false [invalid-value]
cfgcheck: usage error: 1 finding; first: invalid-value (exit 2)
$ cfgcheck check ---x ../cfgcheck/testdata/good.conf
cfgcheck: usage: unknown flag ---x; the flags are --help, --json, --max-bytes [unknown-flag]
cfgcheck: usage error: 1 finding; first: unknown-flag (exit 2)
```

Commands, operands, files and limits, from the same run:

```text
$ cfgcheck hceck --max-bytes 4096 ../cfgcheck/testdata/good.conf
cfgcheck: usage: unknown command hceck; did you mean check? [unknown-command]
cfgcheck: usage error: 1 finding; first: unknown-command (exit 2)
$ cfgcheck help kyes
cfgcheck: usage: unknown command kyes; did you mean keys? [unknown-command]
cfgcheck: usage error: 1 finding; first: unknown-command (exit 2)
$ cfgcheck keys extra
cfgcheck: usage: unexpected operand extra; write cfgcheck keys [extra-operand]
cfgcheck: usage error: 1 finding; first: extra-operand (exit 2)
$ cfgcheck check
cfgcheck: usage: missing operand FILE; write cfgcheck check FILE [missing-operand]
cfgcheck: usage error: 1 finding; first: missing-operand (exit 2)
$ cfgcheck check ../cfgcheck/testdata/god.conf
cfgcheck: usage: no such file ../cfgcheck/testdata/god.conf; did you mean ../cfgcheck/testdata/good.conf? [no-such-file]
cfgcheck: usage error: 1 finding; first: no-such-file (exit 2)
$ cfgcheck check --max-bytes 16 ../cfgcheck/testdata/good.conf
../cfgcheck/testdata/good.conf: limit: size limit reached before all of the input was read; raise the limit of 16 bytes with --max-bytes [size-limit]
cfgcheck: could not tell: size-limit; nothing was found wrong (exit 3)
$ cfgcheck check ../cfgcheck/testdata/good.conf
cfgcheck: done: 1 file, 2 sections, 5 keys (exit 0)
```

## What Cobra does that the glue cannot change

- **A flag Cobra does not know is taken to have a value.** While it looks for the command, Cobra
  skips an unknown `--flag` and the word after it. So `cfgcheck --max-bytes 4096 --json check
  FILE` finds `check` and passes, and `cfgcheck --max-bytes check 4096 FILE` takes `check` as the
  value and reports `--max-bytes` as an unknown flag of the root:

  ```text
  $ cfgcheck --max-bytes check 4096 ../cfgcheck/testdata/good.conf
  cfgcheck: usage: unknown flag --max-bytes; the flags are --help, --json [unknown-flag]
  cfgcheck: usage error: 1 finding; first: unknown-flag (exit 2)
  ```

- **One finding per run for a wrong call.** pflag stops at the first bad flag, and Cobra calls
  `Args` once, so a call with two mistakes reports the first.
- **A command without `Args` gets Cobra's own check,** which returns plain text, such as
  `unknown command "NAME" for "PROGRAM"` and a suggestion. The kit cannot classify that, so the
  run is "could not tell", exit 3. Give every command a validator; `TestCobraOnItsOwn` pins this.

## How it was verified

In `examples/cobra`, offline, with Cobra and pflag from the module cache:

```sh
go vet ./... && go test ./... && go build -o /dev/null ./...
```

- `TestPflagMessages` and `TestShorthands` pin each pflag message above and the error type it
  comes as, then run the program and check the finding: code, fields and the argument's place.
- `TestCommandFindings`, `TestHelp`, `TestScan` and `TestWantsJSON` check the glue's findings,
  help, places and the JSON pre-scan. `TestCobraOnItsOwn` pins what Cobra does without the glue.
- `TestRuns` runs 20 calls through `yardtest.CheckRun`, from exit 0 to exit 3, in text and JSON.
- `TestArgSlips` runs `yardtest.CheckArgSlips` on `check --max-bytes 4096
  ../cfgcheck/testdata/good.conf`, and `TestLimits` runs `yardtest.CheckLimits` on `--max-bytes`.

  ```text
  yardtest: 15 argument slips of "check --max-bytes 4096 ../cfgcheck/testdata/good.conf": 15 refused, 0 harmless, 10 fixes applied, 0 problems
  yardtest: 6 limits from 0 to 1048576: 4 could not tell, 2 done, 0 problems
  ```

Not verified: no shell completion, aliases, or flags hidden or deprecated in a real program; the
glue was written for this program's two commands and its flag types.
