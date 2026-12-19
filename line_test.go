package yardarm

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"
)

// nameCode is a code whose advice writes a value.
var nameCode = &Code{
	ID:      "unknown-name",
	Kind:    KindInput,
	Finding: "unknown name {name}",
	Advice:  []string{"did you mean {suggestion}?"},
	Write:   "suggestion",
}

// valueCode is a code with one value and no advice.
var valueCode = &Code{ID: "bad-value", Kind: KindInput, Finding: "bad value {value}"}

// digits returns n bytes of "0123456789" repeated, so that a cut shows which bytes it kept.
func digits(n int) string { return strings.Repeat("0123456789", n/10+1)[:n] }

func TestLineWhere(t *testing.T) {
	tests := []struct {
		place Place
		tool  string
		want  string
	}{
		{At("app.conf", 3, 1), "greet", "app.conf:3:1: input: unknown name bob; did you mean Bob? [unknown-name]"},
		{Place{File: "app.conf", Line: 3}, "greet", "app.conf:3: input: unknown name bob; did you mean Bob? [unknown-name]"},
		{InFile("app.conf"), "greet", "app.conf: input: unknown name bob; did you mean Bob? [unknown-name]"},
		{Place{File: "app.conf", Column: 4}, "greet", "app.conf: input: unknown name bob; did you mean Bob? [unknown-name]"},
		{Arg(2), "greet", "greet: input: unknown name bob; did you mean Bob? [unknown-name]"},
		{Place{Key: "server.port"}, "greet", "greet: input: unknown name bob; did you mean Bob? [unknown-name]"},
		{Place{}, "greet", "greet: input: unknown name bob; did you mean Bob? [unknown-name]"},
		{Arg(2), "", "input: unknown name bob; did you mean Bob? [unknown-name]"},
		{At("app.conf", 3, 1), "", "app.conf:3:1: input: unknown name bob; did you mean Bob? [unknown-name]"},
	}
	for _, tt := range tests {
		f := nameCode.At(tt.place, "name", "bob", "suggestion", "Bob")
		line, cut := f.Line(tt.tool)
		if line != tt.want || cut != 0 {
			t.Errorf("Line(%q) at %+v = %q, %d; want %q, 0", tt.tool, tt.place, line, cut, tt.want)
		}
		if tt.tool == "" {
			if got := f.Error(); got != tt.want {
				t.Errorf("Error() at %+v = %q, want %q", tt.place, got, tt.want)
			}
		}
	}
}

func TestLineKinds(t *testing.T) {
	for _, k := range Kinds() {
		c := &Code{ID: "some-code", Kind: k, Finding: "something happened"}
		line, _ := c.At(Place{}).Line("tool")
		if want := "tool: " + string(k) + ": something happened [some-code]"; line != want {
			t.Errorf("kind %s: line = %q, want %q", k, line, want)
		}
	}
	// No advice: no "; ".
	line, _ := TimeLimit.At(Place{}, "tool", "cfgcheck").Line("cfgcheck")
	if want := "cfgcheck: limit: time limit reached before everything was checked [time-limit]"; line != want {
		t.Errorf("line = %q, want %q", line, want)
	}
}

func TestLineCutValue(t *testing.T) {
	v := digits(300)
	line, cut := valueCode.At(Arg(1), "value", v).Line("t")
	want := "t: input: bad value " + v[:40] + "…[cut 244 bytes]…" + v[284:] + " [bad-value]"
	if line != want || cut != 1 {
		t.Errorf("line, cut = %q, %d\nwant        %q, 1", line, cut, want)
	}
	// The JSON keeps the whole value.
	if f := valueCode.At(Arg(1), "value", v); f.Finding != "bad value "+v || f.Fields["value"] != v {
		t.Errorf("the finding's data lost the whole value")
	}
}

// TestLineCutThreshold checks that a value longer than FieldBytes is cut only when the cut makes
// it shorter: from 77 bytes, where 40 + "…[cut 21 bytes]…" + 16 = 76.
func TestLineCutThreshold(t *testing.T) {
	for _, n := range []int{FieldBytes, FieldBytes + 1, 70, 76} {
		v := digits(n)
		line, cut := valueCode.At(Arg(1), "value", v).Line("t")
		if want := "t: input: bad value " + v + " [bad-value]"; line != want || cut != 0 {
			t.Errorf("%d bytes: line, cut = %q, %d; want it whole", n, line, cut)
		}
	}
	v := digits(77)
	line, cut := valueCode.At(Arg(1), "value", v).Line("t")
	if want := "t: input: bad value " + v[:40] + "…[cut 21 bytes]…" + v[61:] + " [bad-value]"; line != want || cut != 1 {
		t.Errorf("77 bytes: line, cut = %q, %d; want %q, 1", line, cut, want)
	}
}

func TestLineCutUTF8(t *testing.T) {
	tests := []struct {
		name, value, want string
	}{
		{"two-byte characters", strings.Repeat("é", 100),
			strings.Repeat("é", 20) + "…[cut 144 bytes]…" + strings.Repeat("é", 8)},
		{"three-byte characters", strings.Repeat("€", 100),
			strings.Repeat("€", 13) + "…[cut 246 bytes]…" + strings.Repeat("€", 5)},
		{"shifted by one byte", "a" + strings.Repeat("€", 100),
			"a" + strings.Repeat("€", 13) + "…[cut 246 bytes]…" + strings.Repeat("€", 5)},
		{"escapes are never split", strings.Repeat("\xff", 30) + strings.Repeat("a", 50),
			strings.Repeat(`\xff`, 10) + "…[cut 114 bytes]…" + strings.Repeat("a", 16)},
		{"an escape at the edge of the head", "abc" + strings.Repeat("\x01", 20) + strings.Repeat("z", 60),
			"abc" + strings.Repeat(`\x01`, 9) + "…[cut 88 bytes]…" + strings.Repeat("z", 16)},
	}
	for _, tt := range tests {
		line, cut := valueCode.At(Arg(1), "value", tt.value).Line("t")
		if want := "t: input: bad value " + tt.want + " [bad-value]"; line != want || cut != 1 {
			t.Errorf("%s: line, cut = %q, %d\nwant                %q, 1", tt.name, line, cut, want)
		}
		if !utf8.ValidString(line) {
			t.Errorf("%s: line is not valid UTF-8: %q", tt.name, line)
		}
	}
}

func TestLineEscapes(t *testing.T) {
	v := "a\nb\tc\rd\x1be\x00f\x7fg\xffh\u0085i\u2028j\u202ek é€日本\uFFFD"
	want := `a\nb\tc\rd\x1be\x00f\x7fg\xffh\u0085i\u2028j\u202ek` + " é€日本\uFFFD"
	line, cut := valueCode.At(At("a\nb.conf", 1, 2), "value", v).Line("t")
	if w := `a\nb.conf:1:2: input: bad value ` + want + " [bad-value]"; line != w || cut != 0 {
		t.Errorf("line, cut = %q, %d\nwant        %q, 0", line, cut, w)
	}
	line, _ = valueCode.At(Arg(1), "value", "x").Line("my\ttool")
	if w := `my\ttool: input: bad value x [bad-value]`; line != w {
		t.Errorf("line = %q, want %q", line, w)
	}
	// Templates are escaped too, should one hold a control character.
	c := &Code{ID: "c", Kind: KindNote, Finding: "two\nlines", Advice: []string{"tab\there"}}
	line, _ = c.At(Place{}).Line("t")
	if w := `t: note: two\nlines; tab\there [c]`; line != w {
		t.Errorf("line = %q, want %q", line, w)
	}
	// No line ever holds a raw control character or invalid UTF-8.
	for i := 0; i < 256; i++ {
		s := "x" + string([]byte{byte(i)}) + "y" + string(rune(i))
		line, _ := valueCode.At(At(s, 1, 1), "value", strings.Repeat(s, 30)).Line(s)
		if !utf8.ValidString(line) || strings.ContainsFunc(line, func(r rune) bool { return r < 0x20 || r >= 0x7f && r < 0xa0 }) {
			t.Errorf("byte %#x: line holds a raw control character or invalid UTF-8: %q", i, line)
		}
	}
}

func TestLineWriteNeverCut(t *testing.T) {
	s := strings.Repeat("s", 100)
	// The line fits: the value to write stays whole, even though it is longer than FieldBytes.
	line, cut := nameCode.At(Arg(1), "name", "bob", "suggestion", s).Line("t")
	if want := "t: input: unknown name bob; did you mean " + s + "? [unknown-name]"; line != want || cut != 0 {
		t.Errorf("line, cut = %q, %d; want %q, 0", line, cut, want)
	}
	// The line is too long after the first cut: the second cut takes the other value to 8 + 8
	// bytes, and the value to write stays whole.
	n := strings.Repeat("n", 100)
	f := nameCode.At(Arg(1), "name", n, "suggestion", s)
	line, cut = f.Line("t")
	want := "t: input: unknown name " + n[:8] + "…[cut 84 bytes]…" + n[:8] + "; did you mean " + s + "? [unknown-name]"
	if line != want || cut != 1 {
		t.Errorf("line, cut = %q, %d\nwant        %q, 1", line, cut, want)
	}
	if f.Write != s {
		t.Errorf("write = %q, want the whole value", f.Write)
	}
}

func TestLineSecondCut(t *testing.T) {
	c := &Code{ID: "two-values", Kind: KindInput, Finding: "the values {a} and {b} differ in the two files{c}"}
	a, b, short := strings.Repeat("a", 100), strings.Repeat("b", 100), " (30 bytes, never worth a cut)"
	line, cut := c.At(Place{}, "a", a, "b", b, "c", short).Line("t")
	want := "t: input: the values aaaaaaaa…[cut 84 bytes]…aaaaaaaa and bbbbbbbb…[cut 84 bytes]…bbbbbbbb differ in the two files" + short + " [two-values]"
	if line != want || cut != 2 {
		t.Errorf("line, cut = %q, %d\nwant        %q, 2", line, cut, want)
	}
	// With a shorter template the first cut alone fits: both values keep 40 + 16 bytes.
	c = &Code{ID: "two-values", Kind: KindInput, Finding: "values {a} and {b}"}
	line, cut = c.At(Place{}, "a", a, "b", b).Line("t")
	want = "t: input: values " + a[:40] + "…[cut 44 bytes]…" + a[:16] + " and " + b[:40] + "…[cut 44 bytes]…" + b[:16] + " [two-values]"
	if len(want) > HeadBytes {
		t.Fatalf("test case too long: %d bytes", len(want))
	}
	if line != want || cut != 2 {
		t.Errorf("line, cut = %q, %d\nwant        %q, 2", line, cut, want)
	}
}

// TestLineCutCountsFields checks that a value shown twice and cut twice counts once.
func TestLineCutCountsFields(t *testing.T) {
	flag := "--" + strings.Repeat("f", 100)
	line, cut := MissingValue.At(Arg(1), "flag", flag, "value", "N").Line("t")
	part := flag[:8] + "…[cut 86 bytes]…" + flag[94:]
	if want := "t: usage: missing value for " + part + "; write " + part + " N [missing-value]"; line != want || cut != 1 {
		t.Errorf("line, cut = %q, %d\nwant        %q, 1", line, cut, want)
	}
}

func TestLineFindingClauseCut(t *testing.T) {
	text := " is not one of the values this tool takes in this section of the file, which the manual lists with what each one means and when to use it, so read the manual first and then"
	c := &Code{ID: "long-finding", Kind: KindInput, Finding: "value {a}" + text}
	a := strings.Repeat("a", 50)
	line, cut := c.At(Place{}, "a", a).Line("t")
	clause := "value " + a[:8] + "…[cut 34 bytes]…" + a[:8] + text
	room := HeadBytes - len("t: input: ") - len(" [long-finding]") - len("…")
	want := "t: input: " + strings.TrimRight(clause[:room], " ") + "… [long-finding]"
	if line != want || cut != 1 {
		t.Errorf("line, cut = %q, %d\nwant        %q, 1", line, cut, want)
	}
	if len(line) > HeadBytes {
		t.Errorf("line is %d bytes", len(line))
	}

	// Only template text is left out: the cut still counts, so the cut line says so.
	c = &Code{ID: "long-text", Kind: KindInput, Finding: strings.Repeat("word ", 50) + "end"}
	line, cut = c.At(Place{}).Line("t")
	if len(line) > HeadBytes || !strings.HasSuffix(line, "word… [long-text]") || cut != 1 {
		t.Errorf("line, cut = %q (%d bytes), %d", line, len(line), cut)
	}

	// A value the cut leaves out counts as cut.
	c = &Code{ID: "late-value", Kind: KindInput, Finding: strings.Repeat("word ", 40) + "{late}"}
	line, cut = c.At(Place{}, "late", "x").Line("t")
	if len(line) > HeadBytes || strings.Contains(line, "x [") || cut != 1 {
		t.Errorf("line, cut = %q (%d bytes), %d", line, len(line), cut)
	}
}

// TestLineOverBudget checks a finding whose advice, value to write, place and code alone exceed
// HeadBytes: the finding clause becomes "…" and the line goes over.
func TestLineOverBudget(t *testing.T) {
	s := strings.Repeat("s", 200)
	line, cut := nameCode.At(Arg(1), "name", "bob", "suggestion", s).Line("t")
	if want := "t: input: …; did you mean " + s + "? [unknown-name]"; line != want || cut != 1 {
		t.Errorf("line, cut = %q, %d\nwant        %q, 1", line, cut, want)
	}
	// Just under the edge: the finding clause keeps what fits.
	s = strings.Repeat("s", 150)
	line, cut = nameCode.At(Arg(1), "name", "bob", "suggestion", s).Line("t")
	if want := "t: input: unknow…; did you mean " + s + "? [unknown-name]"; line != want || cut != 1 || len(line) != HeadBytes {
		t.Errorf("line, cut = %q (%d bytes), %d\nwant        %q, 1", line, len(line), cut, want)
	}
}

func TestLineDecoded(t *testing.T) {
	var f Finding
	in := `{"kind":"input","code":"unknown-key","place":{"file":"app.conf","line":3,"column":1},
		"finding":"unknown key colour","advice":"did you mean color?","write":"color","fields":{"key":"colour"}}`
	if err := json.Unmarshal([]byte(in), &f); err != nil {
		t.Fatal(err)
	}
	line, cut := f.Line("cfgcheck")
	if want := "app.conf:3:1: input: unknown key colour; did you mean color? [unknown-key]"; line != want || cut != 0 {
		t.Errorf("line, cut = %q, %d; want %q, 0", line, cut, want)
	}
	// A long decoded finding has no templates to cut values in: the end of its clause is cut.
	f.Finding = "unknown key " + strings.Repeat("k", 300)
	line, cut = f.Line("cfgcheck")
	if len(line) != HeadBytes || !strings.HasSuffix(line, "k…; did you mean color? [unknown-key]") || cut != 1 {
		t.Errorf("line, cut = %q (%d bytes), %d", line, len(line), cut)
	}
}

// TestLineFromData checks that the line says what the finding's data says, even when its fields
// were changed after it was made.
func TestLineFromData(t *testing.T) {
	f := nameCode.At(Arg(1), "name", "bob")
	f.Fields["name"] = "alice"
	if line, _ := f.Line("t"); line != "t: input: unknown name bob [unknown-name]" {
		t.Errorf("line = %q", line)
	}
}
