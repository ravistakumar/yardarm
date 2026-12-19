package yardtest

import (
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/ravistakumar/yardarm"
)

func TestHead(t *testing.T) {
	long := strings.Repeat("a", 250)
	for _, c := range []struct{ in, want string }{
		{"", ""},
		{"short", "short"},
		{long[:200], long[:200]},
		{long, long[:200]},
		// "é" is two bytes: at bytes 199 and 200 it does not fit whole, at 198 and 199 it does.
		{long[:199] + "é" + "x", long[:199]},
		{long[:198] + "é" + "xyz", long[:198] + "é"},
		// "✓" is three bytes, at bytes 198 to 200.
		{long[:198] + "✓" + "x", long[:198]},
	} {
		if got := Head(c.in); got != c.want {
			t.Errorf("Head of %d bytes = %d bytes %q, want %d bytes", len(c.in), len(got), short(got), len(c.want))
		}
	}
}

func TestLastLine(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"", ""},
		{"\n\n", ""},
		{"only", "only"},
		{"a\nb\n", "b"},
		{"a\nb", "b"},
		{"a\nb\n\n  \n\t\n", "b"},
		{"a\r\nb\r\n", "b"},
		{"  indented\n", "  indented"},
	} {
		if got := LastLine(c.in); got != c.want {
			t.Errorf("LastLine(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestLexicons(t *testing.T) {
	matchesAny := func(s string, which string) bool {
		res := SuccessWords
		switch which {
		case "error":
			res = ErrorWords
		case "kind":
			res = KindWords
		}
		for _, re := range res {
			if re.MatchString(s) {
				return true
			}
		}
		return false
	}
	for _, c := range []struct {
		line  string
		which string
		want  bool
	}{
		{"all ok", "success", true},
		{"OK", "success", true},
		{"Done.", "success", true},
		{"build successful", "success", true},
		{"Successfully installed", "success", true},
		{"12 tests passed", "success", true},
		{"completed in 2s", "success", true},
		{"finished", "success", true},
		{"no errors found", "success", true},
		{"0 errors, 2 warnings", "success", true},
		{"✓ ready", "success", true},
		{"✔", "success", true},
		{"the --ok flag", "success", false},
		{"took a look", "success", false},
		{"10 errors", "success", false},
		{"cfgcheck: refused: 1 finding; first: unknown-key (exit 1)", "success", false},
		{"cfgcheck: usage error: 1 finding; first: unknown-flag (exit 2)", "success", false},
		{"cfgcheck: could not tell: size-limit; nothing was found wrong (exit 3)", "success", false},
		{"cfgcheck: done: app.conf: 2 sections, 5 keys (exit 0)", "success", true},

		{"error: bad", "error", true},
		{"fatal: not a git repository", "error", true},
		{"tests failed", "error", true},
		{"FAIL", "error", true},
		{"a failure", "error", true},
		{"invalid value", "error", true},
		{"unknown flag", "error", true},
		{"cannot open", "error", true},
		{"can't read", "error", true},
		{"could not tell", "error", true},
		{"file not found", "error", true},
		{"no such file", "error", true},
		{"permission denied", "error", true},
		{"unexpected token", "error", true},
		{"syntax", "error", true},
		{"0 errors", "error", false},
		{"terrors", "error", false},
		{"cfgcheck: done: app.conf: 2 sections, 5 keys (exit 0)", "error", false},
		{"cfgcheck: done: no findings; 1 note (exit 0)", "error", false},
		{"cfgcheck: usage error: 1 finding; first: unknown-flag (exit 2)", "error", true},

		{"unknown key colour", "kind", true},
		{"unrecognized option", "kind", true},
		{"unrecognised option", "kind", true},
		{"invalid value", "kind", true},
		{"unexpected text", "kind", true},
		{"expected ']'", "kind", true},
		{"expecting a value", "kind", true},
		{"missing value", "kind", true},
		{"requires an argument", "kind", true},
		{"no such file", "kind", true},
		{"'x' is not a git command", "kind", true},
		{"not a command", "kind", true},
		{"syntax error", "kind", true},
		{"parse error", "kind", true},
		{"mismatched brackets", "kind", true},
		{"unmatched (", "kind", true},
		{"unclosed header", "kind", true},
		{"unterminated string", "kind", true},
		{"bad option", "kind", true},
		{"illegal option", "kind", true},
		{"flag provided but not defined", "kind", true},
		{"could not open data.bin", "kind", true},
		{"duplicate key port", "kind", false},
		{"value out of range", "kind", false},
		{"wrong type", "kind", false},
	} {
		if got := matchesAny(c.line, c.which); got != c.want {
			t.Errorf("%s words match %q: %v, want %v", c.which, c.line, got, c.want)
		}
	}
	if len(SuccessWords) != 9 || len(ErrorWords) != 11 || len(KindWords) != 19 {
		t.Errorf("the lists have %d, %d and %d patterns; s7 v1 and j1 v1 have 9, 11 and 19",
			len(SuccessWords), len(ErrorWords), len(KindWords))
	}
}

func TestLastLineAgrees(t *testing.T) {
	for _, c := range []struct {
		exit   int
		merged string
		ok     bool
	}{
		{0, "result\ncfgcheck: done: app.conf: 5 keys (exit 0)\n", true},
		{1, "cfgcheck: refused: 1 finding; first: unknown-key (exit 1)\n", true},
		{2, "cfgcheck: usage error: 1 finding; first: unknown-flag (exit 2)\n", true},
		{3, "cfgcheck: could not tell: size-limit; nothing was found wrong (exit 3)\n", true},
		{0, "", true},
		{1, "", true},
		{0, "cfgcheck: usage error: 1 finding; first: unknown-flag (exit 2)\n", false},
		{0, "cfgcheck: could not tell: size-limit; nothing was found wrong (exit 3)\n", false},
		{1, "cfgcheck: done: app.conf: 5 keys (exit 0)\n", false},
		{3, "all checks passed\n", false},
		{1, "error: x\nDone\n\n", false},
	} {
		err := LastLineAgrees(c.exit, c.merged)
		if (err == nil) != c.ok {
			t.Errorf("LastLineAgrees(%d, %q) = %v, want ok %v", c.exit, c.merged, err, c.ok)
		}
	}
	err := LastLineAgrees(0, "x: error: bad (exit 0)")
	if err == nil || !strings.Contains(err.Error(), `"error"`) {
		t.Errorf("LastLineAgrees names the word: %v", err)
	}
}

// tool returns a Runner for a run function that writes its outputs and returns exit.
func tool(stdout, stderr string, exit int) Runner {
	return Main(func(args []string, out, errw io.Writer) int {
		io.WriteString(out, stdout)
		io.WriteString(errw, stderr)
		return exit
	})
}

func TestRunProblemsGood(t *testing.T) {
	for _, r := range []Result{
		tool("", "fake: done: no findings (exit 0)\n", 0)(nil),
		tool("8 lines\n", "fake: done: 8 lines; 1 note (exit 0)\n", 0)(nil),
		tool("", "a.conf:3:1: input: unknown key x [unknown-key]\nfake: refused: 1 finding; first: unknown-key (exit 1)\n", 1)(nil),
		tool("", "fake: refused: 2 findings; first: bad-key (exit 1)\n", 1)(nil),
		tool("", "fake: usage: unknown flag --x [unknown-flag]\nfake: usage error: 1 finding; first: unknown-flag (exit 2)\n", 2)(nil),
		tool("", "fake: could not tell: size-limit and 2 more; nothing was found wrong (exit 3)\n", 3)(nil),
		tool("", "done: no findings (exit 0)\n", 0)(nil), // a tool with no name
		tool(`{"schema": 1, "status": "refused", "exit": 1, "last_line": "fake: refused: 1 finding; first: bad-key (exit 1)", "findings": [{"kind": "input", "code": "bad-key"}]}`+"\n", "", 1)(nil),
	} {
		if ps := RunProblems(r); len(ps) > 0 {
			t.Errorf("RunProblems of stdout %q, stderr %q, exit %d:\n%s", r.Stdout, r.Stderr, r.Exit, strings.Join(ps, "\n"))
		}
	}
}

// TestRunProblemsMustFail runs a fake tool that breaks each rule of RunProblems and checks that
// the rule's problem is reported.
func TestRunProblemsMustFail(t *testing.T) {
	long := strings.Repeat("x", 201)
	calls := 0
	flaky := Main(func(args []string, stdout, stderr io.Writer) int {
		calls++
		fmt.Fprintln(stderr, "fake: done: no findings (exit 0)")
		return calls % 2
	})
	growing := Main(func(args []string, stdout, stderr io.Writer) int {
		calls++
		fmt.Fprintln(stdout, strings.Repeat("x", calls))
		fmt.Fprintln(stderr, "fake: done: no findings (exit 0)")
		return 0
	})
	for _, c := range []struct {
		name string
		r    Result
		want []string
	}{
		{"exit 0 with an error last line", tool("", "fake: error: the file is broken\n", 0)(nil),
			[]string{"exit 0, but the last line reads as a failure", `"error"`}},
		{"exit 1 whose last line says done", tool("", "fake: done: all checked (exit 1)\n", 1)(nil),
			[]string{"exit 1, but the last line reads as a success", `"done"`}},
		{"exit 1 whose last line says done", tool("", "fake: done: all checked (exit 1)\n", 1)(nil),
			[]string{`the last line says "done", but exit 1 is "refused"`}},
		{"error text on stdout only", tool("error: unknown flag --x\n", "", 1)(nil),
			[]string{"exit 1, but stderr is empty; stdout has", "unknown flag"}},
		{"silent failure", tool("", "", 1)(nil),
			[]string{"exit 1, and nothing was written"}},
		{"a line over 200 bytes on stderr", tool("", long+"\nfake: refused: 1 finding; first: long-line (exit 1)\n", 1)(nil),
			[]string{"stderr line 1 is 201 bytes, over 200"}},
		{"a last line with the wrong exit number", tool("", "fake: refused: 1 finding; first: bad-key (exit 2)\n", 1)(nil),
			[]string{"the last line says (exit 2), but the run exited 1"}},
		{"an exit status out of range", tool("", "fake: refused: 1 finding; first: bad-key (exit 5)\n", 5)(nil),
			[]string{"exit 5; the exit status must be 0, 1, 2 or 3"}},
		{"a last line that is not of the form", tool("", "something went wrong\n", 1)(nil),
			[]string{"the last line is not TOOL: STATUS: SUMMARY (exit N)"}},
		{"a done run with no last line", tool("result\n", "", 0)(nil),
			[]string{"stderr is empty, so the run has no last line"}},
		{"a refused summary of the wrong form", tool("", "fake: refused: bad-key (exit 1)\n", 1)(nil),
			[]string{"summary is not N finding(s); first: CODE"}},
		// The form before the ruling of 2026-12-19 named the first finding's place; a place is
		// input, and "done.conf" reads as a success.
		{"a refused last line that names a place", tool("", "fake: refused: 1 finding; first: bad-key at a.conf:3:1 (exit 1)\n", 1)(nil),
			[]string{"the last line names a place after the code; it must end at the code"}},
		{"a refused last line whose place reads as a success", tool("", "fake: refused: 1 finding; first: bad-key at done.conf:3 (exit 1)\n", 1)(nil),
			[]string{`exit 1, but the last line reads as a success ("done")`}},
		{"a refused JSON last line that names a place", tool(`{"status": "refused", "exit": 1, "last_line": "fake: refused: 1 finding; first: x at a.conf:1 (exit 1)"}`, "", 1)(nil),
			[]string{"the last line names a place after the code"}},
		{"a usage summary of the wrong form", tool("", "fake: usage error: unknown-flag (exit 2)\n", 2)(nil),
			[]string{"summary is not N finding(s); first: CODE"}},
		{"a usage last line that names a place", tool("", "fake: usage error: 1 finding; first: unknown-flag at a.conf (exit 2)\n", 2)(nil),
			[]string{"the last line names a place after the code"}},
		{"a could-not-tell summary of the wrong form", tool("", "fake: could not tell: size-limit (exit 3)\n", 3)(nil),
			[]string{"summary is not CODE; nothing was found wrong"}},
		{"a count that does not read right", tool("", "fake: refused: 2 finding; first: bad-key (exit 1)\n", 1)(nil),
			[]string{"count of findings does not read right"}},
		{"a merged output that does not end with the last line",
			Result{Stdout: "8 lines\n", Stderr: "fake: done: no findings (exit 0)\n", Merged: "fake: done: no findings (exit 0)\n8 lines\n"},
			[]string{`the merged output ends with "8 lines", not with the last line on stderr`}},
		{"runs whose exits differ", flaky(nil),
			[]string{"the two runs differ: the run with stdout and stderr apart exited 1, the merged run 0"}},
		{"runs whose sizes differ", growing(nil),
			[]string{"the two runs differ: the merged run wrote"}},
		{"a run that panics", Main(func([]string, io.Writer, io.Writer) int { panic("boom") })(nil),
			[]string{"the run failed: the run function panicked: boom"}},
		{"a JSON report whose exit disagrees", tool(`{"status": "done", "exit": 0, "last_line": "fake: done: no findings (exit 0)"}`, "", 1)(nil),
			[]string{"the JSON report says exit 0, but the run exited 1"}},
		{"a JSON report whose status disagrees", tool(`{"status": "done", "exit": 1, "last_line": "fake: refused: 1 finding; first: x (exit 1)"}`, "", 1)(nil),
			[]string{`the JSON report's status is "done", but the run exited 1`}},
		{"a JSON report whose last line disagrees", tool(`{"status": "refused", "exit": 1, "last_line": "fake: done: all good (exit 1)"}`, "", 1)(nil),
			[]string{"in the JSON report, exit 1, but the last line reads as a success"}},
		// The JSON form writes nothing on stderr, and its findings give its status.
		{"a JSON run with text on stderr", tool(`{"schema": 1, "status": "done", "exit": 0, "last_line": "x: done: no findings (exit 0)", "findings": []}`, "warning: slow disk\n", 0)(nil),
			[]string{`the run wrote the JSON form, but stderr has "warning: slow disk\n"`}},
		{"a JSON report whose findings disagree with its status", tool(`{"schema": 1, "status": "done", "exit": 0, "last_line": "x: done: no findings (exit 0)", "findings": [{"kind": "input", "code": "bad"}]}`, "", 0)(nil),
			[]string{`the JSON report's status is "done", but its findings give "refused"`}},
		{"a JSON finding of no kind", tool(`{"schema": 1, "status": "refused", "exit": 1, "last_line": "x: refused: 1 finding; first: bad (exit 1)", "findings": [{"kind": "oops", "code": "bad"}]}`, "", 1)(nil),
			[]string{`finding 1 of the JSON report has kind "oops", which is not one of the kinds`}},
		// The text form escapes control characters and bytes that are not UTF-8 (P5).
		{"a raw escape on stderr", tool("", "x.conf:1: input: bad \x1b[2J value [bad]\nx: refused: 1 finding; first: bad (exit 1)\n", 1)(nil),
			[]string{"stderr line 1 holds the raw control character U+001B"}},
		{"invalid UTF-8 on stderr", tool("", "x.conf:1: input: bad \xff value [bad]\nx: refused: 1 finding; first: bad (exit 1)\n", 1)(nil),
			[]string{"stderr line 1 is not valid UTF-8"}},
		{"stdout that is not JSON", tool("{not json\n", "fake: done: no findings (exit 0)\n", 0)(nil),
			[]string{`stdout starts with "{" but is not a JSON report`}},
	} {
		t.Run(c.name, func(t *testing.T) {
			wantProblem(t, RunProblems(c.r), c.want...)
		})
	}
}

func TestRunProblemsResultAfterReport(t *testing.T) {
	fk, _ := newFake(t, reportFirst)
	r := fk.runner()([]string{"check", "good.conf"})
	wantProblem(t, RunProblems(r), `the merged output ends with "8 lines", not with the last line on stderr`)
}

func TestCheckRun(t *testing.T) {
	rec := &recorder{TB: t}
	CheckRun(rec, Result{Args: []string{"check", "a.conf"}, Exit: 1})
	if len(rec.errors) != 1 || !strings.Contains(rec.errors[0], "exit 1, and nothing was written") {
		t.Errorf("errors = %q", rec.errors)
	}
	if got, want := rec.summary(t), `yardtest: run of "check a.conf": exit 1, 1 problem`; got != want {
		t.Errorf("summary = %q, want %q", got, want)
	}
	rec = &recorder{TB: t}
	fk, _ := newFake(t, "")
	CheckRun(rec, fk.runner()([]string{"check", "good.conf"}))
	if len(rec.errors) != 0 {
		t.Errorf("errors = %q", rec.errors)
	}
	if got, want := rec.summary(t), `yardtest: run of "check good.conf": exit 0, 0 problems`; got != want {
		t.Errorf("summary = %q, want %q", got, want)
	}
}

// TestCoreOutputPasses runs reports that yardarm itself writes, for each status in text and JSON
// form, through RunProblems: yardtest must accept what the kit writes. The refused finding is in
// a file named done.conf, whose name must not reach the last line.
func TestCoreOutputPasses(t *testing.T) {
	unknownKey := yardarm.NewCatalog("cfgcheck").Add(goodCode("unknown-key", yardarm.KindInput))
	for _, c := range []struct {
		name string
		exit int
		add  func(r *yardarm.Report)
	}{
		{"done", 0, func(r *yardarm.Report) { r.Summary = "2 sections, 5 keys" }},
		{"done with no summary", 0, func(r *yardarm.Report) {}},
		{"refused", 1, func(r *yardarm.Report) {
			r.Add(unknownKey.At(yardarm.At("done.conf", 3, 1).Span(6), "key", "colour", "suggestion", "color"))
		}},
		{"usage", 2, func(r *yardarm.Report) {
			r.Add(yardarm.UnknownFlag.At(yardarm.Arg(2), "flag", "--jsno", "suggestion", "--json"))
		}},
		{"could not tell", 3, func(r *yardarm.Report) {
			r.Add(yardarm.SizeLimit.At(yardarm.Place{}, "limit", "16 bytes", "flag", "--max-bytes"))
		}},
	} {
		for _, json := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, JSON %v", c.name, json), func(t *testing.T) {
				r := Main(func(args []string, stdout, stderr io.Writer) int {
					return yardarm.Run(yardarm.Tool{Name: "cfgcheck"}, stdout, stderr, func(rep *yardarm.Report) {
						rep.JSON = json
						if c.exit == 0 && !json {
							fmt.Fprintln(stdout, "the result")
						}
						c.add(rep)
					})
				})(nil)
				if r.Exit != c.exit {
					t.Errorf("exit %d, want %d; merged:\n%s", r.Exit, c.exit, r.Merged)
				}
				wantNone(t, RunProblems(r))
				if json {
					if _, err := decode(r.Stdout); err != nil {
						t.Errorf("decode: %v", err)
					}
				}
			})
		}
	}
}

func TestMatchesCut(t *testing.T) {
	full := "a.conf:3: input: unknown key abcdefghijklmnopqrstuvwxyz0123456789; did you mean x? [unknown-key]"
	for _, c := range []struct {
		line string
		want bool
	}{
		{full, true},
		{"a.conf:3: input: unknown key abcdefgh…[cut 20 bytes]…23456789; did you mean x? [unknown-key]", true},
		{"a.conf:3: input: unknown key abc…; did you mean x? [unknown-key]", true},
		{"a.conf:3: input: unknown key abcdefgh…[cut 20 bytes]…23456789; did you mean y? [unknown-key]", false},
		{"a.conf:3: input: unknown key zzz…[cut 20 bytes]…23456789; did you mean x? [unknown-key]", false},
		{"a.conf:3: input: unknown key abcdefghijklmnopqrstuvwxyz0123456789; did you mean x? [other]", false},
	} {
		if got := matchesCut(c.line, full); got != c.want {
			t.Errorf("matchesCut(%q) = %v, want %v", c.line, got, c.want)
		}
	}
	tok := "--include-every-upstream-host-in-the-connection-pool"
	for _, c := range []struct {
		text string
		want bool
	}{
		{"unknown flag --include-every-upstream-hos…[cut 12 bytes]…onnection-pool; did", true},
		{"unknown flag --includ…[cut 37 bytes]…ion-pool", true},
		{"unknown flag --include-every-upstream-hos; did", false},
		{"unknown flag --other-every-upstream-hos…[cut 12 bytes]…onnection-pool", false},
	} {
		if got := containsCutToken(c.text, tok); got != c.want {
			t.Errorf("containsCutToken(%q) = %v, want %v", c.text, got, c.want)
		}
	}
}
