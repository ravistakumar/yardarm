package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/ravistakumar/yardarm"
	"github.com/ravistakumar/yardarm/examples/cfgcheck/conf"
)

// toolName is the tool's name. The report is made for a tool of this name, so every line of its
// text starts with the place in the file or with "check_config:".
const toolName = "check_config"

// defaultMaxBytes is how much of the content the tool checks when the call does not say: 1 MiB,
// as cfgcheck's --max-bytes.
const defaultMaxBytes = 1 << 20

// checkConfigTool is the tool as tools/list describes it.
var checkConfigTool = toolInfo{
	Name:  toolName,
	Title: "Check a .conf file",
	Description: "Check the content of a .conf file against cfgcheck's schema: sections [server] and [log], " +
		"key = value lines, # comments. Give the file's name and its whole text; the server reads no files. " +
		"The text content is the report: one line per finding, such as " +
		"\"app.conf:3:1: input: unknown key prot in [server]; did you mean port? [unknown-key]\", " +
		"then a last line with the status. structuredContent is the same report as JSON. " +
		"isError is true unless the status is done.",
	InputSchema: json.RawMessage(`{
		"type": "object",
		"properties": {
			"file": {"type": "string", "minLength": 1, "description": "The file's name, as findings name their place: app.conf"},
			"content": {"type": "string", "description": "The file's whole text"},
			"max_bytes": {"type": "integer", "minimum": 1, "description": "Check at most this many bytes of the content; 1048576 when left out"}
		},
		"required": ["file", "content"],
		"additionalProperties": false
	}`),
	Annotations: &toolAnnotations{ReadOnlyHint: true, OpenWorldHint: false},
}

type toolInfo struct {
	Name        string           `json:"name"`
	Title       string           `json:"title,omitempty"`
	Description string           `json:"description"`
	InputSchema json.RawMessage  `json:"inputSchema"`
	Annotations *toolAnnotations `json:"annotations,omitempty"`
}

type toolAnnotations struct {
	ReadOnlyHint  bool `json:"readOnlyHint"`
	OpenWorldHint bool `json:"openWorldHint"`
}

// codes is the catalog of the codes the server reports about a call's arguments. The findings
// about the content come from conf.Codes.
var codes = yardarm.NewCatalog(toolName)

var (
	missingArgument = codes.Add(yardarm.Code{
		ID:      "missing-argument",
		Kind:    yardarm.KindUsage,
		Finding: "missing argument {argument}",
		Advice:  []string{"add {argument}: {about}"},
		Means:   "The tool call does not give an argument that the tool needs.",
		Fix:     "Call the tool again with the argument the advice names.",
		Example: map[string]any{"argument": "content", "about": "the file's whole text"},
	})
	unknownArgument = codes.Add(yardarm.Code{
		ID:      "unknown-argument",
		Kind:    yardarm.KindUsage,
		Finding: "unknown argument {argument}",
		Advice:  []string{"did you mean {suggestion}?", "the arguments are {arguments}"},
		Write:   "suggestion",
		Means:   "The tool call gives an argument that the tool does not define.",
		Fix:     "Rename the argument as the advice says, or leave it out.",
		Example: map[string]any{"argument": "contents", "suggestion": "content", "arguments": []string{"file", "content", "max_bytes"}},
	})
	invalidArgument = codes.Add(yardarm.Code{
		ID:      "invalid-argument",
		Kind:    yardarm.KindUsage,
		Finding: "invalid value {value} for {argument}",
		Advice:  []string{"{argument} takes {expected}"},
		Means:   "An argument of the tool call has a value of the wrong type or out of range.",
		Fix:     "Give the argument a value of the kind the advice names.",
		Example: map[string]any{"value": `"ten"`, "argument": "max_bytes", "expected": "a whole number of at least 1"},
	})
)

// arguments are check_config's arguments, in the order of its input schema.
var arguments = []string{"file", "content", "max_bytes"}

// check is the work the tool does: cfgcheck's own check of one file. Tests replace it to make
// the work panic.
var check = conf.CheckFile

// checkConfig answers a call of check_config with the kit: it checks the arguments, checks the
// content into a report, and returns the report as the tool's result. A wrong call is a usage
// finding; a panic in the work is an internal-panic finding, so a bug in the tool never reads as
// a refusal of the content.
func checkConfig(args map[string]json.RawMessage) (res yardarm.MCPResult) {
	r := yardarm.NewReport(yardarm.Tool{
		Name:    toolName,
		Version: serverVersion,
		Whole:   "structuredContent has all of it",
	})
	defer func() {
		if v := recover(); v != nil {
			r.Add(yardarm.InternalPanic.At(yardarm.Place{}, "panic", fmt.Sprint(v)))
			res = r.MCPResult()
		}
	}()
	file, content, maxBytes := readArguments(r, args)
	if r.Status() != yardarm.Done {
		return r.MCPResult()
	}
	f := checkContent(r, file, content, maxBytes)
	// The summary is cfgcheck's for one file. It does not name the file: a name such as
	// "errors.conf" would put a word that reads as a failure in the last line of a run that passed.
	r.Summary = fmt.Sprintf("1 file, %s, %s", count(f.Sections, "section", "sections"), count(f.Keys, "key", "keys"))
	r.Data = f
	return r.MCPResult()
}

// checkContent checks content with conf into r and returns what conf learned about the file.
// conf words its size-limit finding for cfgcheck's command line, where --max-bytes raises the
// limit; a tool call raises it with its max_bytes argument, so the finding is said again with
// that. Every other finding goes into r as conf made it.
func checkContent(r *yardarm.Report, file, content string, maxBytes int) conf.File {
	cli := yardarm.NewReport(r.Tool)
	f := check(cli, file, []byte(content), maxBytes)
	for _, x := range cli.Findings() {
		if x.Code == yardarm.SizeLimit.ID {
			x = x.With("flag", "max_bytes")
		}
		r.Add(x)
	}
	return f
}

// readArguments reads check_config's arguments, and adds a usage finding to r for each one that
// is unknown, missing or of the wrong kind.
func readArguments(r *yardarm.Report, args map[string]json.RawMessage) (file, content string, maxBytes int) {
	for _, name := range slices.Sorted(maps.Keys(args)) {
		if !slices.Contains(arguments, name) {
			r.Add(unknownArgument.At(yardarm.Place{Key: name},
				"argument", name, "suggestion", yardarm.Suggest(name, arguments), "arguments", arguments))
		}
	}
	file = textArgument(r, args, "file", "the file's name, such as app.conf", "a file name such as app.conf")
	content = textArgument(r, args, "content", "the file's whole text", "text")
	maxBytes = defaultMaxBytes
	if raw, ok := args["max_bytes"]; ok {
		var n int
		if json.Unmarshal(raw, &n) != nil || n < 1 {
			r.Add(invalidArgument.At(yardarm.Place{Key: "max_bytes"},
				"argument", "max_bytes", "value", compact(raw), "expected", "a whole number of at least 1"))
		} else {
			maxBytes = n
		}
	}
	return file, content, maxBytes
}

// textArgument returns the text argument name, and adds a finding when it is missing, is not
// text, or is empty when it must not be (file).
func textArgument(r *yardarm.Report, args map[string]json.RawMessage, name, about, expected string) string {
	raw, ok := args[name]
	if !ok {
		r.Add(missingArgument.At(yardarm.Place{Key: name}, "argument", name, "about", about))
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) != nil || raw[0] != '"' || (s == "" && name == "file") {
		r.Add(invalidArgument.At(yardarm.Place{Key: name}, "argument", name, "value", compact(raw), "expected", expected))
		return ""
	}
	return s
}

// compact returns the JSON value raw on one line, as a finding quotes it.
func compact(raw json.RawMessage) string {
	var b bytes.Buffer
	if json.Compact(&b, raw) != nil {
		return string(raw)
	}
	return b.String()
}

// count returns n and the noun that agrees with it: "1 key", "5 keys".
func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}
