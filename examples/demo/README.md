# Demo: what an agent sees

![The demo in a terminal: a slip on the command line and in a file, before and after](../../docs/demo.gif)

`run.sh` shows what an agent sees from a command-line tool built with yardarm. The tool is
[cfgcheck](../cfgcheck), the example in this repository, built from this checkout. Its output is in
[transcript.txt](transcript.txt), and [docs/demo.gif](../../docs/demo.gif) is drawn from that transcript.

## Run it

From anywhere inside the checkout:

```sh
bash examples/demo/run.sh      # or: make demo
```

It needs Go and the usual Unix tools (bash, `awk`, `grep`, `sed`, `mktemp`), and no network. It works in a temporary directory and deletes it at the end; `KEEP=1` keeps it and prints
where it is. Nothing outside that directory is touched.

`make demo-check` (`sh scripts/demo-check.sh`) runs the demo and compares its output with
`transcript.txt`, byte for byte. CI runs it on Linux and macOS. After a change on purpose, write the
new transcript with `bash examples/demo/run.sh > examples/demo/transcript.txt`, then redraw the GIF
with `python3 scripts/demo-gif.py` (it needs Pillow; update its `SCENES` line numbers if the
transcript's lines moved).

## What each step shows

The agent works on `app.conf`, a small config with one misspelt key (`prot` for `port`).

1. **A slip on the command line.** Before: a tiny program, built in the temporary directory, that
   declares the same flags with the standard `flag` package's defaults, as most Go tools ship. It
   answers `--jsno` with "flag provided but not defined" and its list of flags. After: cfgcheck
   answers with one finding line (`did you mean --json?`) and a last line that names exit 2.
2. **The same slip with `--json` beside it.** The run still answers in JSON, so an agent that asked
   for JSON gets JSON. The finding carries `write` (the literal to type) and `place.arg` (which
   argument).
3. **A slip in the file.** The finding line reads `app.conf:4:1: input: unknown key prot in
   [server]; did you mean port? [unknown-key]`: place, kind, finding, advice, code. Exit 1, and the
   last line says "refused".
4. **The fix.** An agent that reads JSON takes the place (line, column, length) and the `write`
   value, writes `port` there with `awk`, and runs again: done, exit 0.
5. **A limit.** `--max-bytes 30` is too small to read the whole file. cfgcheck says it could not
   tell, that nothing was found wrong, and exits 3: never a refusal, never a pass.
6. **The codes page.** The row for `unknown-key` in
   [examples/cfgcheck/docs/codes.md](../cfgcheck/docs/codes.md), generated from the source.

## Notes

- Every step runs live: both programs are built and run each time, and every line of the
  transcript is their real output. Nothing is replayed or edited.
- Each command's standard error is shown with its standard output, in the order they were written;
  cfgcheck writes its text report to standard error and JSON to standard output.
- The "before" program is a stand-in written for this demo, not a real tool. It shows the standard
  `flag` package's own message, which most Go tools that use it print unchanged.
- cfgcheck is built with `-trimpath -buildvcs=false`, so its version reads `devel` on every commit
  and system. The output has no paths, timings or versions that vary.
- In step 4 the edit is done by the script, as an agent would do it from the JSON; the values in the
  `awk` command are read from the report, not written into the script.
- The demo sets `LC_ALL=C`, `GOTOOLCHAIN=local` and an empty `GOFLAGS`, and prints no colour unless
  its standard output is a terminal.
