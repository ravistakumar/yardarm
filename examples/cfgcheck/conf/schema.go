package conf

import (
	"strconv"
	"strings"
)

// Type is the type of value a key takes.
type Type int

// The types a key can take.
const (
	// Text is text in double quotes: "example.com".
	Text Type = iota + 1
	// Number is a whole number: 8080.
	Number
	// TextList is a list of text on one line: ["web", "api"].
	TextList
)

// String returns the type as `cfgcheck keys` prints it: "text", "number" or "list of text".
func (t Type) String() string {
	switch t {
	case Text:
		return "text"
	case Number:
		return "number"
	case TextList:
		return "list of text"
	}
	return "type(" + strconv.Itoa(int(t)) + ")"
}

// want returns how a finding names what a key of this type takes.
func (t Type) want() string {
	switch t {
	case Text:
		return "text in double quotes"
	case Number:
		return "a whole number"
	case TextList:
		return "a list of text"
	}
	return "a value"
}

// Key is one key of the schema.
type Key struct {
	// Section is the section the key belongs in: "server".
	Section string
	// Name is the key's name within its section: "port".
	Name string
	// Type is the type of value the key takes.
	Type Type
	// Required is true when every file must set the key.
	Required bool
	// Min and Max bound a Number key's value when Max is above Min.
	Min, Max int64
	// OneOf lists the values a Text key may take, when it is not empty.
	OneOf []string
	// Sample is a value for the key as a file writes it, for advice.
	Sample string
}

// Path returns the key as "section.name".
func (k Key) Path() string { return k.Section + "." + k.Name }

// Rule returns the key's rule as `cfgcheck keys` prints it, such as "required, 1 to 65535" or
// "optional, one of debug, info, warn, error".
func (k Key) Rule() string {
	parts := []string{"optional"}
	if k.Required {
		parts[0] = "required"
	}
	if k.Max > k.Min {
		parts = append(parts, strconv.FormatInt(k.Min, 10)+" to "+strconv.FormatInt(k.Max, 10))
	}
	if len(k.OneOf) > 0 {
		parts = append(parts, "one of "+strings.Join(k.OneOf, ", "))
	}
	return strings.Join(parts, ", ")
}

// schema is every key cfgcheck knows, in the order `cfgcheck keys` lists them.
var schema = []Key{
	{Section: "server", Name: "host", Type: Text, Required: true, Sample: `"example.com"`},
	{Section: "server", Name: "port", Type: Number, Required: true, Min: 1, Max: 65535, Sample: "8080"},
	{Section: "server", Name: "tags", Type: TextList, Sample: `["web"]`},
	{Section: "log", Name: "level", Type: Text, OneOf: []string{"debug", "info", "warn", "error"}, Sample: `"info"`},
	{Section: "log", Name: "file", Type: Text, Sample: `"app.log"`},
}

// Keys returns every key of the schema, in the order `cfgcheck keys` lists them.
func Keys() []Key {
	out := make([]Key, len(schema))
	for i, k := range schema {
		k.OneOf = append([]string(nil), k.OneOf...)
		out[i] = k
	}
	return out
}

// Sections returns the names of the schema's sections, in the order of Keys.
func Sections() []string {
	var out []string
	for _, k := range schema {
		if len(out) == 0 || out[len(out)-1] != k.Section {
			out = append(out, k.Section)
		}
	}
	return out
}

// lookup returns the schema's key name in section.
func lookup(section, name string) (Key, bool) {
	for _, k := range schema {
		if k.Section == section && k.Name == name {
			return k, true
		}
	}
	return Key{}, false
}

// knownSection reports whether the schema has a section called name.
func knownSection(name string) bool {
	for _, k := range schema {
		if k.Section == name {
			return true
		}
	}
	return false
}

// sectionKeys returns the names of the keys of section, in schema order.
func sectionKeys(section string) []string {
	var out []string
	for _, k := range schema {
		if k.Section == section {
			out = append(out, k.Name)
		}
	}
	return out
}

// homeOf returns the section whose keys include name, or "" when none does.
func homeOf(name string) string {
	for _, k := range schema {
		if k.Name == name {
			return k.Section
		}
	}
	return ""
}
