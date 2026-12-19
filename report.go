package yardarm

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"sync"
)

// Tool names the program a report is for.
type Tool struct {
	// Name is the program's name, as every line of text starts with it: "cfgcheck".
	Name string
	// Version is the program's version, given in the JSON report when set.
	Version string
	// Whole says where the whole report is, for the cut line of text: "rerun with --json for
	// all of it". When empty, the cut line says "the JSON report has all of it".
	Whole string
}

// Report is the one document a run produces. Findings are added as the run goes; at the end,
// Finish writes the report as text on stderr or as JSON on stdout and returns the exit status.
// A Report is safe for concurrent use by several goroutines. Its JSON form holds everything its
// text form does, but for bytes that are not valid UTF-8: the text shows \xNN, the JSON U+FFFD.
type Report struct {
	// Tool is the program the report is for.
	Tool Tool
	// Command is the subcommand that ran, if any; the JSON report gives it.
	Command string
	// Summary is what the last line says after "done:" when the run is done, in the tool's own
	// words, such as "2 files, 12 keys". It should hold no input (no file names, no values): a
	// word in the input can read as success or failure, and the last line's words must agree
	// with the exit status. When empty, the last line says "no findings". Other statuses build
	// their summary from the findings.
	Summary string
	// Data is the tool's own result, given in the JSON report under "data". In text form the
	// tool writes its result on stdout itself, before Finish.
	Data any
	// JSON selects the JSON form for Finish. Set it from the tool's own flag, such as --json.
	JSON bool

	mu       sync.Mutex
	findings []Finding
}

// NewReport returns an empty report for tool t.
func NewReport(t Tool) *Report {
	return &Report{Tool: t}
}

// Add adds findings to the report. A finding whose code uses the field "tool" and does not set
// it gets the report's tool name. A finding with no code or with a kind that is not one of the
// kinds (one built by hand, not with Code.At) is replaced by an Unclassified finding that says so,
// so the run reads as could not tell and both forms of the report stay valid.
func (r *Report) Add(fs ...Finding) {
	if len(fs) == 0 {
		return
	}
	tool := r.Tool.Name
	add := make([]Finding, len(fs))
	for i, f := range fs {
		switch {
		case f.Code == "":
			f = Unclassified.At(f.Place, "error", "a finding with no code was added")
		case !f.Kind.Valid():
			f = Unclassified.At(f.Place, "error", fmt.Sprintf("a finding with code %q and kind %q was added; the kind is not one of the kinds", f.Code, f.Kind))
		}
		if f.code != nil && tool != "" && fieldValue(f.Fields["tool"]) == nil && f.code.usesTool() {
			f = f.With("tool", tool)
		} else if f.Fields != nil {
			f.Fields = maps.Clone(f.Fields)
		}
		add[i] = f
	}
	r.mu.Lock()
	r.findings = append(r.findings, add...)
	r.mu.Unlock()
}

// AddError adds a finding for err. A Finding inside err (found with errors.As) is added as it
// is. An error that is or wraps context.DeadlineExceeded becomes a TimeLimit finding. Any other
// error becomes an Unclassified finding, whose status is CouldNotTell: the kit cannot know
// that the caller was at fault, so it never reports an unclassified error as a refusal. A nil
// err adds nothing.
func (r *Report) AddError(err error) {
	if err == nil {
		return
	}
	var f Finding
	if errors.As(err, &f) {
		r.Add(f)
		return
	}
	var pf *Finding
	if errors.As(err, &pf) && pf != nil {
		r.Add(*pf)
		return
	}
	if errors.Is(err, context.DeadlineExceeded) {
		r.Add(TimeLimit.At(Place{}))
		return
	}
	msg := err.Error()
	if msg == "" {
		msg = fmt.Sprintf("an error of type %T with no message", err)
	}
	r.Add(Unclassified.At(Place{}, "error", msg))
}

// Findings returns the findings in the order both forms render them: by kind in the order of
// Kinds, and in the order they were added within a kind.
func (r *Report) Findings() []Finding {
	fs := r.snap().findings
	for i := range fs {
		if fs[i].Fields != nil {
			fs[i].Fields = maps.Clone(fs[i].Fields)
		}
	}
	return fs
}

// Status returns the run's status, decided by the findings: Usage if any finding is of kind
// usage; else Refused if any is of kind input or conflict; else CouldNotTell if any is of kind
// limit, unavailable or internal; else Done. A refusal stands even when a limit was also met.
func (r *Report) Status() Status {
	r.mu.Lock()
	defer r.mu.Unlock()
	return statusOf(r.findings)
}

// LastLine returns the last line of the text form, at most HeadBytes bytes:
//
//	TOOL: done: SUMMARY (exit 0)
//	TOOL: refused: N findings; first: CODE (exit 1)
//	TOOL: usage error: N findings; first: CODE (exit 2)
//	TOOL: could not tell: CODE; nothing was found wrong (exit 3)
//
// docs/format.md gives every variant. The JSON report gives the same line as "last_line".
func (r *Report) LastLine() string {
	s := r.snap()
	return s.lastLine()
}

// WriteText writes the text form to w: one line per finding (at most 20; the JSON report has
// the rest), a cut line when anything was cut or left out, and the last line.
func (r *Report) WriteText(w io.Writer) error {
	s := r.snap()
	return s.writeText(w)
}

// WriteJSON writes the JSON form to w: one object, indented by two spaces, ending in a newline.
// Nothing in it is cut. JSON cannot carry text that is not valid UTF-8, so each such byte is
// written as U+FFFD, where the text form shows \xNN. Numbers are kept exactly: decoding the
// report and writing it again gives the same bytes.
func (r *Report) WriteJSON(w io.Writer) error {
	b, err := r.snap().marshal()
	if err != nil {
		return err
	}
	return writeIndented(w, b)
}

// MarshalJSON encodes the report as WriteJSON writes it, without the indentation.
func (r *Report) MarshalJSON() ([]byte, error) {
	return r.snap().marshal()
}

// UnmarshalJSON decodes a report written by WriteJSON or MarshalJSON. Data is decoded as
// encoding/json decodes into an interface value.
func (r *Report) UnmarshalJSON(b []byte) error {
	return r.unmarshalJSON(b)
}

// Finish writes the report and returns the exit status for os.Exit. In JSON form it writes the
// JSON report on stdout and nothing on stderr; in text form it writes the text form on stderr
// and nothing on stdout. The status it returns is the one the last line names. Call it once, at
// the end of the run, after the tool has written its own result on stdout.
func (r *Report) Finish(stdout, stderr io.Writer) int {
	if r.JSON {
		s, b := r.final()
		_ = writeIndented(stdout, b)
		return int(s.status)
	}
	s := r.snap()
	_ = s.writeText(stderr)
	return int(s.status)
}

// Run makes a report for tool t, calls fn with it and finishes it on stdout and stderr,
// returning the exit status. A panic in fn becomes an InternalPanic finding, so a bug gives
// CouldNotTell and never reads as a refusal of the input.
//
//	func main() {
//		os.Exit(yardarm.Run(tool, os.Stdout, os.Stderr, func(r *yardarm.Report) {
//			// parse flags, do the work, r.Add(...)
//		}))
//	}
func Run(t Tool, stdout, stderr io.Writer, fn func(r *Report)) int {
	r := NewReport(t)
	func() {
		defer func() {
			if v := recover(); v != nil {
				msg := fmt.Sprint(v)
				if msg == "" {
					msg = fmt.Sprintf("a panic with an empty %T", v)
				}
				r.Add(InternalPanic.At(Place{}, "panic", msg))
			}
		}()
		fn(r)
	}()
	return r.Finish(stdout, stderr)
}

// A snapshot is a report's content at one moment, with its findings in the order both forms
// render them. Every form of one Finish or MCPResult is made from one snapshot, so the forms
// agree even while other goroutines add findings.
type snapshot struct {
	tool     Tool
	command  string
	summary  string
	data     any
	findings []Finding
	status   Status
}

func (r *Report) snap() *snapshot {
	r.mu.Lock()
	fs := slices.Clone(r.findings)
	r.mu.Unlock()
	sortFindings(fs)
	return &snapshot{tool: r.Tool, command: r.Command, summary: r.Summary, data: r.Data, findings: fs, status: statusOf(fs)}
}

// sortFindings sorts fs stably by kind, in the order of Kinds.
func sortFindings(fs []Finding) {
	slices.SortStableFunc(fs, func(a, b Finding) int { return kindRank(a.Kind) - kindRank(b.Kind) })
}

// statusOf returns the status the findings give a run: Usage before Refused before CouldNotTell
// before Done.
func statusOf(fs []Finding) Status {
	best, rank := Done, 0
	for _, f := range fs {
		s := f.Kind.Status()
		if r := statusRank(s); r > rank {
			best, rank = s, r
		}
	}
	return best
}

func statusRank(s Status) int {
	switch s {
	case Usage:
		return 3
	case Refused:
		return 2
	case CouldNotTell:
		return 1
	}
	return 0
}
