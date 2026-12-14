package revive_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis"
)

func TestRangeReplacementLine(t *testing.T) {
	const src = "package p\nfunc f(s []int) {\n\tfor i, _ := range s {\n\t\tprintln(i)\n\t}\n}\n"
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filepath.Join(t.TempDir(), "a.go"), src, 0)
	if err != nil {
		t.Fatal(err)
	}
	tf := fset.File(file.Pos())
	for name, configure := range map[string]func(map[string]any) (*analysis.Analyzer, error){"native": nativeRevive.Configure, "hosted": hostedRevive.Configure} {
		t.Run(name, func(t *testing.T) {
			analyzer, err := configure(map[string]any{"rules": []any{map[string]any{"name": "range"}}})
			if err != nil {
				t.Fatal(err)
			}
			var ds []analysis.Diagnostic
			_, err = analyzer.Run(&analysis.Pass{
				Analyzer: analyzer, Fset: fset, Files: []*ast.File{file},
				Pkg: types.NewPackage("example.org/p", "p"), TypesInfo: &types.Info{},
				ReadFile: func(string) ([]byte, error) { return []byte(src), nil },
				Report:   func(d analysis.Diagnostic) { ds = append(ds, d) },
			})
			if err != nil || len(ds) != 1 || len(ds[0].SuggestedFixes) != 1 {
				t.Fatalf("want one range fix, got %+v, %v", ds, err)
			}
			edits := ds[0].SuggestedFixes[0].TextEdits
			if len(edits) != 1 || edits[0].Pos != tf.LineStart(3) || edits[0].End != tf.LineStart(4)-1 || string(edits[0].NewText) != "\tfor i := range s {\n" {
				t.Errorf("unexpected range edit: %+v", edits)
			}
		})
	}
}
