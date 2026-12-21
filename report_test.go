package yardarm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// kindCode returns a code of kind k with no fields.
func kindCode(k Kind) *Code {
	return &Code{ID: string(k) + "-code", Kind: k, Finding: string(k) + " finding"}
}

var (
	conflictCode = &Code{ID: "file-exists", Kind: KindConflict, Finding: "file {path} exists already"}
	noteCode     = &Code{ID: "old-key", Kind: KindNote, Finding: "key {key} is old"}
)

func TestReportStatus(t *testing.T) {
	tests := []struct {
		kinds []Kind
		want  Status
	}{
		{nil, Done},
		{[]Kind{KindNote}, Done},
		{[]Kind{KindNote, KindNote}, Done},
		{[]Kind{KindInput}, Refused},
		{[]Kind{KindConflict}, Refused},
		{[]Kind{KindUsage}, Usage},
		{[]Kind{KindLimit}, CouldNotTell},
		{[]Kind{KindUnavailable}, CouldNotTell},
		{[]Kind{KindInternal}, CouldNotTell},
		{[]Kind{KindInput, KindLimit}, Refused}, // a refusal stands beside a limit
		{[]Kind{KindLimit, KindInput}, Refused},
		{[]Kind{KindInternal, KindConflict, KindNote}, Refused},
		{[]Kind{KindInput, KindUsage}, Usage},
		{[]Kind{KindLimit, KindUsage, KindInput}, Usage},
		{[]Kind{KindNote, KindUnavailable}, CouldNotTell},
		{[]Kind{"warning"}, CouldNotTell}, // Add makes a finding of a kind that is not valid unclassified
	}
	for _, tt := range tests {
		r := NewReport(Tool{Name: "t"})
		for _, k := range tt.kinds {
			r.Add(kindCode(k).At(Place{}))
		}
		if got := r.Status(); got != tt.want {
			t.Errorf("kinds %v: Status() = %v, want %v", tt.kinds, got, tt.want)
		}
	}
	var zero Report
	if zero.Status() != Done {
		t.Errorf("a zero Report's status = %v, want done", zero.Status())
	}
}

func TestReportLastLine(t *testing.T) {
	key := keyCode.At(At("app.conf", 3, 1), "key", "colour")
	note := noteCode.At(At("app.conf", 9, 1), "key", "port")
	tests := []struct {
		name     string
		tool     string
		summary  string
		findings []Finding
		want     string
	}{
		{"done", "cfgcheck", "", nil,
			"cfgcheck: done: no findings (exit 0)"},
		{"done with a summary", "cfgcheck", "1 file, 2 sections, 5 keys", nil,
			"cfgcheck: done: 1 file, 2 sections, 5 keys (exit 0)"},
		{"done with a note", "cfgcheck", "3 files, 12 keys", []Finding{note},
			"cfgcheck: done: 3 files, 12 keys; 1 note (exit 0)"},
		{"done with notes", "cfgcheck", "", []Finding{note, note},
			"cfgcheck: done: no findings; 2 notes (exit 0)"},
		{"refused", "cfgcheck", "ignored", []Finding{key},
			"cfgcheck: refused: 1 finding; first: unknown-key (exit 1)"},
		{"refused at a file named ok.conf", "cfgcheck", "", []Finding{keyCode.At(At("ok.conf", 3, 1), "key", "colour")},
			"cfgcheck: refused: 1 finding; first: unknown-key (exit 1)"},
		{"refused, first by kind, no file", "cfgcheck", "",
			[]Finding{conflictCode.At(InFile("out.conf"), "path", "out.conf"), valueCode.At(Arg(3), "value", "x")},
			"cfgcheck: refused: 2 findings; first: bad-value (exit 1)"},
		{"refused beside a limit and a note", "cfgcheck", "",
			[]Finding{SizeLimit.At(Place{}), note, key},
			"cfgcheck: refused: 1 finding; first: unknown-key (exit 1)"},
		{"usage error", "cfgcheck", "", []Finding{UnknownFlag.At(Arg(1), "flag", "--jsno")},
			"cfgcheck: usage error: 1 finding; first: unknown-flag (exit 2)"},
		{"usage errors", "cfgcheck", "",
			[]Finding{key, MissingValue.At(Arg(2), "flag", "--max-bytes"), UnknownFlag.At(Arg(1), "flag", "--jsno")},
			"cfgcheck: usage error: 2 findings; first: missing-value (exit 2)"},
		{"could not tell", "cfgcheck", "", []Finding{TimeLimit.At(Place{})},
			"cfgcheck: could not tell: time-limit; nothing was found wrong (exit 3)"},
		{"could not tell, one more", "cfgcheck", "", []Finding{note, Unclassified.At(Place{}, "error", "x"), kindCode(KindUnavailable).At(Place{})},
			"cfgcheck: could not tell: unavailable-code and 1 more; nothing was found wrong (exit 3)"},
		{"could not tell, more", "cfgcheck", "",
			[]Finding{Unclassified.At(Place{}, "error", "x"), InternalPanic.At(Place{}, "panic", "y"), SizeLimit.At(Place{})},
			"cfgcheck: could not tell: size-limit and 2 more; nothing was found wrong (exit 3)"},
		{"a long summary", "cfgcheck", strings.Repeat("x", 300), nil,
			"cfgcheck: done: " + strings.Repeat("x", 172) + "… (exit 0)"},
		{"a long summary with notes", "cfgcheck", strings.Repeat("y", 300), []Finding{note, note},
			"cfgcheck: done: " + strings.Repeat("y", 163) + "…; 2 notes (exit 0)"},
		{"a long summary of words", "cfgcheck", strings.Repeat("ab ", 100), nil,
			"cfgcheck: done: " + strings.TrimRight(strings.Repeat("ab ", 100)[:172], " ") + "… (exit 0)"},
		{"a long tool name", strings.Repeat("t", 155), "", []Finding{key},
			strings.Repeat("t", 155) + ": refused: " +
				"1 finding; first: unknown-key"[:HeadBytes-155-len(": refused: ")-len(" (exit 1)")-len("…")] + "… (exit 1)"},
		{"a summary with a control character", "cfgcheck", "read a\nb", nil,
			`cfgcheck: done: read a\nb (exit 0)`},
		{"no tool name", "", "", nil,
			"done: no findings (exit 0)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := NewReport(Tool{Name: tt.tool})
			r.Summary = tt.summary
			r.Add(tt.findings...)
			got := r.LastLine()
			if got != tt.want {
				t.Errorf("LastLine() = %q\nwant         %q", got, tt.want)
			}
			if len(got) > HeadBytes {
				t.Errorf("LastLine() is %d bytes", len(got))
			}
			if want := " (exit " + strconv.Itoa(int(r.Status())) + ")"; !strings.HasSuffix(got, want) {
				t.Errorf("LastLine() = %q does not end in %q", got, want)
			}
		})
	}
}

// TestReportLastLineHoldsNoInput checks that the last line of a refused run leaves out the place:
// a file name is input and can hold a word such as "ok", which must not read as success when
// the exit status is 1. The first finding line, in the head, has the place.
func TestReportLastLineHoldsNoInput(t *testing.T) {
	r := NewReport(Tool{Name: "cfgcheck"})
	r.Add(keyCode.At(At("ok.conf", 3, 1), "key", "colour", "suggestion", "color"))
	last := r.LastLine()
	if want := "cfgcheck: refused: 1 finding; first: unknown-key (exit 1)"; last != want {
		t.Errorf("LastLine() = %q, want %q", last, want)
	}
	if strings.Contains(last, "ok") || strings.Contains(last, "ok.conf") {
		t.Errorf("LastLine() = %q holds the file name or its word", last)
	}
	var b strings.Builder
	if err := r.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	ls := lines(t, b.String())
	if want := "ok.conf:3:1: input: unknown key colour in []; did you mean color? [unknown-key]"; ls[0] != want {
		t.Errorf("first line = %q, want %q", ls[0], want)
	}
	if ls[len(ls)-1] != last {
		t.Errorf("text form's last line = %q, want %q", ls[len(ls)-1], last)
	}
}

func TestReportFindingsOrder(t *testing.T) {
	r := NewReport(Tool{Name: "t"})
	add := []Finding{
		kindCode(KindNote).At(Place{}),
		kindCode(KindInternal).At(Place{}),
		valueCode.At(Arg(1), "value", "first"),
		kindCode(KindUsage).At(Place{}),
		valueCode.At(Arg(2), "value", "second"),
		kindCode(KindLimit).At(Place{}),
		kindCode(KindConflict).At(Place{}),
		kindCode(KindUnavailable).At(Place{}),
		kindCode("warning").At(Place{}),
	}
	r.Add(add...)
	var got []string
	for _, f := range r.Findings() {
		got = append(got, f.Code+" "+f.Finding)
	}
	want := []string{
		"usage-code usage finding",
		"bad-value bad value first",
		"bad-value bad value second",
		"conflict-code conflict finding",
		"limit-code limit finding",
		"unavailable-code unavailable finding",
		"internal-code internal finding",
		`unclassified-error a finding with code "warning-code" and kind "warning" was added; the kind is not one of the kinds`,
		"note-code note finding",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Findings() order:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	// Findings returns copies: changing one does not change the report.
	fs := r.Findings()
	fs[1].Fields["value"] = "changed"
	fs[1].Finding = "changed"
	if again := r.Findings(); again[1].Fields["value"] != "first" || again[1].Finding != "bad value first" {
		t.Errorf("Findings() shares its findings with the report")
	}
}

// lines splits text into its lines, which must each end in a newline.
func lines(t *testing.T, text string) []string {
	t.Helper()
	if !strings.HasSuffix(text, "\n") {
		t.Fatalf("text does not end in a newline: %q", text)
	}
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

func TestReportWriteText(t *testing.T) {
	long := digits(300)
	tests := []struct {
		name     string
		whole    string
		findings func() []Finding
		count    int    // finding lines
		cut      string // the cut line, or ""
		last     string
	}{
		{
			name: "no cut",
			findings: func() []Finding {
				return []Finding{valueCode.At(At("a.conf", 1, 1), "value", "x"), noteCode.At(Place{}, "key", "k")}
			},
			count: 2,
			last:  "cfgcheck: refused: 1 finding; first: bad-value (exit 1)",
		},
		{
			name: "25 findings",
			findings: func() []Finding {
				var fs []Finding
				for i := range 25 {
					fs = append(fs, valueCode.At(At("a.conf", i+1, 1), "value", strconv.Itoa(i)))
				}
				return fs
			},
			count: 20,
			cut:   "cfgcheck: cut: 5 findings not shown; the JSON report has all of it",
			last:  "cfgcheck: refused: 25 findings; first: bad-value (exit 1)",
		},
		{
			name:  "25 findings, values shortened, a custom whole",
			whole: "rerun with --json for all of it",
			findings: func() []Finding {
				var fs []Finding
				for i := range 25 {
					v := strconv.Itoa(i)
					if i == 0 || i == 7 || i == 19 || i > 20 {
						v = long // only the shown lines count
					}
					fs = append(fs, valueCode.At(At("a.conf", i+1, 1), "value", v))
				}
				return fs
			},
			count: 20,
			cut:   "cfgcheck: cut: 3 values shortened and 5 findings not shown; rerun with --json for all of it",
			last:  "cfgcheck: refused: 25 findings; first: bad-value (exit 1)",
		},
		{
			name: "one value shortened",
			findings: func() []Finding {
				return []Finding{valueCode.At(At("a.conf", 1, 1), "value", long)}
			},
			count: 1,
			cut:   "cfgcheck: cut: 1 value shortened; the JSON report has all of it",
			last:  "cfgcheck: refused: 1 finding; first: bad-value (exit 1)",
		},
		{
			name: "one finding not shown",
			findings: func() []Finding {
				var fs []Finding
				for range 21 {
					fs = append(fs, UnknownFlag.At(Arg(1), "flag", "-x"))
				}
				return fs
			},
			count: 20,
			cut:   "cfgcheck: cut: 1 finding not shown; the JSON report has all of it",
			last:  "cfgcheck: usage error: 21 findings; first: unknown-flag (exit 2)",
		},
		{
			name:  "a long whole",
			whole: strings.Repeat("w", 300),
			findings: func() []Finding {
				return []Finding{valueCode.At(At("a.conf", 1, 1), "value", long)}
			},
			count: 1,
			cut:   "cfgcheck: cut: 1 value shortened; " + strings.Repeat("w", 200-len("cfgcheck: cut: 1 value shortened; ")-len("…")) + "…",
			last:  "cfgcheck: refused: 1 finding; first: bad-value (exit 1)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := NewReport(Tool{Name: "cfgcheck", Whole: tt.whole})
			fs := tt.findings()
			r.Add(fs...)
			var b bytes.Buffer
			if err := r.WriteText(&b); err != nil {
				t.Fatal(err)
			}
			ls := lines(t, b.String())
			want := tt.count + 1
			if tt.cut != "" {
				want++
			}
			if len(ls) != want {
				t.Fatalf("%d lines, want %d:\n%s", len(ls), want, b.String())
			}
			for i, f := range r.Findings()[:tt.count] {
				if l, _ := f.Line("cfgcheck"); ls[i] != l {
					t.Errorf("line %d = %q, want %q", i+1, ls[i], l)
				}
			}
			if tt.cut != "" && ls[tt.count] != tt.cut {
				t.Errorf("cut line = %q\nwant       %q", ls[tt.count], tt.cut)
			}
			if got := ls[len(ls)-1]; got != tt.last || got != r.LastLine() {
				t.Errorf("last line = %q, want %q", got, tt.last)
			}
			for i, l := range ls {
				if len(l) > HeadBytes {
					t.Errorf("line %d is %d bytes: %q", i+1, len(l), l)
				}
			}
		})
	}
}

// exitOf returns the exit status the last line of text names.
func exitOf(t *testing.T, text string) int {
	t.Helper()
	ls := lines(t, text)
	last := ls[len(ls)-1]
	i := strings.LastIndex(last, "(exit ")
	if i < 0 || !strings.HasSuffix(last, ")") {
		t.Fatalf("last line %q does not end in (exit N)", last)
	}
	n, err := strconv.Atoi(last[i+len("(exit ") : len(last)-1])
	if err != nil {
		t.Fatalf("last line %q: %v", last, err)
	}
	return n
}

func TestReportFinish(t *testing.T) {
	reports := map[string][]Finding{
		"done":           {noteCode.At(Place{}, "key", "k")},
		"refused":        {keyCode.At(At("app.conf", 3, 1), "key", "colour")},
		"usage":          {UnknownFlag.At(Arg(1), "flag", "--jsno", "suggestion", "--json")},
		"could-not-tell": {TimeLimit.At(Place{})},
	}
	for name, fs := range reports {
		t.Run(name, func(t *testing.T) {
			r := NewReport(Tool{Name: "cfgcheck"})
			r.Add(fs...)
			if r.Status().String() != name {
				t.Fatalf("status %v, want %s", r.Status(), name)
			}

			var stdout, stderr, text bytes.Buffer
			exit := r.Finish(&stdout, &stderr)
			if stdout.Len() != 0 {
				t.Errorf("text form wrote on stdout: %q", stdout.String())
			}
			if err := r.WriteText(&text); err != nil {
				t.Fatal(err)
			}
			if stderr.String() != text.String() {
				t.Errorf("stderr = %q, want the text form %q", stderr.String(), text.String())
			}
			if exit != int(r.Status()) || exitOf(t, stderr.String()) != exit {
				t.Errorf("Finish = %d, Status = %d, last line %q", exit, r.Status(), r.LastLine())
			}

			r.JSON = true
			stdout.Reset()
			stderr.Reset()
			exit = r.Finish(&stdout, &stderr)
			if stderr.Len() != 0 {
				t.Errorf("JSON form wrote on stderr: %q", stderr.String())
			}
			var js bytes.Buffer
			if err := r.WriteJSON(&js); err != nil {
				t.Fatal(err)
			}
			if stdout.String() != js.String() {
				t.Errorf("stdout = %q, want the JSON form %q", stdout.String(), js.String())
			}
			var got struct {
				Status   string `json:"status"`
				Exit     int    `json:"exit"`
				LastLine string `json:"last_line"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if got.Exit != exit || got.Status != name || exit != int(r.Status()) || exitOf(t, got.LastLine+"\n") != exit {
				t.Errorf("Finish = %d; JSON status %q, exit %d, last line %q", exit, got.Status, got.Exit, got.LastLine)
			}
		})
	}
}

func TestRun(t *testing.T) {
	tool := Tool{Name: "cfgcheck"}
	tests := []struct {
		name string
		fn   func(r *Report)
		exit int
		text string
	}{
		{"done", func(r *Report) { r.Summary = "1 file" }, 0,
			"cfgcheck: done: 1 file (exit 0)\n"},
		{"refused", func(r *Report) { r.Add(keyCode.At(At("app.conf", 3, 1), "key", "colour")) }, 1,
			"app.conf:3:1: input: unknown key colour in []; see the manual [unknown-key]\n" +
				"cfgcheck: refused: 1 finding; first: unknown-key (exit 1)\n"},
		{"a panic", func(r *Report) { panic("boom") }, 3,
			"cfgcheck: internal: internal error in cfgcheck: boom; report it to the authors of cfgcheck [internal-panic]\n" +
				"cfgcheck: could not tell: internal-panic; nothing was found wrong (exit 3)\n"},
		{"a panic with an error", func(r *Report) { panic(errors.New("bad state")) }, 3,
			"cfgcheck: internal: internal error in cfgcheck: bad state; report it to the authors of cfgcheck [internal-panic]\n" +
				"cfgcheck: could not tell: internal-panic; nothing was found wrong (exit 3)\n"},
		{"a runtime error", func(r *Report) {
			var s []int
			_ = s[3]
		}, 3,
			"cfgcheck: internal: internal error in cfgcheck: runtime error: index out of range [3] with length 0; report it to the authors of cfgcheck [internal-panic]\n" +
				"cfgcheck: could not tell: internal-panic; nothing was found wrong (exit 3)\n"},
		{"a panic with an empty message", func(r *Report) { panic("") }, 3,
			"cfgcheck: internal: internal error in cfgcheck: a panic with an empty string; report it to the authors of cfgcheck [internal-panic]\n" +
				"cfgcheck: could not tell: internal-panic; nothing was found wrong (exit 3)\n"},
		{"a panic after a refusal", func(r *Report) {
			r.Add(keyCode.At(At("app.conf", 3, 1), "key", "colour"))
			panic("boom")
		}, 1,
			"app.conf:3:1: input: unknown key colour in []; see the manual [unknown-key]\n" +
				"cfgcheck: internal: internal error in cfgcheck: boom; report it to the authors of cfgcheck [internal-panic]\n" +
				"cfgcheck: refused: 1 finding; first: unknown-key (exit 1)\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			exit := Run(tool, &stdout, &stderr, tt.fn)
			if exit != tt.exit || stderr.String() != tt.text || stdout.Len() != 0 {
				t.Errorf("Run = %d, stdout %q, stderr:\n%s\nwant %d, stderr:\n%s", exit, stdout.String(), stderr.String(), tt.exit, tt.text)
			}
		})
	}

	// In JSON form a panic gives the JSON report, with no stack.
	var stdout, stderr bytes.Buffer
	exit := Run(tool, &stdout, &stderr, func(r *Report) {
		r.JSON = true
		panic("boom")
	})
	if exit != 3 || stderr.Len() != 0 {
		t.Errorf("Run = %d, stderr %q", exit, stderr.String())
	}
	var r Report
	if err := r.UnmarshalJSON(stdout.Bytes()); err != nil {
		t.Fatal(err)
	}
	fs := r.Findings()
	if len(fs) != 1 || fs[0].Code != "internal-panic" || fs[0].Fields["panic"] != "boom" || r.Status() != CouldNotTell {
		t.Errorf("JSON report after a panic: %+v", fs)
	}
	if strings.Contains(stdout.String(), "goroutine") || strings.Contains(stdout.String(), ".go:") {
		t.Errorf("the JSON report holds a stack: %s", stdout.String())
	}
}

func TestReportAddError(t *testing.T) {
	flagErr := UnknownFlag.At(Arg(1), "flag", "-x")
	keyErr := keyCode.At(At("app.conf", 3, 1), "key", "colour")
	tests := []struct {
		name   string
		err    error
		code   string // "" when nothing is added
		kind   Kind
		place  Place
		fields map[string]any
		text   string // the finding
	}{
		{name: "nil"},
		{"a finding", flagErr, "unknown-flag", KindUsage, Arg(1),
			map[string]any{"flag": "-x"}, "unknown flag -x"},
		{"a wrapped finding", fmt.Errorf("parsing: %w", flagErr), "unknown-flag", KindUsage, Arg(1),
			map[string]any{"flag": "-x"}, "unknown flag -x"},
		{"a wrapped pointer to a finding", fmt.Errorf("checking: %w", &keyErr), "unknown-key", KindInput, At("app.conf", 3, 1),
			map[string]any{"key": "colour"}, "unknown key colour in []"},
		{"a deadline", context.DeadlineExceeded, "time-limit", KindLimit, Place{},
			nil, "time limit reached before everything was checked"},
		{"a wrapped deadline", fmt.Errorf("fetching: %w", context.DeadlineExceeded), "time-limit", KindLimit, Place{},
			nil, "time limit reached before everything was checked"},
		{"a canceled context", context.Canceled, "unclassified-error", KindInternal, Place{},
			map[string]any{"error": "context canceled"}, "context canceled"},
		{"a plain error", errors.New("open data.bin: permission denied"), "unclassified-error", KindInternal, Place{},
			map[string]any{"error": "open data.bin: permission denied"}, "open data.bin: permission denied"},
		{"an error with no message", errors.New(""), "unclassified-error", KindInternal, Place{},
			map[string]any{"error": "an error of type *errors.errorString with no message"}, "an error of type *errors.errorString with no message"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := NewReport(Tool{Name: "cfgcheck"})
			r.AddError(tt.err)
			fs := r.Findings()
			if tt.code == "" {
				if len(fs) != 0 {
					t.Errorf("AddError(nil) added %+v", fs)
				}
				return
			}
			if len(fs) != 1 {
				t.Fatalf("AddError added %d findings: %+v", len(fs), fs)
			}
			f := fs[0]
			if f.Code != tt.code || f.Kind != tt.kind || f.Place != tt.place || f.Finding != tt.text || !reflect.DeepEqual(f.Fields, tt.fields) {
				t.Errorf("AddError added %+v", f)
			}
			if f.Kind == KindInternal || f.Kind == KindLimit {
				if r.Status() != CouldNotTell {
					t.Errorf("status = %v, want could not tell", r.Status())
				}
			}
		})
	}
}

// TestReportAddErrorTree checks an error that holds more than one thing, as errors.Join and
// fmt.Errorf's %w build it. Every Finding in it is added, and a part that holds no Finding still
// becomes a finding of its own, so a failure joined to a note or to a refusal is never lost.
func TestReportAddErrorTree(t *testing.T) {
	note := noteCode.At(Place{}, "key", "colour")
	flagErr := UnknownFlag.At(Arg(1), "flag", "-x")
	keyErr := keyCode.At(At("app.conf", 3, 1), "key", "colour")
	exists := conflictCode.At(InFile("out.conf"), "path", "out.conf")
	type found struct{ code, finding string }
	tests := []struct {
		name   string
		err    error
		want   []found // in the order the report renders them
		status Status
	}{
		{"a note joined to a plain error", errors.Join(note, errors.New("disk on fire")),
			[]found{{"unclassified-error", "disk on fire"}, {"old-key", "key colour is old"}}, CouldNotTell},
		{"a plain error joined to a note", errors.Join(errors.New("disk on fire"), note),
			[]found{{"unclassified-error", "disk on fire"}, {"old-key", "key colour is old"}}, CouldNotTell},
		{"two refusals", errors.Join(keyErr, exists),
			[]found{{"unknown-key", "unknown key colour in []"}, {"file-exists", "file out.conf exists already"}}, Refused},
		{"a finding beside a deadline", errors.Join(context.DeadlineExceeded, flagErr),
			[]found{{"unknown-flag", "unknown flag -x"}, {"time-limit", "time limit reached before everything was checked"}}, Usage},
		{"findings under two wraps", fmt.Errorf("checking: %w", errors.Join(fmt.Errorf("app.conf: %w", keyErr), &flagErr)),
			[]found{{"unknown-flag", "unknown flag -x"}, {"unknown-key", "unknown key colour in []"}}, Usage},
		{"two errors wrapped by one message", fmt.Errorf("%w; then %w", keyErr, errors.New("write out.conf: no space left")),
			[]found{{"unknown-key", "unknown key colour in []"}, {"unclassified-error", "write out.conf: no space left"}}, Refused},
		{"a part with no finding keeps its whole message", errors.Join(note, fmt.Errorf("read b.conf: %w", errors.New("permission denied"))),
			[]found{{"unclassified-error", "read b.conf: permission denied"}, {"old-key", "key colour is old"}}, CouldNotTell},
		{"a wrapped deadline beside a note", errors.Join(note, fmt.Errorf("fetching: %w", context.DeadlineExceeded)),
			[]found{{"time-limit", "time limit reached before everything was checked"}, {"old-key", "key colour is old"}}, CouldNotTell},
		{"plain errors joined stay one finding", errors.Join(errors.New("first"), errors.New("second")),
			[]found{{"unclassified-error", "first\nsecond"}}, CouldNotTell},
		{"a nil pointer to a finding", (*Finding)(nil),
			[]found{{"unclassified-error", "a nil *yardarm.Finding was given as an error"}}, CouldNotTell},
		{"a nil pointer to a finding beside a note", errors.Join(note, (*Finding)(nil)),
			[]found{{"unclassified-error", "a nil *yardarm.Finding was given as an error"}, {"old-key", "key colour is old"}}, CouldNotTell},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := NewReport(Tool{Name: "cfgcheck"})
			r.AddError(tt.err)
			var got []found
			for _, f := range r.Findings() {
				got = append(got, found{f.Code, f.Finding})
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("AddError added %q, want %q", got, tt.want)
			}
			if r.Status() != tt.status {
				t.Errorf("status = %v, want %v", r.Status(), tt.status)
			}
		})
	}
}

// failWriter is a stream that cannot be written, as a full disk or a closed pipe is.
type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("no space left on device") }

// TestReportFinishWriteError checks a report that could not be written. Nobody read that the run
// was done, so Finish does not return 0: a lost report never reads as a pass. A status that says
// the run did not pass stays as it is.
func TestReportFinishWriteError(t *testing.T) {
	tests := []struct {
		name string
		add  []Finding
		want int
	}{
		{"done", nil, 3},
		{"done with a note", []Finding{noteCode.At(Place{}, "key", "k")}, 3},
		{"refused", []Finding{keyCode.At(At("app.conf", 3, 1), "key", "colour")}, 1},
		{"usage", []Finding{UnknownFlag.At(Arg(1), "flag", "--jsno")}, 2},
		{"could not tell", []Finding{TimeLimit.At(Place{})}, 3},
	}
	for _, tt := range tests {
		for _, form := range []string{"text", "JSON"} {
			t.Run(tt.name+" as "+form, func(t *testing.T) {
				r := NewReport(Tool{Name: "cfgcheck"})
				r.JSON = form == "JSON"
				r.Add(tt.add...)
				// The form's own stream fails; the other one is never written.
				var other bytes.Buffer
				stdout, stderr := io.Writer(&other), io.Writer(failWriter{})
				if r.JSON {
					stdout, stderr = failWriter{}, &other
				}
				if got := r.Finish(stdout, stderr); got != tt.want {
					t.Errorf("Finish = %d when the report cannot be written, want %d", got, tt.want)
				}
				if other.Len() != 0 {
					t.Errorf("Finish wrote on the other stream: %q", other.String())
				}
			})
		}
	}

	// Run ends the same way.
	if got := Run(Tool{Name: "cfgcheck"}, io.Discard, failWriter{}, func(r *Report) { r.Summary = "1 file" }); got != 3 {
		t.Errorf("Run = %d when the report cannot be written, want 3", got)
	}
	// A stream that works still gives 0.
	if got := Run(Tool{Name: "cfgcheck"}, failWriter{}, io.Discard, func(r *Report) { r.Summary = "1 file" }); got != 0 {
		t.Errorf("Run = %d in text form with a stdout that fails, want 0: the text form does not write there", got)
	}
}

// TestKindStatus checks the status each kind gives. A kind that is not one of the kinds decides
// nothing a reader can trust, so its status is could not tell: it must never read as a pass.
func TestKindStatus(t *testing.T) {
	want := map[Kind]Status{
		KindUsage: Usage, KindInput: Refused, KindConflict: Refused,
		KindLimit: CouldNotTell, KindUnavailable: CouldNotTell, KindInternal: CouldNotTell, KindNote: Done,
	}
	for _, k := range Kinds() {
		s, ok := want[k]
		if !ok {
			t.Fatalf("kind %q is not in this test", k)
		}
		if got := k.Status(); got != s {
			t.Errorf("Kind(%q).Status() = %v, want %v", k, got, s)
		}
	}
	for _, k := range []Kind{"", "warning", "error", "Input", "notes"} {
		if got := k.Status(); got != CouldNotTell {
			t.Errorf("Kind(%q).Status() = %v, want could not tell: it is not one of the kinds", k, got)
		}
	}
}

func TestReportAddFillsTool(t *testing.T) {
	r := NewReport(Tool{Name: "cfgcheck"})
	r.Add(
		InternalPanic.At(Place{}, "panic", "x"),
		InternalPanic.At(Place{}, "panic", "x", "tool", "other"),
		UnknownFlag.At(Arg(1), "flag", "-x"),
	)
	fs := r.Findings()
	if fs[0].Finding != "unknown flag -x" || fs[0].Fields["tool"] != nil {
		t.Errorf("a code that does not use tool got it: %+v", fs[0])
	}
	if fs[1].Finding != "internal error in cfgcheck: x" || fs[1].Fields["tool"] != "cfgcheck" {
		t.Errorf("tool not filled: %+v", fs[1])
	}
	if fs[2].Finding != "internal error in other: x" || fs[2].Advice != "report it to the authors of other" {
		t.Errorf("a tool the finding set was replaced: %+v", fs[2])
	}
	// A report with no tool name fills nothing.
	r = NewReport(Tool{})
	r.Add(InternalPanic.At(Place{}, "panic", "x"))
	if f := r.Findings()[0]; f.Fields["tool"] != nil || f.Finding != "internal error in : x" {
		t.Errorf("tool filled from an empty name: %+v", f)
	}
}

func TestReportAddConcurrent(t *testing.T) {
	r := NewReport(Tool{Name: "cfgcheck"})
	var wg sync.WaitGroup
	for g := range 100 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 10 {
				if i%2 == 0 {
					r.Add(valueCode.At(At("a.conf", g+1, i+1), "value", strconv.Itoa(i)))
				} else {
					r.AddError(errors.New("e"))
				}
				_ = r.Status()
				_ = r.LastLine()
				_ = r.WriteText(io.Discard)
			}
		}()
	}
	wg.Wait()
	if n := len(r.Findings()); n != 1000 {
		t.Errorf("%d findings, want 1000", n)
	}
	if got, want := r.LastLine(), "cfgcheck: refused: 500 findings; first: bad-value (exit 1)"; got != want {
		t.Errorf("LastLine() = %q, want %q", got, want)
	}
}

// TestReportAddHandBuilt checks that a finding built by hand, with no code or with a kind that is
// not one of the kinds, becomes an Unclassified finding, so the run reads as could not tell and
// the JSON report can be decoded.
func TestReportAddHandBuilt(t *testing.T) {
	tests := []struct {
		name string
		f    Finding
		want string
	}{
		{"no code", Finding{Kind: KindInput, Finding: "y"}, "a finding with no code was added"},
		{"no kind", Finding{Code: "x", Finding: "y"}, `a finding with code "x" and kind "" was added; the kind is not one of the kinds`},
		{"a kind that is not one", Finding{Kind: "bogus", Code: "x", Finding: "y"}, `a finding with code "x" and kind "bogus" was added; the kind is not one of the kinds`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := NewReport(Tool{Name: "t"})
			r.Add(tt.f)
			fs := r.Findings()
			if len(fs) != 1 || fs[0].Code != Unclassified.ID || fs[0].Fields["error"] != tt.want {
				t.Fatalf("Findings() = %#v, want one %s finding with error %q", fs, Unclassified.ID, tt.want)
			}
			if got, want := r.LastLine(), "t: could not tell: unclassified-error; nothing was found wrong (exit 3)"; got != want {
				t.Errorf("LastLine() = %q, want %q", got, want)
			}
			b, err := json.Marshal(r)
			if err != nil {
				t.Fatal(err)
			}
			var back Report
			if err := json.Unmarshal(b, &back); err != nil {
				t.Errorf("the JSON cannot be decoded: %v\n%s", err, b)
			}
		})
	}
}
