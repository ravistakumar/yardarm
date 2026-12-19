package yardtest

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// fakeGood is the only settings file the fake accepts, comment lines aside.
const fakeGood = `# fake's settings
[server]
host = "localhost"
port = 8080
tags = ["a", "b"]

[log]
level = 'info'
`

// A fake is a tool made for these tests: "fake check [--json] [--max-bytes N] FILE". It accepts
// FILE when it holds fakeGood, comment lines aside, and refuses each line that differs, with the
// literal that gives the line back. It writes its text and its JSON by hand, without yardarm, so
// that yardtest is tested on output it did not make. With no fault it follows every rule; each
// fault breaks one.
type fake struct {
	dir   string // the folder FILE is read from; FILE is printed as given
	fault string
}

// The faults a fake can have.
const (
	acceptsTypos  = "accepts-typos"  // an unknown flag is skipped and named on stdout
	unsure        = "unsure"         // an unknown flag or command gives exit 3
	vague         = "vague"          // an unknown flag or command is not named
	wrongWrite    = "wrong-write"    // the literal to write is wrong
	hiddenWrite   = "hidden-write"   // the text does not show the literal to write
	wrongArg      = "wrong-arg"      // the literal is placed in the next argument
	farPlace      = "far-place"      // a line of the file is placed three lines below
	textOnUsage   = "text-on-usage"  // a usage error is text even with --json
	limitRefuses  = "limit-refuses"  // meeting the size limit is a refusal
	oldLastLine   = "old-last-line"  // a refused last line names the first finding's place
	textDiffers   = "text-differs"   // the text's advice is not the JSON report's
	stdoutNoise   = "stdout-noise"   // a refusal is written on stdout too
	usageForFile  = "usage-for-file" // a line of the file that differs is a usage error
	reportFirst   = "report-first"   // the result is written on stdout after the report
	exitOneOnDone = "exit-one"       // a run that is done exits 1
)

func (fk *fake) runner() Runner { return Main(fk.main) }

// fakeFinding and fakePlace are a finding as yardarm's JSON report holds it.
type fakeFinding struct {
	Kind    string     `json:"kind"`
	Code    string     `json:"code"`
	Place   *fakePlace `json:"place,omitempty"`
	Finding string     `json:"finding"`
	Advice  string     `json:"advice,omitempty"`
	Write   string     `json:"write,omitempty"`
}

type fakePlace struct {
	File   string `json:"file,omitempty"`
	Line   int    `json:"line,omitempty"`
	Column int    `json:"column,omitempty"`
	Length int    `json:"length,omitempty"`
	Arg    int    `json:"arg,omitempty"`
}

// where returns the start of the finding's line: its place, or the tool's name.
func (f fakeFinding) where() string {
	if f.Place == nil || f.Place.File == "" {
		return "fake"
	}
	s := f.Place.File
	if f.Place.Line > 0 {
		s += ":" + strconv.Itoa(f.Place.Line)
		if f.Place.Column > 0 {
			s += ":" + strconv.Itoa(f.Place.Column)
		}
	}
	return s
}

func (f fakeFinding) line() string {
	s := f.where() + ": " + f.Kind + ": " + f.Finding
	if f.Advice != "" {
		s += "; " + f.Advice
	}
	return s + " [" + f.Code + "]"
}

// fakeRun is one run of the fake: its findings and its result.
type fakeRun struct {
	json        bool
	oldLastLine bool
	command     string
	findings    []fakeFinding
	result      []string // the result's lines, on stdout in text form
	summary     string
	data        any
}

func (r *fakeRun) usage(code string, arg int, finding, advice string) {
	f := fakeFinding{Kind: "usage", Code: code, Finding: finding, Advice: advice}
	if arg > 0 {
		f.Place = &fakePlace{Arg: arg}
	}
	r.findings = append(r.findings, f)
}

// exit returns the status the findings give, as yardarm decides it.
func (r *fakeRun) exit() int {
	has := func(kinds ...string) bool {
		return slices.ContainsFunc(r.findings, func(f fakeFinding) bool { return slices.Contains(kinds, f.Kind) })
	}
	switch {
	case has("usage"):
		return 2
	case has("input", "conflict"):
		return 1
	case has("limit", "unavailable", "internal"):
		return 3
	}
	return 0
}

func (r *fakeRun) lastLine(exit int) string {
	var first fakeFinding
	n := 0
	for _, f := range r.findings {
		if exit == 1 && (f.Kind == "input" || f.Kind == "conflict") || exit == 2 && f.Kind == "usage" || exit == 3 {
			if n == 0 {
				first = f
			}
			n++
		}
	}
	count := "1 finding"
	if n != 1 {
		count = strconv.Itoa(n) + " findings"
	}
	switch exit {
	case 1:
		at := ""
		if r.oldLastLine && first.Place != nil && first.Place.File != "" {
			at = " at " + first.where()
		}
		return "fake: refused: " + count + "; first: " + first.Code + at + " (exit 1)"
	case 2:
		return "fake: usage error: " + count + "; first: " + first.Code + " (exit 2)"
	case 3:
		return "fake: could not tell: " + first.Code + "; nothing was found wrong (exit 3)"
	}
	return "fake: done: " + r.summary + " (exit 0)"
}

func (fk *fake) main(args []string, stdout, stderr io.Writer) int {
	r := &fakeRun{json: slices.Contains(args, "--json"), oldLastLine: fk.fault == oldLastLine}
	fk.run(r, args)
	exit := r.exit()
	status := []string{"done", "refused", "usage", "could-not-tell"}[exit]
	if r.json && !(fk.fault == textOnUsage && exit == 2) {
		fs := r.findings
		if fs == nil {
			fs = []fakeFinding{}
		}
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		enc.Encode(struct {
			Schema   int           `json:"schema"`
			Tool     string        `json:"tool"`
			Command  string        `json:"command,omitempty"`
			Status   string        `json:"status"`
			Exit     int           `json:"exit"`
			LastLine string        `json:"last_line"`
			Findings []fakeFinding `json:"findings"`
			Data     any           `json:"data,omitempty"`
		}{1, "fake", r.command, status, exit, r.lastLine(exit), fs, r.data})
	} else {
		for _, l := range r.result {
			if fk.fault != reportFirst {
				fmt.Fprintln(stdout, l)
			}
		}
		if fk.fault == stdoutNoise && exit != 0 {
			fmt.Fprintln(stdout, r.findings[0].line())
		}
		for _, f := range r.findings {
			if fk.fault == textDiffers && f.Advice != "" {
				f.Advice += " or see fake help"
			}
			fmt.Fprintln(stderr, f.line())
		}
		fmt.Fprintln(stderr, r.lastLine(exit))
		if fk.fault == reportFirst {
			for _, l := range r.result {
				fmt.Fprintln(stdout, l)
			}
		}
	}
	if fk.fault == exitOneOnDone && exit == 0 {
		return 1
	}
	return exit
}

func (fk *fake) run(r *fakeRun, args []string) {
	if len(args) == 0 {
		r.usage("missing-operand", 0, "missing operand COMMAND", "write fake check FILE")
		return
	}
	if args[0] != "check" {
		fk.unknown(r, "unknown-command", 1, "command", args[0], []string{"check"})
		return
	}
	r.command = "check"
	maxBytes := 1 << 20
	var files []int
	for i := 1; i < len(args); i++ {
		switch tok := args[i]; {
		case tok == "--json":
		case tok == "--max-bytes":
			if i+1 == len(args) {
				r.usage("missing-value", i+1, "missing value for --max-bytes", "write --max-bytes N")
				return
			}
			n, err := strconv.Atoi(args[i+1])
			if err != nil || n < 1 {
				r.usage("invalid-value", i+1, "invalid value "+args[i+1]+" for --max-bytes", "--max-bytes takes a whole number")
				return
			}
			maxBytes = n
			i++
		case strings.HasPrefix(tok, "-") && tok != "-":
			if fk.fault == acceptsTypos {
				// A lenient parser: an unknown flag is skipped, with the number after it.
				r.result = append(r.result, "ignoring "+tok)
				if i+1 < len(args) {
					if _, err := strconv.Atoi(args[i+1]); err == nil {
						i++
					}
				}
				continue
			}
			fk.unknown(r, "unknown-flag", i+1, "flag", tok, []string{"--json", "--max-bytes"})
			return
		default:
			files = append(files, i)
		}
	}
	switch {
	case len(files) == 0:
		r.usage("missing-operand", 0, "missing operand FILE", "write fake check FILE")
		return
	case len(files) > 1:
		r.usage("extra-operand", files[1]+1, "unexpected operand "+args[files[1]], "write fake check FILE")
		return
	}
	name := args[files[0]]
	content, err := os.ReadFile(filepath.Join(fk.dir, name))
	if err != nil {
		r.usage("no-such-file", files[0]+1, "no such file "+name, "name a file that exists")
		return
	}
	fk.check(r, name, string(content), maxBytes)
}

// unknown refuses an unknown flag or command, tok at argument arg, and suggests the known one
// that two swapped letters make tok, if any.
func (fk *fake) unknown(r *fakeRun, code string, arg int, what, tok string, known []string) {
	f := fakeFinding{Kind: "usage", Code: code, Place: &fakePlace{Arg: arg}, Finding: "unknown " + what + " " + tok}
	switch fk.fault {
	case unsure:
		f.Kind, f.Code = "internal", "unclassified-error"
	case vague:
		f.Finding = "unknown " + what
	}
	suggestion := ""
	for _, k := range known {
		if oneSwap(tok, k) {
			suggestion = k
		}
	}
	if suggestion == "" {
		f.Advice = "the " + what + "s are " + strings.Join(known, ", ")
		r.findings = append(r.findings, f)
		return
	}
	f.Write = suggestion
	if fk.fault == wrongWrite {
		f.Write = suggestion + "x"
	}
	f.Advice = "did you mean " + f.Write + "?"
	if fk.fault == hiddenWrite {
		f.Advice = "see fake help"
	}
	if fk.fault == wrongArg {
		f.Place.Arg++
	}
	r.findings = append(r.findings, f)
}

// oneSwap reports whether swapping two adjacent bytes of a gives b.
func oneSwap(a, b string) bool {
	if len(a) != len(b) || a == b {
		return false
	}
	i := 0
	for a[i] == b[i] {
		i++
	}
	return i+1 < len(a) && a[i] == b[i+1] && a[i+1] == b[i] && a[i+2:] == b[i+2:]
}

// check compares the first maxBytes bytes of content with fakeGood, whole lines only.
func (fk *fake) check(r *fakeRun, name, content string, maxBytes int) {
	cut := len(content) > maxBytes
	if cut {
		content = content[:maxBytes]
	}
	got := strings.SplitAfter(content, "\n")
	if last := got[len(got)-1]; last == "" || cut && !strings.HasSuffix(last, "\n") {
		got = got[:len(got)-1]
	}
	want := strings.SplitAfter(fakeGood, "\n")
	want = want[:len(want)-1]
	for i, g := range got {
		g = strings.TrimSuffix(g, "\n")
		w := ""
		if i < len(want) {
			w = strings.TrimSuffix(want[i], "\n")
		}
		if g == w || strings.HasPrefix(g, "#") && strings.HasPrefix(w, "#") {
			continue
		}
		fk.differs(r, name, i+1, g, w)
	}
	switch {
	case len(r.findings) > 0:
	case cut && fk.fault == limitRefuses:
		r.findings = append(r.findings, fakeFinding{Kind: "input", Code: "unexpected-end", Place: &fakePlace{File: name},
			Finding: "unexpected end of " + name})
	case cut:
		r.findings = append(r.findings, fakeFinding{Kind: "limit", Code: "size-limit",
			Finding: "size limit met before fake could decide", Advice: fmt.Sprintf("raise the limit of %d bytes with --max-bytes", maxBytes)})
	case len(got) < len(want):
		fk.differs(r, name, len(got)+1, "", strings.TrimSuffix(want[len(got)], "\n"))
	default:
		r.summary = fmt.Sprintf("%d lines", len(got)) // the tool's own words: no input
		r.result = append(r.result, fmt.Sprintf("%d lines", len(got)))
		r.data = map[string]int{"lines": len(got)}
	}
}

// differs refuses line number line, which is got where fakeGood has want, and gives the literal
// that makes it want again.
func (fk *fake) differs(r *fakeRun, name string, line int, got, want string) {
	p := 0
	for p < len(got) && p < len(want) && got[p] == want[p] {
		p++
	}
	s := 0
	for s < len(got)-p && s < len(want)-p && got[len(got)-1-s] == want[len(want)-1-s] {
		s++
	}
	gm, wm := got[p:len(got)-s], want[p:len(want)-s]
	f := fakeFinding{Kind: "input", Place: &fakePlace{File: name, Line: line, Column: p + 1, Length: len(gm)}}
	if gm == "" {
		f.Code, f.Finding = "missing-text", "missing text"
	} else {
		f.Code, f.Finding = "unexpected-text", "unexpected text "+gm
	}
	if wm != "" {
		f.Write = wm
		if fk.fault == wrongWrite {
			f.Write = wm + "x"
		}
		f.Advice = "did you mean " + f.Write + "?"
		if gm == "" {
			f.Advice = "expected '" + f.Write + "'"
		}
		if fk.fault == hiddenWrite {
			f.Advice = "see the settings guide"
		}
	}
	switch fk.fault {
	case farPlace:
		f.Place.Line += 3
	case usageForFile:
		f.Kind = "usage"
	}
	r.findings = append(r.findings, f)
}

// newFake returns a fake with the given fault, whose good.conf holds fakeGood, and good.conf's
// path.
func newFake(t testing.TB, fault string) (*fake, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "good.conf")
	if err := os.WriteFile(path, []byte(fakeGood), 0o644); err != nil {
		t.Fatal(err)
	}
	return &fake{dir: dir, fault: fault}, path
}

// recorder is a testing.TB that keeps what a check reports instead of failing the test.
type recorder struct {
	testing.TB
	errors, logs []string
}

func (r *recorder) Helper() {}

func (r *recorder) Errorf(format string, a ...any) {
	r.errors = append(r.errors, fmt.Sprintf(format, a...))
}

func (r *recorder) Logf(format string, a ...any) {
	r.logs = append(r.logs, fmt.Sprintf(format, a...))
}

// summary returns the one summary line the check logged, and fails the test unless there is
// exactly one log line and it is a summary line.
func (r *recorder) summary(t *testing.T) string {
	t.Helper()
	if len(r.logs) != 1 || !strings.HasPrefix(r.logs[0], "yardtest: ") {
		t.Fatalf("the check logged %q; want one line that starts with \"yardtest: \"", r.logs)
	}
	return r.logs[0]
}

// wantProblem fails the test unless one of problems holds every part of want.
func wantProblem(t *testing.T, problems []string, want ...string) {
	t.Helper()
	for _, p := range problems {
		ok := true
		for _, w := range want {
			ok = ok && strings.Contains(p, w)
		}
		if ok {
			return
		}
	}
	t.Errorf("no problem holds all of %q; the problems:\n%s", want, strings.Join(problems, "\n"))
}

// wantNone fails the test when there is a problem.
func wantNone(t *testing.T, problems []string) {
	t.Helper()
	if len(problems) > 0 {
		t.Errorf("%d problems; want none:\n%s", len(problems), strings.Join(problems, "\n"))
	}
}
