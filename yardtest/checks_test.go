package yardtest

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/ravistakumar/yardarm"
)

// fakeOptions are the options for the fake: its JSON flag, its subcommand at args[0] and the
// option that takes a value.
var fakeOptions = Options{JSON: "--json", Subcommand: "check", TakesValue: []string{"--max-bytes"}}

// fakeArgs is the call the slips start from.
var fakeArgs = []string{"check", "--max-bytes", "4096", "good.conf"}

// TestGoodFakePassesEveryCheck runs every check on the fake that follows every rule: each must
// pass with no problem and log its summary line.
func TestGoodFakePassesEveryCheck(t *testing.T) {
	fk, path := newFake(t, "")
	run := fk.runner()
	limits := func(limit int) Result {
		return run([]string{"check", "--max-bytes", strconv.Itoa(limit), "good.conf"})
	}
	rel := filepath.Join(filepath.Base(fk.dir), "good.conf") // path, from the folder above
	bad := filepath.Join(fk.dir, "bad.conf")
	planted := strings.Replace(strings.Replace(fakeGood, `"localhost"`, `"localhost`, 1), `"a", "b"`, `"a" "b"`, 1)
	if err := os.WriteFile(bad, []byte(planted), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name  string
		check func(t testing.TB)
		want  string
	}{
		{"run", func(t testing.TB) { CheckRun(t, run(fakeArgs)) },
			`yardtest: run of "check --max-bytes 4096 good.conf": exit 0, 0 problems`},
		// 6 flag-typos and 4 subcommand-typos are refused with a literal that mends them; the
		// dropped value and operand and the 3 swaps are refused without one.
		{"argument slips", func(t testing.TB) { CheckArgSlips(t, run, fakeArgs, fakeOptions) },
			`yardtest: 15 argument slips of "check --max-bytes 4096 good.conf": 15 refused, 0 harmless, 10 fixes applied, 0 problems`},
		// With --json in the call: 3 more flag-typos (of --json) and 1 more swap.
		{"argument slips of a JSON call", func(t testing.TB) {
			CheckArgSlips(t, run, []string{"check", "--json", "--max-bytes", "4096", "good.conf"}, fakeOptions)
		}, `yardtest: 19 argument slips of "check --json --max-bytes 4096 good.conf": 19 refused, 0 harmless, 13 fixes applied, 0 problems`},
		{"sampled argument slips", func(t testing.TB) {
			o := fakeOptions
			o.Max, o.Seed = 5, 3
			CheckArgSlips(t, run, fakeArgs, o)
		}, `yardtest: 5 of 15 argument slips of "check --max-bytes 4096 good.conf", seed 3: 5 refused, 0 harmless, `},
		// fakeGood has 27 file slips. Two leave the comment on line 1 a comment, which the fake
		// skips: the swap of "fake's settings" and the dropped quote in "fake's".
		{"file slips", func(t testing.TB) { CheckFileSlips(t, run, fakeArgs, path, fakeOptions) },
			`yardtest: 27 file slips of "good.conf": 25 refused, 2 harmless, 25 fixes applied, 0 problems`},
		{"file slips of a JSON call", func(t testing.TB) {
			CheckFileSlips(t, run, []string{"check", "--json", "good.conf"}, path, fakeOptions)
		}, `yardtest: 27 file slips of "good.conf": 25 refused, 2 harmless, 25 fixes applied, 0 problems`},
		// A relative path is named as given.
		{"file slips by a relative path", func(t testing.TB) {
			t.Chdir(filepath.Dir(fk.dir))
			CheckFileSlips(t, run, fakeArgs, rel, fakeOptions)
		}, `yardtest: 27 file slips of "` + rel + `": 25 refused, 2 harmless, 25 fixes applied, 0 problems`},
		{"advice in the file", func(t testing.TB) { CheckAdvice(t, run, []string{"check", "bad.conf"}, bad, fakeOptions) },
			`yardtest: advice for "check bad.conf": 2 fixes applied, ends at exit 0, 0 problems`},
		{"advice in the call", func(t testing.TB) {
			o := fakeOptions
			o.Subcommand = "chekc" // the subcommand as this call spells it
			CheckAdvice(t, run, []string{"chekc", "--max-bytse", "4096", "good.conf"}, "", o)
		}, `yardtest: advice for "chekc --max-bytse 4096 good.conf": 2 fixes applied, ends at exit 0, 0 problems`},
		// fakeGood is 98 bytes: 16 and 64 bytes cut it short, 4096 do not.
		{"limits", func(t testing.TB) { CheckLimits(t, limits, []int{4096, 16, 64, 16}) },
			`yardtest: 3 limits from 16 to 4096: 2 could not tell, 1 done, 0 problems`},
		{"catalog", func(t testing.TB) { CheckCatalog(t, yardarm.Builtin) },
			`yardtest: catalog of "TOOL": 11 codes, 0 problems`},
	} {
		t.Run(c.name, func(t *testing.T) {
			rec := &recorder{TB: t}
			c.check(rec)
			if len(rec.errors) > 0 {
				t.Errorf("%d problems; want none:\n%s", len(rec.errors), strings.Join(rec.errors, "\n"))
			}
			if got := rec.summary(t); !strings.HasPrefix(got, c.want) {
				t.Errorf("summary:\ngot  %s\nwant %s", got, c.want)
			}
		})
	}
	for _, p := range []string{path, bad} {
		got, err := os.ReadFile(p)
		if err != nil || p == path && string(got) != fakeGood || p == bad && string(got) != planted {
			t.Errorf("%s was not put back: %q, %v", p, got, err)
		}
	}
}

// TestSummaryLines pins the summary lines of checks that found problems, which make measure
// reads.
func TestSummaryLines(t *testing.T) {
	fk, path := newFake(t, usageForFile)
	run := fk.runner()
	for _, c := range []struct {
		check func(t testing.TB)
		want  string
	}{
		// The control exits 2 (no file), so none of the 4 subcommand-typos is run.
		{func(t testing.TB) { CheckArgSlips(t, run, []string{"check"}, fakeOptions) },
			`yardtest: 0 argument slips of "check": 0 refused, 0 harmless, 0 fixes applied, 1 problem`},
		// Each of the 25 slips the good fake refuses is a usage error here: one problem each.
		{func(t testing.TB) { CheckFileSlips(t, run, fakeArgs, path, fakeOptions) },
			`yardtest: 27 file slips of "good.conf": 0 refused, 2 harmless, 0 fixes applied, 25 problems`},
		{func(t testing.TB) {
			o := fakeOptions
			o.Max, o.Seed = 30, 1 // more than there are: all of them, not sampled
			CheckFileSlips(t, run, fakeArgs, path, o)
		}, `yardtest: 27 file slips of "good.conf": 0 refused, 2 harmless, 0 fixes applied, 25 problems`},
		{func(t testing.TB) { CheckRun(t, run([]string{"check", "nothing.conf"})) },
			`yardtest: run of "check nothing.conf": exit 2, 0 problems`},
		{func(t testing.TB) { CheckLimits(t, nil, nil) },
			`yardtest: 0 limits: 0 could not tell, 0 done, 1 problem`},
	} {
		rec := &recorder{TB: t}
		c.check(rec)
		if got := rec.summary(t); got != c.want {
			t.Errorf("summary:\ngot  %s\nwant %s", got, c.want)
		}
		if len(rec.errors) != 0 && !strings.HasSuffix(c.want, fmt.Sprintf(" %s", plural(len(rec.errors), "problem"))) {
			t.Errorf("%d errors for the summary %q", len(rec.errors), c.want)
		}
		for _, e := range rec.errors {
			if strings.Contains(e, "yardtest: ") {
				t.Errorf("a problem line holds \"yardtest: \", which make measure reads as a summary: %s", e)
			}
		}
	}
}

// TestArgSlipRules runs a fake that breaks one rule of the argument slips at a time and checks
// that ArgSlipProblems reports it.
func TestArgSlipRules(t *testing.T) {
	for _, c := range []struct {
		fault string
		want  []string
	}{
		{acceptsTypos, []string{`flag-typo 1 "--max-bytes" → "--amx-bytes": accepted (exit 0), but stdout differs from the control's: line 1 is "ignoring --amx-bytes", not "8 lines"`}},
		{unsure, []string{`flag-typo 1 "--max-bytes" → "--amx-bytes": exit 3 (could not tell); a slip must be refused`}},
		{vague, []string{`flag-typo 1 "--max-bytes" → "--amx-bytes": refused, but the first 200 bytes do not name "--amx-bytes"`}},
		{vague, []string{`subcommand-typo 0 "check" → "hceck": refused, but the first 200 bytes do not name "hceck"`}},
		{wrongWrite, []string{`flag-typo 1 "--max-bytes" → "--amx-bytes": writing "--max-bytesx" in args[1] does not give the control's result: exit 2, not 0`}},
		{hiddenWrite, []string{`flag-typo 1 "--max-bytes" → "--amx-bytes": the advice writes "--max-bytes", but its text "see fake help" does not show it`}},
		{textDiffers, []string{`flag-typo 1 "--max-bytes" → "--amx-bytes": the first 200 bytes of text do not hold the first finding's line as the JSON report gives it: "fake: usage: unknown flag --amx-bytes; did you mean --max-bytes? [unknown-flag]"`}},
		{wrongArg, []string{`flag-typo 1 "--max-bytes" → "--amx-bytes": the advice writes "--max-bytes" in args[2] ("4096"), which the slip did not change`}},
		{wrongArg, []string{`subcommand-typo 0 "check" → "hceck": the advice writes "check" in argument 2 of the JSON run, the JSON flag itself`}},
		{textOnUsage, []string{`flag-typo 1 "--max-bytes" → "--amx-bytes": JSON run: stdout is not a JSON report: ""`}},
		{stdoutNoise, []string{`swap 1 "--max-bytes 4096" → "4096 --max-bytes": refused, but stdout has "fake: usage: invalid value good.conf`}},
		{reportFirst, []string{`control: the merged output ends with "8 lines", not with the last line on stderr`}},
		{exitOneOnDone, []string{"control: exit 1, but the last line reads as a success", "control: exit 1; the call without a slip must exit 0"}},
	} {
		t.Run(c.fault, func(t *testing.T) {
			fk, _ := newFake(t, c.fault)
			ps := ArgSlipProblems(fk.runner(), fakeArgs, fakeOptions)
			for _, w := range c.want {
				wantProblem(t, ps, w)
			}
		})
	}
}

// TestFileSlipRules runs a fake that breaks one rule of the file slips at a time and checks that
// FileSlipProblems reports it.
func TestFileSlipRules(t *testing.T) {
	for _, c := range []struct {
		fault string
		want  []string
	}{
		{farPlace, []string{
			`drop-open 2:1 "[" → "": refused, but the first 200 bytes place it at good.conf:5, not within 1 line of good.conf:2`,
			`drop-open 2:1 "[" → "": writing "[" at good.conf:5:1 does not give the control's result: exit 1, not 0`,
		}},
		{wrongWrite, []string{`drop-open 2:1 "[" → "": writing "[x" at good.conf:2:1 does not give the control's result: exit 1, not 0`}},
		// "[" shows by chance in "[missing-text]"; the advice must show it on purpose.
		{hiddenWrite, []string{`drop-open 2:1 "[" → "": the advice writes "[", but its text "see the settings guide" does not show it`}},
		{textDiffers, []string{`drop-open 2:1 "[" → "": the first 200 bytes of text do not hold the first finding's line as the JSON report gives it`}},
		{usageForFile, []string{`drop-open 2:1 "[" → "": exit 2 (usage error); a slip in a file is refused with exit 1`}},
		{stdoutNoise, []string{`drop-open 2:1 "[" → "": refused, but stdout has "good.conf:2:1: input: missing text`}},
		{oldLastLine, []string{
			`drop-open 2:1 "[" → "": the last line names a place after the code; it must end at the code`,
			`drop-open 2:1 "[" → "": JSON run: in the JSON report, the last line names a place after the code`,
		}},
	} {
		t.Run(c.fault, func(t *testing.T) {
			fk, path := newFake(t, c.fault)
			ps := FileSlipProblems(fk.runner(), fakeArgs, path, fakeOptions)
			for _, w := range c.want {
				wantProblem(t, ps, w)
			}
			if got, _ := os.ReadFile(path); string(got) != fakeGood {
				t.Errorf("the file was not put back: %q", got)
			}
		})
	}
	t.Run("lines", func(t *testing.T) {
		// Three lines away is fine when Options.Lines allows it.
		fk, path := newFake(t, farPlace)
		o := fakeOptions
		o.Lines = 3
		for _, p := range FileSlipProblems(fk.runner(), fakeArgs, path, o) {
			if strings.Contains(p, "place it") {
				t.Errorf("with Lines 3: %s", p)
			}
		}
	})
}

// TestFileSlipsPutTheFileBack checks that the file is put back when the tool panics halfway.
func TestFileSlipsPutTheFileBack(t *testing.T) {
	fk, path := newFake(t, "")
	calls := 0
	run := func(args []string) Result {
		calls++
		if calls == 6 {
			panic("the tool broke")
		}
		return fk.runner()(args)
	}
	func() {
		defer func() {
			if v := recover(); v != "the tool broke" {
				t.Errorf("recovered %v", v)
			}
		}()
		FileSlipProblems(run, fakeArgs, path, fakeOptions)
	}()
	if got, _ := os.ReadFile(path); string(got) != fakeGood {
		t.Errorf("the file was not put back: %q", got)
	}
}

// TestNothingToCheck checks that a check that runs nothing reports a problem.
func TestNothingToCheck(t *testing.T) {
	fk, path := newFake(t, "")
	run := fk.runner()
	empty := filepath.Join(fk.dir, "empty.conf")
	if err := os.WriteFile(empty, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	noJSON := fakeOptions
	noJSON.JSON = ""
	for _, c := range []struct {
		name string
		ps   []string
		want string
	}{
		{"an empty slip list", ArgSlipProblems(run, nil, Options{JSON: "--json"}),
			`"" has no argument slips, so nothing was checked`},
		{"a file with no slips", FileSlipProblems(run, []string{"check", "empty.conf"}, empty, fakeOptions),
			"empty.conf has no file slips, so nothing was checked"},
		{"a file that is not there", FileSlipProblems(run, fakeArgs, filepath.Join(fk.dir, "nothing.conf"), fakeOptions),
			"the file to slip: open "},
		{"a control that fails", ArgSlipProblems(run, []string{"check", "--max-bytes", "4096", "missing.conf"}, fakeOptions),
			"control: exit 2; the call without a slip must exit 0 before slips can be judged"},
		{"a file control that fails", FileSlipProblems(run, []string{"check", "missing.conf"}, path, fakeOptions),
			"control: exit 2; the call without a slip must exit 0"},
		{"a missing JSON flag", ArgSlipProblems(run, fakeArgs, noJSON),
			"Options.JSON is empty: the check needs the tool's JSON flag"},
		{"a missing JSON flag for file slips", FileSlipProblems(run, fakeArgs, path, noJSON),
			"Options.JSON is empty"},
		{"a missing JSON flag for advice", AdviceProblems(run, fakeArgs, "", noJSON),
			"Options.JSON is empty"},
		{"a subcommand that is an option", ArgSlipProblems(run, fakeArgs, Options{JSON: "--json", Subcommand: "--max-bytes"}),
			`Options.Subcommand is the option "--max-bytes"`},
		{"a subcommand the call does not hold", ArgSlipProblems(run, []string{"chekc", "good.conf"}, fakeOptions),
			`Options.Subcommand is "check", but the arguments "chekc good.conf" do not hold it`},
		{"a subcommand the file call does not hold", FileSlipProblems(run, []string{"good.conf"}, path, fakeOptions),
			`Options.Subcommand is "check", but the arguments "good.conf" do not hold it`},
		{"a subcommand the advice call does not hold", AdviceProblems(run, []string{"chekc", "good.conf"}, "", fakeOptions),
			`Options.Subcommand is "check", but the arguments "chekc good.conf" do not hold it`},
		{"advice from a good call", AdviceProblems(run, fakeArgs, path, fakeOptions),
			"round 1: the call exits 0, so there is no advice to follow"},
	} {
		t.Run(c.name, func(t *testing.T) { wantProblem(t, c.ps, c.want) })
	}
}

// usageTool is a tool that refuses every call with one unknown-flag finding. In JSON form the
// finding is at os.Args index place(n), for the n-th JSON run, and writes write(n).
func usageTool(place func(n int) int, write func(n int) string) Runner {
	n := 0
	return func(args []string) Result {
		if len(args) == 0 || args[0] != "--json" {
			return tool("", "fake: usage: unknown flag x [unknown-flag]\nfake: usage error: 1 finding; first: unknown-flag (exit 2)\n", 2)(args)
		}
		n++
		return tool(fmt.Sprintf(`{"schema": 1, "tool": "fake", "status": "usage", "exit": 2, `+
			`"last_line": "fake: usage error: 1 finding; first: unknown-flag (exit 2)", "findings": `+
			`[{"kind": "usage", "code": "unknown-flag", "place": {"arg": %d}, "finding": "unknown flag x", "write": %q}]}`,
			place(n), write(n))+"\n", "", 2)(args)
	}
}

// TestAdviceRules runs advice that does not reach exit 0 and checks that AdviceProblems reports
// it.
func TestAdviceRules(t *testing.T) {
	write := func(t *testing.T, fk *fake, text string) string {
		p := filepath.Join(fk.dir, "bad.conf")
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	noSubcommand := Options{JSON: "--json"}
	t.Run("a write that does not mend", func(t *testing.T) {
		// The fake asks for "]x" where "]" is missing; then the "x" is unexpected, with no
		// literal to write.
		fk, _ := newFake(t, wrongWrite)
		text := strings.Replace(fakeGood, "[log]", "[log", 1)
		bad := write(t, fk, text)
		ps := AdviceProblems(fk.runner(), []string{"check", "bad.conf"}, bad, fakeOptions)
		wantProblem(t, ps, "round 2: exit 1, and the first finding, unexpected-text, has no literal to write")
		if got, _ := os.ReadFile(bad); string(got) != text {
			t.Errorf("the file was not put back: %q", got)
		}
	})
	t.Run("a write that leaves the finding", func(t *testing.T) {
		run := usageTool(func(int) int { return 2 }, func(int) string { return "--fixed" })
		ps := AdviceProblems(run, []string{"--x", "a"}, "", noSubcommand)
		wantProblem(t, ps, "round 2: unknown-flag is still reported where the last literal was written")
	})
	t.Run("a finding with no write", func(t *testing.T) {
		fk, _ := newFake(t, "")
		bad := write(t, fk, fakeGood+"extra = 1\n")
		ps := AdviceProblems(fk.runner(), []string{"check", "bad.conf"}, bad, fakeOptions)
		wantProblem(t, ps, "round 1: exit 1, and the first finding, unexpected-text, has no literal to write")
	})
	t.Run("a write in another file", func(t *testing.T) {
		fk, path := newFake(t, "")
		write(t, fk, strings.Replace(fakeGood, "[log]", "[log", 1))
		ps := AdviceProblems(fk.runner(), []string{"check", "bad.conf"}, path, fakeOptions)
		wantProblem(t, ps, `round 1: the advice writes "]" in bad.conf, but the check was given the file`)
	})
	t.Run("a write the text does not show", func(t *testing.T) {
		fk, _ := newFake(t, hiddenWrite)
		o := fakeOptions
		o.Subcommand = "chekc"
		ps := AdviceProblems(fk.runner(), []string{"chekc", "good.conf"}, "", o)
		wantProblem(t, ps, `round 1: the advice writes "check", but its text "see fake help" does not show it`)
	})
	t.Run("a write at the JSON flag", func(t *testing.T) {
		run := usageTool(func(int) int { return 1 }, func(int) string { return "--fixed" })
		ps := AdviceProblems(run, []string{"--x"}, "", noSubcommand)
		wantProblem(t, ps, `round 1: the advice writes "--fixed" in argument 1 of the JSON run, the JSON flag itself`)
	})
	t.Run("advice that ends at exit 3", func(t *testing.T) {
		fk, _ := newFake(t, unsure)
		ps := AdviceProblems(fk.runner(), []string{"check", "--jsno", "good.conf"}, "", fakeOptions)
		wantProblem(t, ps, "round 1: exit 3; advice is followed only from a refusal (1 or 2), and must end at exit 0")
	})
	t.Run("advice that never ends", func(t *testing.T) {
		// Each write moves the finding to the other argument, so it is never still there.
		run := usageTool(func(n int) int { return 2 + n%2 }, func(n int) string { return "--y" + strconv.Itoa(n) })
		ps := AdviceProblems(run, []string{"--x", "--z"}, "", noSubcommand)
		wantProblem(t, ps, "round 21: still exit 2 after 20 literals were written")
	})
}

func TestApplyWrite(t *testing.T) {
	content := []byte("ab\ncd\n")
	for _, c := range []struct {
		p    yardarm.Place
		w    string
		want string
		err  string
	}{
		{yardarm.At("f", 1, 1), "x", "xab\ncd\n", ""},
		{yardarm.At("f", 1, 3), "x", "abx\ncd\n", ""},
		{yardarm.At("f", 2, 1).Span(2), "xyz", "ab\nxyz\n", ""},
		{yardarm.At("f", 2, 2).Span(1), "", "ab\nc\n", ""},
		{yardarm.At("f", 3, 1), "ef", "ab\ncd\nef", ""},
		{yardarm.At("f", 4, 1), "x", "", "the file has 3 lines"},
		{yardarm.At("f", 1, 4), "x", "", "line 1 has 2 bytes"},
		{yardarm.At("f", 1, 2).Span(5), "x", "", "line 1 has 2 bytes, fewer than 5 from column 2"},
		{yardarm.At("f", 0, 1), "x", "", "the place has no line and column"},
		{yardarm.InFile("f"), "x", "", "the place has no line and column"},
		{yardarm.At("f", 1, 1).Span(-1), "x", "", "the place has no line and column"},
	} {
		got, err := applyWrite(content, c.p, c.w)
		switch {
		case c.err == "" && (err != nil || string(got) != c.want):
			t.Errorf("applyWrite(%v, %q) = %q, %v; want %q", c.p, c.w, got, err, c.want)
		case c.err != "" && (err == nil || err.Error() != c.err):
			t.Errorf("applyWrite(%v, %q) error = %v; want %q", c.p, c.w, err, c.err)
		}
	}
}

func TestArgIndex(t *testing.T) {
	// The arguments a b c, with the JSON flag put at index 1: a --json b c, os.Args 1 to 4.
	for arg, want := range map[int]string{1: "0", 2: "flag", 3: "1", 4: "2", 0: "out", 5: "out", -1: "out"} {
		i, err := argIndex(arg, 1, 3)
		got := strconv.Itoa(i)
		switch {
		case err != nil && strings.Contains(err.Error(), "JSON flag itself"):
			got = "flag"
		case err != nil:
			got = "out"
		}
		if got != want {
			t.Errorf("argIndex(%d) = %s (%v), want %s", arg, got, err, want)
		}
	}
}

func TestContainsToken(t *testing.T) {
	for _, c := range []struct {
		text, tok string
		want      bool
	}{
		{"fake: usage: unknown flag --amx-bytes; did you mean --max-bytes?", "--amx-bytes", true},
		{"flag provided but not defined: -amx-bytes", "amx-bytes", true},
		{"unknown command chekc", "chekc", true},
		{"cfgcheck: done", "check", false},
		{"rechecked", "check", false},
		{"check.", "check", true},
		{"(exit 2)", "2", true},
		{"a 24 b", "2", false},
		{"x --json", "json", true},
		{"é4096", "4096", false},
		{"", "x", false},
	} {
		if got := containsToken(c.text, c.tok); got != c.want {
			t.Errorf("containsToken(%q, %q) = %v, want %v", c.text, c.tok, got, c.want)
		}
	}
}

func TestPlaced(t *testing.T) {
	for _, c := range []struct {
		merged string
		path   string
		line   int
		seen   string
		ok     bool
	}{
		{"a/good.conf:3:1: input: x [y]\n", "a/good.conf", 3, "", true},
		{"good.conf:4:1: input: x [y]\n", "a/good.conf", 3, "", true},
		{"./a/good.conf:2: input: x [y]\n", "a/good.conf", 3, "", true},
		{"good.conf:6:1: input: x [y]\n", "a/good.conf", 3, "at good.conf:6", false},
		{"notgood.conf:3:1: input: x [y]\n", "a/good.conf", 3, "nowhere", false},
		{"fake: refused: 1 finding (exit 1)\n", "good.conf", 3, "nowhere", false},
		{strings.Repeat("x", 200) + " good.conf:3:1\n", "good.conf", 3, "nowhere", false},
	} {
		seen, ok := placed(Result{Merged: c.merged}, c.path, c.line, 1)
		if seen != c.seen || ok != c.ok {
			t.Errorf("placed(%q, %s:%d) = %q, %v; want %q, %v", c.merged, c.path, c.line, seen, ok, c.seen, c.ok)
		}
	}
}

// TestRunnerPanicsAreProblems checks that a run function that panics is a problem of the slip,
// not a crash of the check.
func TestRunnerPanicsAreProblems(t *testing.T) {
	fk, _ := newFake(t, "")
	run := Main(func(args []string, stdout, stderr io.Writer) int {
		if args[0] == "hceck" {
			panic("index out of range")
		}
		return fk.main(args, stdout, stderr)
	})
	ps := ArgSlipProblems(run, fakeArgs, fakeOptions)
	wantProblem(t, ps, `subcommand-typo 0 "check" → "hceck": the run failed: the run function panicked: index out of range`)
}

// longOpt is a bool flag of 79 bytes with its dashes: the kit cuts it in the middle in text.
const longOpt = "include-every-upstream-host-in-the-connection-pool-report-output-and-more-words"

// longTool is a tool built only from the kit, with the flag longOpt and --json. It follows every
// rule, so every check must pass it although the kit cuts its long values in the text.
func longTool(args []string, stdout, stderr io.Writer) int {
	return yardarm.Run(yardarm.Tool{Name: "lt"}, stdout, stderr, func(r *yardarm.Report) {
		fs := flag.NewFlagSet("lt", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		fs.Bool(longOpt, false, "include every upstream host")
		fs.Bool("json", false, "write the JSON report")
		r.JSON = slices.Contains(args, "--json")
		if err := fs.Parse(args); err != nil {
			if f, ok := yardarm.FlagError(fs, args, 1, err); ok {
				r.Add(f)
			}
			return
		}
		r.Summary = "1 flag"
	})
}

// TestLongValuesPass is the must-pass case for values the kit cuts: the flag-typos of a
// 79-byte flag are named, and their advice shown, although the text cuts the typo.
func TestLongValuesPass(t *testing.T) {
	run := Main(longTool)
	r := run([]string{"--" + longOpt[1:2] + longOpt[0:1] + longOpt[2:]})
	if !strings.Contains(r.Merged, "…[cut ") {
		t.Fatalf("the kit did not cut the long flag, so this test tests nothing:\n%s", r.Merged)
	}
	rec := &recorder{TB: t}
	CheckArgSlips(rec, run, []string{"--" + longOpt}, Options{JSON: "--json"})
	if len(rec.errors) > 0 {
		t.Errorf("%d problems; want none:\n%s", len(rec.errors), strings.Join(rec.errors, "\n"))
	}
	if got := rec.summary(t); !strings.HasSuffix(got, " 0 problems") || !strings.Contains(got, " refused, 0 harmless, ") {
		t.Errorf("summary: %s", got)
	}
}
