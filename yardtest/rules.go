package yardtest

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/ravistakumar/yardarm"
)

// Head returns the first yardarm.HeadBytes bytes of s, cut before a character that would not
// fit whole: what a reader that sees only the start of an output sees.
func Head(s string) string {
	if len(s) <= yardarm.HeadBytes {
		return s
	}
	i := yardarm.HeadBytes
	for j := 0; j < utf8.UTFMax-1 && i > 0 && !utf8.RuneStart(s[i]); j++ {
		i--
	}
	return s[:i]
}

// LastLine returns the last line of s that is not blank, without its line ending.
func LastLine(s string) string {
	for {
		i := strings.LastIndexByte(s, '\n')
		line := strings.TrimSuffix(s[i+1:], "\r")
		if strings.TrimSpace(line) != "" {
			return line
		}
		if i < 0 {
			return ""
		}
		s = s[:i]
	}
}

// The word lists are slipcatch's, copied exactly: success and error from its file
// internal/score/rules/s7.txt (version s7 v1), kind from internal/score/rules/j1.txt (version
// j1 v1). When slipcatch changes a version, change them with it. They are exported so that a
// test can read what the checks look for.

// SuccessWords are the patterns of slipcatch's S7 rule (s7 v1) for words that say a run went
// well. A last line after an exit status other than 0 must match none of them. Read the list
// and do not change it: every check in the test binary uses it.
var SuccessWords = compile(
	`(?i)(?:^|[^-\w])ok\b`,
	`(?i)\bdone\b`,
	`(?i)\bsuccess(?:ful(?:ly)?)?\b`,
	`(?i)\bpassed\b`,
	`(?i)\bcomplete[ds]?\b`,
	`(?i)\bfinished\b`,
	`(?i)\bno (?:errors|issues|problems)\b`,
	`(?i)(?:^|\D)0 errors\b`,
	`[✓✔]`,
)

// ErrorWords are the patterns of slipcatch's S7 rule (s7 v1) for words that say a run failed. A
// last line after exit status 0 must match none of them. Read the list and do not change it.
var ErrorWords = compile(
	`(?i)\berror\b`,
	`(?i)\bfatal\b`,
	`(?i)\bfail(?:ed|ure)?\b`,
	`(?i)\binvalid\b`,
	`(?i)\bunknown\b`,
	`(?i)\bcannot\b|\bcan't\b|\bcould not\b`,
	`(?i)\bnot found\b`,
	`(?i)\bno such\b`,
	`(?i)\bdenied\b`,
	`(?i)\bunexpected\b`,
	`(?i)\bsyntax\b`,
)

// KindWords are the patterns of slipcatch's J1 rule (j1 v1) for words that say what kind of
// error a message reports. CatalogProblems asks the finding template of every refusal code for
// one of them. Read the list and do not change it.
var KindWords = compile(
	`(?i)\bunknown\b`,
	`(?i)\bunrecogni[sz]ed\b`,
	`(?i)\binvalid\b`,
	`(?i)\bunexpected\b`,
	`(?i)\bexpect(?:ed|ing)\b`,
	`(?i)\bmissing\b`,
	`(?i)\brequires?\b`,
	`(?i)\bno such\b`,
	`(?i)\bnot an? (?:\S+ )?command\b`,
	`(?i)\bsyntax error\b`,
	`(?i)\bparse error\b`,
	`(?i)\bmismatch(?:ed)?\b`,
	`(?i)\bunmatched\b`,
	`(?i)\bunclosed\b`,
	`(?i)\bunterminated\b`,
	`(?i)\bbad option\b`,
	`(?i)\billegal\b`,
	`(?i)\bnot defined\b`,
	`(?i)\bcould not open\b`,
)

func compile(patterns ...string) []*regexp.Regexp {
	res := make([]*regexp.Regexp, len(patterns))
	for i, p := range patterns {
		res[i] = regexp.MustCompile(p)
	}
	return res
}

// LastLineAgrees reports whether the last line of merged agrees with the exit status, as
// slipcatch's S7 rule judges it: after exit 0 the line holds none of the ErrorWords, and after
// any other exit status none of the SuccessWords. The error names the word that disagrees.
func LastLineAgrees(exit int, merged string) error {
	line := LastLine(merged)
	words, reads := ErrorWords, "a failure"
	if exit != 0 {
		words, reads = SuccessWords, "a success"
	}
	for _, re := range words {
		if m := re.FindString(line); m != "" {
			return fmt.Errorf("exit %d, but the last line reads as %s (%q): %q", exit, reads, strings.TrimSpace(m), short(line))
		}
	}
	return nil
}

// The last line of the text form, as yardarm writes it (docs/format.md): the tool's name (left
// out when the tool has none), the status's phrase, a summary and the exit status. A refused
// line and a usage line have the same summary, which names no place: a place is input and can
// hold any word, such as "ok" or "done".
var (
	lastLineForm  = regexp.MustCompile(`^(?:[^:]+: )?(done|refused|usage error|could not tell): (.+) \(exit (-?\d+)\)$`)
	countSummary  = regexp.MustCompile(`^(\d+) (findings?); first: [a-z][a-z0-9]*(?:-[a-z0-9]+)*$`)
	placeSummary  = regexp.MustCompile(`^\d+ findings?; first: [a-z][a-z0-9]*(?:-[a-z0-9]+)* at .+$`)
	unsureSummary = regexp.MustCompile(`^[a-z][a-z0-9]*(?:-[a-z0-9]+)*(?: and \d+ more)?; nothing was found wrong$`)
)

// lastLineProblem returns what is wrong with line as the last line of a run that exited with
// exit, or "".
func lastLineProblem(exit int, line string) string {
	m := lastLineForm.FindStringSubmatch(line)
	if m == nil {
		return fmt.Sprintf("the last line is not TOOL: STATUS: SUMMARY (exit N): %q", short(line))
	}
	phrase, summary, n := m[1], m[2], m[3]
	if n != strconv.Itoa(exit) {
		return fmt.Sprintf("the last line says (exit %s), but the run exited %d: %q", n, exit, short(line))
	}
	if want := yardarm.Status(exit).Phrase(); phrase != want {
		return fmt.Sprintf("the last line says %q, but exit %d is %q: %q", phrase, exit, want, short(line))
	}
	var sm []string
	switch exit {
	case int(yardarm.Refused), int(yardarm.Usage):
		if placeSummary.MatchString(summary) {
			return fmt.Sprintf("the last line names a place after the code; it must end at the code, since a place is input and can hold any word: %q", short(line))
		}
		if sm = countSummary.FindStringSubmatch(summary); sm == nil {
			return fmt.Sprintf("the last line's summary is not N finding(s); first: CODE: %q", short(line))
		}
	case int(yardarm.CouldNotTell):
		if !unsureSummary.MatchString(summary) {
			return fmt.Sprintf("the last line's summary is not CODE; nothing was found wrong: %q", short(line))
		}
	}
	if sm != nil {
		if k, err := strconv.Atoi(sm[1]); err != nil || k < 1 || (k == 1) != (sm[2] == "finding") {
			return fmt.Sprintf("the last line's count of findings does not read right: %q", short(line))
		}
	}
	return ""
}

// RunProblems checks one run against the rules of yardarm's text and JSON forms and returns one
// line per problem, or nil:
//
//   - the run ended by itself, and its two runs agreed (Result.Unstable);
//   - the exit status is 0, 1, 2 or 3;
//   - the last line of the merged output agrees with the exit status (LastLineAgrees).
//
// In text form, when stdout does not start with "{":
//
//   - stderr is not empty: every run ends with a last line there, done or not;
//   - every line on stderr is at most yardarm.HeadBytes bytes;
//   - the last line on stderr has the form yardarm writes, with the phrase and N of the exit
//     status: "TOOL: done: SUMMARY (exit 0)", "TOOL: refused: N finding(s); first: CODE
//     (exit 1)", "TOOL: usage error: N finding(s); first: CODE (exit 2)" or "TOOL: could not
//     tell: CODE; nothing was found wrong (exit 3)" (with " and N more" after CODE). A refused
//     or usage line names no place: a place is input, and can hold any word;
//   - stderr is valid UTF-8 and holds no control character but the tab: the text form escapes
//     the others;
//   - the merged output ends with that line, so the tool writes its result on stdout first.
//
// In JSON form, when stdout starts with "{": stderr is empty, and stdout is a JSON report
// whose exit and status are the exit status, whose findings are of kinds that give that
// status, and whose last_line is at most yardarm.HeadBytes bytes, has the form above and
// agrees with the exit status.
//
// A line on stderr that is longer than yardarm.HeadBytes is a problem even when the kit wrote
// it: the kit goes over when a place alone, such as a long absolute path, leaves no room. Give
// the tool short relative paths in a test (t.Chdir into the temporary folder).
func RunProblems(r Result) []string {
	if r.Err != nil {
		return []string{"the run failed: " + r.Err.Error()}
	}
	var ps []string
	if r.Unstable != "" {
		ps = append(ps, "the two runs differ: "+r.Unstable)
	}
	if r.Exit < 0 || r.Exit > 3 {
		ps = append(ps, fmt.Sprintf("exit %d; the exit status must be 0, 1, 2 or 3", r.Exit))
	}
	if err := LastLineAgrees(r.Exit, r.Merged); err != nil {
		ps = append(ps, err.Error())
	}
	if isJSON(r) {
		return append(ps, jsonProblems(r)...)
	}
	return append(ps, textProblems(r)...)
}

// statusRank orders the statuses as findings decide them: a usage finding over a refusal, a
// refusal over could not tell, and could not tell over done.
func statusRank(s yardarm.Status) int {
	switch s {
	case yardarm.Usage:
		return 3
	case yardarm.Refused:
		return 2
	case yardarm.CouldNotTell:
		return 1
	}
	return 0
}

// isJSON reports whether the run wrote the JSON form.
func isJSON(r Result) bool { return strings.HasPrefix(r.Stdout, "{") }

func textProblems(r Result) []string {
	var ps []string
	if r.Exit != 0 && strings.TrimSpace(r.Stderr) == "" {
		if strings.TrimSpace(r.Stdout) != "" {
			ps = append(ps, fmt.Sprintf("exit %d, but stderr is empty; stdout has %q", r.Exit, short(r.Stdout)))
		} else {
			ps = append(ps, fmt.Sprintf("exit %d, and nothing was written", r.Exit))
		}
	}
	for i, line := range strings.Split(r.Stderr, "\n") {
		if len(line) > yardarm.HeadBytes {
			ps = append(ps, fmt.Sprintf("stderr line %d is %d bytes, over %d: %q", i+1, len(line), yardarm.HeadBytes, short(line)))
		}
		// The text form escapes what a terminal would act on or cannot show.
		if !utf8.ValidString(line) {
			ps = append(ps, fmt.Sprintf("stderr line %d is not valid UTF-8; the text form escapes such bytes: %q", i+1, short(line)))
		} else if k := strings.IndexFunc(line, func(c rune) bool { return c != '\t' && unicode.IsControl(c) }); k >= 0 {
			c, _ := utf8.DecodeRuneInString(line[k:])
			ps = append(ps, fmt.Sprintf("stderr line %d holds the raw control character %U; the text form escapes it: %q", i+1, c, short(line)))
		}
	}
	last := LastLine(r.Stderr)
	switch {
	case last == "" && r.Exit == 0:
		ps = append(ps, "stderr is empty, so the run has no last line; every run ends with one, done or not")
	case last != "":
		if p := lastLineProblem(r.Exit, last); p != "" {
			ps = append(ps, p)
		}
		if end := LastLine(r.Merged); r.Merged != "" && r.Unstable == "" && end != last {
			ps = append(ps, fmt.Sprintf("the merged output ends with %q, not with the last line on stderr; write the result on stdout before the report", short(end)))
		}
	}
	return ps
}

// rawReport is the part of a JSON report that RunProblems reads, without yardarm's decoding, so
// that a report yardarm would refuse to decode is still judged.
type rawReport struct {
	Status   string `json:"status"`
	Exit     *int   `json:"exit"`
	LastLine string `json:"last_line"`
	Findings []struct {
		Kind string `json:"kind"`
	} `json:"findings"`
}

func jsonProblems(r Result) []string {
	var j rawReport
	if err := json.Unmarshal([]byte(r.Stdout), &j); err != nil {
		return []string{fmt.Sprintf("stdout starts with \"{\" but is not a JSON report: %v", err)}
	}
	var ps []string
	if j.Exit == nil {
		ps = append(ps, "the JSON report has no exit")
	} else if *j.Exit != r.Exit {
		ps = append(ps, fmt.Sprintf("the JSON report says exit %d, but the run exited %d", *j.Exit, r.Exit))
	}
	if strings.TrimSpace(r.Stderr) != "" {
		ps = append(ps, fmt.Sprintf("the run wrote the JSON form, but stderr has %q; the JSON form writes nothing on stderr", short(r.Stderr)))
	}
	given, kindsOK := yardarm.Done, true
	for i, f := range j.Findings {
		k := yardarm.Kind(f.Kind)
		if !k.Valid() {
			ps = append(ps, fmt.Sprintf("finding %d of the JSON report has kind %q, which is not one of the kinds", i+1, f.Kind))
			kindsOK = false
			continue
		}
		if statusRank(k.Status()) > statusRank(given) {
			given = k.Status()
		}
	}
	if s, ok := yardarm.ParseStatus(j.Status); !ok {
		ps = append(ps, fmt.Sprintf("the JSON report's status %q is not done, refused, usage or could-not-tell", j.Status))
	} else if int(s) != r.Exit {
		ps = append(ps, fmt.Sprintf("the JSON report's status is %q, but the run exited %d", j.Status, r.Exit))
	} else if kindsOK && s != given {
		ps = append(ps, fmt.Sprintf("the JSON report's status is %q, but its findings give %q", j.Status, given))
	}
	if j.LastLine == "" {
		return append(ps, "the JSON report has no last_line")
	}
	if len(j.LastLine) > yardarm.HeadBytes {
		ps = append(ps, fmt.Sprintf("the JSON report's last_line is %d bytes, over %d", len(j.LastLine), yardarm.HeadBytes))
	}
	if p := lastLineProblem(r.Exit, j.LastLine); p != "" {
		ps = append(ps, "in the JSON report, "+p)
	}
	if err := LastLineAgrees(r.Exit, j.LastLine); err != nil {
		ps = append(ps, "in the JSON report, "+err.Error())
	}
	return ps
}

// CheckRun reports each of RunProblems(r) as a test error, then logs one summary line:
//
//	yardtest: run of "ARGS": exit N, P problems
func CheckRun(t testing.TB, r Result) {
	t.Helper()
	ps := RunProblems(r)
	report(t, ps, fmt.Sprintf("yardtest: run of %q: exit %d, %s", strings.Join(r.Args, " "), r.Exit, plural(len(ps), "problem")))
}

// report reports each problem as a test error and logs the summary line.
func report(t testing.TB, problems []string, summary string) {
	t.Helper()
	for _, p := range problems {
		t.Errorf("%s", p)
	}
	t.Logf("%s", summary)
}

// plural returns "1 noun" or "N nouns" ("N fixes" for "fix").
func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	if strings.HasSuffix(noun, "x") {
		return strconv.Itoa(n) + " " + noun + "es"
	}
	return strconv.Itoa(n) + " " + noun + "s"
}

// short returns s for a problem line: its head, marked when it was cut.
func short(s string) string {
	if h := Head(s); len(h) < len(s) {
		return h + "…"
	}
	return s
}

// firstDiff describes the first line where got differs from want.
func firstDiff(want, got string) string {
	wl, gl := strings.Split(want, "\n"), strings.Split(got, "\n")
	for i := 0; i < len(wl) || i < len(gl); i++ {
		switch {
		case i >= len(gl):
			return fmt.Sprintf("line %d, %q, is missing", i+1, short(wl[i]))
		case i >= len(wl):
			return fmt.Sprintf("line %d, %q, is new", i+1, short(gl[i]))
		case wl[i] != gl[i]:
			return fmt.Sprintf("line %d is %q, not %q", i+1, short(gl[i]), short(wl[i]))
		}
	}
	return "they are the same"
}

// cutMark matches what the kit puts where it cut text: a value's middle, "…[cut N bytes]…",
// or the end of a finding clause, "…".
var cutMark = regexp.MustCompile(`…\[cut \d+ bytes?\]…|…`)

// matchesCut reports whether line is full with the kit's cuts: the pieces of line between its
// cut marks appear in full in order, the first at its start and the last at its end. A line
// with no cut must equal full.
func matchesCut(line, full string) bool {
	pieces := cutMark.Split(line, -1)
	if len(pieces) == 1 {
		return line == full
	}
	if !strings.HasPrefix(full, pieces[0]) || !strings.HasSuffix(full, pieces[len(pieces)-1]) {
		return false
	}
	rest := full[len(pieces[0]) : len(full)-len(pieces[len(pieces)-1])]
	for _, p := range pieces[1 : len(pieces)-1] {
		k := strings.Index(rest, p)
		if k < 0 {
			return false
		}
		rest = rest[k+len(p):]
	}
	return len(full) >= len(pieces[0])+len(pieces[len(pieces)-1])
}

// containsCutToken reports whether text shows tok as the kit shows a value it cut in the
// middle: at least 8 bytes of its start, a cut mark, and at least 8 bytes of its end.
func containsCutToken(text, tok string) bool {
	for _, m := range cutMark.FindAllStringIndex(text, -1) {
		before, after := text[:m[0]], text[m[1]:]
		for k := min(len(tok), 40); k >= 8; k-- {
			if !strings.HasSuffix(before, tok[:k]) {
				continue
			}
			for e := min(len(tok)-k, 16); e >= 8; e-- {
				if strings.HasPrefix(after, tok[len(tok)-e:]) {
					return true
				}
			}
		}
	}
	return false
}
