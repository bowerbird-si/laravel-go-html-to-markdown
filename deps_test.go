package htmltomarkdown_test

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCorePackageStaysFrameworkFree ensures the root htmltomarkdown package
// imports only the Go standard library and golang.org/x/net/html (never
// go.laravel.com), keeping GOARCH=386 builds clean.
func TestCorePackageStaysFrameworkFree(t *testing.T) {
	t.Parallel()

	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read root dir: %v", err)
	}
	fset := token.NewFileSet()
	checked := 0
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		path := filepath.Join(".", name)
		file, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		checked++
		for _, imp := range file.Imports {
			importPath := strings.Trim(imp.Path.Value, `"`)
			if importPath == "golang.org/x/net/html" {
				continue
			}
			firstSeg, _, _ := strings.Cut(importPath, "/")
			if strings.Contains(firstSeg, ".") {
				t.Errorf("%s imports disallowed package %q; core must stay framework-free", path, importPath)
			}
		}
	}
	if checked == 0 {
		t.Fatal("expected at least one Go source file in root package")
	}
}
