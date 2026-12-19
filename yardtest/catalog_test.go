package yardtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ravistakumar/yardarm"
)

// goodCode returns a code that passes every check, of kind kind.
func goodCode(id string, kind yardarm.Kind) yardarm.Code {
	return yardarm.Code{
		ID:      id,
		Kind:    kind,
		Finding: "unknown key {key}",
		Advice:  []string{"did you mean {suggestion}?"},
		Write:   "suggestion",
		Means:   "The key is not one the tool knows.",
		Fix:     "Write the key the advice names.",
		Example: map[string]any{"key": "colour", "suggestion": "color"},
	}
}

func catalog(tool string, codes ...yardarm.Code) *yardarm.Catalog {
	c := yardarm.NewCatalog(tool)
	for _, code := range codes {
		c.Add(code)
	}
	return c
}

func TestCatalogGood(t *testing.T) {
	wantNone(t, CatalogProblems(yardarm.Builtin))
	// A note may name a success in its ID, and needs no kind word: it never decides a run.
	note := goodCode("all-done", yardarm.KindNote)
	note.Finding = "{n} keys were checked"
	note.Advice, note.Write = nil, ""
	note.Example = map[string]any{"n": 3}
	wantNone(t, CatalogProblems(catalog("cfgcheck", goodCode("unknown-key", yardarm.KindInput), note)))
}

// TestCatalogRules builds catalogs that break one rule of CatalogProblems at a time and checks
// that it is reported.
func TestCatalogRules(t *testing.T) {
	noKindWord := goodCode("bad-key", yardarm.KindInput)
	noKindWord.Finding = "the key {key} is wrong"
	// The kind word must be in the template's own words, not in a field's name.
	fieldOnly := goodCode("odd-key", yardarm.KindConflict)
	fieldOnly.Finding = "the key {unknown}"
	fieldOnly.Example = map[string]any{"unknown": "x", "suggestion": "y"}
	long := goodCode("long-advice", yardarm.KindInput)
	long.Advice = []string{"did you mean {suggestion}? " + strings.Repeat("read the guide ", 14)}
	badExample := goodCode("no-example", yardarm.KindInput)
	badExample.Example = map[string]any{"suggestion": "color"}
	for _, c := range []struct {
		name string
		c    *yardarm.Catalog
		want string
	}{
		{"a refusal code with no kind word", catalog("cfgcheck", noKindWord),
			`bad-key: the finding "the key {key} is wrong" has no word that says what kind of error it is`},
		{"a kind word only in a field's name", catalog("cfgcheck", fieldOnly),
			`odd-key: the finding "the key {unknown}" has no word that says what kind of error it is`},
		{"a tool name that reads as a success", catalog("lint-passed", goodCode("unknown-key", yardarm.KindInput)),
			`the tool's name "lint-passed" holds "passed", which reads as a success or a failure`},
		{"a tool name that reads as a failure", catalog("fatal-lint", goodCode("unknown-key", yardarm.KindInput)),
			`the tool's name "fatal-lint" holds "fatal", which reads as a success or a failure`},
		{"a refusal code whose ID reads as a success", catalog("cfgcheck", goodCode("not-done", yardarm.KindInput)),
			`not-done: the ID holds "done", which reads as a success`},
		{"a limit code whose ID reads as a success", catalog("cfgcheck", goodCode("check-passed", yardarm.KindLimit)),
			`check-passed: the ID holds "passed", which reads as a success`},
		{"a line over 200 bytes", catalog("cfgcheck", long),
			"long-advice: the example's line is 2"},
		{"a problem of the catalog itself", catalog("cfgcheck", badExample),
			"no-example: Example has no value for key"},
		{"a catalog with no codes", catalog("cfgcheck"),
			"the catalog of cfgcheck has no codes, so nothing was checked"},
		{"no catalog", nil, "the catalog is nil"},
	} {
		t.Run(c.name, func(t *testing.T) {
			wantProblem(t, CatalogProblems(c.c), c.want)
		})
	}
}

func TestCheckCatalogSummary(t *testing.T) {
	rec := &recorder{TB: t}
	CheckCatalog(rec, catalog("cfgcheck", goodCode("not-done", yardarm.KindInput), goodCode("unknown-key", yardarm.KindInput)))
	if got, want := rec.summary(t), `yardtest: catalog of "cfgcheck": 2 codes, 1 problem`; got != want {
		t.Errorf("summary = %q, want %q", got, want)
	}
	if len(rec.errors) != 1 {
		t.Errorf("errors = %q", rec.errors)
	}
}

func TestGolden(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "testdata", "page.md")

	t.Setenv("YARDARM_UPDATE", "")
	rec := &recorder{TB: t}
	Golden(rec, path, []byte("one\n"))
	if len(rec.errors) != 1 || !strings.Contains(rec.errors[0], "run the test with YARDARM_UPDATE=1 to write it") {
		t.Errorf("a missing golden file: errors %q", rec.errors)
	}

	t.Setenv("YARDARM_UPDATE", "1")
	rec = &recorder{TB: t}
	Golden(rec, path, []byte("one\ntwo\n"))
	if got, err := os.ReadFile(path); err != nil || string(got) != "one\ntwo\n" || len(rec.errors) != 0 {
		t.Errorf("update: file %q, %v; errors %q", got, err, rec.errors)
	}
	if len(rec.logs) != 1 || rec.logs[0] != "golden file "+path+" written (8 bytes)" {
		t.Errorf("update: logs %q", rec.logs)
	}
	rec = &recorder{TB: t}
	Golden(rec, path, []byte("one\ntwo\n"))
	if len(rec.logs) != 1 || rec.logs[0] != "golden file "+path+" is current" {
		t.Errorf("update of a current file: logs %q", rec.logs)
	}

	t.Setenv("YARDARM_UPDATE", "")
	rec = &recorder{TB: t}
	Golden(rec, path, []byte("one\ntwo\n"))
	if len(rec.errors) != 0 || len(rec.logs) != 0 {
		t.Errorf("a current file: errors %q, logs %q", rec.errors, rec.logs)
	}
	rec = &recorder{TB: t}
	Golden(rec, path, []byte("one\n2\n"))
	want := `golden file ` + path + ` is out of date (line 2 is "2", not "two"); run the test with YARDARM_UPDATE=1 to write it again`
	if len(rec.errors) != 1 || rec.errors[0] != want {
		t.Errorf("an old file: errors %q, want %q", rec.errors, want)
	}
	for _, s := range append(rec.errors, rec.logs...) {
		if strings.Contains(s, "yardtest: ") {
			t.Errorf("a Golden line holds \"yardtest: \", which make measure reads as a summary: %s", s)
		}
	}
}
