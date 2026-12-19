package yardarm

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestTemplateParse(t *testing.T) {
	tests := []struct {
		template string
		parts    []tmplPart
		err      string // a part of the error, or "" for none
	}{
		{"", nil, ""},
		{"unknown key {key}", []tmplPart{{text: "unknown key "}, {field: "key"}}, ""},
		{"{a}{b_2}", []tmplPart{{field: "a"}, {field: "b_2"}}, ""},
		{"{{literal}}", []tmplPart{{text: "{literal}"}}, ""},
		{"a {{{x}}} b", []tmplPart{{text: "a {"}, {field: "x"}, {text: "} b"}}, ""},
		{"expected '{{'", []tmplPart{{text: "expected '{'"}}, ""},
		{"a { b", []tmplPart{{text: "a { b"}}, "the { at byte 3 is not closed"},
		{"a } b", []tmplPart{{text: "a } b"}}, "the } at byte 3 closes nothing"},
		{"x {Key}", []tmplPart{{text: "x {Key}"}}, `"{Key}" is not a field`},
		{"{1x}", []tmplPart{{text: "{1x}"}}, `"{1x}" is not a field`},
		{"{a b}", []tmplPart{{text: "{a b}"}}, `"{a b}" is not a field`},
		{"{}", []tmplPart{{text: "{}"}}, `"{}" is not a field`},
		{"{a{b}", []tmplPart{{text: "{a"}, {field: "b"}}, `"{a{b}" is not a field`},
	}
	for _, tt := range tests {
		parts, err := parseTemplate(tt.template)
		if !reflect.DeepEqual(parts, tt.parts) {
			t.Errorf("parseTemplate(%q) parts = %#v, want %#v", tt.template, parts, tt.parts)
		}
		switch {
		case tt.err == "" && err != nil:
			t.Errorf("parseTemplate(%q) error = %v, want none", tt.template, err)
		case tt.err != "" && (err == nil || !strings.Contains(err.Error(), tt.err)):
			t.Errorf("parseTemplate(%q) error = %v, want one containing %q", tt.template, err, tt.err)
		}
	}
}

// keyCode is a code with a finding, three advice templates and a field to write.
var keyCode = &Code{
	ID:      "unknown-key",
	Kind:    KindInput,
	Finding: "unknown key {key} in [{section}]",
	Advice:  []string{"did you mean {suggestion}?", "the keys are {keys}", "see the manual"},
	Write:   "suggestion",
	Means:   "The file has a key that its section does not define.",
	Fix:     "Write the key the advice names.",
	Example: map[string]any{"key": "colour", "section": "server", "suggestion": "color", "keys": []string{"color", "host"}},
}

func TestCodeAt(t *testing.T) {
	p := At("app.conf", 3, 1).Span(6)
	tests := []struct {
		name                   string
		kv                     []any
		finding, advice, write string
		fields                 map[string]any
	}{
		{
			name:    "every field",
			kv:      []any{"key", "colour", "section", "server", "suggestion", "color"},
			finding: "unknown key colour in [server]", advice: "did you mean color?", write: "color",
			fields: map[string]any{"key": "colour", "section": "server", "suggestion": "color"},
		},
		{
			name:    "unset fields render empty; the second advice; a list",
			kv:      []any{"key", "colour", "keys", []string{"color", "host"}},
			finding: "unknown key colour in []", advice: "the keys are color, host",
			fields: map[string]any{"key": "colour", "keys": []string{"color", "host"}},
		},
		{
			name:    "no advice template is filled but the last needs no field",
			kv:      []any{"key", "colour"},
			finding: "unknown key colour in []", advice: "see the manual",
			fields: map[string]any{"key": "colour"},
		},
		{
			name:    "empty string, nil and an empty slice are not set",
			kv:      []any{"key", "colour", "suggestion", "", "keys", []string{}, "section", nil},
			finding: "unknown key colour in []", advice: "see the manual",
			fields: map[string]any{"key": "colour"},
		},
		{
			name:    "a later pair replaces an earlier one",
			kv:      []any{"key", "colour", "key", "size", "suggestion", "color", "suggestion", ""},
			finding: "unknown key size in []", advice: "see the manual",
			fields: map[string]any{"key": "size"},
		},
		{
			name:    "no fields",
			finding: "unknown key  in []", advice: "see the manual",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := keyCode.At(p, tt.kv...)
			if f.Kind != KindInput || f.Code != "unknown-key" || f.Place != p {
				t.Errorf("kind, code, place = %q, %q, %+v", f.Kind, f.Code, f.Place)
			}
			if f.Finding != tt.finding || f.Advice != tt.advice || f.Write != tt.write {
				t.Errorf("finding, advice, write = %q, %q, %q; want %q, %q, %q", f.Finding, f.Advice, f.Write, tt.finding, tt.advice, tt.write)
			}
			if !reflect.DeepEqual(f.Fields, tt.fields) {
				t.Errorf("fields = %#v, want %#v", f.Fields, tt.fields)
			}
		})
	}
}

func TestCodeAtValues(t *testing.T) {
	c := &Code{ID: "values", Kind: KindInput, Finding: "port {port} is {ok}, {ratio} and {list}"}
	f := c.At(Place{}, "port", 8080, "ok", false, "ratio", 0.5, "list", []string{"a", "b", "c"})
	if want := "port 8080 is false, 0.5 and a, b, c"; f.Finding != want {
		t.Errorf("finding = %q, want %q", f.Finding, want)
	}
	// Zero numbers and false are set: only "", nil and empty slices are not.
	f = c.At(Place{}, "port", 0, "ok", false, "ratio", 0.0, "list", []string{"x"})
	if want := "port 0 is false, 0 and x"; f.Finding != want {
		t.Errorf("finding = %q, want %q", f.Finding, want)
	}
}

// TestCodeAtWrite checks that Write is set only when the advice chosen uses the field it names.
func TestCodeAtWrite(t *testing.T) {
	c := &Code{
		ID:      "unknown-name",
		Kind:    KindInput,
		Finding: "unknown name {name}",
		Advice:  []string{"write {other}", "did you mean {suggestion}?"},
		Write:   "suggestion",
	}
	f := c.At(Place{}, "name", "bob", "other", "x", "suggestion", "Bob")
	if f.Advice != "write x" || f.Write != "" {
		t.Errorf("advice, write = %q, %q; want %q, %q", f.Advice, f.Write, "write x", "")
	}
	f = c.At(Place{}, "name", "bob", "suggestion", "Bob")
	if f.Advice != "did you mean Bob?" || f.Write != "Bob" {
		t.Errorf("advice, write = %q, %q; want %q, %q", f.Advice, f.Write, "did you mean Bob?", "Bob")
	}
	// The value to write is a list's text when the field holds a list.
	l := &Code{ID: "l", Kind: KindInput, Finding: "f", Advice: []string{"write {v}"}, Write: "v"}
	if f := l.At(Place{}, "v", []string{"a", "b"}); f.Write != "a, b" {
		t.Errorf("write = %q, want %q", f.Write, "a, b")
	}
}

func TestCodeAtPanics(t *testing.T) {
	tests := []struct {
		name string
		call func()
		want string
	}{
		{"odd count", func() { keyCode.At(Place{}, "key") }, "Code.At takes pairs of a field name and a value, but got 1 values"},
		{"odd count after pairs", func() { keyCode.At(Place{}, "key", "x", "section") }, "but got 3 values"},
		{"name not a string", func() { keyCode.At(Place{}, 1, "x") }, "Code.At takes field names as strings, but value 1 is a int"},
		{"With odd count", func() { keyCode.At(Place{}).With("key") }, "Finding.With takes pairs"},
		{"With name not a string", func() { keyCode.At(Place{}).With("key", "x", true, "y") }, "Finding.With takes field names as strings, but value 3 is a bool"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer func() {
				v := recover()
				s, _ := v.(string)
				if !strings.Contains(s, tt.want) {
					t.Errorf("panic = %v, want one containing %q", v, tt.want)
				}
			}()
			tt.call()
		})
	}
}

func TestFindingWith(t *testing.T) {
	p := At("app.conf", 3, 1)
	f := keyCode.At(p, "key", "colour", "keys", []string{"color"})
	g := f.With("suggestion", "color", "section", "server")
	if g.Finding != "unknown key colour in [server]" || g.Advice != "did you mean color?" || g.Write != "color" {
		t.Errorf("With: finding, advice, write = %q, %q, %q", g.Finding, g.Advice, g.Write)
	}
	if g.Place != p || g.Code != "unknown-key" || g.Kind != KindInput {
		t.Errorf("With: place, code, kind = %+v, %q, %q", g.Place, g.Code, g.Kind)
	}
	// f is unchanged, and the two do not share their fields.
	if f.Advice != "the keys are color" || f.Write != "" || len(f.Fields) != 2 {
		t.Errorf("With changed the original: %+v", f)
	}
	g.Fields["key"] = "changed"
	if f.Fields["key"] != "colour" {
		t.Errorf("With shares its fields with the original")
	}
	// An unset value removes the field.
	h := g.With("suggestion", "", "section", nil)
	if h.Advice != "the keys are color" || h.Write != "" || h.Finding != "unknown key changed in []" {
		t.Errorf("With unset: finding, advice, write = %q, %q, %q", h.Finding, h.Advice, h.Write)
	}
	if _, ok := h.Fields["suggestion"]; ok {
		t.Errorf("With unset: suggestion still in fields: %v", h.Fields)
	}
	// A finding decoded from JSON has no templates: With sets the fields and keeps the text.
	var d Finding
	if err := json.Unmarshal([]byte(`{"kind":"input","code":"x","finding":"bad x","fields":{"a":"1"}}`), &d); err != nil {
		t.Fatal(err)
	}
	e := d.With("b", "2")
	if e.Finding != "bad x" || !reflect.DeepEqual(e.Fields, map[string]any{"a": "1", "b": "2"}) {
		t.Errorf("With on a decoded finding = %+v", e)
	}
	if len(d.Fields) != 1 {
		t.Errorf("With changed the decoded finding's fields: %v", d.Fields)
	}
}

func TestCodeFields(t *testing.T) {
	c := &Code{Finding: "{a} and {b} {{c}}", Advice: []string{"{b} {c}", "{a} {d}", "none", "{e"}}
	if got, want := c.Fields(), []string{"a", "b", "c", "d"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Fields() = %q, want %q", got, want)
	}
	if got := (&Code{Finding: "nothing"}).Fields(); got != nil {
		t.Errorf("Fields() = %q, want nil", got)
	}
	if got, want := UnknownFlag.Fields(), []string{"flag", "suggestion", "flags"}; !reflect.DeepEqual(got, want) {
		t.Errorf("UnknownFlag.Fields() = %q, want %q", got, want)
	}
}

type testPort int
type testWord string

func TestFieldValue(t *testing.T) {
	var nilBuffer *bytes.Buffer
	list := []string{"a", "b"}
	tests := []struct {
		name string
		in   any
		want any
	}{
		{"string", "x", "x"},
		{"empty string", "", nil},
		{"nil", nil, nil},
		{"list", list, []string{"a", "b"}},
		{"empty list", []string{}, nil},
		{"nil list", []string(nil), nil},
		{"int", 3, 3},
		{"int8", int8(-3), int8(-3)},
		{"uint64", uint64(7), uint64(7)},
		{"float", 2.5, 2.5},
		{"bool", false, false},
		{"NaN", math.NaN(), "NaN"},
		{"infinity", math.Inf(-1), "-Inf"},
		{"float32 infinity", float32(math.Inf(1)), "+Inf"},
		{"error", errors.New("boom"), "boom"},
		{"Stringer", 90 * time.Second, "1m30s"},
		{"nil pointer Stringer", nilBuffer, nil},
		{"bytes", []byte("hi"), "hi"},
		{"named int", testPort(80), int64(80)},
		{"named string", testWord("w"), "w"},
		{"empty named string", testWord(""), nil},
		{"int list", []int{1, 2}, []string{"1", "2"}},
		{"any list", []any{"a", 1, nil}, []string{"a", "1", ""}},
		{"empty any list", []any{}, nil},
		{"array", [2]string{"x", "y"}, []string{"x", "y"}},
		{"json number", json.Number("12"), int64(12)},
		{"json number, negative", json.Number("-3"), int64(-3)},
		{"json number, fraction", json.Number("1.5"), 1.5},
		{"json number beyond int64", json.Number("18446744073709551615"), json.Number("18446744073709551615")},
		{"json number with an exponent", json.Number("1e400"), json.Number("1e400")},
		{"json number written long", json.Number("1.50"), json.Number("1.50")},
		{"json number not a number", json.Number("twelve"), "twelve"},
		{"struct", struct{ A int }{1}, "{1}"},
	}
	for _, tt := range tests {
		got := fieldValue(tt.in)
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: fieldValue(%#v) = %#v, want %#v", tt.name, tt.in, got, tt.want)
		}
	}
	// A list is copied: changing the caller's slice later does not change the finding.
	f := UnknownFlag.At(Place{}, "flag", "-x", "flags", list)
	list[0] = "changed"
	if got := f.Fields["flags"].([]string)[0]; got != "a" {
		t.Errorf("the finding shares the caller's slice: %q", got)
	}
}

func TestValueText(t *testing.T) {
	tests := []struct {
		in   any
		want string
	}{
		{nil, ""},
		{"x", "x"},
		{[]string{"a", "b"}, "a, b"},
		{[]any{"a", 2.0, true}, "a, 2, true"},
		{3, "3"},
		{3.0, "3"},
		{1.5, "1.5"},
		{true, "true"},
		{json.Number("12"), "12"},
	}
	for _, tt := range tests {
		if got := valueText(tt.in); got != tt.want {
			t.Errorf("valueText(%#v) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
