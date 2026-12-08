package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func sourceFiles(t *testing.T, root string) map[string]*ast.File {
	t.Helper()
	out := map[string]*ast.File{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") && path != root {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		tree, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ParseComments)
		if err != nil {
			return err
		}
		out[filepath.ToSlash(path)] = tree
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}
func TestExtBoundary(t *testing.T) {
	owners := map[string]string{"files": "documents", "trash": "documents", "markdown": "formats", "host": "delivery", "process": "delivery"}
	seen := map[string]map[string]bool{}
	for path, file := range sourceFiles(t, ".") {
		for _, imp := range file.Imports {
			name, _ := strconv.Unquote(imp.Path.Value)
			if !strings.HasPrefix(name, "ofam.dev/o-md/ext/") {
				continue
			}
			service := strings.TrimPrefix(name, "ofam.dev/o-md/ext/")
			peer := ""
			parts := strings.Split(path, "/")
			if len(parts) > 2 && parts[0] == "subsystems" {
				peer = parts[1]
			}
			if peer == "" || owners[service] != peer {
				t.Errorf("%s imports %s; owner is %s", path, name, owners[service])
			}
			if seen[service] == nil {
				seen[service] = map[string]bool{}
			}
			seen[service][peer] = true
		}
	}
	for service := range owners {
		if len(seen[service]) != 1 {
			t.Errorf("ext/%s has %d owners; require exactly one", service, len(seen[service]))
		}
	}
}
func TestValuesPure(t *testing.T) {
	for path, file := range sourceFiles(t, "subsystems/values") {
		for _, imp := range file.Imports {
			name, _ := strconv.Unquote(imp.Path.Value)
			if strings.Contains(strings.Split(name, "/")[0], ".") {
				t.Errorf("%s: non-stdlib import %s", path, name)
			}
		}
	}
}
func TestDependencyBoundaries(t *testing.T) {
	const prefix = "ofam.dev/o-md/"
	for path, file := range sourceFiles(t, "subsystems") {
		parts := strings.Split(path, "/")
		for _, imp := range file.Imports {
			name, _ := strconv.Unquote(imp.Path.Value)
			if !strings.HasPrefix(name, prefix) {
				continue
			}
			local := strings.TrimPrefix(name, prefix)
			if strings.HasPrefix(local, "ext/") || local == "subsystems/values" || local == "subsystems/"+parts[1] {
				continue
			}
			t.Errorf("%s imports %s; compose peers through domain contracts", path, name)
		}
	}
}
