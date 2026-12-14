package gen

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/report"
)

// Brief is everything an AI needs to write a test that kills one surviving mutant.
type Brief struct {
	Mutant        int    `json:"mutant"`
	Function      string `json:"function"`
	File          string `json:"file"`
	FunctionSrc   string `json:"function_source"`
	MutantDiff    string `json:"mutant_diff"`
	NearestTest   string `json:"nearest_test"`
	Prompt        string `json:"prompt"`
	VerifyCommand string `json:"verify_command"`
}

// NewBrief builds the brief of surviving mutant id of rep; id 0 picks the first survivor. reportPath is quoted in the verify command.
func NewBrief(rep *report.Report, reportPath string, id int) (*Brief, error) {
	if rep.Mutation == nil {
		return nil, fmt.Errorf("report has no mutation result")
	}
	m := pickMutant(rep.Mutation.Mutants, id)
	if m == nil {
		return nil, fmt.Errorf("no surviving mutant %d in the report", id)
	}
	path := filepath.Join(rep.Root, filepath.FromSlash(m.File))
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", m.File, err)
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", m.File, err)
	}
	fn := engine.FindFunc(fset, file, m.Function)
	if fn == nil {
		return nil, fmt.Errorf("function %s not found in %s", m.Function, m.File)
	}
	b := &Brief{Mutant: m.ID, Function: m.Function, File: m.File}
	b.FunctionSrc = string(src[fset.Position(fn.Pos()).Offset:fset.Position(fn.End()).Offset])
	b.MutantDiff = mutantDiff(fset, fn, *m)
	b.NearestTest = nearestTest(filepath.Dir(path), fn, *m)
	suggested := filepath.ToSlash(filepath.Join(filepath.Dir(m.File), strings.TrimSuffix(filepath.Base(m.File), ".go")+"_vxaudit_test.go"))
	b.VerifyCommand = fmt.Sprintf("vxaudit verify-test -report %s -mutant %d -test %s", reportPath, m.ID, suggested)
	b.Prompt = fmt.Sprintf("Write a Go test for %s in %s that passes on the current code and fails when this change is applied:\n%s\n"+
		"Assert on the exact result, not only that the call succeeds. Follow the style of the nearest test. Save it as %s (or add it to an existing test file of the package), then run:\n%s\n"+
		"The test is accepted only if it compiles, passes on the original five times, fails on the mutant and stays green under -count=5 -shuffle=on; read the reason it returns and fix the test until it is accepted.",
		m.Function, m.File, b.MutantDiff, suggested, b.VerifyCommand)
	return b, nil
}

func pickMutant(mutants []report.Mutant, id int) *report.Mutant {
	for i := range mutants {
		if mutants[i].Status == report.Survived && (id == 0 || mutants[i].ID == id) {
			return &mutants[i]
		}
	}
	return nil
}

func mutantDiff(fset *token.FileSet, fn *ast.FuncDecl, m report.Mutant) string {
	head := fmt.Sprintf("@@ %s:%d in %s (%s) @@\n", m.File, m.Line, m.Function, m.Operator)
	if m.Operator == "extreme" {
		zero, _ := engine.ZeroReturn(fset, fn)
		return head + "- the whole body of " + m.Function + "\n+ " + zero
	}
	return head + "- " + m.Original + "\n+ " + m.Replacement
}

func nearestTest(dir string, fn *ast.FuncDecl, m report.Mutant) string {
	files, _ := filepath.Glob(filepath.Join(dir, "*_test.go"))
	sort.Strings(files)
	covering := map[string]bool{}
	for _, c := range m.Covering {
		covering[c[strings.LastIndex(c, ".")+1:]] = true
	}
	var fallback string
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, f, src, parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		for _, d := range file.Decls {
			t, ok := d.(*ast.FuncDecl)
			if !ok || t.Recv != nil || !strings.HasPrefix(t.Name.Name, "Test") || t.Body == nil {
				continue
			}
			text := string(src[fset.Position(t.Pos()).Offset:fset.Position(t.End()).Offset])
			if covering[t.Name.Name] {
				return text
			}
			if fallback == "" && strings.Contains(text, fn.Name.Name+"(") {
				fallback = text
			}
		}
	}
	return fallback
}
