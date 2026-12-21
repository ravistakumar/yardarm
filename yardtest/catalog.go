package yardtest

import (
	"bytes"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/ravistakumar/yardarm"
)

// CatalogProblems checks every code of c and returns one line per problem, or nil:
//
//   - c.Problems();
//   - a catalog with no codes;
//   - a tool name that holds one of the SuccessWords or ErrorWords: the name starts every last
//     line, so it would make a done line read as a failure or a refused line as a success;
//   - a code that is not a note whose ID holds one of the SuccessWords, such as "not-done": a
//     refused, usage or could-not-tell last line names the ID of its first finding;
//   - a refusal code (kind usage, input or conflict) whose finding template has none of the
//     KindWords, the words slipcatch looks for to tell what kind of error a message reports. So
//     "file {path} exists already" is a problem and "unexpected file {path}: it exists already"
//     is not. A test that accepts other words calls CatalogProblems and leaves out the lines
//     it accepts;
//   - a code whose line, rendered from its Example, is longer than yardarm.HeadBytes.
//
// The line is rendered as a report renders it, with the field "tool" set to the catalog's tool
// name: at no place (so it starts with the tool's name) for the kinds usage, limit, unavailable
// and internal, and at file.conf:10:5 for the others.
func CatalogProblems(c *yardarm.Catalog) []string {
	if c == nil {
		return []string{"the catalog is nil"}
	}
	ps := slices.Clone(c.Problems())
	codes := c.Codes()
	if len(codes) == 0 {
		ps = append(ps, fmt.Sprintf("the catalog of %s has no codes, so nothing was checked", c.Tool()))
	}
	if w := firstWord(c.Tool(), SuccessWords, ErrorWords); w != "" {
		ps = append(ps, fmt.Sprintf("the tool's name %q holds %q, which reads as a success or a failure; the name starts every last line", c.Tool(), w))
	}
	for _, code := range codes {
		if w := firstWord(code.ID, SuccessWords); w != "" && code.Kind != yardarm.KindNote {
			ps = append(ps, fmt.Sprintf("%s: the ID holds %q, which reads as a success; a last line that does not exit 0 names the ID of its first finding", code.ID, w))
		}
		switch code.Kind {
		case yardarm.KindUsage, yardarm.KindInput, yardarm.KindConflict:
			if !hasKindWord(code.Finding) {
				ps = append(ps, fmt.Sprintf("%s: the finding %q has no word that says what kind of error it is, such as unknown, missing, invalid or unexpected", code.ID, code.Finding))
			}
		}
		line, err := exampleLine(c.Tool(), code)
		if err != nil {
			ps = append(ps, fmt.Sprintf("%s: %v", code.ID, err))
		} else if len(line) > yardarm.HeadBytes {
			ps = append(ps, fmt.Sprintf("%s: the example's line is %d bytes, over %d: %q", code.ID, len(line), yardarm.HeadBytes, short(line)))
		}
	}
	return ps
}

// CheckCatalog reports each of CatalogProblems as a test error, then logs one summary line:
//
//	yardtest: catalog of "cfgcheck": 34 codes, 0 problems
func CheckCatalog(t testing.TB, c *yardarm.Catalog) {
	t.Helper()
	ps := CatalogProblems(c)
	tool, n := "", 0
	if c != nil {
		tool, n = c.Tool(), len(c.Codes())
	}
	report(t, ps, fmt.Sprintf("yardtest: catalog of %q: %s, %s", tool, plural(n, "code"), plural(len(ps), "problem")))
}

// field matches a field of a template, which says nothing until it is filled.
var field = regexp.MustCompile(`\{[a-z][a-z0-9_]*\}`)

// hasKindWord reports whether template, without its fields, holds one of the KindWords.
func hasKindWord(template string) bool {
	text := field.ReplaceAllString(template, " ")
	for _, re := range KindWords {
		if re.MatchString(text) {
			return true
		}
	}
	return false
}

// firstWord returns the text of the first match in s of a pattern in lists, or "".
func firstWord(s string, lists ...[]*regexp.Regexp) string {
	for _, list := range lists {
		for _, re := range list {
			if m := re.FindString(s); m != "" {
				return strings.TrimSpace(strings.TrimLeft(m, "-:,.;()[]{}"))
			}
		}
	}
	return ""
}

// exampleLine renders the line of a finding of code made from its Example.
func exampleLine(tool string, code *yardarm.Code) (line string, err error) {
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("rendering the example panicked: %v", v)
		}
	}()
	place := yardarm.At("file.conf", 10, 5)
	switch code.Kind {
	case yardarm.KindUsage, yardarm.KindLimit, yardarm.KindUnavailable, yardarm.KindInternal:
		place = yardarm.Place{}
	}
	var kv []any
	for _, name := range slices.Sorted(maps.Keys(code.Example)) {
		kv = append(kv, name, code.Example[name])
	}
	if _, ok := code.Example["tool"]; !ok {
		kv = append(kv, "tool", tool)
	}
	line, _ = code.At(place, kv...).Line(tool)
	return line, nil
}

// Golden compares got with the file at path and reports a difference as a test error. With
// YARDARM_UPDATE=1 in the environment it writes got to path instead, making its folder, and logs
// that it did; commit the file it wrote.
func Golden(t testing.TB, path string, got []byte) {
	t.Helper()
	if os.Getenv("YARDARM_UPDATE") == "1" {
		if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, got) {
			t.Logf("golden file %s is current", path)
			return
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Errorf("golden file %s: %v", path, err)
			return
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Errorf("golden file %s: %v", path, err)
			return
		}
		t.Logf("golden file %s written (%s)", path, plural(len(got), "byte"))
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Errorf("golden file: %v; run the test with YARDARM_UPDATE=1 to write it", err)
		return
	}
	if !bytes.Equal(want, got) {
		t.Errorf("golden file %s is out of date (%s); run the test with YARDARM_UPDATE=1 to write it again", path, firstDiff(string(want), string(got)))
	}
}
