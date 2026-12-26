# yardarm and slipcatch

[slipcatch](https://github.com/ravistakumar/slipcatch) is a message lab by the same author. It takes
another tool's known-good command line or input file, plants one small slip at a time (a swapped
letter in a flag, a dropped bracket), runs the tool, and scores what comes back for an agent: was
the slip refused, was the error on stderr, did the first 200 bytes name it or place it, does the
tool's own suggested fix work, does the last line agree with the exit status.

yardtest, yardarm's test package, judges a tool the way slipcatch does, so that a tool which passes
yardtest's checks should also score well in slipcatch. This page says what the two share and where
they differ, and why. The rule versions named here (`s7 v1`, `j1 v1`, `suggestions v1`,
`places v1`) are those of slipcatch's v0.1 rule files, which its page on scores lists. The two are
separate programs: yardarm does not import slipcatch, and slipcatch has not scored the example tool
(see [Not run yet](measured.md#not-run-yet)).

## What they share

- **Exit statuses.** 0 done, 1 refused, 2 called wrongly, 3 could not tell, with the same meanings.
  slipcatch's own exit 1 means "a threshold failed", which is its form of a refusal.
- **The last line agrees with the exit status.** yardtest's `SuccessWords` and `ErrorWords` are
  the same regular expressions as slipcatch's `s7 v1` lists: a done run's last line may hold none
  of the error words (`error`, `fatal`, `fail`, `invalid`, `unknown`, `cannot`, `not found`,
  `no such`, `denied`, `unexpected`, `syntax`), and a failed run's last line none of the success
  words (`ok`, `done`, `success`, `passed`, `complete`, `finished`, `no errors`, `0 errors`, a check
  mark). This is why yardarm's last lines say `refused`, `usage error` and `could not tell`, and say
  `done` only for exit 0, and why they hold no input: a refusal of a file named `done.conf` would
  otherwise put a success word in its last line.
- **The head is the first 200 bytes** of what the agent sees, stdout and stderr merged.
- **Kind words.** yardtest's `KindWords` are slipcatch's `j1 v1` kind words (`unknown`,
  `invalid`, `unexpected`, `expected`, `missing`, `unclosed`, `unterminated` and others). Every
  refusal code's finding must hold one, so the head says what kind of error it is.
- **Slips.** The same kinds and names, and the same edits but for one case of `missing-value`
  (below). In arguments: `flag-typo` (two adjacent letters of a `--long` option swapped),
  `subcommand-typo` (the same in the subcommand), `missing-value` (the value after an option that
  takes one dropped), `missing-operand` (the last positional dropped) and `swap` (two adjacent
  arguments swapped). In files: `drop-close`, `drop-open`, `drop-separator`, `drop-quote` and
  `swap-tokens`. The same tokens are protected: `-n`, `--dry-run`, `--check`, `--offline`,
  `--no-*`, `--` and `-i` are never edited or removed.
- **Advice forms.** yardarm's advice says `did you mean X?` and `expected 'X'`, two of the forms
  slipcatch's `suggestions v1` grammar extracts as the text to write.
- **Places.** A place in a file is printed `FILE:LINE:COLUMN`, slipcatch's `file-line-col` pattern
  (`places v1`).
- **Errors go to stderr.**
- **A missing program or a limit is "could not tell"**, never a pass and never a refusal.

## Where they differ, and why

- **A harmless slip passes in yardtest.** When a slipped run gives the same exit status and the
  same stdout as the control, yardtest counts it as harmless: the slip changed nothing the result
  depends on, such as two file operands in another order. slipcatch's S1 fails every slip the tool
  accepted, harmless or not: to slipcatch an accepted slip is a finding of its own.
- **What counts as refused.** For slipcatch a slip is refused when its exit status differs from
  the control's, whatever it is, or when the run has the control's status but wrote to stderr where
  the control did not and wrote another stdout. yardtest asks for exit 1 or 2: a slip that ends in
  3, could not tell, is a problem, because the tool did not say that the call or the file was
  wrong.
- **A refused run's stdout.** yardtest asks that a refused run in text form write nothing on
  stdout, or exactly what the control wrote: what a refusal says belongs on stderr, and a tool
  built with yardarm writes a result only when it has one. slipcatch's S2 passes those two cases
  too, and also a stdout that differs from the control's but holds no error-kind word; it fails
  one that holds such a word.
- **Where the fix comes from.** yardtest applies the `write` value from the run's JSON report, the
  data a program would use, and also checks that the text's head holds the same literal, so an
  agent reading the text can do the same. slipcatch has only the text, and extracts candidates from
  it with its `suggestions v1` grammar.
- **Which missing-value slips are made.** Both drop the value of an option that takes one, and
  neither drops a protected value or lets a protected token become the option's value. They differ
  at the end of the call. yardtest makes the slip whenever another argument follows the value, also
  when that argument is the last one: `check --max-bytes 4096 app.conf` becomes
  `check --max-bytes app.conf`. slipcatch makes none there, since the last argument would become
  the option's value; it makes one when the value is itself the last argument, and it cuts
  `--name=value` to `--name`. yardtest makes neither of those two. The two rules were written
  apart; the difference is not a judgment about tools.
- **Limits.** yardtest climbs a ladder of limits now (`CheckLimits`): each run must give 0 or 3,
  never 1 or 2, and once a limit is large enough every larger one must give 0. slipcatch v0.1 has
  no limit ladder.
- **A missing file is a usage error.** A file named on the command line that does not exist gives
  exit 2 with `no-such-file` in yardarm: the call named the wrong thing. slipcatch records the exit
  status but grades only whether it differs from the control's, so it does not judge 1 against 2.
