package prof

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"testing"
	"time"
)

func generatedSources() map[string][]byte {
	return map[string][]byte{
		"label":  labelHelper("pkg"),
		"alloc":  allocExtra.Helper("pkg"),
		"stable": allocStableExtra.Helper("pkg"),
		"trace":  traceExtra.Helper("pkg"),
		"leaks":  isolateImports([]byte(strings.NewReplacer("%[1]s", "pkg", "%[2]d", "1", "%[3]d", "1", "%[4]d", "1", "%[5]d", "1").Replace(leakHelperSource))),
		"owner":  append([]byte("package pkg\n"), ownerHelper([]string{"TestA"})...),
	}
}

func TestGeneratedSourcesCannotCollideWithPackageNames(t *testing.T) {
	for name, src := range generatedSources() {
		f, err := parser.ParseFile(token.NewFileSet(), name+".go", src, 0)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		for _, imp := range f.Imports {
			if imp.Name == nil || !strings.HasPrefix(imp.Name.Name, importAliasPrefix) {
				t.Errorf("%s: import %s lacks a %s alias", name, imp.Path.Value, importAliasPrefix)
			}
		}
		for _, d := range f.Decls {
			for _, id := range topLevelNames(d) {
				if id != "init" && id != "_" && !strings.HasPrefix(id, "vxprof") {
					t.Errorf("%s: top-level name %q lacks the vxprof prefix", name, id)
				}
			}
		}
	}
}

func topLevelNames(d ast.Decl) []string {
	var out []string
	switch d := d.(type) {
	case *ast.FuncDecl:
		if d.Recv == nil {
			out = append(out, d.Name.Name)
		}
	case *ast.GenDecl:
		for _, s := range d.Specs {
			switch s := s.(type) {
			case *ast.ValueSpec:
				for _, n := range s.Names {
					out = append(out, n.Name)
				}
			case *ast.TypeSpec:
				out = append(out, s.Name.Name)
			}
		}
	}
	return out
}

func TestEveryModeProfilesAPackageThatDeclaresTheHelpersImportNames(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs a labeled fixture binary per mode")
	}
	modes := map[string]Options{
		"cpu":          {NoAlloc: true},
		"alloc":        {},
		"alloc-stable": {AllocStable: true},
		"alloc-fast":   {AllocFast: true},
		"block":        {NoAlloc: true, Block: true},
		"mutex":        {NoAlloc: true, Mutex: true},
		"isolate":      {Isolate: true},
	}
	for name, o := range modes {
		o.Root, o.Patterns, o.Jobs, o.TopN, o.Timeout = fixtureRoot(t), []string{"./collide"}, 1, 3, time.Minute
		res, err := ProfileTests(t.Context(), o)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if len(res.Tests) != 1 || !res.Tests[0].Passed {
			t.Errorf("%s: tests = %+v", name, res.Tests)
		}
	}
}
