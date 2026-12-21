package yardarm

// Finding is one thing a run reports: a refusal, a limit, a fault or a note. It is data first;
// its text is a rendering of the data. Make one with Code.At, never by hand: the code's
// templates are what let the text be cut and the codes page be generated.
//
// Text that is not valid UTF-8 differs between the two forms: the text form shows each such byte
// as \xNN, while the JSON form, which cannot carry it, holds U+FFFD in its place.
//
// After At, set only Place by hand. The other fields are the code's rendering of the data, and
// With and Report.Add may render them again and so drop a change made to them.
//
// A Finding is an error, but not a comparable one: it holds a map, so comparing two errors that
// hold Findings with == panics. Find a Finding with errors.As and compare its Code.
type Finding struct {
	// Kind is the code's kind.
	Kind Kind
	// Code is the code's ID.
	Code string
	// Place is where the finding is; it may be zero.
	Place Place
	// Finding is what is wrong, rendered whole from the code's template.
	Finding string
	// Advice is what to write or do instead, rendered whole from the first advice template
	// whose fields are all set, or "".
	Advice string
	// Write is the literal text to write at Place, when the code names a Write field and the
	// advice used says it; otherwise "".
	Write string
	// Fields holds the values the templates were filled with.
	Fields map[string]any

	// code is the code the finding was made from. It is nil for a finding decoded from JSON,
	// whose text is then rendered from Finding and Advice.
	code *Code
}

// With returns a copy of f with more fields set, rendered again from its code. kv is as in
// Code.At. A finding decoded from JSON has no code to render from: With sets its fields and
// leaves its text as it is.
func (f Finding) With(kv ...any) Finding {
	fields := addFields(cleanFields(f.Fields), kv, "Finding.With")
	if len(fields) == 0 {
		fields = nil
	}
	if f.code == nil {
		// A finding decoded from JSON has no templates to render again.
		f.Fields = fields
		return f
	}
	return f.code.finding(f.Place, fields)
}

// Line returns the finding as one line of text, as a report renders it for the tool named tool:
//
//	WHERE: KIND: FINDING; ADVICE [CODE]
//
// WHERE is the place's String, or the tool's name when the place has no file. The line is at
// most HeadBytes bytes when it can be: field values are cut first, then the end of the finding
// clause; the place, the advice, the value to write and the code are never cut. The second
// result reports how many field values were cut or left out; a finding clause cut at its end
// counts as one when no value was.
func (f Finding) Line(tool string) (line string, cut int) {
	return f.line(tool)
}

// Error returns the finding's line for a tool with no name, so that a Finding can travel as an
// error. Report.AddError finds it again with errors.As.
func (f Finding) Error() string {
	line, _ := f.line("")
	return line
}

// MarshalJSON encodes the finding as the JSON report holds it (docs/format.md).
func (f Finding) MarshalJSON() ([]byte, error) {
	return f.marshalJSON()
}

// UnmarshalJSON decodes a finding from the JSON report.
func (f *Finding) UnmarshalJSON(b []byte) error {
	return f.unmarshalJSON(b)
}
