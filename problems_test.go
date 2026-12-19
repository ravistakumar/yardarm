package yardarm

import (
	"reflect"
	"strings"
	"testing"
)

// goodCode returns a code that has no problem.
func goodCode() Code {
	return Code{
		ID:      "unknown-key",
		Kind:    KindInput,
		Finding: "unknown key {key}",
		Advice:  []string{"did you mean {suggestion}?", "the keys are {keys}"},
		Write:   "suggestion",
		Means:   "The file has a key that is not defined.",
		Fix:     "Use a key the advice names.",
		Example: map[string]any{"key": "colour", "suggestion": "color", "keys": []string{"color", "host"}},
	}
}

func TestProblems(t *testing.T) {
	tests := []struct {
		name   string
		change func(c *Code)
		want   []string
	}{
		{"none", func(c *Code) {}, nil},
		{"a kind that is not one", func(c *Code) { c.Kind = "warning" },
			[]string{`kind "warning" is not one of the kinds`}},
		{"no kind", func(c *Code) { c.Kind = "" },
			[]string{`kind "" is not one of the kinds`}},
		{"an empty finding", func(c *Code) { c.Finding = "" },
			[]string{"Finding is empty"}},
		{"an empty advice", func(c *Code) { c.Advice[1] = "" },
			[]string{"Advice[1] is empty"}},
		{"a brace not closed", func(c *Code) { c.Finding = "unknown key {key" },
			[]string{"Finding is malformed: the { at byte 13 is not closed; write {{ for a literal brace"}},
		{"a brace that closes nothing", func(c *Code) { c.Advice[1] = "the keys are {keys} }" },
			[]string{"Advice[1] is malformed: the } at byte 21 closes nothing; write }} for a literal brace"}},
		{"a field name that is not one", func(c *Code) { c.Finding = "unknown key {Key}" },
			[]string{`Finding is malformed: "{Key}" is not a field: a field name is a lower-case letter, then lower-case letters, digits and _`}},
		{"a capital letter", func(c *Code) { c.Finding = "Unknown key {key}" },
			[]string{"Finding starts with a capital letter"}},
		{"a capital letter in advice", func(c *Code) { c.Advice[0] = "Did you mean {suggestion}?" },
			[]string{"Advice[0] starts with a capital letter"}},
		{"a full stop", func(c *Code) { c.Advice[1] = "the keys are {keys}." },
			[]string{"Advice[1] ends in a full stop"}},
		{"a control character", func(c *Code) { c.Finding = "unknown key\t{key}" },
			[]string{"Finding holds a control character"}},
		{"a newline", func(c *Code) { c.Advice[1] = "the keys are\n{keys}" },
			[]string{"Advice[1] holds a control character"}},
		{"invalid UTF-8", func(c *Code) { c.Finding = "unknown key \xff{key}" },
			[]string{"Finding is not valid UTF-8"}},
		{"Write not in the first advice", func(c *Code) { c.Write = "keys" },
			[]string{"Write names keys, which Advice[0] does not use"}},
		{"Write with no advice", func(c *Code) { c.Advice = nil },
			[]string{"Write names suggestion, but there is no advice"}},
		{"no Means", func(c *Code) { c.Means = "" },
			[]string{"Means is empty"}},
		{"blank Means", func(c *Code) { c.Means = " \n" },
			[]string{"Means is empty"}},
		{"no Fix", func(c *Code) { c.Fix = "" },
			[]string{"Fix is empty"}},
		{"an Example without a field", func(c *Code) { delete(c.Example, "keys") },
			[]string{"Example has no value for keys"}},
		{"an Example with an empty value", func(c *Code) { c.Example["key"] = "" },
			[]string{"Example has no value for key"}},
		{"no Example", func(c *Code) { c.Example = nil },
			[]string{"Example has no value for key", "Example has no value for suggestion", "Example has no value for keys"}},
		{"tool needs no example", func(c *Code) { c.Finding = "unknown key {key} for {tool}" }, nil},
		{"several problems, in order", func(c *Code) {
			c.Kind = "x"
			c.Finding = "Unknown key {key}."
			c.Fix = ""
		}, []string{
			`kind "x" is not one of the kinds`,
			"Finding starts with a capital letter",
			"Finding ends in a full stop",
			"Fix is empty",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code := goodCode()
			tt.change(&code)
			cat := NewCatalog("t")
			cat.Add(code)
			var want []string
			for _, p := range tt.want {
				want = append(want, "unknown-key: "+p)
			}
			if got := cat.Problems(); !reflect.DeepEqual(got, want) {
				t.Errorf("Problems() =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
		})
	}
}

func TestProblemsCatalogOrder(t *testing.T) {
	cat := NewCatalog("t")
	a, b, c := goodCode(), goodCode(), goodCode()
	a.ID, b.ID, c.ID = "zeta", "alpha", "mid"
	a.Fix, c.Means = "", ""
	cat.Add(a)
	cat.Add(b)
	cat.Add(c)
	want := []string{"zeta: Fix is empty", "mid: Means is empty"}
	if got := cat.Problems(); !reflect.DeepEqual(got, want) {
		t.Errorf("Problems() = %q, want %q", got, want)
	}
	if got := NewCatalog("t").Problems(); got != nil {
		t.Errorf("an empty catalog's Problems() = %q, want nil", got)
	}
}

// TestBuiltinProblems checks the kit's own codes. builtin.go belongs to the controller: when this
// fails, fix the code there, not the check.
func TestBuiltinProblems(t *testing.T) {
	if got := Builtin.Problems(); got != nil {
		t.Errorf("Builtin.Problems() =\n%s", strings.Join(got, "\n"))
	}
	// Every built-in code's sample line fits HeadBytes, as a page shows it.
	for _, c := range Builtin.Codes() {
		var kv []any
		for _, name := range c.Fields() {
			if name == "tool" {
				kv = append(kv, name, Builtin.Tool())
			} else {
				kv = append(kv, name, c.Example[name])
			}
		}
		line, cut := c.At(Place{}, kv...).Line(Builtin.Tool())
		if len(line) > HeadBytes || cut != 0 {
			t.Errorf("%s: sample line is %d bytes with %d cuts: %q", c.ID, len(line), cut, line)
		}
	}
}
