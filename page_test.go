package yardarm

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// pageTicks returns s with each ^ turned into a backtick, so that Markdown can sit in a raw
// string literal.
func pageTicks(s string) string { return strings.ReplaceAll(s, "^", "`") }

// pageWantPage is the page of a catalog of the tool TOOL that holds UnknownFlag alone, byte for
// byte: the layout every codes page has.
var pageWantPage = pageTicks(`# Codes of TOOL

Every code TOOL can report, generated from its source by yardarm. A code keeps its meaning and is never renamed, so
a program or a skill can rely on it. Do not edit this page; it is rewritten from the source.

| Code | Kind | Exit | Finding |
| --- | --- | --- | --- |
| [unknown-flag](#unknown-flag) | usage | 2 | ^unknown flag {flag}^ |

## unknown-flag

Kind ^usage^, exit status 2 (usage error).

^^^text
TOOL: usage: unknown flag --jsno; did you mean --json? [unknown-flag]
^^^

- Finding: ^unknown flag {flag}^
- Advice: ^did you mean {suggestion}?^; when that cannot be filled, ^the flags are {flags}^
- Writes: the value of ^suggestion^, at the place
- Fields: ^flag^, ^suggestion^, ^flags^

The command line has an option that the command does not define.

What to do: Use the flag the advice names; the tool's help lists every flag.
`)

// pageWantInfo fills every SkillInfo field with its placeholder, so that the skill made with it
// is the layout itself. The name is in lower case, as the format wants it.
var pageWantInfo = SkillInfo{
	Name:        "name",
	Description: "DESCRIPTION",
	License:     "LICENSE",
	Title:       "TITLE",
	Intro:       "INTRO",
	JSON:        "JSON",
}

// pageWantSkill is the skill of the same catalog made with pageWantInfo, byte for byte.
var pageWantSkill = pageTicks(`---
name: name
description: DESCRIPTION
license: LICENSE
metadata:
  generator: yardarm
---

# TITLE

INTRO

## Exit statuses

| Exit | Status | What to do |
| --- | --- | --- |
| 0 | done | Nothing to mend. |
| 1 | refused | Mend what the findings name, then run the same command again. |
| 2 | usage error | Correct the command line as the advice says. Nothing was checked yet. |
| 3 | could not tell | Nothing was found wrong. A limit, a missing service or a bug stopped the run: raise the limit or report it, and do not change the input because of it. |

## Reading the output

Each finding is one line on stderr:

^^^text
WHERE: KIND: FINDING; ADVICE [CODE]
^^^

- WHERE is ^FILE:LINE:COLUMN^, or the tool's name when the finding is about the command line.
- KIND is one of usage, input, conflict, limit, unavailable, internal, note.
- ADVICE says what to write instead. ^did you mean X?^ means: write X in place of what the finding names.
  ^expected 'X'^ means: insert X at the place.
- CODE names a row of the table below.

The last line names the status and the exit status, such as
^TOOL: refused: 2 findings; first: CODE (exit 1)^. Read the exit status, not only the words.
A line ^TOOL: cut: ...^ means some values were shortened or some findings left out: JSON.

## Errors

| Code | Exit | Finding | Cause | Fix |
| --- | --- | --- | --- | --- |
| unknown-flag | 2 | ^unknown flag {flag}^ | The command line has an option that the command does not define. | Use the flag the advice names; the tool's help lists every flag. |

## The JSON report

JSON. It holds the same findings, whole: ^status^, ^exit^, ^last_line^, and for each finding ^kind^, ^code^,
^place^, ^finding^, ^advice^, ^write^ and ^fields^.
`)

// pageTestCatalog returns a catalog of the tool "demo" with a code of every kind but usage
// (pageWantPage has one), with zero, one and three advice templates, a pipe and backticks in
// templates, and codes with and without fields, Write and the field tool.
func pageTestCatalog() *Catalog {
	c := NewCatalog("demo")
	c.Add(Code{
		ID:      "bad-key",
		Kind:    KindInput,
		Finding: "unknown key {key} in [{section}]",
		Advice:  []string{"did you mean {suggestion}?", "the keys are {keys}", "remove {key}"},
		Write:   "suggestion",
		Means:   "The file has a key\nthat the schema does not define.  ",
		Fix:     "Use the key the advice names.",
		Example: map[string]any{"key": "colour", "section": "server", "suggestion": "color", "keys": []string{"color", "host"}},
	})
	c.Add(Code{
		ID:      "pipe-sep",
		Kind:    KindConflict,
		Finding: "unexpected {left} | {right}",
		Means:   "Two values clash.",
		Fix:     "Keep one of them.",
		Example: map[string]any{"left": "a", "right": "b"},
	})
	c.Add(Code{
		ID:      "tick-mark",
		Kind:    KindInput,
		Finding: "unexpected ` in {key}",
		Advice:  []string{"write `{close}`"},
		Means:   "A value holds a backtick.",
		Fix:     "Close the value.",
		Example: map[string]any{"key": "name", "close": "```"},
	})
	c.Add(Code{
		ID:      "no-answer",
		Kind:    KindUnavailable,
		Finding: "no answer from {host}",
		Advice:  []string{"try again when {host} answers"},
		Means:   "A service the tool needs did not answer.",
		Fix:     "Try again later.",
		Example: map[string]any{"host": "example.com"},
	})
	c.Add(Code{
		ID:      "fyi",
		Kind:    KindNote,
		Finding: "nothing to report",
		Means:   "A note that changes nothing.",
		Fix:     "Nothing.",
	})
	c.Use(SizeLimit, InternalPanic)
	return c
}

// pageTestSamples holds the line each code of pageTestCatalog shows on its page.
var pageTestSamples = map[string]string{
	"bad-key":        "file.conf:10:5: input: unknown key colour in [server]; did you mean color? [bad-key]",
	"pipe-sep":       "file.conf:10:5: conflict: unexpected a | b [pipe-sep]",
	"tick-mark":      "file.conf:10:5: input: unexpected ` in name; write ````` [tick-mark]",
	"no-answer":      "demo: unavailable: no answer from example.com; try again when example.com answers [no-answer]",
	"fyi":            "file.conf:10:5: note: nothing to report [fyi]",
	"size-limit":     "demo: limit: size limit reached before all of the input was read; raise the limit of 1048576 bytes with --max-bytes [size-limit]",
	"internal-panic": "demo: internal: internal error in demo: runtime error: index out of range [3] with length 3; report it to the authors of demo [internal-panic]",
}

// pageGolden compares got with the file at path, relative to the package directory. With
// YARDARM_UPDATE=1 in the environment it writes got to the file instead.
func pageGolden(t *testing.T, path string, got []byte) {
	t.Helper()
	if os.Getenv("YARDARM_UPDATE") == "1" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("wrote %s", path)
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v; run YARDARM_UPDATE=1 go test -run Golden . to write it", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s is not current; run YARDARM_UPDATE=1 go test -run Golden . to write it again\n%s",
			path, pageDiff(string(got), string(want)))
	}
}

// pageDiff describes the first line where got and want differ, or returns "" when they are
// equal.
func pageDiff(got, want string) string {
	if got == want {
		return ""
	}
	g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := 0; ; i++ {
		a, b := "(end)", "(end)"
		if i < len(g) {
			a = strconv.Quote(g[i])
		}
		if i < len(w) {
			b = strconv.Quote(w[i])
		}
		if a != b {
			return fmt.Sprintf("line %d:\n got: %s\nwant: %s", i+1, a, b)
		}
	}
}

// pageCheckLayout checks the rules every generated document keeps: at most one blank line
// between blocks, no trailing spaces, a single newline at the end.
func pageCheckLayout(t *testing.T, doc string) {
	t.Helper()
	if !strings.HasSuffix(doc, "\n") || strings.HasSuffix(doc, "\n\n") {
		t.Errorf("does not end in a single newline: %q", doc[max(0, len(doc)-20):])
	}
	if strings.Contains(doc, "\n\n\n") {
		t.Errorf("has two blank lines in a row")
	}
	for i, line := range strings.Split(doc, "\n") {
		if strings.TrimRight(line, " \t") != line {
			t.Errorf("line %d ends in a space: %q", i+1, line)
		}
	}
}

// pageSections splits a page at its second-level headings: the part before the first, then
// each section without its "## ".
func pageSections(page string) []string {
	return strings.Split(page, "\n## ")
}

// pageSamples returns the line inside each fenced text block of doc.
func pageSamples(t *testing.T, doc string) []string {
	t.Helper()
	fence := regexp.MustCompile("^(`{3,})text$")
	lines := strings.Split(doc, "\n")
	var samples []string
	for i := 0; i < len(lines); i++ {
		m := fence.FindStringSubmatch(lines[i])
		if m == nil {
			continue
		}
		if i+2 >= len(lines) || lines[i+2] != m[1] {
			t.Fatalf("the text block at line %d does not hold exactly one line", i+1)
		}
		samples = append(samples, lines[i+1])
		i += 2
	}
	return samples
}

// pageCells splits a table row into its cells as GitHub does: at each pipe that no backslash
// escapes.
func pageCells(row string) []string {
	row = strings.TrimSuffix(strings.TrimPrefix(row, "| "), " |")
	var cells []string
	start := 0
	for i := 0; i < len(row); i++ {
		switch row[i] {
		case '\\':
			i++
		case '|':
			cells = append(cells, strings.TrimSpace(row[start:i]))
			start = i + 1
		}
	}
	return append(cells, strings.TrimSpace(row[start:]))
}

// pageTable returns the body rows of the table that follows the line heading in doc, split
// into cells, after checking that each row has as many cells as the header.
func pageTable(t *testing.T, doc, heading string) [][]string {
	t.Helper()
	_, rest, ok := strings.Cut(doc, heading+"\n\n")
	if !ok {
		t.Fatalf("no %q followed by a blank line", heading)
	}
	table, _, _ := strings.Cut(rest, "\n\n")
	lines := strings.Split(table, "\n")
	if len(lines) < 2 || !strings.HasPrefix(lines[1], "| --- |") {
		t.Fatalf("no table after %q: %q", heading, table)
	}
	width := len(pageCells(lines[0]))
	var rows [][]string
	for _, line := range lines[2:] {
		cells := pageCells(line)
		if len(cells) != width {
			t.Errorf("row has %d cells, the header %d: %q", len(cells), width, line)
		}
		rows = append(rows, cells)
	}
	return rows
}

func TestGoldenBuiltinPage(t *testing.T) {
	pageGolden(t, filepath.Join("docs", "codes.md"), Builtin.Page())
}

func TestPageLayout(t *testing.T) {
	got := string(NewCatalog("TOOL").Use(UnknownFlag).Page())
	if d := pageDiff(got, pageWantPage); d != "" {
		t.Errorf("the page differs from its layout at %s", d)
	}
}

func TestPageEveryCode(t *testing.T) {
	c := pageTestCatalog()
	page := string(c.Page())
	pageCheckLayout(t, page)

	if !strings.HasPrefix(page, "# Codes of demo\n\nEvery code demo can report, ") {
		t.Errorf("the page does not start with its title and intro: %q", page[:min(len(page), 80)])
	}
	codes := c.Codes()
	rows := pageTable(t, page, "Do not edit this page; it is rewritten from the source.")
	if len(rows) != len(codes) {
		t.Fatalf("the index has %d rows for %d codes", len(rows), len(codes))
	}
	sections := pageSections(page)[1:]
	if len(sections) != len(codes) {
		t.Fatalf("the page has %d sections for %d codes", len(sections), len(codes))
	}
	samples := pageSamples(t, page)
	if len(samples) != len(codes) {
		t.Fatalf("the page has %d sample lines for %d codes", len(samples), len(codes))
	}

	for i, code := range codes {
		status := code.Kind.Status()
		exit := strconv.Itoa(int(status))

		wantRow := []string{"[" + code.ID + "](#" + code.ID + ")", string(code.Kind), exit}
		if got := rows[i][:3]; fmt.Sprint(got) != fmt.Sprint(wantRow) {
			t.Errorf("index row %d is %q, want it to start %q", i+1, rows[i], wantRow)
		}

		section := sections[i]
		heading, _, _ := strings.Cut(section, "\n")
		if heading != code.ID {
			t.Errorf("section %d is headed %q, want %q", i+1, heading, code.ID)
			continue
		}
		kind := "\n\nKind `" + string(code.Kind) + "`, exit status " + exit + " (" + status.Phrase() + ").\n\n"
		if !strings.Contains(section, kind) {
			t.Errorf("%s: no line %q", code.ID, strings.TrimSpace(kind))
		}
		if samples[i] != pageTestSamples[code.ID] {
			t.Errorf("%s: sample line\n got: %s\nwant: %s", code.ID, samples[i], pageTestSamples[code.ID])
		}
		if strings.Contains(section, "- Writes:") != (code.Write != "") {
			t.Errorf("%s: a Writes line should be there exactly when Write is set (%q)", code.ID, code.Write)
		}
		means := "\n\n" + strings.Join(strings.Fields(code.Means), " ") + "\n\nWhat to do: " + code.Fix
		if !strings.HasSuffix(strings.TrimSuffix(section, "\n"), means) {
			t.Errorf("%s: the section does not end with its meaning and fix %q", code.ID, means)
		}
	}

	for _, want := range []string{
		// Three advice templates; Write named.
		"- Advice: `did you mean {suggestion}?`; when that cannot be filled, `the keys are {keys}`; " +
			"when that cannot be filled, `remove {key}`\n" +
			"- Writes: the value of `suggestion`, at the place\n" +
			"- Fields: `key`, `section`, `suggestion`, `keys`\n",
		// A pipe is escaped in a table cell only.
		"| [pipe-sep](#pipe-sep) | conflict | 1 | `unexpected {left} \\| {right}` |\n",
		"- Finding: `unexpected {left} | {right}`\n- Advice: none\n- Fields: `left`, `right`\n",
		// Backticks inside a template lengthen the code span's fence.
		"| [tick-mark](#tick-mark) | input | 1 | ``unexpected ` in {key}`` |\n",
		"- Finding: ``unexpected ` in {key}``\n- Advice: `` write `{close}` ``\n- Fields: `key`, `close`\n",
		// A sample line that holds backticks gets a longer fence.
		"\n``````text\n" + pageTestSamples["tick-mark"] + "\n``````\n",
		// No advice, no fields.
		"- Finding: `nothing to report`\n- Advice: none\n- Fields: none\n",
		// The field tool is listed, and the page fills it with the catalog's tool name.
		"- Fields: `limit`, `flag`\n",
		"- Fields: `tool`, `panic`\n",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %q", want)
		}
	}
}

func TestPageStable(t *testing.T) {
	if a, b := Builtin.Page(), Builtin.Page(); !bytes.Equal(a, b) {
		t.Errorf("two pages of Builtin differ at %s", pageDiff(string(a), string(b)))
	}
	for i := 0; i < 10; i++ {
		if a, b := pageTestCatalog().Page(), pageTestCatalog().Page(); !bytes.Equal(a, b) {
			t.Fatalf("two pages of equal catalogs differ at %s", pageDiff(string(a), string(b)))
		}
	}
	page := string(Builtin.Page())
	pageCheckLayout(t, page)
	for _, code := range Builtin.Codes() {
		if !strings.Contains(page, "\n## "+code.ID+"\n") {
			t.Errorf("no heading for %s", code.ID)
		}
		if !strings.Contains(page, "\n| ["+code.ID+"](#"+code.ID+") | ") {
			t.Errorf("no index row for %s", code.ID)
		}
	}
}

func TestPageBuiltinSamplesFit(t *testing.T) {
	codes := Builtin.Codes()
	samples := pageSamples(t, string(Builtin.Page()))
	if len(samples) != len(codes) {
		t.Fatalf("the page of Builtin has %d sample lines for %d codes", len(samples), len(codes))
	}
	for i, line := range samples {
		if len(line) > HeadBytes {
			t.Errorf("%s: the sample line is %d bytes, more than %d: %s", codes[i].ID, len(line), HeadBytes, line)
		}
		if !strings.HasSuffix(line, " ["+codes[i].ID+"]") {
			t.Errorf("%s: the sample line does not end with its code: %s", codes[i].ID, line)
		}
		if strings.Contains(line, "{") {
			t.Errorf("%s: the sample line has an unfilled field: %s", codes[i].ID, line)
		}
	}
}

func TestPageToolName(t *testing.T) {
	c := NewCatalog("demo")
	c.Add(Code{
		ID:      "tool-broke",
		Kind:    KindInternal,
		Finding: "{tool} broke on {thing}",
		Means:   "A bug.",
		Fix:     "Report it.",
		Example: map[string]any{"tool": "other", "thing": "a value"},
	})
	samples := pageSamples(t, string(c.Page()))
	if want := "demo: internal: demo broke on a value [tool-broke]"; len(samples) != 1 || samples[0] != want {
		t.Errorf("the sample lines are %q, want the catalog's tool name in %q", samples, want)
	}
}

func TestPageSkillLayout(t *testing.T) {
	got := string(NewCatalog("TOOL").Use(UnknownFlag).Skill(pageWantInfo))
	if d := pageDiff(got, pageWantSkill); d != "" {
		t.Errorf("the skill differs from its layout at %s", d)
	}
}

// pageFrontMatter reads the front matter of a generated skill as the simple YAML it is: lines
// of "key: value", one level of nesting under a key with no value, and values plain or
// double-quoted. It returns the keys in order, nested ones as "parent.key", and their values. It
// fails the test on a plain value that YAML would not read back as the same string.
func pageFrontMatter(t *testing.T, skill string) (keys []string, values map[string]string) {
	t.Helper()
	rest, ok := strings.CutPrefix(skill, "---\n")
	if !ok {
		t.Fatalf("the skill does not start with ---")
	}
	front, _, ok := strings.Cut(rest, "\n---\n")
	if !ok {
		t.Fatalf("the front matter does not end with ---")
	}
	values = map[string]string{}
	parent := ""
	for _, line := range strings.Split(front, "\n") {
		nested := strings.HasPrefix(line, "  ")
		key, value, ok := strings.Cut(strings.TrimPrefix(line, "  "), ":")
		if !ok || !regexp.MustCompile(`^[a-z][a-z0-9_-]*$`).MatchString(key) {
			t.Fatalf("not a key and a value: %q", line)
		}
		switch {
		case nested && parent == "":
			t.Fatalf("an indented line outside a mapping: %q", line)
		case nested:
			key = parent + "." + key
		default:
			parent = ""
		}
		if value == "" {
			if nested {
				t.Fatalf("a mapping nested twice: %q", line)
			}
			parent = key
			keys = append(keys, key)
			continue
		}
		value, ok = strings.CutPrefix(value, " ")
		if !ok {
			t.Fatalf("no space after the colon: %q", line)
		}
		if strings.HasPrefix(value, `"`) {
			unquoted, err := strconv.Unquote(value)
			if err != nil {
				t.Fatalf("a bad double-quoted value %s: %v", value, err)
			}
			value = unquoted
		} else if problem := pagePlainProblem(value); problem != "" {
			t.Fatalf("the plain value %q %s; it must be quoted", value, problem)
		}
		keys = append(keys, key)
		values[key] = value
	}
	return keys, values
}

// pagePlainProblem says why YAML would not read v, written plain after a key, as the string v,
// or returns "".
func pagePlainProblem(v string) string {
	switch {
	case v == "":
		return "is empty, which YAML reads as null"
	case strings.ContainsAny(v[:1], "-?:,[]{}#&*!|>'\"%@`"):
		return "starts with an indicator"
	case strings.Contains(v, ": ") || strings.HasSuffix(v, ":"):
		return "holds a colon that starts a mapping"
	case strings.Contains(v, " #"):
		return "holds a comment"
	case regexp.MustCompile(`^(?i:y|n|yes|no|true|false|on|off|null|~)$`).MatchString(v):
		return "reads as a bool or null"
	case regexp.MustCompile(`^[-+.]?[0-9.]`).MatchString(v):
		return "may read as a number or a date"
	case strings.ContainsFunc(v, func(r rune) bool { return r < 0x20 || r >= 0x7f && r < 0xa0 }):
		return "holds a control character"
	}
	return ""
}

func TestPageSkillFrontMatter(t *testing.T) {
	c := NewCatalog("demo").Use(UnknownFlag)
	for _, info := range []SkillInfo{
		{Name: "check-config-files", Description: "Checks config files: keys, values and sections.", License: "Apache-2.0"},
		{Name: "x", Description: "Plain words, with a comma and a colon:inside"},
		{Name: "x", Description: "-starts with a dash", License: "  "},
		{Name: "x", Description: `has "quotes" and a \ backslash: here`},
		{Name: "x", Description: "two\nlines\n\n  of text\r\n"},
		{Name: "x", Description: "yes"},
		{Name: "x", Description: "42"},
		{Name: "x", Description: "a #hash"},
		{Name: "x", Description: "ends with a colon:"},
		{Name: "x", Description: "a bell \a and a C1 \u0085\u0086 control: here"},
		{Name: "x", Description: "\"quoted\""},
		{Name: "x", Description: "Prüft Dateien: schnell"},
		{Name: "x", Description: "x", License: "MIT OR Apache-2.0"},
		{Name: "42", Description: "null"},
		{Name: "true", Description: "[a list]", License: "%license"},
	} {
		skill := string(c.Skill(info))
		keys, values := pageFrontMatter(t, skill)
		want := []string{"name", "description", "license", "metadata", "metadata.generator"}
		if strings.TrimSpace(info.License) == "" {
			want = []string{"name", "description", "metadata", "metadata.generator"}
		}
		if fmt.Sprint(keys) != fmt.Sprint(want) {
			t.Errorf("%+v: the front matter has the keys %q, want %q", info, keys, want)
		}
		for key, given := range map[string]string{"name": info.Name, "description": info.Description, "license": info.License} {
			if _, ok := values[key]; !ok {
				continue
			}
			if want := strings.Join(strings.Fields(given), " "); values[key] != want {
				t.Errorf("%s reads back as %q, want %q", key, values[key], want)
			}
		}
		if values["metadata.generator"] != "yardarm" {
			t.Errorf("metadata.generator is %q, want yardarm", values["metadata.generator"])
		}
	}

	skill := string(c.Skill(SkillInfo{Name: "check-config-files", Description: "Checks config files: keys and values."}))
	if want := "\ndescription: \"Checks config files: keys and values.\"\n"; !strings.Contains(skill, want) {
		t.Errorf("a description with \": \" is not quoted: want %q in\n%s", want, skill)
	}
	if want := "\nname: check-config-files\n"; !strings.Contains(skill, want) {
		t.Errorf("a plain name is quoted: want %q", want)
	}
	if strings.Contains(skill, "license:") {
		t.Errorf("a skill with no license has a license line")
	}
}

func TestPageSkillErrors(t *testing.T) {
	c := pageTestCatalog()
	skill := string(c.Skill(SkillInfo{Name: "use-demo", Description: "Runs demo.", JSON: "add --json after the command"}))
	pageCheckLayout(t, skill)

	var want [][]string
	for _, code := range c.Codes() {
		if code.Kind == KindNote {
			continue
		}
		finding := "`" + strings.ReplaceAll(code.Finding, "|", `\|`) + "`"
		if strings.Contains(code.Finding, "`") {
			finding = "``" + code.Finding + "``"
		}
		want = append(want, []string{code.ID, strconv.Itoa(int(code.Kind.Status())), finding,
			strings.Join(strings.Fields(code.Means), " "), code.Fix})
	}
	rows := pageTable(t, skill, "\n## Errors")
	if fmt.Sprintf("%q", rows) != fmt.Sprintf("%q", want) {
		t.Errorf("the error table is\n%q\nwant\n%q", rows, want)
	}
	if strings.Contains(skill, "fyi") {
		t.Errorf("the skill lists the note fyi")
	}
	if !strings.Contains(skill, "\n| pipe-sep | 1 | `unexpected {left} \\| {right}` | Two values clash. | Keep one of them. |\n") {
		t.Errorf("the pipe in a template is not escaped in its row")
	}
	if !strings.Contains(skill, "such as\n`demo: refused: 2 findings;") || !strings.Contains(skill, "A line `demo: cut: ...` means") {
		t.Errorf("the skill does not name the tool in the sample lines")
	}

	exits := pageTable(t, skill, "\n## Exit statuses")
	for i, s := range []Status{Done, Refused, Usage, CouldNotTell} {
		if exits[i][0] != strconv.Itoa(int(s)) || exits[i][1] != s.Phrase() {
			t.Errorf("exit row %d is %q, want status %d %q", i+1, exits[i], s, s.Phrase())
		}
	}
}

func TestPageSkillText(t *testing.T) {
	c := NewCatalog("demo").Use(UnknownFlag)
	for _, tc := range []struct {
		name string
		info SkillInfo
		want []string
	}{
		{
			name: "JSON copied as given, upper-cased to start a sentence",
			info: SkillInfo{Name: "use-demo", Description: "Runs demo.", Title: "Check config files", JSON: " add --json after the command\n"},
			want: []string{
				"\n\n# Check config files\n\n## Exit statuses\n\n",
				"some findings left out: add --json after the command.\n",
				"\n\nAdd --json after the command. It holds the same findings, whole: `status`,",
			},
		},
		{
			name: "one full stop",
			info: SkillInfo{Name: "use-demo", Description: "Runs demo.", JSON: "Add --json after the command."},
			want: []string{
				"some findings left out: Add --json after the command.\n",
				"\n\nAdd --json after the command. It holds the same findings, whole: `status`,",
			},
		},
		{
			name: "no JSON, no title",
			info: SkillInfo{Name: "use-demo", Description: "Runs demo.", Intro: "\n\n  demo checks files.\n\nRun `demo check FILE`.  \n\n"},
			want: []string{
				"\n\n# demo\n\ndemo checks files.\n\nRun `demo check FILE`.\n\n## Exit statuses\n\n",
				"some findings left out: the JSON report has all of it.\n",
				"\n\n## The JSON report\n\nThe JSON report holds the same findings, whole: `status`,",
			},
		},
	} {
		skill := string(c.Skill(tc.info))
		pageCheckLayout(t, skill)
		for _, want := range tc.want {
			if !strings.Contains(skill, want) {
				t.Errorf("%s: the skill lacks %q", tc.name, want)
			}
		}
		if strings.Contains(skill, "..\n") {
			t.Errorf("%s: a sentence ends in two full stops", tc.name)
		}
	}

	if a, b := pageTestCatalog().Skill(pageWantInfo), pageTestCatalog().Skill(pageWantInfo); !bytes.Equal(a, b) {
		t.Errorf("two skills of equal catalogs differ at %s", pageDiff(string(a), string(b)))
	}
}

// The Agent Skills format gives rules for a skill's name and description, and a loader may turn
// a skill that breaks one away. Skill refuses such a skill loudly, as Add refuses a malformed
// ID, so that the test that keeps a tool's skill current finds the mistake.
func TestPageSkillRules(t *testing.T) {
	c := NewCatalog("demo").Use(UnknownFlag)
	skill := func(info SkillInfo) (out string, panicked any) {
		defer func() { panicked = recover() }()
		return string(c.Skill(info)), nil
	}

	// A description of at most 1024 characters, counted as the skill holds it.
	for _, tc := range []struct {
		name        string
		description string
		chars       int // the length of the description as the skill holds it
	}{
		{"1 character", "x", 1},
		{"1024 characters", strings.Repeat("a", 1024), 1024},
		{"1024 characters of two bytes", strings.Repeat("é", 1024), 1024},
		{"long only until its white space is folded", strings.Repeat("word \n\t  ", 200), 999},
	} {
		out, panicked := skill(SkillInfo{Name: "use-demo", Description: tc.description})
		if panicked != nil {
			t.Errorf("%s: Skill panics on a description that fits: %v", tc.name, panicked)
			continue
		}
		_, values := pageFrontMatter(t, out)
		if got := utf8.RuneCountInString(values["description"]); got != tc.chars {
			t.Errorf("%s: the skill holds a description of %d characters, want %d", tc.name, got, tc.chars)
		}
	}
	for _, tc := range []struct {
		name        string
		description string
		want        string // in the panic's message
	}{
		{"1025 characters", strings.Repeat("a", 1025), "is 1025 characters"},
		{"1025 characters of two bytes", strings.Repeat("é", 1025), "is 1025 characters"},
		{"too long after its white space is folded", strings.Repeat("word \n\t  ", 206), "is 1029 characters"},
		{"empty", "", "is empty"},
		{"white space only", " \n\t ", "is empty"},
	} {
		_, panicked := skill(SkillInfo{Name: "use-demo", Description: tc.description})
		if panicked == nil {
			t.Errorf("%s: Skill writes a description the format does not allow", tc.name)
			continue
		}
		msg := fmt.Sprint(panicked)
		for _, want := range []string{"yardarm: ", "SkillInfo.Description", tc.want, "1 to 1024 characters"} {
			if !strings.Contains(msg, want) {
				t.Errorf("%s: the panic says %q, want %q in it", tc.name, msg, want)
			}
		}
	}

	// A name of 1 to 64 lower-case letters, digits and single hyphens between them. The format's
	// reference validator takes the letters and digits of every script, so Skill does too.
	for _, name := range []string{
		"x", "use-demo", "check-config-files", "a1-b2-c3", "42", "true", strings.Repeat("a", 64),
		"prüft-dateien", "技能", "мой-навык", strings.Repeat("é", 64), " use-demo\n",
	} {
		out, panicked := skill(SkillInfo{Name: name, Description: "Runs demo."})
		if panicked != nil {
			t.Errorf("Skill panics on the name %q, which the format allows: %v", name, panicked)
			continue
		}
		// The skill holds the name without the white space around it, which is what a loader reads.
		if _, values := pageFrontMatter(t, out); values["name"] != strings.TrimSpace(name) {
			t.Errorf("the skill holds the name %q, want %q", values["name"], strings.TrimSpace(name))
		}
	}
	for _, name := range []string{
		"", " ", "Use-Demo", "NAME", "НАВЫК", "use demo", "use_demo", "use.demo", "use/demo", "use-demo!",
		"-use-demo", "use-demo-", "use--demo", "-", "bad\xffname", strings.Repeat("a", 65), strings.Repeat("é", 65),
	} {
		_, panicked := skill(SkillInfo{Name: name, Description: "Runs demo."})
		if panicked == nil {
			t.Errorf("Skill writes the name %q, which the format does not allow", name)
			continue
		}
		msg := fmt.Sprint(panicked)
		for _, want := range []string{"yardarm: ", "SkillInfo.Name", strconv.Quote(name), "lower-case letters, digits and single hyphens"} {
			if !strings.Contains(msg, want) {
				t.Errorf("name %q: the panic says %q, want %q in it", name, msg, want)
			}
		}
	}
}

func TestPageYAML(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"check-config-files", "check-config-files"},
		{"Apache-2.0", "Apache-2.0"},
		{"MIT OR Apache-2.0", "MIT OR Apache-2.0"},
		{"Checks .conf files, keys [and] values.", "Checks .conf files, keys [and] values."},
		{`say "hi" a#b`, `say "hi" a#b`},
		{"see https://example.com", "see https://example.com"},
		{"Prüft Dateien", "Prüft Dateien"},
		{"  two\n lines\t", "two lines"},
		{"", `""`},
		{"a: b", `"a: b"`},
		{"a #b", `"a #b"`},
		{"ends:", `"ends:"`},
		{"-x", `"-x"`},
		{"[x]", `"[x]"`},
		{"'x'", `"'x'"`},
		{`"x"`, `"\"x\""`},
		{`a\b: c`, `"a\\b: c"`},
		{"yes", `"yes"`},
		{"No", `"No"`},
		{"~", `"~"`},
		{"1.5", `"1.5"`},
		{".inf", `".inf"`},
		{"2026-12-19", `"2026-12-19"`},
		{"bell\a!", `"bell\u0007!"`},
		{"c1\u0080!", `"c1\u0080!"`},
		{"bom\ufeff!", `"bom\uFEFF!"`},
		{"bad\xffbyte", "bad\ufffdbyte"},
	} {
		if got := pageYAML(tc.in); got != tc.want {
			t.Errorf("pageYAML(%q) = %s, want %s", tc.in, got, tc.want)
		}
	}
}

func TestPageCode(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"a", "`a`"},
		{"unknown flag {flag}", "`unknown flag {flag}`"},
		{"a`b", "``a`b``"},
		{"a``b", "```a``b```"},
		{"`a", "`` `a ``"},
		{"a`", "`` a` ``"},
		{" a ", "`  a  `"},
		{"two\nlines", "`two lines`"},
		{"", "` `"},
	} {
		if got := pageCode(tc.in); got != tc.want {
			t.Errorf("pageCode(%q) = %s, want %s", tc.in, got, tc.want)
		}
	}
}
