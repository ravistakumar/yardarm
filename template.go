package yardarm

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
)

// A template is text with fields: "{name}" stands for the value of the field name, and "{{" and
// "}}" stand for literal braces. A name is a lower-case letter followed by lower-case letters,
// digits and underscores.

// tmplPart is one part of a parsed template: literal text, or a field.
type tmplPart struct {
	text  string // the literal text, when field is ""
	field string // the field's name
}

// parseTemplate splits t into parts. It always returns every part it could read: a brace that
// does not open a field and is not doubled is kept as literal text, and err describes the first
// such brace. Catalog.Problems reports err; rendering goes on with the parts.
func parseTemplate(t string) (parts []tmplPart, err error) {
	var lit strings.Builder
	flush := func() {
		if lit.Len() > 0 {
			parts = append(parts, tmplPart{text: lit.String()})
			lit.Reset()
		}
	}
	for i := 0; i < len(t); {
		switch t[i] {
		case '{':
			if strings.HasPrefix(t[i:], "{{") {
				lit.WriteByte('{')
				i += 2
				continue
			}
			end := strings.IndexByte(t[i+1:], '}')
			if end >= 0 && validFieldName(t[i+1:i+1+end]) {
				flush()
				parts = append(parts, tmplPart{field: t[i+1 : i+1+end]})
				i += end + 2
				continue
			}
			if err == nil {
				if end < 0 {
					err = fmt.Errorf("the { at byte %d is not closed; write {{ for a literal brace", i+1)
				} else {
					err = fmt.Errorf("%q is not a field: a field name is a lower-case letter, then lower-case letters, digits and _", t[i:i+end+2])
				}
			}
			lit.WriteByte('{')
			i++
		case '}':
			if strings.HasPrefix(t[i:], "}}") {
				lit.WriteByte('}')
				i += 2
				continue
			}
			if err == nil {
				err = fmt.Errorf("the } at byte %d closes nothing; write }} for a literal brace", i+1)
			}
			lit.WriteByte('}')
			i++
		default:
			lit.WriteByte(t[i])
			i++
		}
	}
	flush()
	return parts, err
}

// validFieldName reports whether name is a lower-case letter followed by lower-case letters,
// digits and underscores.
func validFieldName(name string) bool {
	if name == "" || name[0] < 'a' || name[0] > 'z' {
		return false
	}
	for i := 1; i < len(name); i++ {
		b := name[i]
		if !(b >= 'a' && b <= 'z' || b >= '0' && b <= '9' || b == '_') {
			return false
		}
	}
	return true
}

// renderParts fills the parts with the fields' values. An unset field renders as "".
func renderParts(parts []tmplPart, fields map[string]any) string {
	var b strings.Builder
	for _, p := range parts {
		if p.field == "" {
			b.WriteString(p.text)
		} else {
			b.WriteString(valueText(fields[p.field]))
		}
	}
	return b.String()
}

// usesField reports whether the parts use the field name.
func usesField(parts []tmplPart, name string) bool {
	for _, p := range parts {
		if p.field != "" && p.field == name {
			return true
		}
	}
	return false
}

// allSet reports whether every field the parts use is set in fields.
func allSet(parts []tmplPart, fields map[string]any) bool {
	for _, p := range parts {
		if p.field != "" && fieldValue(fields[p.field]) == nil {
			return false
		}
	}
	return true
}

// chosenAdvice returns the parsed parts of the first advice template of c whose fields are all
// set, or nil when there is none.
func (c *Code) chosenAdvice(fields map[string]any) []tmplPart {
	for _, a := range c.Advice {
		parts, _ := parseTemplate(a)
		if allSet(parts, fields) {
			if parts == nil {
				// An empty template is chosen too; it renders as "".
				return []tmplPart{}
			}
			return parts
		}
	}
	return nil
}

// usesTool reports whether one of c's templates uses the field "tool".
func (c *Code) usesTool() bool {
	for _, name := range c.Fields() {
		if name == "tool" {
			return true
		}
	}
	return false
}

// finding renders a finding of code c at place p with the given fields, which must already hold
// only set values in the forms fieldValue returns.
func (c *Code) finding(p Place, fields map[string]any) Finding {
	if len(fields) == 0 {
		fields = nil
	}
	f := Finding{Kind: c.Kind, Code: c.ID, Place: p, Fields: fields, code: c}
	parts, _ := parseTemplate(c.Finding)
	f.Finding = renderParts(parts, fields)
	if advice := c.chosenAdvice(fields); advice != nil {
		f.Advice = renderParts(advice, fields)
		if c.Write != "" && usesField(advice, c.Write) {
			f.Write = valueText(fields[c.Write])
		}
	}
	return f
}

// addFields puts the pairs of kv in dst (made when nil) and returns it. A value that is not set
// removes the field. It panics, naming who, when kv has an odd length or a name is not a string:
// both are mistakes in the caller's source.
func addFields(dst map[string]any, kv []any, who string) map[string]any {
	if len(kv)%2 != 0 {
		panic(fmt.Sprintf("yardarm: %s takes pairs of a field name and a value, but got %d values", who, len(kv)))
	}
	for i := 0; i < len(kv); i += 2 {
		name, ok := kv[i].(string)
		if !ok {
			panic(fmt.Sprintf("yardarm: %s takes field names as strings, but value %d is a %T", who, i+1, kv[i]))
		}
		v := fieldValue(kv[i+1])
		if v == nil {
			delete(dst, name)
			continue
		}
		if dst == nil {
			dst = map[string]any{}
		}
		dst[name] = v
	}
	return dst
}

// cleanFields returns a copy of fields with every value in the form fieldValue returns and the
// fields that are not set left out, or nil when none is set.
func cleanFields(fields map[string]any) map[string]any {
	var out map[string]any
	for name, v := range fields {
		if v = fieldValue(v); v != nil {
			if out == nil {
				out = make(map[string]any, len(fields))
			}
			out[name] = v
		}
	}
	return out
}

// fieldValue returns v in the form a finding keeps, or nil when v is not set. A field is set when
// it is present and is not "", nil or an empty slice. Strings, bools, numbers and []string are
// kept (a slice is copied); a json.Number that is a valid number becomes an int64 when it is a
// whole number that fits, a float64 when that writes the same text, else it is kept as it is. Other values become
// text, so the JSON report holds what the text says: an error its message, a fmt.Stringer its
// String, a NaN or an infinity its fmt text, a []byte its string, any other slice or array a
// []string of its elements' text, anything else its fmt text.
func fieldValue(v any) any {
	switch x := v.(type) {
	case nil:
		return nil
	case string:
		if x == "" {
			return nil
		}
		return x
	case []string:
		if len(x) == 0 {
			return nil
		}
		return append([]string(nil), x...)
	case bool, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, uintptr:
		return x
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return fmt.Sprint(x)
		}
		return x
	case float32:
		if math.IsNaN(float64(x)) || math.IsInf(float64(x), 0) {
			return fmt.Sprint(x)
		}
		return x
	case json.Number:
		if x == "" {
			return nil
		}
		if s := string(x); (s[0] == '-' || s[0] >= '0' && s[0] <= '9') && json.Valid([]byte(s)) {
			return numberValue(x)
		}
		return string(x)
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Interface, reflect.Func, reflect.Chan, reflect.Slice, reflect.UnsafePointer:
		if rv.IsNil() {
			return nil
		}
	}
	switch x := v.(type) {
	case []byte:
		return fieldValue(string(x))
	case error, fmt.Stringer:
		// fmt recovers a panic in an Error or String method.
		return fieldValue(fmt.Sprint(x))
	}
	switch rv.Kind() {
	case reflect.String:
		return fieldValue(rv.String())
	case reflect.Bool:
		return rv.Bool()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return rv.Int()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return rv.Uint()
	case reflect.Float32, reflect.Float64:
		return fieldValue(rv.Float())
	case reflect.Slice, reflect.Array:
		if rv.Len() == 0 {
			return nil
		}
		out := make([]string, rv.Len())
		for i := range out {
			out[i] = valueText(fieldValue(rv.Index(i).Interface()))
		}
		return out
	}
	return fieldValue(fmt.Sprint(v))
}

// valueText returns a field value as text puts it: a string as it is, a list joined with ", ",
// anything else in its fmt form, and "" for nil.
func valueText(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case []string:
		return strings.Join(x, ", ")
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			parts[i] = valueText(e)
		}
		return strings.Join(parts, ", ")
	case json.Number:
		return string(x)
	}
	return fmt.Sprint(v)
}

// numberValue returns a valid JSON number n as an int64 when it is a whole number that fits, as a
// float64 when the float64 is written as the same text, and else as n itself, whose text is kept
// exactly (such as a whole number beyond the range of int64).
func numberValue(n json.Number) any {
	if i, err := n.Int64(); err == nil && strconv.FormatInt(i, 10) == string(n) {
		return i
	}
	if f, err := n.Float64(); err == nil {
		if b, err := json.Marshal(f); err == nil && string(b) == string(n) {
			return f
		}
	}
	return n
}
