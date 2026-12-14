package core

import (
	"go/ast"
	"go/types"
	"regexp"
	"strings"
	"sync"
)

var versioningPackagePattern = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(`v[0-9]+$`)
})

type importTracker struct {
	Imported map[string][]string
}

func newImportTracker() *importTracker {
	return &importTracker{
		Imported: make(map[string][]string),
	}
}

func (t *importTracker) TrackFile(file *ast.File) {
	for _, imp := range file.Imports {
		t.TrackImport(imp)
	}
}

func (t *importTracker) TrackPackages(pkgs ...*types.Package) {
	for _, pkg := range pkgs {
		t.Imported[pkg.Path()] = []string{pkg.Name()}
	}
}

func (t *importTracker) TrackImport(imported *ast.ImportSpec) {
	importPath := strings.Trim(imported.Path.Value, `"`)
	if imported.Name != nil {
		if imported.Name.Name != "_" {

			t.Imported[importPath] = append(t.Imported[importPath], imported.Name.String())
		}
	} else {
		t.Imported[importPath] = append(t.Imported[importPath], importName(importPath))
	}
}

func importName(importPath string) string {
	parts := strings.Split(importPath, "/")
	name := importPath
	if len(parts) > 0 {
		name = parts[len(parts)-1]
	}

	if len(parts) > 1 && versioningPackagePattern().MatchString(name) {
		name = parts[len(parts)-2]
	}
	return name
}
