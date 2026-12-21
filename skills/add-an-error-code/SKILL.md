---
name: add-an-error-code
description: Adds or changes one error code in a Go tool that already reports through yardarm - chooses its kind and a stable ID, writes the finding and advice templates ("did you mean X?", "expected 'X'") with the literal to write, Means, Fix and Example, reports it at the right place, regenerates the codes page and skill, and proves the advice with a planted-slip test. Use when someone asks to add an error code, a new finding or a new check to a yardarm tool, to improve an error message or its advice, to give an error a "did you mean" suggestion, or when CheckCatalog, Catalog.Problems or a golden codes page test fails after a code changed. Skip it for adopting yardarm in a tool that does not use it yet (use report-errors-for-agents), for errors in tools that do not use yardarm, for log messages, and for a failing test that is not about a code.
license: Apache-2.0
compatibility: Needs Go 1.25 or later and a Go tool whose codes are declared with yardarm's Catalog.Add, with yardtest in its tests. Tried on macOS. No network.
metadata:
  project: yardarm
  version: "0.1.0"
---

# Add an error code

A code is declared once, in the source. Its ID is what programs and skills key on; its words can
improve later. The codes page and the generated skill are made from it, and yardtest checks it.
The outputs below come from a real run of `envcheck`, a trial tool written for this skill that
checks `NAME=value` files, when the code `missing-equals` was added to it. envcheck is not in the
repository, so these outputs cannot be rerun from it. In the yardarm repository itself the
codes of the example are in `examples/cfgcheck/conf/codes.go`.

## Steps

1. **Look for a code that fits already.** Read the tool's codes page (`docs/codes.md` in the
   trial, or the catalog in the source) and yardarm's own codes, such as `unknown-flag`,
   `no-such-file` and `size-limit`
   ([docs/codes.md](https://github.com/ravistakumar/yardarm/blob/main/docs/codes.md)). A kit code
   goes in the catalog with `Codes.Use(yardarm.NoSuchFile)`; do not declare a copy.
2. **Choose the kind.** It decides the exit status:

   | Kind | When | Exit |
   | --- | --- | --- |
   | `KindUsage` | the call is wrong: flag, command, operand, a file that does not exist | 2 |
   | `KindInput` | what the call names or gives is wrong: a file's content, a value | 1 |
   | `KindConflict` | the call clashes with the state it meets, such as a file that exists | 1 |
   | `KindLimit` | a time, size or work limit stopped the tool | 3 |
   | `KindUnavailable` | a program, the network or a service is missing | 3 |
   | `KindInternal` | a bug, or an error the tool does not classify | 3 |
   | `KindNote` | information that never changes the status | 0 |

   When you cannot say the input is wrong, it is not 1 or 2.
3. **Choose the ID**: lower-case words joined by hyphens, at most 40 bytes, naming what is wrong,
   such as `missing-equals`. Never a word that reads as success, such as `done` or `passed`: IDs
   appear in last lines, and `CheckCatalog` refuses them. Never an ID the tool used before, even
   for a code that was removed.
4. **Write the test first.** Plant the mistake in a copy of a good input, and let `CheckAdvice`
   follow the advice until the run is done:

   ```sh
   printf 'HOST=example.com\nPORT 8080\n' > testdata/no-equals.env
   ```

   ```go
   func TestAdviceMissingEquals(t *testing.T) {
   	yardtest.CheckAdvice(t, envcheck, []string{"check", "testdata/no-equals.env"}, "testdata/no-equals.env", opts)
   }
   ```

   Before the code existed, `go test -count=1 -run MissingEquals ./...` failed:

   ```text
   envcheck_test.go:38: round 1: the call exits 0, so there is no advice to follow; plant a mistake in the call or the file
   ```

   A code with no literal to write cannot pass `CheckAdvice`; test it by its line instead, as
   `TestTestdata` in `examples/cfgcheck/yardtest_test.go` does.
5. **Declare the code** with the others:

   ```go
   var MissingEquals = Codes.Add(yardarm.Code{
   	ID:      "missing-equals",
   	Kind:    yardarm.KindInput,
   	Finding: "missing '=' after {name}",
   	Advice:  []string{"did you mean {suggestion}?", "write {name}=VALUE"},
   	Write:   "suggestion",
   	Means:   "A line has no '=' between the name and the value.",
   	Fix:     "Write '=' between the name and the value.",
   	Example: map[string]any{"name": "PORT", "suggestion": "PORT=8080"},
   })
   ```

   - `Finding` says what is wrong in one lower-case clause with no full stop, with a word for the
     kind of error: unknown, missing, invalid, unexpected, unclosed. `duplicate` alone is not one
     of the words `CheckCatalog` looks for, so cfgcheck writes `unexpected duplicate key`.
   - `Advice` holds what to write instead. The first template whose fields are all set is used.
     For a replacement write `did you mean {suggestion}?`. For an insertion write `expected
     '{insert}'` and give the place a length of 0: a reader of the text inserts what `expected`
     names, so a place that replaces bytes would make the text and the JSON disagree. Agents
     and message checkers read those two forms. Put a fallback after it without the literal,
     such as `the variables are {names}`.
   - `Write` names the field that holds the literal, and the first advice must use it. A program
     reading the JSON writes that value at the place; an agent reading text sees it in the advice.
   - `Means` (one or two sentences) and `Fix` (one sentence) are for the codes page and the skill.
   - `Example` has a value for every field the templates use (`tool` is filled for you). Write
     literals in it: a package variable from another file makes Go set the code up later, and
     the code moves down the codes page.
   - In text, a field value longer than 64 bytes is cut in the middle; the value `Write` names
     is never cut, and the JSON keeps every value whole.
6. **Report it at the place the literal goes.** `Span(n)` is the bytes that `write` replaces; 0
   means insert. Here the whole line is replaced by the line with `=` in it:

   ```go
   if sp := strings.IndexByte(line, ' '); sp > 0 {
   	r.Add(MissingEquals.At(yardarm.At(path, i+1, 1).Span(len(line)),
   		"name", line[:sp], "suggestion", line[:sp]+"="+line[sp+1:]))
   }
   ```

   A first try of this code said `expected '='` at the space, with `Span(1)`. The JSON replaced
   the space and gave `PORT=8080`; a reader of the text, who inserts `=` at column 5, gets
   `PORT= 8080`. `CheckAdvice` applies the JSON only and passed, so read the text line yourself.

   For a `did you mean`, fill the suggestion with `yardarm.Suggest(word, candidates)`: it returns
   "" when nothing is close, and the fallback advice is used. In the trial, a name with no close
   match gave:

   ```text
   testdata/far.env:1:1: input: unknown variable COLOR; the variables are HOST, LOG_LEVEL, PORT [unknown-variable]
   ```

7. **Regenerate the page and the skill.** The tests now fail only on the golden files:

   ```text
   envcheck_test.go:24: golden file docs/codes.md is out of date (line 19 is "| [missing-equals](#missing-equals) | input | 1 | `missing '=' after {name}` |", not ""); run the test with YARDARM_UPDATE=1 to write it again
   ```

   Run `YARDARM_UPDATE=1 go test -count=1 -run Golden ./...` (in the yardarm repository,
   `make gen`), read the new section of the page, and commit the generated files with the code.
8. **Run every test.** `go test -count=1 -v ./... 2>&1 | grep 'yardtest:'` printed:

   ```text
       envcheck_test.go:15: yardtest: 6 argument slips of "check testdata/good.env": 6 refused, 0 harmless, 4 fixes applied, 0 problems
       envcheck_test.go:19: yardtest: advice for "check testdata/typo.env": 1 fix applied, ends at exit 0, 0 problems
       envcheck_test.go:22: yardtest: catalog of "envcheck": 12 codes, 0 problems
       envcheck_test.go:38: yardtest: advice for "check testdata/no-equals.env": 1 fix applied, ends at exit 0, 0 problems
   ```

   And the planted file, by hand (`echo "exit $?"` after it):

   ```text
   $ envcheck check testdata/no-equals.env
   testdata/no-equals.env:2:1: input: missing '=' after PORT; did you mean PORT=8080? [missing-equals]
   envcheck: refused: 1 finding; first: missing-equals (exit 1)
   exit 1
   ```

   With `--json`, the finding has `"place": {"file": "testdata/no-equals.env", "line": 2,
   "column": 1, "length": 9}` and `"write": "PORT=8080"`.

Done when `go vet ./...` and `go test ./...` pass and the generated files are committed with the
code. In the yardarm repository: `make check` exits 0. A new file in `examples/cfgcheck/testdata`
also needs its line in `testdataOut`, and an advice fixture its name in `adviceFixtures`, both in
`examples/cfgcheck/yardtest_test.go`.

## What the catalog check says

`yardtest.CheckCatalog` (and `Catalog.Problems`) refuse a code that breaks the rules. A first try
of the code above, with `Finding: "Line {line} has no '='. Write {name}={value}."`, no advice and
`Example: map[string]any{"line": 2}`, gave:

```text
envcheck_test.go:22: missing-equals: Finding starts with a capital letter
envcheck_test.go:22: missing-equals: Finding ends in a full stop
envcheck_test.go:22: missing-equals: Example has no value for name
envcheck_test.go:22: missing-equals: Example has no value for value
envcheck_test.go:22: missing-equals: the finding "Line {line} has no '='. Write {name}={value}." has no word that says what kind of error it is, such as unknown, missing, invalid or unexpected
envcheck_test.go:22: yardtest: catalog of "envcheck": 12 codes, 5 problems
```

Advice whose fallback came first, so `Write` was not in the first template, gave:

```text
envcheck_test.go:22: unknown-variable: Write names suggestion, which Advice[0] does not use
```

## Never

- **Rename a code, reuse an ID or give a code a new meaning.** Programs and skills key on it.
  Improve `Finding`, `Advice`, `Means` and `Fix` freely; a new meaning gets a new ID. No check
  catches a rename except the golden page changing, so look at that diff.
- **Put the fix inside the finding.** The finding says what is wrong; the advice says what to
  write. When a line is too long, the end of the finding clause is cut first; the advice, the
  literal and the code are not. The catalog check does not catch this one; read your templates.
- **End a template with a full stop, or start it with a capital letter.** The finding line joins
  them with `; ` and ` [CODE]`.
- **Give a limit, a missing service or an unclassified error the kind usage, input or conflict.**
  Exit 1 and 2 tell the agent to change what it gave.
- **Edit the generated page or skill by hand.** Regenerate them.
- **Weaken a check or skip the test to get a pass.** If the advice does not lead to exit 0, the
  advice is wrong.

## Untested

Linux and Windows for this trial; a code of kind conflict, unavailable or note (the trial added
one of kind input); a real agent following the new advice.
