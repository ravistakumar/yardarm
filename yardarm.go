// Package yardarm is a reporting kit for command-line tools and MCP servers whose user is an
// agent.
//
// A run builds one Report of findings. The report renders as text for a reader and as JSON for a
// program, and its status is the exit status, so the last line of the text, the "status" of the
// JSON and the exit status always agree.
//
// The rules it holds (docs/format.md has the whole contract):
//
//   - A refusal is data: a kind from a closed list, a stable code, typed fields and a place, with
//     the finding (what is wrong) kept apart from the advice (what to write instead).
//   - A line of text is at most HeadBytes bytes, unless its place, its advice and its code alone
//     are longer than that. Long values are cut in the middle, and a cut line says what was cut
//     and where the whole report is. The JSON is never cut.
//   - Four exit statuses: 0 done, 1 refused, 2 usage error (called incorrectly), 3 could not tell.
//     A limit, a missing service or a bug gives 3, never 1.
//   - The last line names the status and the exit status, and never looks like a pass when the
//     run did not pass.
//
// It uses only the standard library and works beside any flag or command package.
package yardarm

import "strconv"

// HeadBytes is the most bytes a line of text may take. Many readers, agents above all, see only
// the start of a line or of an output, so each line puts its kind, its place and what to write
// within this budget. One kind of line can be longer: the place, the advice, the value to write
// and the code are never cut, so a line whose place (a very long path) or advice alone passes
// the budget is written whole.
const HeadBytes = 200

// FieldBytes is the most bytes a field value takes in a line of text. A longer value is cut in
// the middle and the cut is marked; the JSON report keeps the whole value. The value a finding
// says to write is never cut.
const FieldBytes = 64

// Status is the outcome of a run. Its value is the exit status.
type Status int

const (
	// Done: the tool did what it was asked. Exit status 0.
	Done Status = 0
	// Refused: the tool checked what it was given and refused it; the caller must mend the
	// input. Exit status 1.
	Refused Status = 1
	// Usage: the call itself was wrong: a flag, an operand, a command, a file named that does
	// not exist. Exit status 2.
	Usage Status = 2
	// CouldNotTell: a limit, a missing service or a bug stopped the tool before it could
	// decide. Nothing was found wrong. Exit status 3.
	CouldNotTell Status = 3
)

// String returns the status's word in the JSON report: "done", "refused", "usage" or
// "could-not-tell".
func (s Status) String() string {
	switch s {
	case Done:
		return "done"
	case Refused:
		return "refused"
	case Usage:
		return "usage"
	case CouldNotTell:
		return "could-not-tell"
	}
	return "status(" + strconv.Itoa(int(s)) + ")"
}

// Phrase returns the status as the last line of text says it: "done", "refused", "usage error"
// or "could not tell".
func (s Status) Phrase() string {
	switch s {
	case Done:
		return "done"
	case Refused:
		return "refused"
	case Usage:
		return "usage error"
	case CouldNotTell:
		return "could not tell"
	}
	return s.String()
}

// ParseStatus returns the status whose String is word.
func ParseStatus(word string) (Status, bool) {
	for _, s := range []Status{Done, Refused, Usage, CouldNotTell} {
		if s.String() == word {
			return s, true
		}
	}
	return 0, false
}

// Kind says who must act on a finding. The list is closed, and each kind decides one status.
type Kind string

const (
	// KindUsage: the call is wrong. Status Usage.
	KindUsage Kind = "usage"
	// KindInput: what the call names or gives is wrong: a file's content, a value. Status
	// Refused.
	KindInput Kind = "input"
	// KindConflict: the call clashes with the state it meets, such as a file that exists
	// already. Status Refused.
	KindConflict Kind = "conflict"
	// KindLimit: a limit of time, size or work stopped the tool before it checked everything.
	// Status CouldNotTell, unless another finding decides.
	KindLimit Kind = "limit"
	// KindUnavailable: something the tool needs is missing or unreachable: a program, the
	// network, a service. Status CouldNotTell.
	KindUnavailable Kind = "unavailable"
	// KindInternal: a fault in the tool itself, or an error it does not classify. Status
	// CouldNotTell.
	KindInternal Kind = "internal"
	// KindNote: information that never changes the status.
	KindNote Kind = "note"
)

// Kinds returns every kind in the order findings are rendered: the kinds that decide the status
// first, notes last.
func Kinds() []Kind {
	return []Kind{KindUsage, KindInput, KindConflict, KindLimit, KindUnavailable, KindInternal, KindNote}
}

// Valid reports whether k is one of the kinds in Kinds.
func (k Kind) Valid() bool {
	for _, c := range Kinds() {
		if k == c {
			return true
		}
	}
	return false
}

// Status returns the status a finding of this kind gives a run when it is the finding that
// decides: Usage for KindUsage; Refused for KindInput and KindConflict; CouldNotTell for
// KindLimit, KindUnavailable and KindInternal; Done for KindNote. A kind that is not valid gives
// CouldNotTell: what it means is not known, so it never reads as a pass.
func (k Kind) Status() Status {
	switch k {
	case KindUsage:
		return Usage
	case KindInput, KindConflict:
		return Refused
	case KindNote:
		return Done
	}
	return CouldNotTell
}

// Place says where a finding is: in a file (by line and column), in the command line (by the
// index of an argument), or in structured input (by a key). Every part is optional.
type Place struct {
	// File is the path as the caller gave it, so that it can be pasted back.
	File string `json:"file,omitempty"`
	// Line is 1-based; 0 when unknown.
	Line int `json:"line,omitempty"`
	// Column is 1-based and counts bytes; 0 when unknown.
	Column int `json:"column,omitempty"`
	// Length is how many bytes the finding covers from Column; 0 for a point, where text
	// would be inserted.
	Length int `json:"length,omitempty"`
	// Arg is the index of the argument in the program's arguments as os.Args holds them, so
	// 1 is the first argument after the program's name; 0 when the place is not an argument.
	Arg int `json:"arg,omitempty"`
	// Key is a path into structured input, such as "server.port". Only the JSON report gives
	// it: a line of text names the file, the line and the column. When the reader of the text
	// needs the key, put it in the finding's template too.
	Key string `json:"key,omitempty"`
}

// At returns the place at line and column (both 1-based) of file.
func At(file string, line, column int) Place {
	return Place{File: file, Line: line, Column: column}
}

// InFile returns a place that names file and nothing more precise.
func InFile(file string) Place { return Place{File: file} }

// Arg returns the place of the argument at index in os.Args (1 is the first argument).
func Arg(index int) Place { return Place{Arg: index} }

// Span returns p covering length bytes from its column.
func (p Place) Span(length int) Place { p.Length = length; return p }

// WithKey returns p with its key set. The key is given in the JSON report only; see Place.Key.
func (p Place) WithKey(key string) Place { p.Key = key; return p }

// IsZero reports whether p says nothing.
func (p Place) IsZero() bool { return p == Place{} }

// String returns the place as text puts it before a finding: "FILE:LINE:COLUMN", "FILE:LINE" or
// "FILE". It returns "" when the place has no file, also when it has an argument or a key; such
// a finding is introduced by the tool's name instead.
func (p Place) String() string {
	if p.File == "" {
		return ""
	}
	s := p.File
	if p.Line > 0 {
		s += ":" + strconv.Itoa(p.Line)
		if p.Column > 0 {
			s += ":" + strconv.Itoa(p.Column)
		}
	}
	return s
}
