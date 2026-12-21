package yardtest

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/ravistakumar/yardarm"
)

// A tally is what a slip check found.
type tally struct {
	noun     string // "argument slip" or "file slip"
	subject  string // the call or the file
	all, ran int    // slips there are, and slips run
	sampled  bool
	seed     int64
	refused  int
	harmless int
	fixes    int
	problems []string
}

func (t *tally) add(format string, a ...any) {
	t.problems = append(t.problems, fmt.Sprintf(format, a...))
}

// summary returns the summary line of the check:
//
//	yardtest: S argument slips of "ARGS": R refused, H harmless, F fixes applied, P problems
//	yardtest: S of A file slips of "PATH", seed N: R refused, H harmless, F fixes applied, P problems
func (t *tally) summary() string {
	what := fmt.Sprintf("%s of %q", plural(t.ran, t.noun), t.subject)
	if t.sampled {
		what = fmt.Sprintf("%d of %s of %q, seed %d", t.ran, plural(t.all, t.noun), t.subject, t.seed)
	}
	return fmt.Sprintf("yardtest: %s: %d refused, %d harmless, %s applied, %s",
		what, t.refused, t.harmless, plural(t.fixes, "fix"), plural(len(t.problems), "problem"))
}

// optionProblems returns what is wrong with o for a check of args.
func optionProblems(args []string, o Options) []string {
	var ps []string
	if o.JSON == "" {
		ps = append(ps, "Options.JSON is empty: the check needs the tool's JSON flag, such as --json, to read the advice")
	}
	switch _, ok := o.subcommandAt(args); {
	case strings.HasPrefix(o.Subcommand, "-"):
		ps = append(ps, fmt.Sprintf("Options.Subcommand is the option %q; name the subcommand, or give \"\" for a tool without one", o.Subcommand))
	case !ok:
		ps = append(ps, fmt.Sprintf("Options.Subcommand is %q, but the arguments %q do not hold it; give \"\" for a tool without subcommands", o.Subcommand, strings.Join(args, " ")))
	}
	return ps
}

// jsonAt returns where the JSON flag goes in a call that starts from args: right after the
// subcommand, or first. The checks find it once, in the call they start from, and keep it for
// every run, since a slip may misspell or move the subcommand.
func jsonAt(args []string, o Options) int {
	i, _ := o.subcommandAt(args)
	return i + 1
}

// withJSON returns args with o.JSON put at index at (at most at the end), and the index it went
// to.
func withJSON(args []string, o Options, at int) ([]string, int) {
	at = min(at, len(args))
	return slices.Insert(slices.Clone(args), at, o.JSON), at
}

// argIndex maps a place in the JSON run, an index in os.Args, to an index in the arguments
// without the JSON flag, which went to index at. n is the number of arguments without it.
func argIndex(arg, at, n int) (int, error) {
	j := arg - 1
	switch {
	case j < 0 || j > n:
		return 0, fmt.Errorf("argument %d of the JSON run, which has %d", arg, n+1)
	case j == at:
		return 0, fmt.Errorf("argument %d of the JSON run, the JSON flag itself", arg)
	case j > at:
		return j - 1, nil
	}
	return j, nil
}

// decode reads the JSON report a run wrote on stdout.
func decode(stdout string) (*yardarm.Report, error) {
	if !strings.HasPrefix(stdout, "{") {
		return nil, fmt.Errorf("stdout is not a JSON report: %q", short(stdout))
	}
	rep := new(yardarm.Report)
	if err := rep.UnmarshalJSON([]byte(stdout)); err != nil {
		return nil, fmt.Errorf("stdout is not a JSON report: %v", err)
	}
	return rep, nil
}

// controlRun runs the call without a slip, which must exit 0 and pass RunProblems before slips
// can be judged against it.
func controlRun(add func(string, ...any), run Runner, args []string) (Result, bool) {
	c := run(args)
	ps := RunProblems(c)
	for _, p := range ps {
		add("control: %s", p)
	}
	if c.Err == nil && c.Exit != 0 {
		add("control: exit %d; the call without a slip must exit 0 before slips can be judged: %q", c.Exit, short(LastLine(c.Merged)))
	}
	return c, len(ps) == 0 && c.Err == nil && c.Exit == 0
}

// jsonControl runs the call without a slip with the JSON flag, which must give a JSON report of
// exit 0. It reports whether the slips' JSON runs can be read.
func jsonControl(add func(string, ...any), run Runner, args []string, o Options, at int) bool {
	if o.JSON == "" {
		return false
	}
	jargs, _ := withJSON(args, o, at)
	c := run(jargs)
	ok := true
	for _, p := range RunProblems(c) {
		add("JSON control: %s", p)
		ok = false
	}
	if c.Err == nil && c.Exit != 0 {
		add("JSON control: exit %d; %q must exit 0", c.Exit, strings.Join(jargs, " "))
		ok = false
	}
	if _, err := decode(c.Stdout); err != nil {
		add("JSON control: %q: %v", strings.Join(jargs, " "), err)
		ok = false
	}
	return ok
}

// firstFinding runs the JSON run of a refused run r, with the JSON flag at index at, and returns
// the first finding of its report, the tool's name the report gives and the index the JSON flag
// went to. ok is false when there is none; the problems are added.
func firstFinding(add func(string, ...any), run Runner, args []string, o Options, at int, r Result) (f yardarm.Finding, tool string, _ int, ok bool) {
	jargs, at := withJSON(args, o, at)
	rj := run(jargs)
	for _, p := range RunProblems(rj) {
		add("JSON run: %s", p)
	}
	if rj.Err != nil {
		return f, "", at, false
	}
	if rj.Exit != r.Exit {
		add("the JSON run exited %d, the run without the JSON flag %d", rj.Exit, r.Exit)
	}
	rep, err := decode(rj.Stdout)
	if err != nil {
		add("JSON run: %v", err)
		return f, "", at, false
	}
	fs := rep.Findings()
	if len(fs) == 0 {
		add("JSON run: the report of a refused run has no findings")
		return f, "", at, false
	}
	return fs[0], rep.Tool.Name, at, true
}

// showsWrite adds a problem unless the text run r shows the literal f writes. The first
// HeadBytes bytes must hold f's line as the JSON report gives it: its place (or the tool's name),
// kind, finding, advice and code, where the kit may have cut a value in the middle ("…[cut N
// bytes]…") or the end of the finding clause ("…"); so text and JSON agree. The line must hold the
// literal whole, which the kit never cuts, and f's advice must hold it too (so it is shown on
// purpose, not by a bracket or quote that happens to be there). A run in JSON form has no text to
// judge.
func showsWrite(add func(string, ...any), r Result, f yardarm.Finding, tool string) {
	if isJSON(r) {
		return
	}
	where := f.Place.String()
	if where == "" {
		where = tool
	}
	full := where + ": " + string(f.Kind) + ": " + f.Finding
	if f.Advice != "" {
		full += "; " + f.Advice
	}
	full += " [" + f.Code + "]"
	rendered, _ := f.Line(tool)
	found := false
	for _, line := range strings.Split(Head(r.Merged), "\n") {
		if line == rendered || matchesCut(line, full) && strings.Contains(line, f.Write) {
			found = true
			break
		}
	}
	if !found {
		add("the first %d bytes of text do not hold the first finding's line as the JSON report gives it: %q", yardarm.HeadBytes, short(rendered))
	}
	if !strings.Contains(f.Advice, f.Write) {
		add("the advice writes %q, but its text %q does not show it", f.Write, f.Advice)
	}
}

// same reports whether run r gave the control's result: its exit status and its stdout.
func same(r, control Result) bool {
	return r.Err == nil && r.Exit == control.Exit && r.Stdout == control.Stdout
}

// refusedStdout reports a refused run in text form whose stdout is neither empty nor the
// control's: what a refusal says belongs on stderr, and stdout is the tool's result.
func refusedStdout(add func(string, ...any), r, control Result) {
	if !isJSON(r) && r.Stdout != "" && r.Stdout != control.Stdout {
		add("refused, but stdout has %q; a refused run writes nothing on stdout, or what the control wrote", short(r.Stdout))
	}
}

// outcome describes how r differs from the control.
func outcome(r, control Result) string {
	switch {
	case r.Err != nil:
		return r.Err.Error()
	case r.Exit != control.Exit:
		return fmt.Sprintf("exit %d, not %d: %q", r.Exit, control.Exit, short(LastLine(r.Merged)))
	}
	return "stdout differs: " + firstDiff(control.Stdout, r.Stdout)
}

// prefixed returns add with prefix before every problem.
func prefixed(add func(string, ...any), prefix string) func(string, ...any) {
	return func(format string, a ...any) { add("%s%s", prefix, fmt.Sprintf(format, a...)) }
}

// ArgSlipProblems plants each slip of ArgSlips(args, o) in turn, runs it and returns one line
// per problem, or nil. The call without a slip, the control, must exit 0 and pass RunProblems.
// Then each slip's run must pass RunProblems and be:
//
//   - refused, with exit 1 or 2, with nothing on stdout (or the control's stdout), and name the
//     slipped token (or the option that lost its value, or either swapped token) in the first
//     yardarm.HeadBytes bytes; or
//   - harmless: the control's exit status and stdout.
//
// For a refused slip the check reruns the call with o.JSON added. When the report's first
// finding has a literal to write in an argument the slip changed, the first HeadBytes bytes of
// the run without the JSON flag must hold that finding's line as yardarm renders it, its advice
// must show the literal, and the call with that argument replaced by it
// must give the control's exit status and stdout. Every problem line starts with the slip, as
// Slip.String writes it.
func ArgSlipProblems(run Runner, args []string, o Options) []string {
	return argSlipCheck(run, args, o).problems
}

// CheckArgSlips reports each of ArgSlipProblems as a test error, then logs one summary line:
//
//	yardtest: 15 argument slips of "check --max-bytes 4096 testdata/good.conf": 15 refused, 0 harmless, 10 fixes applied, 0 problems
//
// When Options.Max chose among the slips, the line starts "yardtest: 8 of 15 argument slips of
// "ARGS", seed 7:".
func CheckArgSlips(t testing.TB, run Runner, args []string, o Options) {
	t.Helper()
	tl := argSlipCheck(run, args, o)
	report(t, tl.problems, tl.summary())
}

func argSlipCheck(run Runner, args []string, o Options) *tally {
	tl := &tally{noun: "argument slip", subject: strings.Join(args, " "), seed: o.Seed}
	tl.problems = optionProblems(args, o)
	all := ArgSlips(args, o)
	tl.all = len(all)
	if len(all) == 0 {
		tl.add("%q has no argument slips, so nothing was checked; give a call with an option, an operand or two arguments", tl.subject)
		return tl
	}
	if _, ok := o.subcommandAt(args); !ok {
		return tl
	}
	control, ok := controlRun(tl.add, run, args)
	if !ok {
		return tl
	}
	at := jsonAt(args, o)
	jsonOK := jsonControl(tl.add, run, args, o, at)
	slips, sampled := choose(all, o)
	tl.sampled = sampled
	for _, s := range slips {
		tl.ran++
		checkArgSlip(tl, run, control, s, o, at, jsonOK)
	}
	return tl
}

func checkArgSlip(tl *tally, run Runner, control Result, s Slip, o Options, at int, jsonOK bool) {
	add := prefixed(tl.add, s.String()+": ")
	r := run(s.Args)
	for _, p := range RunProblems(r) {
		add("%s", p)
	}
	if r.Err != nil {
		return
	}
	switch r.Exit {
	case 0:
		if same(r, control) {
			tl.harmless++
		} else {
			add("accepted (exit 0), but stdout differs from the control's: %s", firstDiff(control.Stdout, r.Stdout))
		}
		return
	case 1, 2:
		tl.refused++
	case 3:
		add("exit 3 (could not tell); a slip must be refused, with exit 1 or 2, or be harmless")
		return
	default:
		return // RunProblems reported the exit status
	}
	refusedStdout(add, r, control)
	if names := argNames(s); len(names) > 0 && !named(r, names) {
		add("refused, but the first %d bytes do not name %q", yardarm.HeadBytes, names[0])
	}
	if !jsonOK {
		return
	}
	f, tool, at, ok := firstFinding(add, run, s.Args, o, at, r)
	if !ok || f.Write == "" || f.Place.Arg == 0 {
		return
	}
	i, err := argIndex(f.Place.Arg, at, len(s.Args))
	if err != nil {
		add("the advice writes %q in %v", f.Write, err)
		return
	}
	if !slices.Contains(slippedArgs(s), i) {
		add("the advice writes %q in args[%d] (%q), which the slip did not change", f.Write, i, s.Args[i])
		return
	}
	showsWrite(add, r, f, tool)
	fixed := replaced(s.Args, i, f.Write)
	tl.fixes++
	if rf := run(fixed); !same(rf, control) {
		add("writing %q in args[%d] does not give the control's result: %s", f.Write, i, outcome(rf, control))
	}
}

// argNames returns the tokens a refusal of slip s may name, in the order the problem names
// them: the slipped token, the option that lost its value, or either swapped token, each also
// without its leading dashes and its "=value". A dropped operand has nothing to name.
func argNames(s Slip) []string {
	var toks []string
	switch s.Kind {
	case "flag-typo", "subcommand-typo":
		toks = []string{s.Slipped}
	case "missing-value":
		toks = []string{s.Args[s.Index-1]}
	case "swap":
		toks = []string{s.Args[s.Index], s.Args[s.Index+1]}
	}
	var names []string
	for _, tok := range toks {
		name := tok
		if strings.HasPrefix(tok, "-") {
			if k := strings.IndexByte(tok, '='); k >= 0 {
				name = tok[:k]
			}
		}
		for _, n := range []string{tok, name, strings.TrimLeft(tok, "-"), strings.TrimLeft(name, "-")} {
			if n != "" && !slices.Contains(names, n) {
				names = append(names, n)
			}
		}
	}
	return names
}

// slippedArgs returns the indexes, in the slipped arguments, of the arguments slip s changed: a
// literal to write belongs in one of them.
func slippedArgs(s Slip) []int {
	switch s.Kind {
	case "flag-typo", "subcommand-typo":
		return []int{s.Index}
	case "swap":
		return []int{s.Index, s.Index + 1}
	case "missing-value":
		if s.Index < len(s.Args) {
			return []int{s.Index - 1, s.Index}
		}
		return []int{s.Index - 1}
	}
	return nil
}

// named reports whether the start of what r shows names one of names: the first HeadBytes
// bytes of the merged output, or in JSON form the first finding's text. A long name counts as
// named when the kit cut it in the middle and its start and end show around the cut mark.
func named(r Result, names []string) bool {
	text := Head(r.Merged)
	if isJSON(r) {
		rep, err := decode(r.Stdout)
		if err != nil || len(rep.Findings()) == 0 {
			return false
		}
		f := rep.Findings()[0]
		text = f.Finding + "; " + f.Advice
	}
	for _, n := range names {
		if containsToken(text, n) || containsCutToken(text, n) {
			return true
		}
	}
	return false
}

// containsToken reports whether text holds tok, not as part of a longer word: where tok starts
// or ends with a letter, digit or underscore, the byte beside it in text is none of them.
func containsToken(text, tok string) bool {
	for from := 0; ; {
		i := strings.Index(text[from:], tok)
		if i < 0 {
			return false
		}
		i += from
		end := i + len(tok)
		left := i == 0 || !isWord(tok[0]) || !isWord(text[i-1])
		right := end == len(text) || !isWord(tok[len(tok)-1]) || !isWord(text[end])
		if left && right {
			return true
		}
		from = i + 1
	}
}

func isWord(b byte) bool {
	return b == '_' || b >= '0' && b <= '9' || isLetter(b) || b >= 0x80
}

// FileSlipProblems plants each slip of FileSlips in the file at path in turn, runs the call
// args, which reads it, and returns one line per problem, or nil. The file is rewritten in place
// and put back as it was before FileSlipProblems returns, also after a failure; give it a copy
// in t.TempDir when a test killed halfway must not leave a slip behind. The call without a slip,
// the control, must exit 0 and pass RunProblems. Then each slip's run must pass RunProblems and
// be:
//
//   - refused with exit 1 (a slip in a file is not a usage error), with nothing on stdout (or
//     the control's stdout), and with the place PATH:LINE in the first yardarm.HeadBytes bytes,
//     where PATH is path as given or its base name and LINE is at most o.Lines (default 1) from
//     the slip's line; or
//   - harmless: the control's exit status and stdout.
//
// For a refused slip the check reruns the call with o.JSON added. When the report's first
// finding has a literal to write at a place in the file, the first HeadBytes bytes of the run
// without the JSON flag must hold that finding's line as yardarm renders it, its advice must
// show the literal, and the file with the literal written there (on the
// place's line, the place's Length bytes from its Column replaced) must give the control's exit
// status and stdout. Every problem line starts with the slip, as Slip.String writes it.
func FileSlipProblems(run Runner, args []string, path string, o Options) []string {
	return fileSlipCheck(run, args, path, o).problems
}

// CheckFileSlips reports each of FileSlipProblems as a test error, then logs one summary line:
//
//	yardtest: 33 file slips of "testdata/good.conf": 29 refused, 4 harmless, 17 fixes applied, 0 problems
//
// The line names the file as path gives it, or by its base name when path is absolute, such as
// a copy in t.TempDir. When Options.Max chose among the slips, the line starts "yardtest: 20 of
// 33 file slips of "PATH", seed 7:".
//
// The check writes over the file at path, so give it a copy. Keep the copy's name short, since
// the tool prints it in every finding: change to the temporary folder with t.Chdir and name the
// file by its relative path. A long absolute path can take a line past 200 bytes.
func CheckFileSlips(t testing.TB, run Runner, args []string, path string, o Options) {
	t.Helper()
	tl := fileSlipCheck(run, args, path, o)
	report(t, tl.problems, tl.summary())
}

func fileSlipCheck(run Runner, args []string, path string, o Options) (tl *tally) {
	subject := path
	if filepath.IsAbs(path) {
		subject = filepath.Base(path) // a temporary or home folder says nothing, and changes
	}
	tl = &tally{noun: "file slip", subject: subject, seed: o.Seed}
	tl.problems = optionProblems(args, o)
	orig, err := os.ReadFile(path)
	if err != nil {
		tl.add("the file to slip: %v", err)
		return tl
	}
	all := FileSlips(orig)
	tl.all = len(all)
	if len(all) == 0 {
		tl.add("%s has no file slips, so nothing was checked: it has no brackets, separators, quotes or tokens to swap", path)
		return tl
	}
	changed := false
	defer func() {
		if changed {
			if err := os.WriteFile(path, orig, 0o644); err != nil {
				tl.add("the file could not be put back: %v", err)
			}
		}
	}()
	if _, ok := o.subcommandAt(args); !ok {
		return tl
	}
	control, ok := controlRun(tl.add, run, args)
	if !ok {
		return tl
	}
	at := jsonAt(args, o)
	jsonOK := jsonControl(tl.add, run, args, o, at)
	lines := o.Lines
	if lines <= 0 {
		lines = 1
	}
	slips, sampled := choose(all, o)
	tl.sampled = sampled
	for _, s := range slips {
		tl.ran++
		changed = true
		checkFileSlip(tl, run, control, args, path, s, o, at, lines, jsonOK)
	}
	return tl
}

func checkFileSlip(tl *tally, run Runner, control Result, args []string, path string, s Slip, o Options, at, lines int, jsonOK bool) {
	add := prefixed(tl.add, s.String()+": ")
	if err := os.WriteFile(path, s.Content, 0o644); err != nil {
		add("the slip could not be written: %v", err)
		return
	}
	r := run(args)
	for _, p := range RunProblems(r) {
		add("%s", p)
	}
	if r.Err != nil {
		return
	}
	switch r.Exit {
	case 0:
		if same(r, control) {
			tl.harmless++
		} else {
			add("accepted (exit 0), but stdout differs from the control's: %s", firstDiff(control.Stdout, r.Stdout))
		}
		return
	case 1:
		tl.refused++
	case 2:
		add("exit 2 (usage error); a slip in a file is refused with exit 1")
		return
	case 3:
		add("exit 3 (could not tell); a slip must be refused, with exit 1, or be harmless")
		return
	default:
		return // RunProblems reported the exit status
	}
	refusedStdout(add, r, control)
	if seen, ok := placed(r, path, s.Line, lines); !ok {
		add("refused, but the first %d bytes place it %s, not within %s of %s:%d",
			yardarm.HeadBytes, seen, plural(lines, "line"), filepath.Base(path), s.Line)
	}
	if !jsonOK {
		return
	}
	f, tool, _, ok := firstFinding(add, run, args, o, at, r)
	if !ok || f.Write == "" || f.Place.File == "" {
		return
	}
	if !sameFile(f.Place.File, path) {
		add("the advice writes %q in %s, not in %s", f.Write, f.Place.File, path)
		return
	}
	showsWrite(add, r, f, tool)
	fixed, err := applyWrite(s.Content, f.Place, f.Write)
	if err != nil {
		add("the advice writes %q at %s, but %v", f.Write, f.Place, err)
		return
	}
	if err := os.WriteFile(path, fixed, 0o644); err != nil {
		add("the fixed file could not be written: %v", err)
		return
	}
	tl.fixes++
	if rf := run(args); !same(rf, control) {
		add("writing %q at %s does not give the control's result: %s", f.Write, f.Place, outcome(rf, control))
	}
}

// fileNames returns the names a place in path may use: path as given, cleaned, and its base
// name.
func fileNames(path string) []string {
	var names []string
	for _, n := range []string{path, filepath.Clean(path), filepath.Base(path)} {
		if n != "" && n != "." && !slices.Contains(names, n) {
			names = append(names, n)
		}
	}
	return names
}

// sameFile reports whether a finding's file names path.
func sameFile(file, path string) bool {
	if file == "" {
		return false
	}
	f, p := filepath.Clean(file), filepath.Clean(path)
	return f == p || f == filepath.Base(p) || strings.HasSuffix(p, string(filepath.Separator)+f)
}

// placed reports whether what r shows first places it in path within tol lines of line: in the
// first HeadBytes bytes of the merged output, as PATH:LINE, or in JSON form at the first
// finding's place. When it does not, seen says where it does place it.
func placed(r Result, path string, line, tol int) (seen string, ok bool) {
	if isJSON(r) {
		rep, err := decode(r.Stdout)
		if err != nil || len(rep.Findings()) == 0 {
			return "nowhere", false
		}
		p := rep.Findings()[0].Place
		if sameFile(p.File, path) && abs(p.Line-line) <= tol {
			return "", true
		}
		if p.File == "" {
			return "nowhere", false
		}
		return "at " + p.String(), false
	}
	head := Head(r.Merged)
	var found []string
	for _, name := range fileNames(path) {
		for _, n := range linesAfter(head, name) {
			if abs(n-line) <= tol {
				return "", true
			}
			if at := name + ":" + strconv.Itoa(n); !slices.Contains(found, at) {
				found = append(found, at)
			}
		}
	}
	if len(found) == 0 {
		return "nowhere", false
	}
	return "at " + strings.Join(found, ", "), false
}

// linesAfter returns the line numbers that follow name and a colon in text, where name is not the
// end of a longer name.
func linesAfter(text, name string) []int {
	var ns []int
	prefix := name + ":"
	for from := 0; ; {
		i := strings.Index(text[from:], prefix)
		if i < 0 {
			return ns
		}
		i += from
		from = i + 1
		if i > 0 && (isWord(text[i-1]) || text[i-1] == '.' || text[i-1] == '-') {
			continue
		}
		j := i + len(prefix)
		k := j
		for k < len(text) && text[k] >= '0' && text[k] <= '9' {
			k++
		}
		if n, err := strconv.Atoi(text[j:k]); err == nil {
			ns = append(ns, n)
		}
	}
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// applyWrite writes w at place p of content, as docs/format.md says: on line p.Line, the
// p.Length bytes from byte column p.Column are replaced by w (w is inserted when p.Length is
// 0). A place outside the file is an error.
func applyWrite(content []byte, p yardarm.Place, w string) ([]byte, error) {
	if p.Line < 1 || p.Column < 1 || p.Length < 0 {
		return nil, errors.New("the place has no line and column")
	}
	start := 0
	for l := 1; l < p.Line; l++ {
		i := bytes.IndexByte(content[start:], '\n')
		if i < 0 {
			return nil, fmt.Errorf("the file has %s", plural(bytes.Count(content, []byte("\n"))+1, "line"))
		}
		start += i + 1
	}
	end := len(content)
	if i := bytes.IndexByte(content[start:], '\n'); i >= 0 {
		end = start + i
	}
	off := start + p.Column - 1
	switch {
	case off > end:
		return nil, fmt.Errorf("line %d has %s", p.Line, plural(end-start, "byte"))
	case off+p.Length > end:
		return nil, fmt.Errorf("line %d has %s, fewer than %d from column %d", p.Line, plural(end-start, "byte"), p.Length, p.Column)
	}
	out := make([]byte, 0, len(content)-p.Length+len(w))
	out = append(out, content[:off]...)
	out = append(out, w...)
	return append(out, content[off+p.Length:]...), nil
}

// AdviceProblems follows a tool's advice from a call that the tool refuses, and returns one line
// per problem, or nil. It runs args; while the run is refused (exit 1 or 2) it reruns the call
// with o.JSON added, writes the literal of the report's first finding at its place (an argument
// of the call, or a place in the file at path, which may be ""), and runs again. The first run
// must be refused, the advice must end at exit 0 within 20 writes, every run must pass
// RunProblems, and after each write the next report must not hold the same code at the same
// place. The file is put back as it was before AdviceProblems returns.
func AdviceProblems(run Runner, args []string, path string, o Options) []string {
	return adviceCheck(run, args, path, o).problems
}

// CheckAdvice reports each of AdviceProblems as a test error, then logs one summary line:
//
//	yardtest: advice for "check testdata/several.conf": 5 fixes applied, ends at exit 0, 0 problems
func CheckAdvice(t testing.TB, run Runner, args []string, path string, o Options) {
	t.Helper()
	a := adviceCheck(run, args, path, o)
	report(t, a.problems, fmt.Sprintf("yardtest: advice for %q: %s applied, ends at exit %d, %s",
		strings.Join(args, " "), plural(a.fixes, "fix"), a.exit, plural(len(a.problems), "problem")))
}

// maxWrites is the most literals the advice check writes before it gives up.
const maxWrites = 20

type adviceTally struct {
	fixes    int
	exit     int
	problems []string
}

func (a *adviceTally) add(format string, args ...any) {
	a.problems = append(a.problems, fmt.Sprintf(format, args...))
}

// spot is where a literal was written: an argument, or a place in the file.
type spot struct {
	code string
	arg  int // index in the arguments, or -1
	at   yardarm.Place
}

func adviceCheck(run Runner, args []string, path string, o Options) (a *adviceTally) {
	a = &adviceTally{exit: -1}
	a.problems = optionProblems(args, o)
	if _, ok := o.subcommandAt(args); o.JSON == "" || !ok {
		return a
	}
	at := jsonAt(args, o)
	var content []byte
	if path != "" {
		b, err := os.ReadFile(path)
		if err != nil {
			a.add("the file to fix: %v", err)
			return a
		}
		content = b
		orig := b
		defer func() {
			if !bytes.Equal(content, orig) {
				if err := os.WriteFile(path, orig, 0o644); err != nil {
					a.add("the file could not be put back: %v", err)
				}
			}
		}()
	}
	cur := slices.Clone(args)
	var last *spot
	for round := 1; ; round++ {
		add := prefixed(a.add, fmt.Sprintf("round %d: ", round))
		r := run(cur)
		for _, p := range RunProblems(r) {
			add("%s", p)
		}
		a.exit = r.Exit
		if r.Err != nil {
			return a
		}
		if r.Exit == 0 {
			if round == 1 {
				add("the call exits 0, so there is no advice to follow; plant a mistake in the call or the file")
			}
			return a
		}
		if r.Exit != 1 && r.Exit != 2 {
			add("exit %d; advice is followed only from a refusal (1 or 2), and must end at exit 0", r.Exit)
			return a
		}
		jargs, at := withJSON(cur, o, at)
		rj := run(jargs)
		for _, p := range RunProblems(rj) {
			add("JSON run: %s", p)
		}
		rep, err := decode(rj.Stdout)
		if err != nil {
			add("JSON run: %v", err)
			return a
		}
		fs := rep.Findings()
		if last != nil && stillThere(fs, *last, at, len(cur), path) {
			add("%s is still reported where the last literal was written", last.code)
			return a
		}
		if len(fs) == 0 {
			add("exit %d, but the JSON report has no findings", r.Exit)
			return a
		}
		f := fs[0]
		if f.Write == "" {
			add("exit %d, and the first finding, %s, has no literal to write; the advice ends short of exit 0", r.Exit, f.Code)
			return a
		}
		if a.fixes == maxWrites {
			add("still exit %d after %d literals were written", r.Exit, maxWrites)
			return a
		}
		showsWrite(add, r, f, rep.Tool.Name)
		switch {
		case f.Place.Arg > 0:
			i, err := argIndex(f.Place.Arg, at, len(cur))
			if err != nil {
				add("the advice writes %q in %v", f.Write, err)
				return a
			}
			cur[i] = f.Write
			last = &spot{code: f.Code, arg: i}
		case f.Place.File != "":
			if path == "" || !sameFile(f.Place.File, path) {
				add("the advice writes %q in %s, but the check was given the file %q", f.Write, f.Place.File, path)
				return a
			}
			fixed, err := applyWrite(content, f.Place, f.Write)
			if err != nil {
				add("the advice writes %q at %s, but %v", f.Write, f.Place, err)
				return a
			}
			if err := os.WriteFile(path, fixed, 0o644); err != nil {
				add("the fixed file could not be written: %v", err)
				return a
			}
			content = fixed
			last = &spot{code: f.Code, arg: -1, at: f.Place}
		default:
			add("the advice writes %q, but its finding, %s, has no place", f.Write, f.Code)
			return a
		}
		a.fixes++
	}
}

// stillThere reports whether the findings hold the code of the last write at its place.
func stillThere(fs []yardarm.Finding, last spot, at, n int, path string) bool {
	for _, f := range fs {
		if f.Code != last.code {
			continue
		}
		if last.arg >= 0 {
			if i, err := argIndex(f.Place.Arg, at, n); f.Place.Arg > 0 && err == nil && i == last.arg {
				return true
			}
			continue
		}
		if sameFile(f.Place.File, path) && f.Place.Line == last.at.Line && f.Place.Column == last.at.Column {
			return true
		}
	}
	return false
}
