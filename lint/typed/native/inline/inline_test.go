// Code generated from golang.org/x/tools@v0.52.0/go/analysis/passes/inline/inline_test.go; DO NOT EDIT.

// Copyright 2018 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package inline

import (
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"slices"
	"testing"

	gocmp "github.com/google/go-cmp/cmp"
	"github.com/versatile-sh/vxc/lint/typed/native/internal/xtools/testenv"
	"github.com/versatile-sh/vxc/lint/typed/native/internal/xtools/testfiles"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestAnalyzer(t *testing.T) {
	t.Run("a,b", func(t *testing.T) {
		analysistest.RunWithSuggestedFixes(t, analysistest.TestData(), Analyzer, "a", "b")
	})
	t.Run("RemoveImport72035", func(t *testing.T) {
		analysistest.RunWithSuggestedFixes(t, analysistest.TestData(), Analyzer, "rmimport")
	})
	t.Run("Issue76190", func(t *testing.T) {
		dir1 := testfiles.ExtractTxtarFileToTmp(t, "testdata/src/issue76190.txtar")
		analysistest.RunWithSuggestedFixes(t, dir1, Analyzer, "example.com/a", "example.com/b")
	})
	t.Run("Issue77610", func(t *testing.T) {
		dir2 := testfiles.ExtractTxtarFileToTmp(t, "testdata/src/issue77610.txtar")
		analysistest.RunWithSuggestedFixes(t, dir2, Analyzer,
			"example.com/a",
			"example.com/b",
			"example.com/c",
			"example.com/d")
	})
	t.Run("Issue78088", func(t *testing.T) {
		dir3 := testfiles.ExtractTxtarFileToTmp(t, "testdata/src/issue78088.txtar")
		patterns := []string{
			"example.com/g",
			"example.com/h",
		}

		if testenv.Go1Point() >= 26 {
			patterns = append(patterns, "example.com/e", "example.com/f")
		}
		analysistest.RunWithSuggestedFixes(t, dir3, Analyzer, patterns...)
	})
	t.Run("EmbeddedAlias78230", func(t *testing.T) {
		dir := testfiles.ExtractTxtarFileToTmp(t, "testdata/src/embedded_alias.txtar")
		analysistest.Run(t, dir, Analyzer, "example.com")
	})
	t.Run("Issue77844", func(t *testing.T) {
		dir := testfiles.ExtractTxtarFileToTmp(t, "testdata/src/issue77844.txtar")
		analysistest.Run(t, dir, Analyzer, "example.com/main")
	})
	t.Run("Issue78994", func(t *testing.T) {
		dir := testfiles.ExtractTxtarFileToTmp(t, "testdata/src/issue78994.txtar")
		analysistest.RunWithSuggestedFixes(t, dir, Analyzer, "example.com/a")
	})
}

func TestAllowBindingDeclFlag(t *testing.T) {
	saved := allowBindingDecl
	defer func() { allowBindingDecl = saved }()

	run := func(allow bool) {
		name := fmt.Sprintf("binding_%v", allow)
		t.Run(name, func(t *testing.T) {
			allowBindingDecl = allow
			analysistest.RunWithSuggestedFixes(t, analysistest.TestData(), Analyzer, name)
		})
	}
	run(true)
	run(false)
}

func TestTypesWithNames(t *testing.T) {

	testenv.NeedsDefaultImporter(t)

	for _, test := range []struct {
		typeExpr string
		want     []string
	}{
		{
			"int",
			[]string{"int"},
		},
		{
			"*int",
			[]string{"int"},
		},
		{
			"[]*int",
			[]string{"int"},
		},
		{
			"[2]int",
			[]string{"int"},
		},
		{

			"[unsafe.Sizeof(uint(1))]int",
			[]string{"int"},
		},
		{
			"map[string]int",
			[]string{"int", "string"},
		},
		{
			"map[int]struct{x, y int}",
			[]string{"int"},
		},
		{
			"T",
			[]string{"a.T"},
		},
		{
			"iter.Seq[int]",
			[]string{"int", "iter.Seq"},
		},
		{
			"io.Reader",
			[]string{"io.Reader"},
		},
		{
			"map[*io.Writer]map[T]A",
			[]string{"a.A", "a.T", "io.Writer"},
		},
		{
			"func(int, int) (bool, error)",
			[]string{"bool", "error", "int"},
		},
		{
			"func(int, ...string) (T, *T, error)",
			[]string{"a.T", "error", "int", "string"},
		},
		{
			"func(iter.Seq[int])",
			[]string{"int", "iter.Seq"},
		},
		{
			"struct { a int; b bool}",
			[]string{"bool", "int"},
		},
		{
			"struct { io.Reader; a int}",
			[]string{"int", "io.Reader"},
		},
		{
			"map[*string]struct{x chan int; y [2]bool}",
			[]string{"bool", "int", "string"},
		},
		{
			"interface {F(int) bool}",
			[]string{"bool", "int"},
		},
		{
			"interface {io.Reader; F(int) bool}",
			[]string{"bool", "int", "io.Reader"},
		},
		{
			"G",
			[]string{"a.G"},
		},
	} {
		src := `
			package a
			import ("io"; "iter"; "unsafe")
			func _(io.Reader, iter.Seq[int]) uintptr {return unsafe.Sizeof(1)}
			type T int
			type A = T

			func F[G any]() {
				var V ` + test.typeExpr + `
				_ = V
			}`

		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, "a.go", src, 0)
		if err != nil {
			t.Errorf("%s: %v", test.typeExpr, err)
			continue
		}

		info := &types.Info{
			Types:     make(map[ast.Expr]types.TypeAndValue),
			Scopes:    make(map[ast.Node]*types.Scope),
			Defs:      make(map[*ast.Ident]types.Object),
			Implicits: make(map[ast.Node]types.Object),
		}
		conf := &types.Config{
			Error:    func(err error) { t.Fatalf("%s: %v", test.typeExpr, err) },
			Importer: importer.Default(),
		}
		pkg, err := conf.Check(f.Name.Name, fset, []*ast.File{f}, info)
		if err != nil {
			t.Errorf("%s: %v", test.typeExpr, err)
			continue
		}

		typ := pkg.Scope().Lookup("F").(*types.Func).
			Scope().Lookup("V").(*types.Var).Type()
		tns := typenames(typ)

		var got []string
		for _, tn := range tns {
			var prefix string
			if p := tn.Pkg(); p != nil && p.Path() != "" {
				prefix = p.Path() + "."
			}
			got = append(got, prefix+tn.Name())
		}
		slices.Sort(got)
		got = slices.Compact(got)

		if diff := gocmp.Diff(test.want, got); diff != "" {
			t.Errorf("%s: mismatch (-want, +got):\n%s", test.typeExpr, diff)
		}
	}
}
