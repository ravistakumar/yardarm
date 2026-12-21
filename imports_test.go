package yardarm

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// kitImports are the packages the kit's own files may import. None of them is os, a package
// under os or net, or syscall, so the kit has no call that opens a file, reads an environment
// variable or makes a connection: it writes only to the writers it is given. SECURITY.md
// promises that. To add an import, add it here, and check that the promise still holds.
var kitImports = []string{
	"bytes", "context", "encoding/json", "errors", "flag", "fmt", "io", "maps", "math", "reflect",
	"slices", "strconv", "strings", "sync", "time", "unicode", "unicode/utf8",
}

// TestKitImports fails when a file of the kit (not a test) imports a package that is not in
// kitImports.
func TestKitImports(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		checked++
		for _, imp := range f.Imports {
			path, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				t.Fatalf("%s: import %s: %v", name, imp.Path.Value, err)
			}
			if !slices.Contains(kitImports, path) {
				t.Errorf("%s imports %q, which is not in kitImports: the kit opens no file, reads no environment variable and uses no network (SECURITY.md)", name, path)
			}
		}
	}
	if checked == 0 {
		t.Fatal("no file of the kit was found, so nothing was checked")
	}
}
