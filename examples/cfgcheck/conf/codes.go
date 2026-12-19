package conf

import "github.com/ravistakumar/yardarm"

// Codes is every code cfgcheck can report: its own codes for what is wrong in a file, then the
// kit's codes for a wrong call, a limit and a fault. docs/codes.md and the generated skill are made
// from it.
var Codes = yardarm.NewCatalog("cfgcheck")

// The codes for a line that does not follow the format. Each one says where the line breaks; when
// one character inserted at that place makes the line follow the format, the finding says which
// ("expected ']'") and gives it as the literal to write.
var (
	UnclosedHeader = Codes.Add(yardarm.Code{
		ID:      "unclosed-header",
		Kind:    yardarm.KindInput,
		Finding: "unclosed header [{section}",
		Advice:  []string{"expected '{insert}'", "end the header with ']' right after the name"},
		Write:   "insert",
		Means:   "A section header has no closing ']'.",
		Fix:     "Write ']' at the place the finding names, right after the section name.",
		Example: map[string]any{"section": "server", "insert": "]"},
	})
	UnopenedHeader = Codes.Add(yardarm.Code{
		ID:      "unopened-header",
		Kind:    yardarm.KindInput,
		Finding: "missing '[' in header {section}]",
		Advice:  []string{"expected '{insert}'", "start the header with '['"},
		Write:   "insert",
		Means:   "A line ends with ']' and has no '=': a section header that lost its opening '['.",
		Fix:     "Write '[' at the start of the line.",
		Example: map[string]any{"section": "server", "insert": "["},
	})
	MissingEquals = Codes.Add(yardarm.Code{
		ID:      "missing-equals",
		Kind:    yardarm.KindInput,
		Finding: "missing '=' after {word}",
		Advice:  []string{"expected '{insert}'", "write key = value, or start a comment line with #"},
		Write:   "insert",
		Means:   "A line is not a section header, a comment or a key = value line: it has no '='.",
		Fix:     "Write '=' between the key and its value, or start the line with '#' to make it a comment.",
		Example: map[string]any{"word": "host", "insert": "="},
	})
	EmptyKey = Codes.Add(yardarm.Code{
		ID:      "empty-key",
		Kind:    yardarm.KindInput,
		Finding: "missing key before '='",
		Advice:  []string{"write the key's name before '='"},
		Means:   "A line starts with '=': the key before it is missing.",
		Fix:     "Write the key's name before '='; `cfgcheck keys` lists every key.",
		Example: map[string]any{},
	})
	InvalidKey = Codes.Add(yardarm.Code{
		ID:      "invalid-key",
		Kind:    yardarm.KindInput,
		Finding: "invalid key {key}",
		Advice:  []string{"write the key's name with letters, digits, '_' and '-' only"},
		Means:   "The text before '=' is not a key name. A key name is letters, digits, '_' and '-', with no quotes.",
		Fix:     "Write the key as the schema names it; `cfgcheck keys` lists every key.",
		Example: map[string]any{"key": `"host"`},
	})
	EmptyValue = Codes.Add(yardarm.Code{
		ID:      "empty-value",
		Kind:    yardarm.KindInput,
		Finding: "missing value for {key}",
		Advice:  []string{"write {want} after '='"},
		Means:   "A key has '=' but no value after it.",
		Fix:     "Write the value after '='; `cfgcheck keys` says what each key takes.",
		Example: map[string]any{"key": "server.port", "want": "a whole number"},
	})
	UnterminatedString = Codes.Add(yardarm.Code{
		ID:      "unterminated-string",
		Kind:    yardarm.KindInput,
		Finding: "unterminated string in {key}",
		Advice:  []string{"expected '{insert}'", `end the text with '"' on the same line`},
		Write:   "insert",
		Means:   `A text value starts with '"' but has no closing '"' on its line.`,
		Fix:     `Write '"' where the text ends.`,
		Example: map[string]any{"key": "server.host", "insert": `"`},
	})
	UnmatchedQuote = Codes.Add(yardarm.Code{
		ID:      "unmatched-quote",
		Kind:    yardarm.KindInput,
		Finding: `unmatched '"' in {key}`,
		Advice:  []string{"expected '{insert}'", `put the text between two '"'`},
		Write:   "insert",
		Means:   `A value holds a '"' that does not start it: the text lost its opening '"'.`,
		Fix:     `Write '"' where the text starts.`,
		Example: map[string]any{"key": "server.host", "insert": `"`},
	})
	InvalidEscape = Codes.Add(yardarm.Code{
		ID:      "invalid-escape",
		Kind:    yardarm.KindInput,
		Finding: "invalid escape {escape} in {key}",
		Advice:  []string{`write \\ for a backslash and \" for a quote`},
		Means:   `Text holds a backslash that is not followed by '"' or another backslash, the only two escapes.`,
		Fix:     "Write `\\\\` for a backslash and `\\\"` for a quote.",
		Example: map[string]any{"escape": `\q`, "key": "log.file"},
	})
	UnclosedList = Codes.Add(yardarm.Code{
		ID:      "unclosed-list",
		Kind:    yardarm.KindInput,
		Finding: "unclosed list in {key}",
		Advice:  []string{"expected '{insert}'", "end the list with ']' on the same line"},
		Write:   "insert",
		Means:   "A list has no closing ']'. A list takes one line.",
		Fix:     "Write ']' after the last item.",
		Example: map[string]any{"key": "server.tags", "insert": "]"},
	})
	UnopenedList = Codes.Add(yardarm.Code{
		ID:      "unopened-list",
		Kind:    yardarm.KindInput,
		Finding: "missing '[' before list in {key}",
		Advice:  []string{"expected '{insert}'", "start the list with '['"},
		Write:   "insert",
		Means:   "A value of items separated by ',' ends with ']' but has no opening '['.",
		Fix:     "Write '[' before the first item.",
		Example: map[string]any{"key": "server.tags", "insert": "["},
	})
	MissingComma = Codes.Add(yardarm.Code{
		ID:      "missing-comma",
		Kind:    yardarm.KindInput,
		Finding: "missing ',' between items of {key}",
		Advice:  []string{"expected '{insert}'", "separate the items with ','"},
		Write:   "insert",
		Means:   "Two items of a list follow each other with no ',' between them.",
		Fix:     "Write ',' after the item that ends before the place.",
		Example: map[string]any{"key": "server.tags", "insert": ","},
	})
	InvalidLiteral = Codes.Add(yardarm.Code{
		ID:      "invalid-literal",
		Kind:    yardarm.KindInput,
		Finding: "invalid value {value} for {key}",
		Advice:  []string{"did you mean {suggestion}?", "write {want}"},
		Write:   "suggestion",
		Means:   `A value is not text in double quotes, a whole number, true, false or a list such as ["a", "b"].`,
		Fix:     "Write the value in the form its key takes; text goes in double quotes.",
		Example: map[string]any{"value": "example.com", "key": "server.host", "suggestion": `"example.com"`, "want": "text in double quotes"},
	})
	UnexpectedText = Codes.Add(yardarm.Code{
		ID:      "unexpected-text",
		Kind:    yardarm.KindInput,
		Finding: "unexpected '{text}' {where}",
		Advice:  []string{"remove it; {hint}", "remove it"},
		Means:   "A line goes on after its header, its key or its value, or a list holds a ',' with no item.",
		Fix:     "Remove the extra text, or move a comment to a line of its own that starts with '#'.",
		Example: map[string]any{"text": "# web port", "where": "after the value of server.port", "hint": "a comment takes a line of its own"},
	})
)

// The codes for a file that follows the format but not the schema.
var (
	UnknownSection = Codes.Add(yardarm.Code{
		ID:      "unknown-section",
		Kind:    yardarm.KindInput,
		Finding: "unknown section [{section}]",
		Advice:  []string{"did you mean {suggestion}?", "the sections are {sections}"},
		Write:   "suggestion",
		Means:   "A section header names a section that the schema does not have. Its keys are not checked.",
		Fix:     "Rename the section to the one the advice names; `cfgcheck keys` lists every section and key.",
		Example: map[string]any{"section": "servr", "suggestion": "server", "sections": []string{"server", "log"}},
	})
	DuplicateSection = Codes.Add(yardarm.Code{
		ID:      "duplicate-section",
		Kind:    yardarm.KindInput,
		Finding: "unexpected duplicate section [{section}]",
		Advice:  []string{"move its keys under the first [{section}], on line {first}"},
		Means:   "A section header appears twice in one file.",
		Fix:     "Move the keys under the first header and remove the second header.",
		Example: map[string]any{"section": "server", "first": 2},
	})
	MissingHeader = Codes.Add(yardarm.Code{
		ID:      "missing-header",
		Kind:    yardarm.KindInput,
		Finding: "missing section header before key {key}",
		Advice:  []string{"write [{home}] on a line above it", "the sections are {sections}"},
		Means:   "A key comes before the first section header, so it belongs to no section.",
		Fix:     "Write the section's header on a line above the key.",
		Example: map[string]any{"key": "host", "home": "server", "sections": []string{"server", "log"}},
	})
	UnknownKey = Codes.Add(yardarm.Code{
		ID:      "unknown-key",
		Kind:    yardarm.KindInput,
		Finding: "unknown key {key} in [{section}]",
		Advice:  []string{"did you mean {suggestion}?", "{key} belongs in [{home}]", "the keys of [{section}] are {keys}"},
		Write:   "suggestion",
		Means:   "A key is not one of its section's keys in the schema.",
		Fix:     "Rename the key to the one the advice names, or move it to the section it belongs in.",
		Example: map[string]any{"key": "prot", "section": "server", "suggestion": "port", "home": "log", "keys": []string{"host", "port", "tags"}},
	})
	DuplicateKey = Codes.Add(yardarm.Code{
		ID:      "duplicate-key",
		Kind:    yardarm.KindInput,
		Finding: "unexpected duplicate key {key} in [{section}]",
		Advice:  []string{"keep one; the first is on line {first}"},
		Means:   "A key is set twice in one section.",
		Fix:     "Remove one of the two lines.",
		Example: map[string]any{"key": "port", "section": "server", "first": 4},
	})
	MissingKey = Codes.Add(yardarm.Code{
		ID:      "missing-key",
		Kind:    yardarm.KindInput,
		Finding: "missing key {key} in [{section}]",
		Advice:  []string{"add a line such as {key} = {sample}"},
		Means:   "A key that every file must set is not in the file. The check is skipped when a line breaks the format or the file was cut by --max-bytes.",
		Fix:     "Add the key with its value under its section's header.",
		Example: map[string]any{"key": "port", "section": "server", "sample": "8080"},
	})
	WrongType = Codes.Add(yardarm.Code{
		ID:      "wrong-type",
		Kind:    yardarm.KindInput,
		Finding: "invalid type for {key}: expected {want}, found {found}",
		Advice:  []string{"did you mean {suggestion}?", "write {want}"},
		Write:   "suggestion",
		Means:   "A value has the wrong type for its key, such as text where the key takes a number.",
		Fix:     "Write the value in the type the key takes; `cfgcheck keys` lists each key's type.",
		Example: map[string]any{"key": "server.port", "want": "a whole number", "found": "text", "suggestion": "8080"},
	})
	OutOfRange = Codes.Add(yardarm.Code{
		ID:      "out-of-range",
		Kind:    yardarm.KindInput,
		Finding: "invalid {key} {value}: out of range {min} to {max}",
		Advice:  []string{"write a whole number from {min} to {max}"},
		Means:   "A number is outside the range its key allows.",
		Fix:     "Write a number within the range.",
		Example: map[string]any{"key": "server.port", "value": "70000", "min": 1, "max": 65535},
	})
	NotOneOf = Codes.Add(yardarm.Code{
		ID:      "not-one-of",
		Kind:    yardarm.KindInput,
		Finding: "unknown value {value} for {key}",
		Advice:  []string{"did you mean {suggestion}?", "expected one of {choices}"},
		Write:   "suggestion",
		Means:   "A key that takes one of a few words has another word.",
		Fix:     "Write one of the words the advice lists.",
		Example: map[string]any{"value": `"inof"`, "key": "log.level", "suggestion": "info", "choices": []string{"debug", "info", "warn", "error"}},
	})
)

// NotAFile is the code for a folder named where a file must be.
var NotAFile = Codes.Add(yardarm.Code{
	ID:      "not-a-file",
	Kind:    yardarm.KindUsage,
	Finding: "expected a file, found folder {path}",
	Advice:  []string{"name the files in it, such as {example}", "name a file, not a folder"},
	Means:   "The command line names a folder where a file must be.",
	Fix:     "Name each file to check; a shell pattern such as conf.d/*.conf names all the .conf files in a folder.",
	Example: map[string]any{"path": "conf.d", "example": "conf.d/*.conf"},
})

// The kit's codes that cfgcheck reports, after its own.
var _ = Codes.Use(
	yardarm.UnknownFlag,
	yardarm.MissingValue,
	yardarm.InvalidValue,
	yardarm.UnknownCommand,
	yardarm.MissingOperand,
	yardarm.ExtraOperand,
	yardarm.NoSuchFile,
	yardarm.SizeLimit,
	yardarm.InternalPanic,
	yardarm.Unclassified,
)
