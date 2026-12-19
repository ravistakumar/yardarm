package yardarm

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestMCPResult(t *testing.T) {
	r := NewReport(Tool{Name: "t"})
	r.Add(UnknownFlag.At(Arg(1), "flag", "--jsno", "suggestion", "--json"))
	res := r.MCPResult()

	var text bytes.Buffer
	if err := r.WriteText(&text); err != nil {
		t.Fatal(err)
	}
	if len(res.Content) != 1 || res.Content[0].Type != "text" || res.Content[0].Text != text.String() {
		t.Errorf("Content = %+v, want one text item with %q", res.Content, text.String())
	}
	m, err := r.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(res.StructuredContent, m) {
		t.Errorf("StructuredContent = %s, want %s", res.StructuredContent, m)
	}
	if !res.IsError {
		t.Errorf("IsError = false for a usage error")
	}

	b, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"content":[{"type":"text","text":"t: usage: unknown flag --jsno; did you mean --json? [unknown-flag]\nt: usage error: 1 finding; first: unknown-flag (exit 2)\n"}],` +
		`"structuredContent":{"schema":1,"tool":"t","status":"usage","exit":2,"last_line":"t: usage error: 1 finding; first: unknown-flag (exit 2)",` +
		`"findings":[{"kind":"usage","code":"unknown-flag","place":{"arg":1},"finding":"unknown flag --jsno","advice":"did you mean --json?","write":"--json",` +
		`"fields":{"flag":"--jsno","suggestion":"--json"}}]},"isError":true}`
	if string(b) != want {
		t.Errorf("JSON:\n%s\nwant\n%s", b, want)
	}
}

func TestMCPResultStatus(t *testing.T) {
	tests := []struct {
		findings []Finding
		isError  bool
		text     string
	}{
		{nil, false, "t: done: no findings (exit 0)\n"},
		{[]Finding{noteCode.At(Place{}, "key", "k")}, false, "t: note: key k is old [old-key]\nt: done: no findings; 1 note (exit 0)\n"},
		{[]Finding{keyCode.At(InFile("a.conf"), "key", "x")}, true, "a.conf: input: unknown key x in []; see the manual [unknown-key]\nt: refused: 1 finding; first: unknown-key (exit 1)\n"},
		{[]Finding{TimeLimit.At(Place{})}, true, "t: limit: time limit reached before everything was checked [time-limit]\nt: could not tell: time-limit; nothing was found wrong (exit 3)\n"},
	}
	for _, tt := range tests {
		r := NewReport(Tool{Name: "t"})
		r.Add(tt.findings...)
		res := r.MCPResult()
		if res.IsError != tt.isError || res.Content[0].Text != tt.text {
			t.Errorf("MCPResult() = %v, %q; want %v, %q", res.IsError, res.Content[0].Text, tt.isError, tt.text)
		}
	}
}
