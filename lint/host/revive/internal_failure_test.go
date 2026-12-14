package revive

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

func TestAnInternalReviveFailureIsTheRunError(t *testing.T) {
	a, err := Linter(typedapi.ReviveSettings{Rules: []typedapi.ReviveRule{{Name: "var-naming"}}})
	if err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(t.TempDir(), "a.go")
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name, "package a\n\nvar my_var = 1\n", parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	var reported []analysis.Diagnostic
	pass := &analysis.Pass{
		Analyzer:  a,
		Fset:      fset,
		Files:     []*ast.File{f},
		Pkg:       types.NewPackage("example.com/a", "a"),
		TypesInfo: &types.Info{},
		ReadFile:  func(string) ([]byte, error) { return nil, errors.New("unreadable source") },
		Report:    func(d analysis.Diagnostic) { reported = append(reported, d) },
	}
	_, err = a.Run(pass)
	if err == nil || !strings.Contains(err.Error(), "unreadable source") {
		t.Fatalf("got error %v and diagnostics %v, want revive's internal failure as the error", err, reported)
	}
}
