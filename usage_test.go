package yardarm

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestSuggest(t *testing.T) {
	for _, tc := range []struct {
		word       string
		candidates []string
		want       string
	}{
		{"--fromat", []string{"--format", "--json", "--max-bytes"}, "--format"},
		{"chek", []string{"check", "keys", "version"}, "check"},
		{"kyes", []string{"check", "keys", "version"}, "keys"},
		{"colour", []string{"color", "host", "port"}, "color"},
		// A tie: two candidates one edit away.
		{"--prot", []string{"--port", "--prod"}, ""},
		// Too far.
		{"--xyz", []string{"--json", "--max-bytes"}, ""},
		// A 2-byte word allows no edit.
		{"ab", []string{"xy"}, ""},
		// An exact match is the closest.
		{"check", []string{"keys", "check", "version"}, "check"},
		// A 4-byte word allows one edit, not two.
		{"cehk", []string{"check"}, ""},
		// A 5-byte word allows one edit too (5/2 is 2 in integer division).
		{"cheks", []string{"check"}, ""},
		// A 6-byte word allows two.
		{"--jnso", []string{"--json", "--level", "--max-bytes"}, "--json"},
		// Never more than two, however long the word.
		{"--mxa-bitse", []string{"--max-bytes"}, ""},
		{"--verbose", []string{"--verb"}, ""},
		// Dashes are compared as given.
		{"--jsno", []string{"--json"}, "--json"},
		{"--jsno", []string{"json"}, ""},
		{"-jsno", []string{"--json"}, ""},
		// The same candidate twice is one candidate, not a tie.
		{"chek", []string{"check", "check"}, "check"},
		{"chek", []string{"check", "chef", "check"}, ""},
		// Nothing to suggest.
		{"chek", nil, ""},
		{"", []string{"", "a"}, ""},
	} {
		if got := Suggest(tc.word, tc.candidates); got != tc.want {
			t.Errorf("Suggest(%q, %q) = %q, want %q", tc.word, tc.candidates, got, tc.want)
		}
	}
}

func TestSuggestDistance(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want int
	}{
		{"", "", 0},
		{"abc", "", 3},
		{"", "abc", 3},
		{"abc", "abc", 0},
		{"abc", "acb", 1},
		{"ab", "ba", 1},
		{"chek", "check", 1},
		{"colour", "color", 1},
		{"cehk", "check", 2},
		{"kitten", "sitting", 3},
		// Optimal string alignment edits no substring twice, so this is 3, not 2.
		{"ca", "abc", 3},
		{"--mxa-bitse", "--max-bytes", 3},
	} {
		if got := usageDistance(tc.a, tc.b); got != tc.want {
			t.Errorf("usageDistance(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
		if got := usageDistance(tc.b, tc.a); got != tc.want {
			t.Errorf("usageDistance(%q, %q) = %d, want %d", tc.b, tc.a, got, tc.want)
		}
	}
}

// usageTestSet returns a flag set like the check command of the example: ContinueOnError, and
// io.Discard as its output.
func usageTestSet() *flag.FlagSet {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Bool("json", false, "write the report as JSON")
	fs.String("level", "info", "the log `level`")
	fs.Int("max-bytes", 1<<20, "read at most `N` bytes of each file")
	fs.Duration("timeout", 30*time.Second, "stop after this long")
	return fs
}

// usageParseError parses args with fs and returns the error, which must not be nil.
func usageParseError(t *testing.T, fs *flag.FlagSet, args []string) error {
	t.Helper()
	err := fs.Parse(args)
	if err == nil {
		t.Fatalf("Parse(%q) = nil, want an error", args)
	}
	return err
}

func TestFlagErrorParse(t *testing.T) {
	for _, tc := range []struct {
		parse []string // what Parse reads
		given []string // what usageParse is given; nil for the same
		want  usageFlagErr
	}{
		{parse: []string{"--jsno", "app.conf"},
			want: usageFlagErr{kind: usageUnknown, name: "jsno", flag: "--jsno", dashes: "--", index: 0}},
		{parse: []string{"-jsno"},
			want: usageFlagErr{kind: usageUnknown, name: "jsno", flag: "-jsno", dashes: "-", index: 0}},
		{parse: []string{"--json", "--jsno=1", "app.conf"},
			want: usageFlagErr{kind: usageUnknown, name: "jsno", flag: "--jsno", dashes: "--", tail: "=1", index: 1}},
		{parse: []string{"--json", "--max-bytes"},
			want: usageFlagErr{kind: usageMissing, name: "max-bytes", flag: "--max-bytes", dashes: "--", index: 1}},
		// A value that is another flag is a missing value.
		{parse: []string{"--max-bytes", "--json", "app.conf"},
			want: usageFlagErr{kind: usageMissing, name: "max-bytes", flag: "--max-bytes", dashes: "--", value: "--json", index: 0}},
		{parse: []string{"--max-bytes", "--level=warn", "app.conf"},
			want: usageFlagErr{kind: usageMissing, name: "max-bytes", flag: "--max-bytes", dashes: "--", value: "--level=warn", index: 0}},
		{parse: []string{"-max-bytes=--json"},
			want: usageFlagErr{kind: usageMissing, name: "max-bytes", flag: "-max-bytes", dashes: "-", tail: "=--json", value: "--json", index: 0}},
		// A value that starts with a dash but names no flag of the set stays invalid.
		{parse: []string{"--max-bytes", "-x"},
			want: usageFlagErr{kind: usageInvalid, name: "max-bytes", flag: "--max-bytes", dashes: "--", value: "-x", index: 0}},
		{parse: []string{"--max-bytes", "---json"},
			want: usageFlagErr{kind: usageInvalid, name: "max-bytes", flag: "--max-bytes", dashes: "--", value: "---json", index: 0}},
		// A boolean flag takes no value, so its bad value is never a missing one.
		{parse: []string{"--json=--level"},
			want: usageFlagErr{kind: usageInvalid, name: "json", flag: "--json", dashes: "--", tail: "=--level", value: "--level", index: 0}},
		{parse: []string{"--max-bytes", "ten", "app.conf"},
			want: usageFlagErr{kind: usageInvalid, name: "max-bytes", flag: "--max-bytes", dashes: "--", value: "ten", index: 0}},
		{parse: []string{"--json=maybe"},
			want: usageFlagErr{kind: usageInvalid, name: "json", flag: "--json", dashes: "--", tail: "=maybe", value: "maybe", index: 0}},
		{parse: []string{"--json", "-timeout", "30"},
			want: usageFlagErr{kind: usageInvalid, name: "timeout", flag: "-timeout", dashes: "-", value: "30", index: 1}},
		// An empty value is a missing value, unless the flag is boolean.
		{parse: []string{"--max-bytes=", "app.conf"},
			want: usageFlagErr{kind: usageMissing, name: "max-bytes", flag: "--max-bytes", dashes: "--", tail: "=", value: "", index: 0}},
		{parse: []string{"--json", "-max-bytes="},
			want: usageFlagErr{kind: usageMissing, name: "max-bytes", flag: "-max-bytes", dashes: "-", tail: "=", value: "", index: 1}},
		{parse: []string{"--max-bytes", "", "app.conf"},
			want: usageFlagErr{kind: usageMissing, name: "max-bytes", flag: "--max-bytes", dashes: "--", value: "", index: 0}},
		{parse: []string{"--json=", "app.conf"},
			want: usageFlagErr{kind: usageInvalid, name: "json", flag: "--json", dashes: "--", tail: "=", value: "", index: 0}},
		// The value comes back whole, with quotes, control bytes and invalid UTF-8.
		{parse: []string{"--max-bytes", "1\n\"2\xff: x"},
			want: usageFlagErr{kind: usageInvalid, name: "max-bytes", flag: "--max-bytes", dashes: "--", value: "1\n\"2\xff: x", index: 0}},
		{parse: []string{"---x", "app.conf"},
			want: usageFlagErr{kind: usageSyntax, name: "---x", flag: "---x", dashes: "--", index: 0}},
		{parse: []string{"--json", "-=1"},
			want: usageFlagErr{kind: usageSyntax, name: "-=1", flag: "-=1", dashes: "-", index: 1}},
		{parse: []string{"--=1"},
			want: usageFlagErr{kind: usageSyntax, name: "--=1", flag: "--=1", dashes: "--", index: 0}},
		// The token is the one Parse stopped at, not an earlier one with the same name.
		{parse: []string{"--max-bytes", "10", "--max-bytes"},
			want: usageFlagErr{kind: usageMissing, name: "max-bytes", flag: "--max-bytes", dashes: "--", index: 2}},
		{parse: []string{"--max-bytes", "10", "-max-bytes", "ten"},
			want: usageFlagErr{kind: usageInvalid, name: "max-bytes", flag: "-max-bytes", dashes: "-", value: "ten", index: 2}},
		{parse: []string{"--json", "-json=maybe"},
			want: usageFlagErr{kind: usageInvalid, name: "json", flag: "-json", dashes: "-", tail: "=maybe", value: "maybe", index: 1}},
		{parse: []string{"--level", "-jsno", "--jsno"},
			want: usageFlagErr{kind: usageUnknown, name: "jsno", flag: "--jsno", dashes: "--", index: 2}},
		{parse: []string{"--level", "jsno", "-jsno"},
			want: usageFlagErr{kind: usageUnknown, name: "jsno", flag: "-jsno", dashes: "-", index: 2}},
		{parse: []string{"-json", "---json"},
			want: usageFlagErr{kind: usageSyntax, name: "---json", flag: "---json", dashes: "--", index: 1}},
		// Given more arguments than Parse read (the command kept in front), it takes the first
		// token that holds the flag.
		{parse: []string{"--jsno", "app.conf"}, given: []string{"check", "--jsno", "app.conf"},
			want: usageFlagErr{kind: usageUnknown, name: "jsno", flag: "--jsno", dashes: "--", index: 1}},
		{parse: []string{"--max-bytes"}, given: []string{"check", "--max-bytes"},
			want: usageFlagErr{kind: usageMissing, name: "max-bytes", flag: "--max-bytes", dashes: "--", index: 1}},
		{parse: []string{"---x"}, given: []string{"check", "---x"},
			want: usageFlagErr{kind: usageSyntax, name: "---x", flag: "---x", dashes: "--", index: 1}},
		{parse: []string{"--jsno"}, given: []string{"--verbose", "check", "--", "-jsno"},
			want: usageFlagErr{kind: usageUnknown, name: "jsno", flag: "-jsno", dashes: "-", index: 3}},
		{parse: []string{"--max-bytes", "ten"}, given: []string{"--max-bytes"},
			want: usageFlagErr{kind: usageInvalid, name: "max-bytes", flag: "--max-bytes", dashes: "--", value: "ten", index: 0}},
		// Bad syntax is the whole argument, so only the same argument matches it.
		{parse: []string{"---json"}, given: []string{"check", "--json", "---json"},
			want: usageFlagErr{kind: usageSyntax, name: "---json", flag: "---json", dashes: "--", index: 2}},
		// No token holds the flag: no index, and the flag as the flag package names it.
		{parse: []string{"--jsno"}, given: []string{"app.conf"},
			want: usageFlagErr{kind: usageUnknown, name: "jsno", flag: "-jsno", dashes: "-", index: -1}},
		{parse: []string{"--jsno"}, given: []string{"jsno"},
			want: usageFlagErr{kind: usageUnknown, name: "jsno", flag: "-jsno", dashes: "-", index: -1}},
	} {
		fs := usageTestSet()
		err := usageParseError(t, fs, tc.parse)
		given := tc.given
		if given == nil {
			given = tc.parse
		}
		got, ok := usageParse(fs, given, err)
		if !ok || got != tc.want {
			t.Errorf("Parse(%q) = %q; usageParse(%q) =\n\t%+v, %v, want\n\t%+v, true", tc.parse, err, given, got, ok, tc.want)
		}
	}
}

func TestFlagErrorSplit(t *testing.T) {
	type split struct {
		dashes, name, value string
		hasValue, ok        bool
	}
	for _, tc := range []struct {
		arg  string
		want split
	}{
		{"x", split{}},
		{"-", split{}},
		{"--", split{}},
		{"---x", split{}},
		{"-=x", split{}},
		{"--=x", split{}},
		{"-x", split{"-", "x", "", false, true}},
		{"--max-bytes", split{"--", "max-bytes", "", false, true}},
		{"--max-bytes=10", split{"--", "max-bytes", "10", true, true}},
		{"-json=", split{"-", "json", "", true, true}},
		{"-a=b=c", split{"-", "a", "b=c", true, true}},
		{"--a==", split{"--", "a", "=", true, true}},
		{"-a-b", split{"-", "a-b", "", false, true}},
	} {
		var got split
		got.dashes, got.name, got.value, got.hasValue, got.ok = usageSplit(tc.arg)
		if got != tc.want {
			t.Errorf("usageSplit(%q) = %+v, want %+v", tc.arg, got, tc.want)
		}
	}
}

func TestFlagErrorParseOddName(t *testing.T) {
	// A flag name may hold ": ", which also ends the name in the error.
	fs := flag.NewFlagSet("odd", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Int("a: b", 0, "")
	args := []string{"-a: b", "x"}
	got, ok := usageParse(fs, args, usageParseError(t, fs, args))
	want := usageFlagErr{kind: usageInvalid, name: "a: b", flag: "-a: b", dashes: "-", value: "x", index: 0}
	if !ok || got != want {
		t.Errorf("usageParse(%q) = %+v, %v, want %+v, true", args, got, ok, want)
	}
}

// usageRefusingBool is a boolean flag value that refuses every value.
type usageRefusingBool struct{}

func (usageRefusingBool) String() string   { return "false" }
func (usageRefusingBool) Set(string) error { return errors.New("never") }
func (usageRefusingBool) IsBoolFlag() bool { return true }

func TestFlagErrorFalse(t *testing.T) {
	fs := usageTestSet()
	fs.Var(usageRefusingBool{}, "strict", "refuse everything")
	errs := map[string]error{
		"nil":       nil,
		"made up":   errors.New("flag provided but not defined"),
		"made up 2": errors.New("something else went wrong"),
		"wrapped":   fmt.Errorf("check: %w", usageParseError(t, usageTestSet(), []string{"--jsno"})),
		// Help wins over a message it could be read as.
		"help": fmt.Errorf("flag provided but not defined: -jsno (%w)", flag.ErrHelp),
		// Messages in the flag package's words, but malformed.
		"no name":           errors.New("flag provided but not defined: -"),
		"no name 2":         errors.New("flag needs an argument: -"),
		"no argument":       errors.New("bad flag syntax: "),
		"value not quoted":  errors.New("invalid value ten for flag -max-bytes: parse error"),
		"value cut short":   errors.New(`invalid value "ten for flag -max-bytes: parse error`),
		"bool form":         errors.New(`invalid value "ten" for -max-bytes: parse error`),
		"non-bool form":     errors.New(`invalid boolean value "maybe" for flag -json: parse error`),
		"no reason":         errors.New(`invalid value "ten" for flag -max-bytes`),
		"value without one": errors.New(`invalid value "ten" for flag -: parse error`),
	}
	for _, args := range [][]string{{"-h"}, {"--help"}, {"--json", "-help", "--jsno"}, {"--strict"}} {
		errs[fmt.Sprint(args)] = usageParseError(t, fs, args)
	}
	for name, err := range errs {
		f, ok := FlagError(fs, []string{"--jsno"}, 2, err)
		if ok || !reflect.DeepEqual(f, Finding{}) {
			t.Errorf("%s: FlagError(%v) = %+v, %v, want a zero Finding, false", name, err, f, ok)
		}
		if e, ok := usageParse(fs, []string{"--jsno"}, err); ok {
			t.Errorf("%s: usageParse(%v) = %+v, true, want false", name, err, e)
		}
	}
}

// usageGetter is a flag value whose Get returns v.
type usageGetter struct{ v any }

func (usageGetter) String() string   { return "" }
func (usageGetter) Set(string) error { return nil }
func (g usageGetter) Get() any       { return g.v }

// usagePlain is a flag value that is not a flag.Getter.
type usagePlain struct{}

func (usagePlain) String() string   { return "" }
func (usagePlain) Set(string) error { return nil }

func TestFlagErrorExpected(t *testing.T) {
	fs := flag.NewFlagSet("types", flag.ContinueOnError)
	fs.Bool("bool", false, "")
	fs.Int("int", 0, "")
	fs.Int64("int64", 0, "")
	fs.Uint("uint", 0, "")
	fs.Uint64("uint64", 0, "")
	fs.Float64("float64", 0, "")
	fs.Duration("duration", 0, "")
	fs.String("string", "", "")
	fs.Func("func", "", func(string) error { return nil })
	fs.TextVar(new(time.Time), "time", time.Time{}, "")
	fs.Var(usageGetter{int8(1)}, "int8", "")
	fs.Var(usageGetter{uintptr(1)}, "uintptr", "")
	fs.Var(usageGetter{float32(1)}, "float32", "")
	fs.Var(usageGetter{nil}, "nil", "")
	fs.Var(usagePlain{}, "plain", "")
	want := map[string]string{
		"bool":     "true or false",
		"int":      "a whole number",
		"int64":    "a whole number",
		"uint":     "a whole number",
		"uint64":   "a whole number",
		"int8":     "a whole number",
		"uintptr":  "a whole number",
		"float64":  "a number",
		"float32":  "a number",
		"duration": "a duration such as 30s",
		"string":   "a valid value",
		"func":     "a valid value",
		"time":     "a valid value",
		"nil":      "a valid value",
		"plain":    "a valid value",
	}
	fs.VisitAll(func(f *flag.Flag) {
		if got := usageExpected(f); got != want[f.Name] {
			t.Errorf("usageExpected(-%s) = %q, want %q", f.Name, got, want[f.Name])
		}
	})
	if got := usageExpected(nil); got != "a valid value" {
		t.Errorf("usageExpected(nil) = %q, want %q", got, "a valid value")
	}
}

func TestFlagErrorValueName(t *testing.T) {
	fs := flag.NewFlagSet("names", flag.ContinueOnError)
	fs.Int("quoted", 0, "read at most `N` bytes")
	fs.Int("int", 0, "a number")
	fs.Duration("duration", 0, "a duration")
	fs.String("string", "", "a `path` to read")
	fs.Var(usagePlain{}, "plain", "")
	fs.Bool("bool", false, "")
	want := map[string]string{
		"quoted":   "N",
		"int":      "INT",
		"duration": "DURATION",
		"string":   "PATH",
		"plain":    "VALUE",
		"bool":     "VALUE",
	}
	fs.VisitAll(func(f *flag.Flag) {
		if got := usageValueName(f); got != want[f.Name] {
			t.Errorf("usageValueName(-%s) = %q, want %q", f.Name, got, want[f.Name])
		}
	})
	if got := usageValueName(nil); got != "VALUE" {
		t.Errorf("usageValueName(nil) = %q, want %q", got, "VALUE")
	}
}

func TestFlagErrorFindings(t *testing.T) {
	long := []string{"--json", "--level", "--max-bytes", "--timeout"}
	short := []string{"-json", "-level", "-max-bytes", "-timeout"}
	// The arguments follow the command in os.Args: cfgcheck check ARGS..., so offset is 2.
	const offset = 2
	for _, tc := range []struct {
		name    string
		args    []string
		code    *Code
		place   Place
		fields  map[string]any
		finding string
		advice  string
		write   string
	}{
		{"unknown long flag", []string{"--jsno", "app.conf"}, UnknownFlag, Arg(2),
			map[string]any{"flag": "--jsno", "suggestion": "--json", "flags": long},
			"unknown flag --jsno", "did you mean --json?", "--json"},
		{"unknown one-dash flag", []string{"-jsno", "app.conf"}, UnknownFlag, Arg(2),
			map[string]any{"flag": "-jsno", "suggestion": "-json", "flags": short},
			"unknown flag -jsno", "did you mean -json?", "-json"},
		{"value kept in the suggestion", []string{"--level", "warn", "--jsno=1", "app.conf"}, UnknownFlag, Arg(4),
			map[string]any{"flag": "--jsno", "suggestion": "--json=1", "flags": long},
			"unknown flag --jsno", "did you mean --json=1?", "--json=1"},
		{"no close flag", []string{"--verbose", "app.conf"}, UnknownFlag, Arg(2),
			map[string]any{"flag": "--verbose", "flags": long},
			"unknown flag --verbose", "the flags are --json, --level, --max-bytes, --timeout", ""},
		{"missing value at the end", []string{"--json", "--max-bytes"}, MissingValue, Arg(3),
			map[string]any{"flag": "--max-bytes", "value": "N"},
			"missing value for --max-bytes", "write --max-bytes N", ""},
		{"missing value, type name", []string{"-timeout"}, MissingValue, Arg(2),
			map[string]any{"flag": "-timeout", "value": "DURATION"},
			"missing value for -timeout", "write -timeout DURATION", ""},
		{"value that is another flag", []string{"--max-bytes", "--json", "app.conf"}, MissingValue, Arg(2),
			map[string]any{"flag": "--max-bytes", "value": "N"},
			"missing value for --max-bytes", "write --max-bytes N", ""},
		{"invalid int", []string{"--max-bytes", "ten", "app.conf"}, InvalidValue, Arg(2),
			map[string]any{"value": "ten", "flag": "--max-bytes", "expected": "a whole number"},
			"invalid value ten for --max-bytes", "--max-bytes takes a whole number", ""},
		{"invalid bool", []string{"--json=maybe", "app.conf"}, InvalidValue, Arg(2),
			map[string]any{"value": "maybe", "flag": "--json", "expected": "true or false"},
			"invalid value maybe for --json", "--json takes true or false", ""},
		{"empty value", []string{"--max-bytes=", "app.conf"}, MissingValue, Arg(2),
			map[string]any{"flag": "--max-bytes", "value": "N"},
			"missing value for --max-bytes", "write --max-bytes N", ""},
		{"empty value, one dash", []string{"--json", "-max-bytes="}, MissingValue, Arg(3),
			map[string]any{"flag": "-max-bytes", "value": "N"},
			"missing value for -max-bytes", "write -max-bytes N", ""},
		{"empty value argument", []string{"--max-bytes", "", "app.conf"}, MissingValue, Arg(2),
			map[string]any{"flag": "--max-bytes", "value": "N"},
			"missing value for --max-bytes", "write --max-bytes N", ""},
		// A boolean flag cannot miss its value: the empty one is shown as "".
		{"empty bool value", []string{"--json=", "app.conf"}, InvalidValue, Arg(2),
			map[string]any{"value": `""`, "flag": "--json", "expected": "true or false"},
			`invalid value "" for --json`, "--json takes true or false", ""},
		{"invalid duration", []string{"--json", "-timeout", "30", "app.conf"}, InvalidValue, Arg(3),
			map[string]any{"value": "30", "flag": "-timeout", "expected": "a duration such as 30s"},
			"invalid value 30 for -timeout", "-timeout takes a duration such as 30s", ""},
		{"bad syntax", []string{"---x", "app.conf"}, UnknownFlag, Arg(2),
			map[string]any{"flag": "---x", "flags": long},
			"unknown flag ---x", "the flags are --json, --level, --max-bytes, --timeout", ""},
		// Bad syntax gets no suggestion, even with a flag one edit away.
		{"bad syntax, close flag", []string{"-level=warn", "---json", "app.conf"}, UnknownFlag, Arg(3),
			map[string]any{"flag": "---json", "flags": long},
			"unknown flag ---json", "the flags are --json, --level, --max-bytes, --timeout", ""},
		{"bad syntax, one dash", []string{"-=json"}, UnknownFlag, Arg(2),
			map[string]any{"flag": "-=json", "flags": short},
			"unknown flag -=json", "the flags are -json, -level, -max-bytes, -timeout", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fs := usageTestSet()
			err := usageParseError(t, fs, tc.args)
			f, ok := FlagError(fs, tc.args, offset, err)
			if !ok {
				t.Fatalf("FlagError(%q) = false, want true", err)
			}
			if f.Kind != KindUsage || f.Kind != tc.code.Kind || f.Code != tc.code.ID {
				t.Errorf("kind, code = %q, %q, want %q, %q", f.Kind, f.Code, KindUsage, tc.code.ID)
			}
			if f.Place != tc.place {
				t.Errorf("place = %+v, want %+v", f.Place, tc.place)
			}
			if !reflect.DeepEqual(f.Fields, tc.fields) {
				t.Errorf("fields = %#v, want %#v", f.Fields, tc.fields)
			}
			if f.Finding != tc.finding {
				t.Errorf("finding = %q, want %q", f.Finding, tc.finding)
			}
			if f.Advice != tc.advice {
				t.Errorf("advice = %q, want %q", f.Advice, tc.advice)
			}
			if f.Write != tc.write {
				t.Errorf("write = %q, want %q", f.Write, tc.write)
			}
			if line, _ := f.Line("cfgcheck"); strings.Contains(line, "  ") {
				t.Errorf("line %q holds two spaces in a row", line)
			}
			if f.Write == "" {
				return
			}
			// The advice must work: write it in place of the argument and parse again.
			fixed := slices.Clone(tc.args)
			fixed[f.Place.Arg-offset] = f.Write
			if err := usageTestSet().Parse(fixed); err != nil {
				t.Errorf("after writing %q: Parse(%q) = %v, want nil", f.Write, fixed, err)
			}
		})
	}
}

func TestFlagErrorPlace(t *testing.T) {
	fs := usageTestSet()
	err := usageParseError(t, fs, []string{"--jsno"})
	// os.Args holds the command before the arguments Parse read; given those too, with
	// offset 1, the place is still the argument's index in os.Args.
	f, ok := FlagError(fs, []string{"check", "--jsno"}, 1, err)
	if !ok || f.Place != Arg(2) || f.Write != "--json" {
		t.Errorf("FlagError = %+v, %v, want place %+v and write %q", f, ok, Arg(2), "--json")
	}
	// When no argument holds the flag, the finding has no place and names the flag as the
	// flag package does.
	f, ok = FlagError(fs, nil, 2, err)
	if !ok || !f.Place.IsZero() || f.Fields["flag"] != "-jsno" || f.Write != "-json" {
		t.Errorf("FlagError = %+v, %v, want no place, flag %q and write %q", f, ok, "-jsno", "-json")
	}
}

func TestFlagErrorLine(t *testing.T) {
	fs := usageTestSet()
	args := []string{"--jsno", "app.conf"}
	f, ok := FlagError(fs, args, 2, usageParseError(t, fs, args))
	if !ok {
		t.Fatal("FlagError = false, want true")
	}
	want := "cfgcheck: usage: unknown flag --jsno; did you mean --json? [unknown-flag]"
	if line, cut := f.Line("cfgcheck"); line != want || cut != 0 {
		t.Errorf("Line = %q, %d, want %q, 0", line, cut, want)
	}
}

func TestFlagErrorNoFlags(t *testing.T) {
	// A set with no flags has no list to give, so the finding has no advice.
	fs := flag.NewFlagSet("version", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	args := []string{"--json"}
	f, ok := FlagError(fs, args, 2, usageParseError(t, fs, args))
	want := map[string]any{"flag": "--json"}
	if !ok || f.Code != UnknownFlag.ID || !reflect.DeepEqual(f.Fields, want) || f.Advice != "" || f.Write != "" {
		t.Errorf("FlagError = %+v, %v, want unknown-flag with fields %v and no advice", f, ok, want)
	}
}
