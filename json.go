package yardarm

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// schemaVersion is the version of the JSON report's form, given as "schema".
const schemaVersion = 1

// findingJSON is a finding as the JSON report holds it, keys in order.
type findingJSON struct {
	Kind    Kind           `json:"kind"`
	Code    string         `json:"code"`
	Place   *Place         `json:"place,omitempty"`
	Finding string         `json:"finding"`
	Advice  string         `json:"advice,omitempty"`
	Write   string         `json:"write,omitempty"`
	Fields  map[string]any `json:"fields,omitempty"`
}

// reportJSON is a report as the JSON report holds it, keys in order.
type reportJSON struct {
	Schema   int       `json:"schema"`
	Tool     string    `json:"tool"`
	Version  string    `json:"version,omitempty"`
	Command  string    `json:"command,omitempty"`
	Status   string    `json:"status"`
	Exit     int       `json:"exit"`
	LastLine string    `json:"last_line"`
	Findings []Finding `json:"findings"`
	Data     any       `json:"data,omitempty"`
}

// reportJSONIn is reportJSON as UnmarshalJSON reads it: it tells a key that is missing from a
// key with a zero value.
type reportJSONIn struct {
	Schema   *int            `json:"schema"`
	Tool     string          `json:"tool"`
	Version  string          `json:"version"`
	Command  string          `json:"command"`
	Status   *string         `json:"status"`
	Exit     *int            `json:"exit"`
	LastLine string          `json:"last_line"`
	Findings []Finding       `json:"findings"`
	Data     json.RawMessage `json:"data"`
}

// decodeJSON decodes b into v as json.Unmarshal does, but keeps numbers as json.Number, so a
// whole number beyond 2^53 is not rounded and marshal, unmarshal, marshal gives the same bytes.
func decodeJSON(b []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if err := d.Decode(v); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return errors.New("yardarm: the JSON holds more than one value")
	}
	return nil
}

// marshal encodes v as compact JSON without escaping <, > and &, as the JSON report holds text.
func marshal(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), nil
}

// writeIndented writes the compact JSON b to w, indented by two spaces, with a newline at the end.
func writeIndented(w io.Writer, b []byte) error {
	var out bytes.Buffer
	if err := json.Indent(&out, b, "", "  "); err != nil {
		return err
	}
	out.WriteByte('\n')
	_, err := w.Write(out.Bytes())
	return err
}

func (f Finding) marshalJSON() ([]byte, error) {
	j := findingJSON{
		Kind:    f.Kind,
		Code:    f.Code,
		Finding: f.Finding,
		Advice:  f.Advice,
		Write:   f.Write,
		Fields:  cleanFields(f.Fields),
	}
	if !f.Place.IsZero() {
		p := f.Place
		j.Place = &p
	}
	return marshal(j)
}

func (f *Finding) unmarshalJSON(b []byte) error {
	if string(bytes.TrimSpace(b)) == "null" {
		return nil
	}
	var j findingJSON
	if err := decodeJSON(b, &j); err != nil {
		return err
	}
	if !j.Kind.Valid() {
		return fmt.Errorf("yardarm: finding %q has kind %q, which is not one of the kinds", j.Code, j.Kind)
	}
	if j.Code == "" {
		return errors.New("yardarm: finding has no code")
	}
	*f = Finding{
		Kind:    j.Kind,
		Code:    j.Code,
		Finding: j.Finding,
		Advice:  j.Advice,
		Write:   j.Write,
		Fields:  cleanFields(j.Fields),
	}
	if j.Place != nil {
		f.Place = *j.Place
	}
	return nil
}

// marshal encodes the snapshot as the JSON report, compact. A panic while encoding, which only
// the tool's data can cause (a MarshalJSON with a bug in it), is returned as an error.
func (s *snapshot) marshal() (b []byte, err error) {
	defer func() {
		if v := recover(); v != nil {
			b, err = nil, fmt.Errorf("panic: %v", v)
		}
	}()
	fs := s.findings
	if fs == nil {
		fs = []Finding{}
	}
	data := s.data
	if isNil(data) {
		data = nil // "data" is left out, not written as null
	}
	return marshal(reportJSON{
		Schema:   schemaVersion,
		Tool:     s.tool.Name,
		Version:  s.tool.Version,
		Command:  s.command,
		Status:   s.status.String(),
		Exit:     int(s.status),
		LastLine: s.lastLine(),
		Findings: fs,
		Data:     data,
	})
}

// isNil reports whether v is nil or holds a nil pointer, map, slice, channel, function or
// interface.
func isNil(v any) bool {
	if v == nil {
		return true
	}
	switch rv := reflect.ValueOf(v); rv.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Chan, reflect.Func, reflect.Interface, reflect.UnsafePointer:
		return rv.IsNil()
	}
	return false
}

// final returns a snapshot of r and its JSON report, compact. When the tool's data cannot be
// encoded, or panics while it is encoded, the report leaves it out and holds an Unclassified
// finding that says why, so that the JSON is always written and its status says the run could
// not decide.
func (r *Report) final() (*snapshot, []byte) {
	s := r.snap()
	b, err := s.marshal()
	if err == nil {
		return s, b
	}
	s.data = nil
	s.findings = append(s.findings, Unclassified.At(Place{}, "error", "the report's data cannot be written as JSON: "+err.Error()))
	sortFindings(s.findings)
	s.status = statusOf(s.findings)
	b, err = s.marshal()
	if err != nil {
		// Findings always encode: their fields hold strings, numbers, bools and lists.
		panic("yardarm: the report cannot be written as JSON: " + err.Error())
	}
	return s, b
}

func (r *Report) unmarshalJSON(b []byte) error {
	var j reportJSONIn
	if err := decodeJSON(b, &j); err != nil {
		return err
	}
	switch {
	case j.Schema == nil:
		return errors.New("yardarm: the JSON report has no schema")
	case *j.Schema != schemaVersion:
		return fmt.Errorf("yardarm: the JSON report has schema %d; this version reads schema %d", *j.Schema, schemaVersion)
	case j.Status == nil:
		return errors.New("yardarm: the JSON report has no status")
	case j.Exit == nil:
		return errors.New("yardarm: the JSON report has no exit status")
	}
	status, ok := ParseStatus(*j.Status)
	if !ok {
		return fmt.Errorf("yardarm: the JSON report has status %q, which is not a status", *j.Status)
	}
	if *j.Exit != int(status) {
		return fmt.Errorf("yardarm: the JSON report has status %s and exit %d, which disagree", status, *j.Exit)
	}
	fs := j.Findings
	if len(fs) == 0 {
		fs = nil
	}
	for i, f := range fs {
		// A null finding decodes to nothing; every other one was checked as it was decoded.
		if !f.Kind.Valid() || f.Code == "" {
			return fmt.Errorf("yardarm: finding %d of the JSON report is empty", i+1)
		}
	}
	sorted := slices.Clone(fs)
	sortFindings(sorted)
	if got := statusOf(sorted); got != status {
		return fmt.Errorf("yardarm: the JSON report has status %s, but its findings give %s", status, got)
	}
	r.mu.Lock()
	r.findings = fs
	r.mu.Unlock()
	r.Tool.Name = j.Tool
	r.Tool.Version = j.Version
	r.Command = j.Command
	r.Data = dataFrom(j.Data)
	r.Summary = ""
	if status == Done {
		s := &snapshot{tool: r.Tool, findings: sorted}
		r.Summary = s.summaryFrom(j.LastLine)
	}
	return nil
}

// dataFrom returns the "data" of a JSON report as a decoded report holds it: the JSON itself,
// compact, or nil when the report has no data or has null as its data.
func dataFrom(raw json.RawMessage) any {
	var b bytes.Buffer
	if err := json.Compact(&b, raw); err != nil || b.Len() == 0 || b.String() == "null" {
		return nil // the decoder has checked raw, so only an empty raw fails here
	}
	return json.RawMessage(b.Bytes())
}

// summaryFrom returns the summary that the done last line holds, so that a decoded report
// gives the same last line again; "" when line is not such a line or says "no findings".
func (s *snapshot) summaryFrom(line string) string {
	body, ok := strings.CutPrefix(line, toolPrefix(s.tool.Name)+Done.Phrase()+": ")
	if !ok {
		return ""
	}
	if body, ok = strings.CutSuffix(body, " (exit "+strconv.Itoa(int(Done))+")"); !ok {
		return ""
	}
	if k := s.countKinds(KindNote); k > 0 {
		if body, ok = strings.CutSuffix(body, "; "+count(k, "note", "notes")); !ok {
			return ""
		}
	}
	if body == "no findings" {
		return ""
	}
	return body
}
