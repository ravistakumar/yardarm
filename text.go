package yardarm

import (
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// maxLines is the most finding lines the text form writes; the cut line counts the rest.
const maxLines = 20

// ellipsis replaces the end of a clause that was cut.
const ellipsis = "…"

// A unit is the smallest piece of text a cut keeps or drops whole: one printable character as it
// is, or the escape of one control character or one byte that is not valid UTF-8. Cuts fall
// between units, so a cut never splits a character or an escape.

// nextUnit returns the size in s of the unit at the start of s (s is not empty) and its text in a
// line: the unit itself, or its escape. Text never carries a raw control character or invalid
// UTF-8: "\n", "\r" and "\t" are written so; any other control byte and any byte that is not
// valid UTF-8 as "\xNN"; a C1 control character, the line and paragraph separators and the
// bidirectional formatting characters, which can change how a line reads, as "\uNNNN".
func nextUnit(s string) (size int, text string) {
	c := s[0]
	if c < utf8.RuneSelf {
		switch {
		case c == '\n':
			return 1, `\n`
		case c == '\r':
			return 1, `\r`
		case c == '\t':
			return 1, `\t`
		case c < 0x20 || c == 0x7f:
			return 1, escapeByte(c)
		}
		return 1, s[:1]
	}
	r, size := utf8.DecodeRuneInString(s)
	if r == utf8.RuneError && size == 1 {
		return 1, escapeByte(c)
	}
	if escapedRune(r) {
		return size, `\u` + hex(uint64(r), 4)
	}
	return size, s[:size]
}

// escapedRune reports whether text writes r, a valid character outside ASCII, as an escape.
func escapedRune(r rune) bool {
	switch {
	case unicode.IsControl(r): // C1 controls
		return true
	case r == 0x2028 || r == 0x2029: // line and paragraph separators
		return true
	case r == 0x061c || r == 0x200e || r == 0x200f || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069:
		return true // bidirectional formatting characters
	}
	return false
}

func escapeByte(c byte) string { return `\x` + hex(uint64(c), 2) }

// hex returns v in lower-case hexadecimal, padded with zeros to width digits.
func hex(v uint64, width int) string {
	s := strconv.FormatUint(v, 16)
	if len(s) < width {
		s = strings.Repeat("0", width-len(s)) + s
	}
	return s
}

// plainASCII reports whether s is printable ASCII only, which text writes as it is.
func plainASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c < 0x20 || c >= 0x7f {
			return false
		}
	}
	return true
}

// escape returns s as a line of text holds it, with control characters and invalid UTF-8
// escaped.
func escape(s string) string {
	if plainASCII(s) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		size, t := nextUnit(s[i:])
		b.WriteString(t)
		i += size
	}
	return b.String()
}

// escapedLen returns len(escape(s)).
func escapedLen(s string) int {
	if plainASCII(s) {
		return len(s)
	}
	n := 0
	for i := 0; i < len(s); {
		size, t := nextUnit(s[i:])
		n += len(t)
		i += size
	}
	return n
}

// escapedPrefix returns the longest start of s's escaped text, ending between units, that takes
// at most limit bytes.
func escapedPrefix(s string, limit int) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		size, t := nextUnit(s[i:])
		if b.Len()+len(t) > limit {
			break
		}
		b.WriteString(t)
		i += size
	}
	return b.String()
}

// cutMarker returns the mark that stands for n bytes left out of a value.
func cutMarker(n int) string {
	unit := " bytes]"
	if n == 1 {
		unit = " byte]"
	}
	return ellipsis + "[cut " + strconv.Itoa(n) + unit + ellipsis
}

// cutMiddle finds where to cut the middle out of s: s[:hi] is the longest start whose escaped
// text takes at most head bytes, s[ti:] the longest end whose escaped text takes at most tail
// bytes, and n the number of escaped bytes between them. ok is false when the cut would not make
// the text shorter.
func cutMiddle(s string, head, tail int) (hi, ti, n int, ok bool) {
	total := escapedLen(s)
	hb, tb := 0, 0 // escaped bytes of s[:hi] and s[ti:]
	ti = -1
	e := 0 // escaped bytes of s[:i]
	for i := 0; ; {
		if e <= head {
			hi, hb = i, e
		}
		if ti < 0 && total-e <= tail {
			ti, tb = i, total-e
		}
		if i == len(s) {
			break
		}
		size, t := nextUnit(s[i:])
		i += size
		e += len(t)
	}
	if ti < hi {
		return 0, 0, 0, false
	}
	n = total - hb - tb
	if hb+len(cutMarker(n))+tb >= total {
		return 0, 0, 0, false
	}
	return hi, ti, n, true
}

// A piece is a part of a clause of a finding line: template text, or a field's value.
type piece struct {
	text  string // raw text, escaped when the line is written
	field string // the field's name, when the text is its value
	whole bool   // the value is never cut: it is the value to write
}

// A seg is a part of a clause as a line writes it: raw text, which is escaped and may be cut
// between units, or a cut marker, which is kept or left out whole.
type seg struct {
	raw    string
	marker string
	field  string // the field the segment shows, or ""
}

func (s seg) text() string {
	if s.marker != "" {
		return s.marker
	}
	return escape(s.raw)
}

func segsText(segs []seg) string {
	var b strings.Builder
	for _, s := range segs {
		b.WriteString(s.text())
	}
	return b.String()
}

// cutLevels is how many cuts of field values Line tries.
const cutLevels = 2

// cutLevel returns the cut of field values Line tries at level: a value whose text is longer than
// over bytes keeps its first head and last tail bytes.
func cutLevel(level int) (over, head, tail int) {
	if level == 0 {
		return FieldBytes, 40, 16 // every line: a value longer than FieldBytes
	}
	return 0, 8, 8 // the line is still too long: every value
}

// cutClause returns the segments of a clause with its values cut as level says, and adds the
// names of the fields it cut to cut. A value is cut only when the cut makes its text shorter.
func cutClause(ps []piece, level int, cut map[string]bool) []seg {
	over, head, tail := cutLevel(level)
	segs := make([]seg, 0, len(ps))
	for _, p := range ps {
		if p.field == "" || p.whole || escapedLen(p.text) <= over {
			segs = append(segs, seg{raw: p.text, field: p.field})
			continue
		}
		hi, ti, n, ok := cutMiddle(p.text, head, tail)
		if !ok {
			segs = append(segs, seg{raw: p.text, field: p.field})
			continue
		}
		segs = append(segs,
			seg{raw: p.text[:hi], field: p.field},
			seg{marker: cutMarker(n), field: p.field},
			seg{raw: p.text[ti:], field: p.field})
		cut[p.field] = true
	}
	return segs
}

// truncateSegs returns the text of segs cut at its end to fit limit bytes, with "…" in place of
// what was left out, and the fields whose text lost bytes. When the whole text fits, it is
// returned as it is.
func truncateSegs(segs []seg, limit int) (text string, lost []string, cut bool) {
	if whole := segsText(segs); len(whole) <= limit {
		return whole, nil, false
	}
	room := limit - len(ellipsis)
	var b strings.Builder
	stop := len(segs)
segments:
	for i, s := range segs {
		if s.marker != "" {
			if b.Len()+len(s.marker) > room {
				stop = i
				break
			}
			b.WriteString(s.marker)
			continue
		}
		for j := 0; j < len(s.raw); {
			size, t := nextUnit(s.raw[j:])
			if b.Len()+len(t) > room {
				stop = i
				break segments
			}
			b.WriteString(t)
			j += size
		}
	}
	for _, s := range segs[stop:] {
		if s.field != "" && !slices.Contains(lost, s.field) {
			lost = append(lost, s.field)
		}
	}
	return strings.TrimRight(b.String(), " ") + ellipsis, lost, true
}

// pieces returns the clauses of f's line: from the code's templates, so that values can be cut,
// when f was made from a code and its text is still what the templates render; otherwise from
// its Finding and Advice as they are, as for a finding decoded from JSON.
func (f Finding) pieces() (finding, advice []piece) {
	if c := f.code; c != nil {
		fparts, _ := parseTemplate(c.Finding)
		aparts := c.chosenAdvice(f.Fields)
		if renderParts(fparts, f.Fields) == f.Finding && renderParts(aparts, f.Fields) == f.Advice {
			return toPieces(fparts, f.Fields, c.Write), toPieces(aparts, f.Fields, c.Write)
		}
	}
	finding = []piece{{text: f.Finding}}
	if f.Advice != "" {
		advice = []piece{{text: f.Advice}}
	}
	return finding, advice
}

func toPieces(parts []tmplPart, fields map[string]any, write string) []piece {
	ps := make([]piece, 0, len(parts))
	for _, p := range parts {
		if p.field == "" {
			ps = append(ps, piece{text: p.text})
		} else {
			ps = append(ps, piece{text: valueText(fields[p.field]), field: p.field, whole: write != "" && p.field == write})
		}
	}
	return ps
}

// line renders f as one line of text for the tool named tool; see Finding.Line.
func (f Finding) line(tool string) (string, int) {
	where := f.Place.String()
	if where == "" {
		where = tool
	}
	head := ""
	if where != "" {
		head = escape(where) + ": "
	}
	head += escape(string(f.Kind)) + ": "
	tail := " [" + escape(f.Code) + "]"
	fp, ap := f.pieces()

	join := func(finding string, advice []seg) string {
		a := segsText(advice)
		if a == "" {
			return head + finding + tail
		}
		return head + finding + "; " + a + tail
	}
	var (
		fsegs, asegs []seg
		cut          map[string]bool
	)
	for level := 0; level < cutLevels; level++ {
		cut = map[string]bool{}
		fsegs, asegs = cutClause(fp, level, cut), cutClause(ap, level, cut)
		if l := join(segsText(fsegs), asegs); len(l) <= HeadBytes {
			return l, len(cut)
		}
	}
	// The values are cut and the line is still too long: cut the end of the finding clause.
	room := HeadBytes - len(join("", asegs))
	text, lost, truncated := truncateSegs(fsegs, room)
	n := len(cut)
	if truncated {
		extra := 0
		for _, name := range lost {
			if !cut[name] {
				extra++
			}
		}
		if extra == 0 && n == 0 {
			extra = 1 // only template text was left out; the cut line must still say so
		}
		n += extra
	}
	return join(text, asegs), n
}

// fitLine returns prefix + the escaped text of body + fixed + suffix, with the end of body cut
// and marked "…" when the whole would be longer than HeadBytes. The line is longer than HeadBytes
// only when prefix, fixed and suffix alone leave no room.
func fitLine(prefix, body, fixed, suffix string) string {
	line := prefix + escape(body) + fixed + suffix
	if len(line) <= HeadBytes {
		return line
	}
	room := HeadBytes - len(prefix) - len(fixed) - len(suffix) - len(ellipsis)
	return prefix + strings.TrimRight(escapedPrefix(body, room), " ") + ellipsis + fixed + suffix
}

// count returns "1 thing" or "N things".
func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

// kindRank returns k's place in Kinds, or len(Kinds()) for a kind that is not valid.
func kindRank(k Kind) int {
	for i, c := range Kinds() {
		if k == c {
			return i
		}
	}
	return len(Kinds())
}

// toolPrefix returns "TOOL: ", which starts the last line and the cut line, or "" for a tool
// with no name.
func toolPrefix(name string) string {
	if name == "" {
		return ""
	}
	return escape(name) + ": "
}

// lastLine returns the last line of the text form of the snapshot.
func (s *snapshot) lastLine() string {
	prefix := toolPrefix(s.tool.Name) + s.status.Phrase() + ": "
	suffix := " (exit " + strconv.Itoa(int(s.status)) + ")"
	var body, fixed string
	switch s.status {
	case Done:
		body = s.summary
		if body == "" {
			body = "no findings"
		}
		if k := s.countKinds(KindNote); k > 0 {
			fixed = "; " + count(k, "note", "notes")
		}
	case Refused:
		// No place: a file name is input and can hold any word, such as "ok" or "done", and the
		// last line's words must agree with the exit status. The first finding line has the place.
		first, n := s.deciding(KindInput, KindConflict)
		body = count(n, "finding", "findings") + "; first: " + first.Code
	case Usage:
		first, n := s.deciding(KindUsage)
		body = count(n, "finding", "findings") + "; first: " + first.Code
	case CouldNotTell:
		first, n := s.deciding(KindLimit, KindUnavailable, KindInternal)
		body = first.Code
		if n > 1 {
			body += " and " + strconv.Itoa(n-1) + " more"
		}
		fixed = "; nothing was found wrong"
	}
	return fitLine(prefix, body, fixed, suffix)
}

// countKinds returns how many findings are of the given kinds.
func (s *snapshot) countKinds(kinds ...Kind) int {
	_, n := s.deciding(kinds...)
	return n
}

// deciding returns the first finding of the given kinds, in the order the text renders them, and
// how many there are.
func (s *snapshot) deciding(kinds ...Kind) (first Finding, n int) {
	for _, f := range s.findings {
		if slices.Contains(kinds, f.Kind) {
			if n == 0 {
				first = f
			}
			n++
		}
	}
	return first, n
}

// cutLine returns the line that says what the text left out and where the whole is.
func (s *snapshot) cutLine(values, hidden int) string {
	var what []string
	if values > 0 {
		what = append(what, count(values, "value shortened", "values shortened"))
	}
	if hidden > 0 {
		what = append(what, count(hidden, "finding not shown", "findings not shown"))
	}
	whole := s.tool.Whole
	if whole == "" {
		whole = "the JSON report has all of it"
	}
	return fitLine(toolPrefix(s.tool.Name)+"cut: "+strings.Join(what, " and ")+"; ", whole, "", "")
}

// text returns the text form of the snapshot: at most maxLines finding lines, the cut line when
// anything was cut or left out, and the last line.
func (s *snapshot) text() string {
	var b strings.Builder
	shown := s.findings
	if len(shown) > maxLines {
		shown = shown[:maxLines]
	}
	values := 0
	for _, f := range shown {
		l, n := f.Line(s.tool.Name)
		values += n
		b.WriteString(l)
		b.WriteByte('\n')
	}
	if hidden := len(s.findings) - len(shown); values > 0 || hidden > 0 {
		b.WriteString(s.cutLine(values, hidden))
		b.WriteByte('\n')
	}
	b.WriteString(s.lastLine())
	b.WriteByte('\n')
	return b.String()
}

func (s *snapshot) writeText(w io.Writer) error {
	_, err := io.WriteString(w, s.text())
	return err
}
