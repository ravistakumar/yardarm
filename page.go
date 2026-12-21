package yardarm

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Page returns the catalog's codes page in Markdown: an index table, then one section per code
// with its ID as the heading, so that a reader who searches for the code finds it. Each section
// shows the line an agent sees, rendered from the code's Example, and says what the code means
// and what to do. The page is generated from the source; a test keeps the committed copy current.
func (c *Catalog) Page() []byte {
	tool := c.Tool()
	codes := c.Codes()
	index := []string{"| Code | Kind | Exit | Finding |", "| --- | --- | --- | --- |"}
	for _, code := range codes {
		index = append(index, "| ["+code.ID+"](#"+code.ID+") | "+pageCell(pageProse(string(code.Kind)))+" | "+
			pageExit(code.Kind)+" | "+pageCell(pageCode(code.Finding))+" |")
	}
	blocks := []string{
		"# Codes of " + tool,
		"Every code " + tool + " can report, generated from its source by yardarm. A code keeps its meaning and is never renamed, so\n" +
			"a program or a skill can rely on it. Do not edit this page; it is rewritten from the source.",
		strings.Join(index, "\n"),
	}
	for _, code := range codes {
		blocks = append(blocks, pageCodeBlocks(tool, code)...)
	}
	return pageJoin(blocks)
}

// pageCodeBlocks returns the blocks of code's section on the page of tool: the heading, the
// kind and exit status, the line an agent sees, the templates and fields, what the code means
// and what to do.
func pageCodeBlocks(tool string, code *Code) []string {
	items := []string{"- Finding: " + pageCode(code.Finding)}
	if len(code.Advice) == 0 {
		items = append(items, "- Advice: none")
	} else {
		advice := make([]string, len(code.Advice))
		for i, a := range code.Advice {
			advice[i] = pageCode(a)
		}
		items = append(items, "- Advice: "+strings.Join(advice, "; when that cannot be filled, "))
	}
	if code.Write != "" {
		items = append(items, "- Writes: the value of "+pageCode(code.Write)+", at the place")
	}
	var fields []string
	for _, f := range code.Fields() {
		fields = append(fields, pageCode(f))
	}
	if len(fields) == 0 {
		items = append(items, "- Fields: none")
	} else {
		items = append(items, "- Fields: "+strings.Join(fields, ", "))
	}

	line := pageSampleLine(tool, code)
	fence := strings.Repeat("`", max(3, pageBackticks(line)+1))
	status := code.Kind.Status()
	blocks := []string{
		"## " + code.ID,
		"Kind " + pageCode(string(code.Kind)) + ", exit status " + pageExit(code.Kind) + " (" + status.Phrase() + ").",
		fence + "text\n" + line + "\n" + fence,
		strings.Join(items, "\n"),
	}
	if means := pageProse(code.Means); means != "" {
		blocks = append(blocks, means)
	}
	if fix := pageProse(code.Fix); fix != "" {
		blocks = append(blocks, "What to do: "+fix)
	}
	return blocks
}

// pageSampleLine returns the line of text an agent sees for a finding of code, made from the
// code's Example with the field tool set to tool, even when the Example sets it: a page names
// its catalog's tool. A finding of kind input, conflict or note is placed at line 10, column 5
// of file.conf, as one about a file would be; a finding of any other kind has no place, so its
// line starts with the tool's name.
func pageSampleLine(tool string, code *Code) string {
	fields := maps.Clone(code.Example)
	if fields == nil {
		fields = map[string]any{}
	}
	fields["tool"] = tool
	kv := make([]any, 0, 2*len(fields))
	for _, name := range slices.Sorted(maps.Keys(fields)) {
		kv = append(kv, name, fields[name])
	}
	var place Place
	switch code.Kind {
	case KindInput, KindConflict, KindNote:
		place = At("file.conf", 10, 5)
	}
	line, _ := code.At(place, kv...).Line(tool)
	return line
}

// pageExits says what to do after each exit status, for the table of a skill.
var pageExits = []struct {
	status Status
	todo   string
}{
	{Done, "Nothing to mend."},
	{Refused, "Mend what the findings name, then run the same command again."},
	{Usage, "Correct the command line as the advice says. Nothing was checked yet."},
	{CouldNotTell, "Nothing was found wrong. A limit, a missing service or a bug stopped the run: raise the limit or report it, and do not change the input because of it."},
}

// SkillInfo is what a generated skill says beyond the catalog.
type SkillInfo struct {
	// Name is the skill's name, which must also be the name of the folder the skill is kept in:
	// 1 to 64 characters, each a lower-case letter, a digit or a hyphen, with no hyphen first,
	// last or next to another. Skill panics on any other name.
	Name string
	// Description says what the skill does and when to use it, for the agent that chooses
	// skills: 1 to 1024 characters, counted as the skill holds them, on one line with each run
	// of white space made a single space. Skill panics on an empty or a longer one.
	Description string
	// License is the skill's license, such as "Apache-2.0"; left out when empty.
	License string
	// Title is the first heading.
	Title string
	// Intro is Markdown that follows the title: what the tool does and how to call it.
	Intro string
	// JSON says how to get the JSON report, as a phrase such as "add --json after the command".
	// The skill ends one sentence with it and starts the next with it, upper-casing its first
	// letter there.
	JSON string
}

// The limits of the open Agent Skills format on a skill's name and description, in characters.
const (
	skillNameChars        = 64
	skillDescriptionChars = 1024
)

// Skill returns a SKILL.md in the open Agent Skills format for the tool: the front matter, the
// intro, the exit statuses, how to read a line of text, an error table made from the catalog,
// and how to get the JSON report.
//
// It panics when info.Name or info.Description breaks the format's rules for them, which the
// fields of SkillInfo give: a loader may turn such a skill away. That is a mistake in the
// source, as a malformed ID is for Add, and the test that keeps the committed skill current
// finds it.
func (c *Catalog) Skill(info SkillInfo) []byte {
	tool := c.Tool()

	// The name and the description as the front matter holds them, which is what a loader reads.
	name := pageProse(strings.ToValidUTF8(info.Name, "\uFFFD"))
	if !validSkillName(name) {
		panic(fmt.Sprintf("yardarm: SkillInfo.Name is %q; the Agent Skills format allows 1 to %d lower-case letters, digits and single hyphens between them",
			info.Name, skillNameChars))
	}
	description := pageProse(strings.ToValidUTF8(info.Description, "\uFFFD"))
	switch n := utf8.RuneCountInString(description); {
	case n == 0:
		panic(fmt.Sprintf("yardarm: SkillInfo.Description is empty; the Agent Skills format allows 1 to %d characters", skillDescriptionChars))
	case n > skillDescriptionChars:
		panic(fmt.Sprintf("yardarm: SkillInfo.Description is %d characters; the Agent Skills format allows 1 to %d characters",
			n, skillDescriptionChars))
	}
	front := []string{"---", "name: " + pageYAML(name), "description: " + pageYAML(description)}
	if license := pageProse(info.License); license != "" {
		front = append(front, "license: "+pageYAML(license))
	}
	front = append(front, "metadata:", "  generator: yardarm", "---")

	title := pageProse(info.Title)
	if title == "" {
		title = tool // a heading with no text would be no heading
	}
	blocks := []string{strings.Join(front, "\n"), "# " + title}
	if intro := strings.TrimSpace(info.Intro); intro != "" {
		blocks = append(blocks, intro)
	}

	exits := []string{"| Exit | Status | What to do |", "| --- | --- | --- |"}
	for _, e := range pageExits {
		exits = append(exits, "| "+strconv.Itoa(int(e.status))+" | "+e.status.Phrase()+" | "+e.todo+" |")
	}
	var kinds []string
	for _, k := range Kinds() {
		kinds = append(kinds, string(k))
	}
	rows := []string{"| Code | Exit | Finding | Cause | Fix |", "| --- | --- | --- | --- | --- |"}
	for _, code := range c.Codes() {
		if code.Kind == KindNote {
			continue
		}
		rows = append(rows, "| "+code.ID+" | "+pageExit(code.Kind)+" | "+pageCell(pageCode(code.Finding))+" | "+
			pageCell(pageProse(code.Means))+" | "+pageCell(pageProse(code.Fix))+" |")
	}

	// JSON ends one sentence and starts the next, which add their own full stops, so it loses
	// one of its own; the sentence it starts gets an upper-case first letter. With no JSON, the
	// sentences name the JSON report instead.
	how := strings.TrimSuffix(pageProse(info.JSON), ".")
	whole, holds := how, pageSentence(how)+". It holds"
	if how == "" {
		whole, holds = "the JSON report has all of it", "The JSON report holds"
	}

	blocks = append(blocks,
		"## Exit statuses",
		strings.Join(exits, "\n"),
		"## Reading the output",
		"Each finding is one line on stderr:",
		"```text\nWHERE: KIND: FINDING; ADVICE [CODE]\n```",
		"- WHERE is `FILE:LINE:COLUMN`, or the tool's name when the finding is about the command line.\n"+
			"- KIND is one of "+strings.Join(kinds, ", ")+".\n"+
			"- ADVICE says what to write instead. `did you mean X?` means: write X in place of what the finding names.\n"+
			"  `expected 'X'` means: insert X at the place.\n"+
			"- CODE names a row of the table below.",
		"The last line names the status and the exit status, such as\n"+
			"`"+tool+": refused: 2 findings; first: CODE (exit 1)`. Read the exit status, not only the words.\n"+
			"A line `"+tool+": cut: ...` means some values were shortened or some findings left out: "+whole+".",
		"## Errors",
		strings.Join(rows, "\n"),
		"## The JSON report",
		holds+" the same findings, whole: `status`, `exit`, `last_line`, and for each finding `kind`, `code`,\n"+
			"`place`, `finding`, `advice`, `write` and `fields`.",
	)
	return pageJoin(blocks)
}

// pageSentence returns s with its first letter upper-cased, to start a sentence.
func pageSentence(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if !unicode.IsLower(r) {
		return s
	}
	return string(unicode.ToUpper(r)) + s[n:]
}

// pageJoin returns blocks of Markdown as one document: one blank line between blocks and a
// newline at the end.
func pageJoin(blocks []string) []byte {
	return []byte(strings.Join(blocks, "\n\n") + "\n")
}

// pageExit returns the exit status a finding of kind k gives a run, as text.
func pageExit(k Kind) string {
	return strconv.Itoa(int(k.Status()))
}

// pageProse returns s on one line, with each run of white space made a single space.
func pageProse(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// validSkillName reports whether name is a name the Agent Skills format allows: 1 to 64
// characters, each a lower-case letter, a digit or a hyphen, with no hyphen first, last or next
// to another. The format's specification names a to z and 0 to 9; its reference validator takes
// the letters and digits of every script, and so does this.
func validSkillName(name string) bool {
	n := utf8.RuneCountInString(name)
	if n == 0 || n > skillNameChars || strings.ToLower(name) != name ||
		strings.HasPrefix(name, "-") || strings.HasSuffix(name, "-") || strings.Contains(name, "--") {
		return false
	}
	for _, r := range name {
		if r != '-' && !unicode.IsLetter(r) && !unicode.IsNumber(r) {
			return false
		}
	}
	return true
}

// pageCell returns s for a cell of a Markdown table, each pipe escaped with a backslash.
func pageCell(s string) string {
	return strings.ReplaceAll(s, "|", `\|`)
}

// pageCode returns s as a Markdown code span on one line: fenced with one backtick more than the
// longest run of backticks in s, and padded with a space on each side when s starts or ends
// with a backtick, or starts and ends with a space, since Markdown takes such a pad off again.
func pageCode(s string) string {
	s = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ").Replace(s)
	if s == "" {
		return "` `"
	}
	fence := strings.Repeat("`", pageBackticks(s)+1)
	if s[0] == '`' || s[len(s)-1] == '`' || s[0] == ' ' && s[len(s)-1] == ' ' {
		s = " " + s + " "
	}
	return fence + s + fence
}

// pageBackticks returns the length of the longest run of backticks in s.
func pageBackticks(s string) int {
	longest, run := 0, 0
	for i := 0; i < len(s); i++ {
		if s[i] != '`' {
			run = 0
			continue
		}
		run++
		longest = max(longest, run)
	}
	return longest
}

// pageYAML returns s as a YAML scalar on one line, which YAML reads back as s with each run of
// white space made a single space: plain when YAML reads the plain text as that string, and
// double-quoted otherwise, with \\, \" and \uNNNN escapes.
func pageYAML(s string) string {
	s = pageProse(strings.ToValidUTF8(s, "\uFFFD"))
	if pagePlain(s) {
		return s
	}
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '\\' || r == '"':
			b.WriteByte('\\')
			b.WriteRune(r)
		case !pagePrintable(r):
			fmt.Fprintf(&b, `\u%04X`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// pagePlain reports whether YAML reads s, written plain after a key, as the string s. It is
// not when s is empty; starts with an indicator, a sign, a dot or a digit; holds ": " or " #"
// or ends in ":"; is a word that YAML reads as a bool or null; or holds a character that must
// be escaped.
func pagePlain(s string) bool {
	if s == "" || strings.ContainsRune("-?:,[]{}#&*!|>'\"%@`~=+.0123456789", rune(s[0])) {
		return false
	}
	if strings.Contains(s, ": ") || strings.Contains(s, " #") || strings.HasSuffix(s, ":") {
		return false
	}
	switch strings.ToLower(s) {
	case "y", "n", "yes", "no", "true", "false", "on", "off", "null":
		return false
	}
	return !strings.ContainsFunc(s, func(r rune) bool { return !pagePrintable(r) })
}

// pagePrintable reports whether r may stand as it is in a YAML scalar on one line: a printable
// character of YAML that is not a line break, a tab or a byte order mark.
func pagePrintable(r rune) bool {
	switch {
	case r >= 0x20 && r <= 0x7E:
		return true
	case r >= 0xA0 && r <= 0xD7FF:
		return r != 0x2028 && r != 0x2029
	case r >= 0xE000 && r <= 0xFFFD:
		return r != 0xFEFF
	}
	return r >= 0x10000 && r <= 0x10FFFF
}
