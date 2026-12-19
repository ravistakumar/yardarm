package conf

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/ravistakumar/yardarm"
)

// The format, one line at a time:
//
//	line    := blank | comment | header | key
//	comment := "#" anything
//	header  := "[" name "]"
//	key     := name "=" value
//	value   := text | number | "true" | "false" | list
//	text    := '"' { any byte but '"' and '\' | '\"' | '\\' } '"'
//	number  := [ "-" ] digit { digit }
//	list    := "[" [ text { "," text } ] "]"
//	name    := { letter | digit | "_" | "-" }, at least one
//
// Spaces and tabs may stand around every part. A list takes one line, and a comment a line of its
// own: "#" after a value is text after the value.

// lineKind says what a line is.
type lineKind int

const (
	blankLine   lineKind = iota // nothing but spaces and tabs
	commentLine                 // starts with "#"
	headerLine                  // a section header, perhaps broken
	keyLine                     // a key = value line, perhaps broken
	otherLine                   // none of these: a broken line with no "="
)

// span is a part of a line, as byte offsets: from is the first byte, to is one past the last. A
// span with from == to is a point, where text would be inserted.
type span struct{ from, to int }

// valueKind says what a value is.
type valueKind int

const (
	noValue valueKind = iota
	textValue
	numberValue
	boolValue
	listValue
)

// value is a value as a line writes it.
type value struct {
	kind  valueKind
	at    span    // the whole value, quotes and brackets included
	raw   string  // the value as written
	text  string  // textValue: the text, escapes undone
	inner span    // textValue: the text between the quotes, as written
	num   int64   // numberValue: the number
	big   bool    // numberValue: too large or too small for num
	items []value // listValue: the items
}

// line is one line of a file, parsed. A line that breaks the format still says what it can: the
// section of a broken header and the key of a broken key line, so that the lines after it are read
// as they were meant.
type line struct {
	kind   lineKind
	name   string // headerLine: the section; keyLine: the key
	nameAt span
	value  value        // keyLine: the value
	err    *syntaxError // the first place where the line breaks the format, or nil
}

// syntaxError says where a line breaks the format and what the finding says.
type syntaxError struct {
	code *yardarm.Code
	at   span
	// insert is the character that, written at at.from, should mend the line. The checker
	// writes it in the advice only once it has checked that the mended line follows the format.
	insert string
	kv     []any // the finding's fields, the insert field aside
}

// parseLine parses one line, without its line feed. section is the section the line is in, for
// the key names that findings give ("server.port").
func parseLine(s, section string) line {
	s = strings.TrimSuffix(s, "\r")
	i := skipBlank(s, 0)
	if i == len(s) {
		return line{kind: blankLine}
	}
	switch s[i] {
	case '#':
		return line{kind: commentLine}
	case '[':
		return parseHeader(s, i)
	}
	eq := strings.IndexByte(s, '=')
	if eq < 0 {
		return parseOther(s, i)
	}
	return parseKey(s, i, eq, section)
}

// parseHeader parses a line whose first byte after the indent, at i, is '['.
func parseHeader(s string, i int) line {
	l := line{kind: headerLine}
	end := strings.IndexByte(s[i+1:], ']')
	if end < 0 {
		from, to := trimSpan(s, i+1, len(s))
		l.name, l.nameAt = s[from:to], span{from, to}
		at := to
		if from == to {
			at = i + 1
		}
		l.err = &syntaxError{code: UnclosedHeader, at: span{at, at}, insert: "]", kv: []any{"section", l.name}}
		return l
	}
	end += i + 1
	from, to := trimSpan(s, i+1, end)
	l.name, l.nameAt = s[from:to], span{from, to}
	if r := skipBlank(s, end+1); r < len(s) {
		rf, rt := trimSpan(s, r, len(s))
		l.err = &syntaxError{code: UnexpectedText, at: span{rf, rt},
			kv: []any{"text", s[rf:rt], "where", "after header [" + l.name + "]", "hint", hint(s[rf:rt])}}
	}
	return l
}

// parseOther parses a line that has no '=' and does not start with '[' or '#'. A line that ends
// with ']' after a name is a header that lost its '['; any other line lost its '='.
func parseOther(s string, i int) line {
	from, to := trimSpan(s, i, len(s))
	if s[to-1] == ']' {
		nf, nt := trimSpan(s, from, to-1)
		if nf < nt && isName(s[nf:nt]) {
			return line{kind: headerLine, name: s[nf:nt], nameAt: span{nf, nt},
				err: &syntaxError{code: UnopenedHeader, at: span{from, from}, insert: "[", kv: []any{"section", s[nf:nt]}}}
		}
	}
	w := wordEnd(s, from)
	return line{kind: otherLine,
		err: &syntaxError{code: MissingEquals, at: span{w, w}, insert: "=", kv: []any{"word", s[from:w]}}}
}

// parseKey parses a line whose first '=' is at eq; i is the first byte after the indent.
func parseKey(s string, i, eq int, section string) line {
	l := line{kind: keyLine}
	kf, kt := trimSpan(s, i, eq)
	if kf == kt {
		l.err = &syntaxError{code: EmptyKey, at: span{i, i}}
		return l
	}
	we := wordEnd(s, kf)
	if we > kt {
		we = kt
	}
	if !isName(s[kf:we]) {
		l.err = &syntaxError{code: InvalidKey, at: span{kf, we}, kv: []any{"key", s[kf:we]}}
		return l
	}
	l.name, l.nameAt = s[kf:we], span{kf, we}
	key := dotted(section, l.name)
	if we < kt {
		rf := skipBlank(s, we)
		l.err = &syntaxError{code: UnexpectedText, at: span{rf, kt},
			kv: []any{"text", s[rf:kt], "where", "after key " + key, "hint", "a key is one word right before '='"}}
		return l
	}
	k, _ := lookup(section, l.name)
	p := valueParser{s: s, key: key, want: k.Type.want()}
	l.value, l.err = p.value(eq + 1)
	return l
}

// valueParser parses the value of one key line.
type valueParser struct {
	s    string
	key  string // the key as findings name it
	want string // what the key takes, as findings say it
}

// value parses the value that starts after the blanks at from.
func (p valueParser) value(from int) (value, *syntaxError) {
	s := p.s
	j := skipBlank(s, from)
	if j == len(s) {
		return value{}, &syntaxError{code: EmptyValue, at: span{from, from}, kv: []any{"key", p.key, "want", p.want}}
	}
	switch s[j] {
	case '"':
		v, end, err := p.text(j)
		if err != nil {
			return v, err
		}
		return p.after(v, end)
	case '[':
		return p.list(j)
	}
	e := wordEnd(s, j)
	if v, ok := word(s, j, e); ok {
		return p.after(v, e)
	}
	rf, rt := trimSpan(s, j, len(s))
	if strings.IndexByte(s[rf:rt], '"') >= 0 {
		return value{}, &syntaxError{code: UnmatchedQuote, at: span{j, j}, insert: `"`, kv: []any{"key", p.key}}
	}
	return value{}, p.literal(rf, rt)
}

// after checks that nothing but blanks follows the value v, which ends at end.
func (p valueParser) after(v value, end int) (value, *syntaxError) {
	s := p.s
	r := skipBlank(s, end)
	if r == len(s) {
		return v, nil
	}
	rf, rt := trimSpan(s, r, len(s))
	if v.kind == textValue && s[rt-1] == ']' && (s[rf] == ',' || rt-rf == 1) {
		// "a", "b"] or "a"]: a list that lost its '['.
		return v, &syntaxError{code: UnopenedList, at: span{v.at.from, v.at.from}, insert: "[", kv: []any{"key", p.key}}
	}
	return v, &syntaxError{code: UnexpectedText, at: span{rf, rt},
		kv: []any{"text", s[rf:rt], "where", "after the value of " + p.key, "hint", hint(s[rf:rt])}}
}

// text parses the text value whose opening quote is at j, and returns it with the offset just
// past its closing quote.
func (p valueParser) text(j int) (value, int, *syntaxError) {
	s := p.s
	var b strings.Builder
	var bad *syntaxError
	for k := j + 1; k < len(s); {
		switch s[k] {
		case '"':
			v := value{kind: textValue, at: span{j, k + 1}, raw: s[j : k+1], text: b.String(), inner: span{j + 1, k}}
			return v, k + 1, bad
		case '\\':
			if k+1 < len(s) && (s[k+1] == '"' || s[k+1] == '\\') {
				b.WriteByte(s[k+1])
				k += 2
				continue
			}
			n := 1
			if k+1 < len(s) {
				_, size := utf8.DecodeRuneInString(s[k+1:])
				n += size
			}
			if bad == nil {
				bad = &syntaxError{code: InvalidEscape, at: span{k, k + n}, kv: []any{"escape", s[k : k+n], "key", p.key}}
			}
			b.WriteString(s[k : k+n])
			k += n
		default:
			b.WriteByte(s[k])
			k++
		}
	}
	if bad != nil {
		return value{}, len(s), bad
	}
	_, end := trimSpan(s, j, len(s))
	return value{}, len(s), &syntaxError{code: UnterminatedString, at: span{end, end}, insert: `"`, kv: []any{"key", p.key}}
}

// list parses the list whose '[' is at j.
func (p valueParser) list(j int) (value, *syntaxError) {
	s := p.s
	v := value{kind: listValue}
	needItem := true // after '[' or ','
	last := j + 1    // just past the last part read: '[', an item or ','
	comma := -1      // the offset of the last ','
	for k := skipBlank(s, j+1); ; k = skipBlank(s, k) {
		if k == len(s) {
			return v, &syntaxError{code: UnclosedList, at: span{last, last}, insert: "]", kv: []any{"key", p.key}}
		}
		c := s[k]
		if !needItem {
			switch c {
			case ',':
				comma, last, needItem = k, k+1, true
				k++
			case ']':
				v.at = span{j, k + 1}
				v.raw = s[j : k+1]
				return p.after(v, k+1)
			default:
				return v, &syntaxError{code: MissingComma, at: span{last, last}, insert: ",", kv: []any{"key", p.key}}
			}
			continue
		}
		switch c {
		case ']':
			if len(v.items) == 0 && comma < 0 {
				v.at = span{j, k + 1}
				v.raw = s[j : k+1]
				return p.after(v, k+1)
			}
			return v, &syntaxError{code: UnexpectedText, at: span{comma, comma + 1}, kv: []any{"text", ",", "where", "before ']' in " + p.key}}
		case ',':
			return v, &syntaxError{code: UnexpectedText, at: span{k, k + 1}, kv: []any{"text", ",", "where", "with no item before it in " + p.key}}
		case '"':
			item, end, err := p.text(k)
			if err != nil {
				return v, err
			}
			v.items = append(v.items, item)
			k, last, needItem = end, end, false
			continue
		}
		e := k
		for e < len(s) && s[e] != ' ' && s[e] != '\t' && s[e] != ',' && s[e] != ']' {
			e++
		}
		item, ok := word(s, k, e)
		switch {
		case ok:
			v.items = append(v.items, item)
			k, last, needItem = e, e, false
		case strings.IndexByte(s[k:e], '"') >= 0:
			return v, &syntaxError{code: UnmatchedQuote, at: span{k, k}, insert: `"`, kv: []any{"key", p.key}}
		default:
			ip := valueParser{s: s, key: p.key, want: Text.want()}
			return v, ip.literal(k, e)
		}
	}
}

// literal returns the finding for the value s[from:to], which is not a value of any type. When the
// key takes text, or a list of text, it suggests the value in quotes, or in a list.
func (p valueParser) literal(from, to int) *syntaxError {
	w := p.s[from:to]
	sug := ""
	switch p.want {
	case Text.want(), "a value":
		sug = quote(w)
	case TextList.want():
		sug = "[" + quote(w) + "]"
	}
	return &syntaxError{code: InvalidLiteral, at: span{from, to},
		kv: []any{"value", w, "key", p.key, "suggestion", sug, "want", p.want}}
}

// hint returns the advice for unexpected text after a header or a value: a comment needs a line
// of its own, since "#" starts a comment only at the start of a line.
func hint(text string) string {
	if strings.HasPrefix(text, "#") {
		return "a comment takes a line of its own"
	}
	return ""
}

// word returns the value s[from:to] when it is a number, true or false.
func word(s string, from, to int) (value, bool) {
	w := s[from:to]
	switch {
	case w == "true" || w == "false":
		return value{kind: boolValue, at: span{from, to}, raw: w, text: w}, true
	case isNumber(w):
		n, err := strconv.ParseInt(w, 10, 64)
		return value{kind: numberValue, at: span{from, to}, raw: w, text: w, num: n, big: err != nil}, true
	}
	return value{}, false
}

// isNumber reports whether w is a whole number: an optional '-', then one or more digits.
func isNumber(w string) bool {
	w = strings.TrimPrefix(w, "-")
	if w == "" {
		return false
	}
	for i := 0; i < len(w); i++ {
		if w[i] < '0' || w[i] > '9' {
			return false
		}
	}
	return true
}

// isName reports whether w is a section or key name: letters, digits, '_' and '-'.
func isName(w string) bool {
	if w == "" {
		return false
	}
	for i := 0; i < len(w); i++ {
		b := w[i]
		if !(b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '_' || b == '-') {
			return false
		}
	}
	return true
}

// quote returns w as a text value: in double quotes, with '"' and '\' escaped.
func quote(w string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	return `"` + r.Replace(w) + `"`
}

// dotted returns the key as findings name it: "section.key", or the key alone outside a section.
func dotted(section, key string) string {
	if section == "" {
		return key
	}
	return section + "." + key
}

// skipBlank returns the offset of the first byte at or after i that is not a space or a tab.
func skipBlank(s string, i int) int {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return i
}

// wordEnd returns the offset of the first space or tab at or after i, or len(s).
func wordEnd(s string, i int) int {
	for i < len(s) && s[i] != ' ' && s[i] != '\t' {
		i++
	}
	return i
}

// trimSpan returns s[from:to] without the spaces and tabs at either end, as a span.
func trimSpan(s string, from, to int) (int, int) {
	from = skipBlank(s[:to], from)
	for to > from && (s[to-1] == ' ' || s[to-1] == '\t') {
		to--
	}
	return from, to
}
