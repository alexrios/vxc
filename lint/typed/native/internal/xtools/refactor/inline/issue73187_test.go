// Code generated from golang.org/x/tools@v0.52.0/internal/refactor/inline/issue73187_test.go; DO NOT EDIT.

// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package inline

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"strings"
	"testing"

	"golang.org/x/tools/go/ast/inspector"
)

func TestIssue73187(t *testing.T) {
	const src = `package p
func f(args ...string) {
	println(args)
}
func main() {
	f("a", "b")
}
`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "p.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{
		Defs:         make(map[*ast.Ident]types.Object),
		Uses:         make(map[*ast.Ident]types.Object),
		Types:        make(map[ast.Expr]types.TypeAndValue),
		Selections:   make(map[*ast.SelectorExpr]*types.Selection),
		Scopes:       make(map[ast.Node]*types.Scope),
		Implicits:    make(map[ast.Node]types.Object),
		Instances:    make(map[*ast.Ident]types.Instance),
		FileVersions: make(map[*ast.File]string),
	}
	conf := types.Config{}
	pkg, err := conf.Check("p", fset, []*ast.File{file}, info)
	if err != nil {
		t.Fatal(err)
	}

	var fDecl *ast.FuncDecl
	var call *ast.CallExpr
	for _, decl := range file.Decls {
		if fd, ok := decl.(*ast.FuncDecl); ok {
			if fd.Name.Name == "f" {
				fDecl = fd
			} else if fd.Name.Name == "main" {
				call = fd.Body.List[0].(*ast.ExprStmt).X.(*ast.CallExpr)
			}
		}
	}

	curCall, _ := inspector.New([]*ast.File{file}).Root().FindNode(call)
	caller := &Caller{
		Fset:  fset,
		Types: pkg,
		Info:  info,
		Call:  curCall,
	}

	callee, err := AnalyzeCallee(t.Logf, fset, pkg, info, fDecl, []byte(src))
	if err != nil {
		t.Fatal(err)
	}

	callee.impl.Content = bytes.Replace(callee.impl.Content, []byte("...string"), []byte(" []string"), 1)

	if _, err := Inline(caller, callee, &Options{Logf: t.Logf}); err != nil {
		t.Fatalf("Inline failed: %v", err)
	}
}

func TestRecover(t *testing.T) {

	var caller Caller
	var callee Callee
	_, err := Inline(&caller, &callee, &Options{Recover: true})
	if err == nil {
		t.Fatal("Inline unexpectedly succeeded on nil caller")
	}
	if !strings.Contains(err.Error(), "inlining failed") {
		t.Fatalf("expected inlining failed error, got: %v", err)
	}
}
