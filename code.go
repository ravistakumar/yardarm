package yardarm

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Code is one kind of finding a tool can report, declared once in the tool's source. Its ID is
// stable: it never changes meaning and is never renamed once published, so programs and skills
// can key on it while the words improve.
//
// Finding and Advice are templates: "{name}" stands for the value of the field name, and "{{"
// and "}}" stand for literal braces. The field "tool" is filled with the tool's name when a
// finding is added to a report and does not set it.
type Code struct {
	// ID is lower-case words of letters and digits joined by single hyphens, such as
	// "unknown-key", at most 40 bytes.
	ID string
	// Kind decides the status a finding of this code gives a run.
	Kind Kind
	// Finding is the template of what is wrong: one clause, lower case, no full stop, naming
	// the kind of error in a word such as unknown, missing, invalid, unexpected or unclosed.
	Finding string
	// Advice holds templates of what to write or do instead, each one clause with no full
	// stop. A finding uses the first template whose fields are all set; with none, it has no
	// advice. Prefer "did you mean {x}?" for a replacement and "expected '{x}'" for a short
	// insertion, at a place of Length 0: agents and message checkers read those forms.
	Advice []string
	// Write names the field whose value is the literal text to write at the finding's place,
	// replacing the place's Length bytes (or the whole argument, for a place in the command
	// line). The first Advice template must use it. Empty when the code offers no literal
	// edit.
	Write string
	// Means says, in one or two sentences for the codes page and the generated skill, what the
	// code tells about the input.
	Means string
	// Fix says, in one sentence for the codes page and the generated skill, what to do.
	Fix string
	// Example holds a sample value for every field the templates use. The codes page and the
	// skill show the finding with these values, and the tests check its line against
	// HeadBytes.
	Example map[string]any
}

// At returns a finding of code c at place p. kv holds the fields as pairs of a name and a value,
// in the manner of log/slog: At(p, "key", "colour", "suggestion", "color"). A value should be a
// string, a number, a bool or a []string. A field is set when it is present and is not "", nil or
// an empty slice.
//
// A field that a template uses and kv does not set renders as nothing, and an advice template
// that uses it is passed over. So a misspelled field name is not reported: the finding reads
// "unknown key " with nothing after it. A test that compares the finding's line finds it.
func (c *Code) At(p Place, kv ...any) Finding {
	return c.finding(p, addFields(nil, kv, "Code.At"))
}

// Fields returns the names of the fields that c's templates use, in the order of first use,
// Finding first.
func (c *Code) Fields() []string {
	var names []string
	for _, t := range append([]string{c.Finding}, c.Advice...) {
		parts, _ := parseTemplate(t)
		for _, p := range parts {
			if p.field != "" && !slices.Contains(names, p.field) {
				names = append(names, p.field)
			}
		}
	}
	return names
}

// Catalog is the list of codes a tool can report. The codes page and the generated skill are
// made from it, and its tests check it. A tool builds its catalog once, as its package is
// loaded, and only reads it afterwards: a Catalog has no lock, so nothing may add to it while
// another goroutine uses it. The zero Catalog is an empty catalog for a tool with no name.
type Catalog struct {
	tool  string
	codes []*Code
	byID  map[string]*Code
}

// NewCatalog returns an empty catalog for the tool named tool.
func NewCatalog(tool string) *Catalog {
	return &Catalog{tool: tool, byID: map[string]*Code{}}
}

// Add puts a copy of code in the catalog and returns it; the copy has its own Advice and Example.
// It panics when the ID is not well formed or is already in the catalog: both are mistakes in
// the source, and the first test that loads the package finds them.
func (c *Catalog) Add(code Code) *Code {
	code.Advice = slices.Clone(code.Advice)
	code.Example = maps.Clone(code.Example)
	p := &code
	c.put(p)
	return p
}

// Use puts codes declared elsewhere, such as the kit's own UnknownFlag, in the catalog, so that
// its page and skill list them too. It panics as Add does.
func (c *Catalog) Use(codes ...*Code) *Catalog {
	for _, p := range codes {
		c.put(p)
	}
	return c
}

func (c *Catalog) put(p *Code) {
	if !validID(p.ID) {
		panic("yardarm: code ID " + strconv.Quote(p.ID) + " is not lower-case words joined by hyphens of at most 40 bytes")
	}
	if _, dup := c.byID[p.ID]; dup {
		panic("yardarm: code ID " + strconv.Quote(p.ID) + " is in the catalog of " + c.tool + " twice")
	}
	if c.byID == nil {
		c.byID = map[string]*Code{} // a zero Catalog
	}
	c.byID[p.ID] = p
	c.codes = append(c.codes, p)
}

// Tool returns the name of the tool the catalog belongs to.
func (c *Catalog) Tool() string { return c.tool }

// Codes returns the codes in the order they were added.
func (c *Catalog) Codes() []*Code { return append([]*Code(nil), c.codes...) }

// Lookup returns the code with the given ID.
func (c *Catalog) Lookup(id string) (*Code, bool) {
	p, ok := c.byID[id]
	return p, ok
}

// Problems checks every code in the catalog and returns one line per problem, or nil. It checks
// that each kind is valid; that the templates are well formed and do not begin with a capital
// letter or end in a full stop; that Write names a field the first advice template uses; that
// Means and Fix are written; and that Example sets every field the templates use.
func (c *Catalog) Problems() []string {
	var problems []string
	for _, code := range c.codes {
		for _, p := range code.problems() {
			problems = append(problems, code.ID+": "+p)
		}
	}
	return problems
}

// problems returns what is wrong with c, one item per problem.
func (c *Code) problems() []string {
	var problems []string
	if !c.Kind.Valid() {
		problems = append(problems, fmt.Sprintf("kind %q is not one of the kinds", c.Kind))
	}
	check := func(name, t string) {
		if t == "" {
			problems = append(problems, name+" is empty")
			return
		}
		if _, err := parseTemplate(t); err != nil {
			problems = append(problems, name+" is malformed: "+err.Error())
		}
		if r, _ := utf8.DecodeRuneInString(t); unicode.IsUpper(r) {
			problems = append(problems, name+" starts with a capital letter")
		}
		if strings.HasSuffix(t, ".") {
			problems = append(problems, name+" ends in a full stop")
		}
		if strings.ContainsFunc(t, unicode.IsControl) {
			problems = append(problems, name+" holds a control character")
		}
		if !utf8.ValidString(t) {
			problems = append(problems, name+" is not valid UTF-8")
		}
	}
	check("Finding", c.Finding)
	for i, a := range c.Advice {
		check(fmt.Sprintf("Advice[%d]", i), a)
	}
	if c.Write != "" {
		if len(c.Advice) == 0 {
			problems = append(problems, "Write names "+c.Write+", but there is no advice")
		} else if parts, _ := parseTemplate(c.Advice[0]); !usesField(parts, c.Write) {
			problems = append(problems, "Write names "+c.Write+", which Advice[0] does not use")
		}
	}
	if strings.TrimSpace(c.Means) == "" {
		problems = append(problems, "Means is empty")
	}
	if strings.TrimSpace(c.Fix) == "" {
		problems = append(problems, "Fix is empty")
	}
	for _, name := range c.Fields() {
		// The report fills tool, and a page uses the catalog's tool name.
		if name != "tool" && fieldValue(c.Example[name]) == nil {
			problems = append(problems, "Example has no value for "+name)
		}
	}
	return problems
}

// validID reports whether id is lower-case words of letters and digits joined by single
// hyphens, at most 40 bytes, starting with a letter.
func validID(id string) bool {
	if id == "" || len(id) > 40 || id[0] < 'a' || id[0] > 'z' {
		return false
	}
	prev := byte(0)
	for i := 0; i < len(id); i++ {
		b := id[i]
		switch {
		case b >= 'a' && b <= 'z', b >= '0' && b <= '9':
		case b == '-':
			if prev == '-' || i == len(id)-1 {
				return false
			}
		default:
			return false
		}
		prev = b
	}
	return true
}
