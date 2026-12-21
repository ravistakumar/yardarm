package yardarm

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// specReport is the sample report of the JSON form's documentation.
func specReport() *Report {
	r := NewReport(Tool{Name: "cfgcheck", Version: "v0.1.0"})
	r.Command = "check"
	r.Add(keyCode.At(At("app.conf", 3, 1).Span(6), "key", "colour", "section", "server", "suggestion", "color"))
	return r
}

const specJSON = `{
  "schema": 1,
  "tool": "cfgcheck",
  "version": "v0.1.0",
  "command": "check",
  "status": "refused",
  "exit": 1,
  "last_line": "cfgcheck: refused: 1 finding; first: unknown-key (exit 1)",
  "findings": [
    {
      "kind": "input",
      "code": "unknown-key",
      "place": {
        "file": "app.conf",
        "line": 3,
        "column": 1,
        "length": 6
      },
      "finding": "unknown key colour in [server]",
      "advice": "did you mean color?",
      "write": "color",
      "fields": {
        "key": "colour",
        "section": "server",
        "suggestion": "color"
      }
    }
  ]
}
`

// dataReport is a done report with a note, typed fields, data, and characters that HTML would
// escape.
func dataReport() *Report {
	r := NewReport(Tool{Name: "cfgcheck"})
	r.Summary = "1 file, 2 sections, 5 keys"
	r.Data = map[string]any{"files": []string{"app.conf"}, "keys": 5}
	c := &Code{
		ID:      "old-key",
		Kind:    KindNote,
		Finding: "key {key} is old <since {version}> & {count} uses, {ok}",
		Advice:  []string{"write {new}"},
		Write:   "new",
	}
	r.Add(c.At(Place{Key: "server.colour"}, "key", "colour", "version", "v2", "count", 3, "ok", true, "new", "color", "list", []string{"a", "b"}))
	return r
}

const dataJSON = `{
  "schema": 1,
  "tool": "cfgcheck",
  "status": "done",
  "exit": 0,
  "last_line": "cfgcheck: done: 1 file, 2 sections, 5 keys; 1 note (exit 0)",
  "findings": [
    {
      "kind": "note",
      "code": "old-key",
      "place": {
        "key": "server.colour"
      },
      "finding": "key colour is old <since v2> & 3 uses, true",
      "advice": "write color",
      "write": "color",
      "fields": {
        "count": 3,
        "key": "colour",
        "list": [
          "a",
          "b"
        ],
        "new": "color",
        "ok": true,
        "version": "v2"
      }
    }
  ],
  "data": {
    "files": [
      "app.conf"
    ],
    "keys": 5
  }
}
`

const emptyJSON = `{
  "schema": 1,
  "tool": "t",
  "status": "done",
  "exit": 0,
  "last_line": "t: done: no findings (exit 0)",
  "findings": []
}
`

func TestJSONGolden(t *testing.T) {
	tests := []struct {
		name   string
		report *Report
		want   string
	}{
		{"the documented sample", specReport(), specJSON},
		{"data, a note, typed fields", dataReport(), dataJSON},
		{"no findings", NewReport(Tool{Name: "t"}), emptyJSON},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var b bytes.Buffer
			if err := tt.report.WriteJSON(&b); err != nil {
				t.Fatal(err)
			}
			if b.String() != tt.want {
				t.Errorf("WriteJSON:\n%s\nwant\n%s", b.String(), tt.want)
			}
			// MarshalJSON is the same without the indentation.
			m, err := tt.report.MarshalJSON()
			if err != nil {
				t.Fatal(err)
			}
			var compact bytes.Buffer
			if err := json.Compact(&compact, []byte(tt.want)); err != nil {
				t.Fatal(err)
			}
			if string(m) != compact.String() {
				t.Errorf("MarshalJSON:\n%s\nwant\n%s", m, compact.String())
			}
		})
	}
}

func TestJSONOmitted(t *testing.T) {
	r := NewReport(Tool{Name: "t"})
	r.Data = []string(nil)
	r.Add(TimeLimit.At(Place{}))
	m, err := r.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	want := `{"schema":1,"tool":"t","status":"could-not-tell","exit":3,"last_line":"t: could not tell: time-limit; nothing was found wrong (exit 3)",` +
		`"findings":[{"kind":"limit","code":"time-limit","finding":"time limit reached before everything was checked"}]}`
	if string(m) != want {
		t.Errorf("MarshalJSON:\n%s\nwant\n%s", m, want)
	}
	// A finding with no place, advice, write or fields leaves the keys out; "finding" stays.
	b, err := json.Marshal(Finding{Kind: KindNote, Code: "c"})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"kind":"note","code":"c","finding":""}`; string(b) != want {
		t.Errorf("Finding JSON = %s, want %s", b, want)
	}
}

// roundTripReports are reports of every status and form, for the round trip.
func roundTripReports() map[string]*Report {
	long := NewReport(Tool{Name: "cfgcheck"})
	long.Summary = strings.Repeat("summary ", 40)
	long.Add(noteCode.At(Place{}, "key", "a"), noteCode.At(Place{}, "key", "b"))

	ctrl := NewReport(Tool{Name: "cfgcheck"})
	ctrl.Summary = "read a\nb\t\xff"

	usage := NewReport(Tool{Name: "cfgcheck", Version: "devel"})
	usage.Add(UnknownFlag.At(Arg(2), "flag", "--jsno", "suggestion", "--json", "flags", []string{"--json", "--max-bytes"}))

	could := NewReport(Tool{Name: "cfgcheck"})
	could.Add(Unclassified.At(Place{}, "error", "open x: permission denied"), TimeLimit.At(Place{}))

	cut := NewReport(Tool{Name: "cfgcheck"})
	cut.Add(valueCode.At(At("a.conf", 1, 1), "value", digits(300)))
	cut.Data = []any{1.5, "x", true, nil, map[string]any{"a": []any{}}}

	return map[string]*Report{
		"spec": specReport(), "data": dataReport(), "empty": NewReport(Tool{Name: "t"}),
		"long summary": long, "control characters": ctrl, "usage": usage, "could not tell": could, "cut": cut,
	}
}

func TestJSONRoundTrip(t *testing.T) {
	for name, r := range roundTripReports() {
		t.Run(name, func(t *testing.T) {
			b1, err := r.MarshalJSON()
			if err != nil {
				t.Fatal(err)
			}
			var d Report
			if err := json.Unmarshal(b1, &d); err != nil {
				t.Fatal(err)
			}
			b2, err := d.MarshalJSON()
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(b1, b2) {
				t.Errorf("marshal, unmarshal, marshal differs:\n%s\n%s", b1, b2)
			}
			if d.Status() != r.Status() || d.LastLine() != r.LastLine() {
				t.Errorf("decoded status %v, last line %q; want %v, %q", d.Status(), d.LastLine(), r.Status(), r.LastLine())
			}
			if d.Tool.Name != r.Tool.Name || d.Tool.Version != r.Tool.Version || d.Command != r.Command {
				t.Errorf("decoded tool %+v, command %q", d.Tool, d.Command)
			}
		})
	}
}

// TestJSONDecodedText checks that a decoded report renders its text from Finding and Advice: the
// same text as the report it came from, when nothing was cut.
func TestJSONDecodedText(t *testing.T) {
	r := NewReport(Tool{Name: "cfgcheck"})
	r.Add(
		keyCode.At(At("app.conf", 3, 1), "key", "colour", "section", "server", "suggestion", "color"),
		UnknownFlag.At(Arg(1), "flag", "--jsno", "flags", []string{"--json"}),
		noteCode.At(InFile("app.conf"), "key", "port"),
		valueCode.At(Arg(2), "value", "tab\there"),
		TimeLimit.At(Place{}),
	)
	b, err := r.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	var d Report
	if err := d.UnmarshalJSON(b); err != nil {
		t.Fatal(err)
	}
	var want, got bytes.Buffer
	if err := r.WriteText(&want); err != nil {
		t.Fatal(err)
	}
	if err := d.WriteText(&got); err != nil {
		t.Fatal(err)
	}
	if got.String() != want.String() {
		t.Errorf("decoded text:\n%s\nwant\n%s", got.String(), want.String())
	}
	for _, f := range d.Findings() {
		if f.code != nil {
			t.Errorf("a decoded finding has a code: %+v", f)
		}
	}
	// The decoded fields hold the documented types.
	fs := d.Findings()
	if flags, ok := fs[0].Fields["flags"].([]string); !ok || !reflect.DeepEqual(flags, []string{"--json"}) {
		t.Errorf("decoded list field = %#v, want []string", fs[0].Fields["flags"])
	}
}

func TestJSONUnmarshalErrors(t *testing.T) {
	finding := `{"kind":"input","code":"unknown-key","finding":"unknown key x"}`
	tests := []struct {
		name, in, want string
	}{
		{"not JSON", `{`, "unexpected end of JSON input"},
		{"no schema", `{"tool":"t","status":"done","exit":0,"findings":[]}`, "has no schema"},
		{"another schema", `{"schema":2,"tool":"t","status":"done","exit":0,"findings":[]}`, "has schema 2"},
		{"no status", `{"schema":1,"tool":"t","exit":0,"findings":[]}`, "has no status"},
		{"no exit", `{"schema":1,"tool":"t","status":"done","findings":[]}`, "has no exit status"},
		{"an unknown status", `{"schema":1,"tool":"t","status":"maybe","exit":0,"findings":[]}`, `status "maybe", which is not a status`},
		{"status and exit disagree", `{"schema":1,"tool":"t","status":"refused","exit":2,"findings":[` + finding + `]}`, "status refused and exit 2, which disagree"},
		{"status and findings disagree", `{"schema":1,"tool":"t","status":"done","exit":0,"findings":[` + finding + `]}`, "has status done, but its findings give refused"},
		{"a kind that is not one", `{"schema":1,"tool":"t","status":"done","exit":0,"findings":[{"kind":"warning","code":"c","finding":"x"}]}`, `kind "warning", which is not one of the kinds`},
		{"a finding with no code", `{"schema":1,"tool":"t","status":"refused","exit":1,"findings":[{"kind":"input","finding":"x"}]}`, "finding has no code"},
		{"a null finding", `{"schema":1,"tool":"t","status":"refused","exit":1,"findings":[` + finding + `,null]}`, "finding 2 of the JSON report is empty"},
	}
	for _, tt := range tests {
		var r Report
		err := json.Unmarshal([]byte(tt.in), &r)
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: error = %v, want one containing %q", tt.name, err, tt.want)
		}
	}
	// A JSON null leaves a finding as it was, as encoding/json does.
	f := Finding{Code: "kept"}
	if err := f.UnmarshalJSON([]byte("null")); err != nil || f.Code != "kept" {
		t.Errorf("UnmarshalJSON(null) = %v, %+v", err, f)
	}
}

// TestJSONData checks a report whose data cannot be encoded: WriteJSON and MarshalJSON return the
// error; Finish and MCPResult still write a JSON report, without the data and with a finding that
// says why, so the run could not tell.
func TestJSONData(t *testing.T) {
	r := NewReport(Tool{Name: "cfgcheck"})
	r.Data = map[string]any{"c": make(chan int)}
	if err := r.WriteJSON(&bytes.Buffer{}); err == nil {
		t.Errorf("WriteJSON returned no error")
	}
	if _, err := r.MarshalJSON(); err == nil {
		t.Errorf("MarshalJSON returned no error")
	}
	r.JSON = true
	var stdout, stderr bytes.Buffer
	exit := r.Finish(&stdout, &stderr)
	var d Report
	if err := d.UnmarshalJSON(stdout.Bytes()); err != nil {
		t.Fatalf("%v: %s", err, stdout.String())
	}
	fs := d.Findings()
	if exit != 3 || d.Status() != CouldNotTell || d.Data != nil || len(fs) != 1 || fs[0].Code != "unclassified-error" ||
		!strings.Contains(fs[0].Finding, "the report's data cannot be written as JSON: json: unsupported type: chan int") {
		t.Errorf("Finish = %d, stdout:\n%s", exit, stdout.String())
	}
	if res := r.MCPResult(); !res.IsError || !strings.Contains(res.Content[0].Text, "could not tell: unclassified-error") ||
		!bytes.Contains(res.StructuredContent, []byte(`"status":"could-not-tell"`)) {
		t.Errorf("MCPResult = %+v", res)
	}
}

// panicData is data whose encoding panics, as a MarshalJSON with a bug in it does.
type panicData struct{}

func (panicData) MarshalJSON() ([]byte, error) { panic("boom in MarshalJSON") }

// TestJSONDataPanics checks data whose encoding panics. It is treated as data that cannot be
// encoded: the panic does not leave Run, whose exit status would then be the Go runtime's 2, a
// usage error; the run could not tell.
func TestJSONDataPanics(t *testing.T) {
	try := func(name string, fn func()) {
		t.Helper()
		defer func() {
			if v := recover(); v != nil {
				t.Errorf("%s panics: %v", name, v)
			}
		}()
		fn()
	}

	var stdout, stderr bytes.Buffer
	exit := -1
	try("Run", func() {
		exit = Run(Tool{Name: "cfgcheck"}, &stdout, &stderr, func(r *Report) {
			r.JSON = true
			r.Data = panicData{}
		})
	})
	var d Report
	if err := d.UnmarshalJSON(stdout.Bytes()); err != nil {
		t.Fatalf("%v: stdout %q", err, stdout.String())
	}
	fs := d.Findings()
	if exit != 3 || stderr.Len() != 0 || d.Status() != CouldNotTell || d.Data != nil || len(fs) != 1 || fs[0].Code != "unclassified-error" ||
		!strings.Contains(fs[0].Finding, "the report's data cannot be written as JSON: ") || !strings.Contains(fs[0].Finding, "boom in MarshalJSON") {
		t.Errorf("Run = %d, stderr %q, stdout:\n%s", exit, stderr.String(), stdout.String())
	}
	if strings.Contains(stdout.String(), "goroutine") || strings.Contains(stdout.String(), ".go:") {
		t.Errorf("the JSON report holds a stack: %s", stdout.String())
	}

	r := NewReport(Tool{Name: "cfgcheck"})
	r.Data = panicData{}
	try("WriteJSON", func() {
		if err := r.WriteJSON(&bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "boom in MarshalJSON") {
			t.Errorf("WriteJSON returned %v, want an error that names the panic", err)
		}
	})
	try("MarshalJSON", func() {
		if _, err := r.MarshalJSON(); err == nil || !strings.Contains(err.Error(), "boom in MarshalJSON") {
			t.Errorf("MarshalJSON returned %v, want an error that names the panic", err)
		}
	})
	try("MCPResult", func() {
		if res := r.MCPResult(); !res.IsError || !strings.Contains(res.Content[0].Text, "could not tell: unclassified-error") ||
			!bytes.Contains(res.StructuredContent, []byte(`"status":"could-not-tell"`)) {
			t.Errorf("MCPResult = %+v", res)
		}
	})
}

// TestJSONDataKept checks what a decoded report holds as its data: the JSON itself, compact, as
// a json.RawMessage. So data made from a struct keeps the order of its keys, writing the decoded
// report gives the same bytes, and a reader decodes the data into its own type.
func TestJSONDataKept(t *testing.T) {
	type result struct {
		File     string   `json:"file"`
		Sections int      `json:"sections"`
		Keys     int      `json:"keys"`
		Ratio    float64  `json:"ratio"`
		Big      uint64   `json:"big"`
		Text     string   `json:"text"`
		Names    []string `json:"names"`
	}
	in := result{
		File: "app.conf", Sections: 1, Keys: 2, Ratio: 1e-7, Big: 18446744073709551615,
		Text: "a<b>&c \u2028 \x1b é 😀 \xff", Names: []string{"zeta", "alpha"},
	}
	r := NewReport(Tool{Name: "cfgcheck", Version: "devel"})
	r.Command = "check"
	r.Data = in
	for _, form := range []string{"compact", "indented"} {
		t.Run(form, func(t *testing.T) {
			write := func(r *Report) []byte {
				if form == "compact" {
					b, err := r.MarshalJSON()
					if err != nil {
						t.Fatal(err)
					}
					return b
				}
				var b bytes.Buffer
				if err := r.WriteJSON(&b); err != nil {
					t.Fatal(err)
				}
				return b.Bytes()
			}
			first := write(r)
			var d Report
			if err := d.UnmarshalJSON(first); err != nil {
				t.Fatal(err)
			}
			if second := write(&d); !bytes.Equal(first, second) {
				t.Errorf("decoding the report and writing it again changes it:\nfirst:  %s\nsecond: %s", first, second)
			}
			raw, ok := d.Data.(json.RawMessage)
			if !ok {
				t.Fatalf("the decoded Data is a %T, want a json.RawMessage", d.Data)
			}
			if want := `{"file":"app.conf","sections":1,"keys":2,`; !strings.HasPrefix(string(raw), want) {
				t.Errorf("the decoded data is %s, want it compact and in the order written, starting %s", raw, want)
			}
			var back result
			if err := json.Unmarshal(raw, &back); err != nil {
				t.Fatal(err)
			}
			want := in
			want.Text = "a<b>&c \u2028 \x1b é 😀 \uFFFD" // JSON cannot carry the invalid byte
			if !reflect.DeepEqual(back, want) {
				t.Errorf("the data decodes to %+v, want %+v", back, want)
			}
		})
	}

	// A report with no data, or with null as its data, decodes to no data.
	for _, doc := range []string{
		`{"schema":1,"tool":"t","status":"done","exit":0,"last_line":"t: done: no findings (exit 0)","findings":[]}`,
		`{"schema":1,"tool":"t","status":"done","exit":0,"last_line":"t: done: no findings (exit 0)","findings":[],"data":null}`,
		`{"schema":1,"tool":"t","status":"done","exit":0,"last_line":"t: done: no findings (exit 0)","findings":[],"data": null }`,
	} {
		d := Report{Data: "left over"}
		if err := d.UnmarshalJSON([]byte(doc)); err != nil {
			t.Fatal(err)
		}
		if d.Data != nil {
			t.Errorf("%s decodes to the data %#v, want nil", doc, d.Data)
		}
		if b, err := d.MarshalJSON(); err != nil || bytes.Contains(b, []byte(`"data"`)) {
			t.Errorf("%s is written again as %s (%v), want no data key", doc, b, err)
		}
	}

	// Data written by another program keeps its values and loses only its white space.
	var d Report
	doc := `{"schema":1,"tool":"t","status":"done","exit":0,"last_line":"t: done: no findings (exit 0)","findings":[],"data": { "n" : 1.50, "list" : [ 1, 2 ] }}`
	if err := d.UnmarshalJSON([]byte(doc)); err != nil {
		t.Fatal(err)
	}
	if raw, _ := d.Data.(json.RawMessage); string(raw) != `{"n":1.50,"list":[1,2]}` {
		t.Errorf("the decoded data is %q, want the JSON as written, compact", d.Data)
	}
}

// TestJSONBigNumbers checks that whole numbers beyond 2^53, in a field and in data, survive a
// round trip: marshal, unmarshal, marshal gives the same bytes.
func TestJSONBigNumbers(t *testing.T) {
	r := NewReport(Tool{Name: "cfgcheck"})
	r.Add(noteCode.At(Place{}, "key", int64(9007199254740993)))
	r.Add(noteCode.At(Place{}, "key", uint64(18446744073709551615)))
	r.Data = map[string]any{"big": int64(9007199254740993), "list": []any{uint64(18446744073709551615), 1.5}}
	first, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"9007199254740993", "18446744073709551615"} {
		if !strings.Contains(string(first), want) {
			t.Fatalf("first JSON lacks %s:\n%s", want, first)
		}
	}
	var back Report
	if err := json.Unmarshal(first, &back); err != nil {
		t.Fatal(err)
	}
	second, err := json.Marshal(&back)
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Errorf("round trip changed the JSON:\nfirst:  %s\nsecond: %s", first, second)
	}
	if got := back.Findings()[0].Fields["key"]; got != int64(9007199254740993) {
		t.Errorf("decoded field = %#v, want int64(9007199254740993)", got)
	}
}
