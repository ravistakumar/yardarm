package conf

import (
	"bytes"
	"slices"
	"strconv"
	"strings"

	"github.com/ravistakumar/yardarm"
)

// File is what CheckFile learned about one file.
type File struct {
	// Name is the file's name as the caller gave it.
	Name string `json:"file"`
	// Sections counts the section headers in the lines checked.
	Sections int `json:"sections"`
	// Keys counts the key = value lines in the lines checked.
	Keys int `json:"keys"`
	// Cut is true when the file was longer than the limit, so that only its start was checked.
	Cut bool `json:"cut,omitempty"`
}

// Check checks content, the content of the file name, and adds a finding to r for each thing
// wrong in it; each finding's place names the file as name gives it. maxBytes is the most bytes to
// check: when content is longer, Check checks only the complete lines within its first maxBytes
// bytes, skips the missing-key check, and adds a size-limit finding, so that a cut never reads as a
// refusal. A negative maxBytes checks all of content. Check returns the number of keys in the
// lines it checked.
func Check(r *yardarm.Report, name string, content []byte, maxBytes int) (keys int) {
	return CheckFile(r, name, content, maxBytes).Keys
}

// CheckFile is Check, returning what it learned about the file.
func CheckFile(r *yardarm.Report, name string, content []byte, maxBytes int) File {
	f := File{Name: name}
	if maxBytes >= 0 && len(content) > maxBytes {
		f.Cut = true
		content = completeLines(content[:maxBytes])
	}
	c := checkContent(content, !f.Cut)
	for _, is := range c.issues {
		r.Add(is.code.At(is.place(name), is.kv...))
	}
	if f.Cut {
		r.Add(yardarm.SizeLimit.At(yardarm.InFile(name), "limit", strconv.Itoa(maxBytes)+" bytes", "flag", "--max-bytes"))
	}
	f.Sections, f.Keys = c.sections, c.keys
	return f
}

// completeLines returns b up to and including its last line feed.
func completeLines(b []byte) []byte {
	i := bytes.LastIndexByte(b, '\n')
	if i < 0 {
		return nil
	}
	return b[:i+1]
}

// issue is one thing wrong in a file, before it becomes a finding.
type issue struct {
	code *yardarm.Code
	line int  // 1-based; 0 for the file as a whole
	at   span // in the line
	kv   []any
}

// place returns the issue's place in the file name.
func (is issue) place(name string) yardarm.Place {
	if is.line == 0 {
		return yardarm.InFile(name)
	}
	return yardarm.At(name, is.line, is.at.from+1).Span(is.at.to - is.at.from)
}

// parsedLine is a line with what the checker needs to know about it.
type parsedLine struct {
	n  int    // the line's number, from 1
	s  string // the line, without its line feed and carriage return
	in string // the section the line was parsed in
	l  line
}

// checker holds the findings and counts of one file.
type checker struct {
	issues   []issue
	sections int
	keys     int
	searched int // broken lines searched for a mend so far
}

// The search for a mend tries one character at every offset of a broken line. It runs on at most
// maxSearches lines of a file, each at most maxSearchLine bytes long, so that a long or very broken
// file costs no more than a few milliseconds.
const (
	maxSearches   = 20
	maxSearchLine = 512
)

// mendChars are the characters the search tries, in the order it prefers them.
var mendChars = []string{`"`, "]", "[", ",", "="}

// checkContent checks the lines of content. complete is false when content is the start of a
// longer file, so that a key further on may be in the part not read.
func checkContent(content []byte, complete bool) *checker {
	c := &checker{}
	var lines []parsedLine
	section := ""
	for i, s := range splitLines(content) {
		if i == 0 && strings.HasPrefix(s, "\ufeff") {
			s = "   " + s[3:] // a byte order mark: blank, so columns still count bytes
		}
		s = strings.TrimSuffix(s, "\r")
		l := parseLine(s, section)
		lines = append(lines, parsedLine{n: i + 1, s: s, in: section, l: l})
		if l.kind == headerLine {
			section = l.name
		}
	}

	// What the file holds, so that a suggestion never names a section or key that is already
	// there: writing it would make a duplicate.
	headers := map[string]bool{}
	keysIn := map[string]map[string]bool{}
	for _, pl := range lines {
		switch {
		case pl.l.kind == headerLine:
			headers[pl.l.name] = true
		case pl.l.kind == keyLine && pl.l.name != "":
			if keysIn[pl.in] == nil {
				keysIn[pl.in] = map[string]bool{}
			}
			keysIn[pl.in][pl.l.name] = true
		}
	}

	firstHeader := map[string]int{}       // known section -> line of its first header
	firstKey := map[string]int{}          // section.key -> line where it is first set
	suggestedSection := map[string]bool{} // sections an unknown header may have meant
	suggestedKey := map[string]bool{}     // section.key that an unknown key may have meant
	outside := map[string]bool{}          // keys set before any header
	broken := false
	section, known := "", false
	for _, pl := range lines {
		l := pl.l
		ok := l.err == nil
		if !ok {
			broken = true
			c.issues = append(c.issues, c.syntax(pl))
		}
		switch l.kind {
		case headerLine:
			c.sections++
			section, known = l.name, knownSection(l.name)
			if !known {
				sug := yardarm.Suggest(section, without(Sections(), headers))
				if sug != "" {
					suggestedSection[sug] = true
				}
				if ok {
					c.add(pl.n, l.nameAt, UnknownSection, "section", section, "suggestion", sug, "sections", Sections())
				}
				continue
			}
			if first, dup := firstHeader[section]; dup {
				if ok {
					c.add(pl.n, l.nameAt, DuplicateSection, "section", section, "first", first)
				}
				continue
			}
			firstHeader[section] = pl.n
		case keyLine:
			if l.name == "" {
				continue
			}
			c.keys++
			if section == "" {
				if ok && len(outside) == 0 {
					c.add(pl.n, l.nameAt, MissingHeader, "key", l.name, "home", homeOf(l.name), "sections", Sections())
				}
				outside[l.name] = true
				continue
			}
			if !known {
				continue // the header's finding covers its keys
			}
			path := section + "." + l.name
			if first, dup := firstKey[path]; dup {
				if ok {
					c.add(pl.n, l.nameAt, DuplicateKey, "key", l.name, "section", section, "first", first)
				}
				continue
			}
			firstKey[path] = pl.n
			k, inSchema := lookup(section, l.name)
			if !inSchema {
				sug := yardarm.Suggest(l.name, without(sectionKeys(section), keysIn[section]))
				if sug != "" {
					suggestedKey[section+"."+sug] = true
				}
				if ok {
					c.add(pl.n, l.nameAt, UnknownKey, "key", l.name, "section", section, "suggestion", sug,
						"home", homeOf(l.name), "keys", sectionKeys(section))
				}
				continue
			}
			if ok {
				c.value(pl.n, k, l.value)
			}
		}
	}

	// A broken line may hold a key the check cannot see, and a cut file may hold it further on.
	if !complete || broken {
		return c
	}
	for _, k := range schema {
		switch {
		case !k.Required, firstKey[k.Path()] > 0, suggestedKey[k.Path()], outside[k.Name],
			firstHeader[k.Section] == 0 && suggestedSection[k.Section]:
			continue
		}
		c.add(firstHeader[k.Section], span{}, MissingKey, "key", k.Name, "section", k.Section, "sample", k.Sample)
	}
	return c
}

// add adds an issue at the span at of line n.
func (c *checker) add(n int, at span, code *yardarm.Code, kv ...any) {
	c.issues = append(c.issues, issue{code: code, line: n, at: at, kv: kv})
}

// value checks the value v of key k, on line n.
func (c *checker) value(n int, k Key, v value) {
	path := k.Path()
	switch k.Type {
	case Text:
		if v.kind != textValue {
			c.wrongType(n, path, k.Type.want(), v, textFor(v))
			return
		}
		if len(k.OneOf) > 0 && !slices.Contains(k.OneOf, v.text) {
			sug := yardarm.Suggest(v.text, k.OneOf)
			if low := strings.ToLower(v.text); slices.Contains(k.OneOf, low) {
				sug = low
			}
			c.add(n, v.inner, NotOneOf, "value", v.raw, "key", path, "suggestion", sug, "choices", k.OneOf)
		}
	case Number:
		if v.kind != numberValue {
			c.wrongType(n, path, k.Type.want(), v, numberFor(v))
			return
		}
		if v.big || v.num < k.Min || v.num > k.Max {
			c.add(n, v.at, OutOfRange, "key", path, "value", v.raw, "min", k.Min, "max", k.Max)
		}
	case TextList:
		if v.kind != listValue {
			c.wrongType(n, path, k.Type.want(), v, listFor(v))
			return
		}
		for _, item := range v.items {
			if item.kind != textValue {
				c.wrongType(n, path, Text.want(), item, textFor(item))
			}
		}
	}
}

// wrongType adds a wrong-type issue for the value v of key, which takes want.
func (c *checker) wrongType(n int, key, want string, v value, suggestion string) {
	found := map[valueKind]string{textValue: "text", numberValue: "a number", listValue: "a list"}[v.kind]
	if v.kind == boolValue {
		found = v.raw
	}
	c.add(n, v.at, WrongType, "key", key, "want", want, "found", found, "suggestion", suggestion)
}

// textFor returns v written as text, when that is plain: a number or a bool in quotes, or the
// only item of a list.
func textFor(v value) string {
	switch v.kind {
	case numberValue, boolValue:
		return quote(v.raw)
	case listValue:
		if len(v.items) == 1 && v.items[0].kind == textValue {
			return v.items[0].raw
		}
	}
	return ""
}

// numberFor returns v written as a number, when v is text that holds only a number.
func numberFor(v value) string {
	if t := strings.TrimSpace(v.text); v.kind == textValue && isNumber(t) {
		return t
	}
	return ""
}

// listFor returns v written as a list of text: the one item v.
func listFor(v value) string {
	switch v.kind {
	case textValue:
		return "[" + v.raw + "]"
	case numberValue, boolValue:
		return "[" + quote(v.raw) + "]"
	}
	return ""
}

// syntax returns the issue for a line that breaks the format. When the parser names a character
// to insert, the issue offers it as the literal to write only if the line then follows the format.
// When it does not, the parser was right that one character is missing but wrong about which or
// where, as when a quote is missing before a ',': the line is searched for one character that
// mends it, nearest to where the parser stopped, and the issue says that character and its place.
// With no mend found, or for a break that no inserted character mends (an escape, a value with no
// quotes), the issue keeps the parser's words and offers no literal.
func (c *checker) syntax(pl parsedLine) issue {
	e := pl.l.err
	is := issue{code: e.code, line: pl.n, at: e.at, kv: e.kv}
	if e.insert == "" {
		return is
	}
	if mends(pl.s[:e.at.from]+e.insert+pl.s[e.at.from:], pl.in) {
		is.kv = append(slices.Clip(is.kv), "insert", e.insert)
		return is
	}
	if c.searched >= maxSearches || len(pl.s) > maxSearchLine {
		return is
	}
	c.searched++
	best, ch := -1, ""
	for off := 0; off <= len(pl.s); off++ {
		if off > 0 && pl.s[off-1] == '\\' {
			continue // a character written after a backslash is escaped, not inserted
		}
		for _, m := range mendChars {
			if (best < 0 || distance(off, e.at.from) < distance(best, e.at.from)) && mends(pl.s[:off]+m+pl.s[off:], pl.in) {
				best, ch = off, m
			}
		}
	}
	if best < 0 {
		return is
	}
	if m, ok := mended(pl, best, ch); ok {
		return m
	}
	return is
}

// mends reports whether s, a line in section, follows the format.
func mends(s, section string) bool {
	l := parseLine(s, section)
	return l.err == nil && (l.kind != headerLine || isName(l.name))
}

// mended returns the issue for the line pl, which the character ch inserted at offset off mends.
func mended(pl parsedLine, off int, ch string) (issue, bool) {
	l := parseLine(pl.s[:off]+ch+pl.s[off:], pl.in)
	key := dotted(pl.in, l.name)
	var code *yardarm.Code
	var kv []any
	switch {
	case l.kind == headerLine && ch == "]":
		code, kv = UnclosedHeader, []any{"section", l.name}
	case l.kind == headerLine && ch == "[":
		code, kv = UnopenedHeader, []any{"section", l.name}
	case l.kind == keyLine && ch == "=":
		code, kv = MissingEquals, []any{"word", l.name}
	case l.kind == keyLine && ch == "[":
		code, kv = UnopenedList, []any{"key", key}
	case l.kind == keyLine && ch == "]":
		code, kv = UnclosedList, []any{"key", key}
	case l.kind == keyLine && ch == ",":
		code, kv = MissingComma, []any{"key", key}
	case l.kind == keyLine && ch == `"` && opensText(l.value, off):
		code, kv = UnmatchedQuote, []any{"key", key}
	case l.kind == keyLine && ch == `"`:
		code, kv = UnterminatedString, []any{"key", key}
	default:
		return issue{}, false
	}
	return issue{code: code, line: pl.n, at: span{off, off}, kv: append(kv, "insert", ch)}, true
}

// opensText reports whether a text value, v or one of its items, starts at offset off.
func opensText(v value, off int) bool {
	if v.kind == textValue && v.at.from == off {
		return true
	}
	for _, item := range v.items {
		if item.kind == textValue && item.at.from == off {
			return true
		}
	}
	return false
}

// distance returns how far apart two offsets are.
func distance(a, b int) int {
	if a > b {
		return a - b
	}
	return b - a
}

// without returns the names that are not in skip, in their order.
func without(names []string, skip map[string]bool) []string {
	var out []string
	for _, n := range names {
		if !skip[n] {
			out = append(out, n)
		}
	}
	return out
}

// splitLines splits content into lines, without their line feeds. A last line feed ends the last
// line; it does not start another.
func splitLines(content []byte) []string {
	if len(content) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(content), "\n"), "\n")
}
