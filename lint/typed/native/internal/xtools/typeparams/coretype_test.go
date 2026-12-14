// Code generated from golang.org/x/tools@v0.52.0/internal/typeparams/coretype_test.go; DO NOT EDIT.

// Copyright 2022 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package typeparams_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"testing"

	"github.com/versatile-sh/vxc/lint/typed/native/internal/xtools/typeparams"
)

func TestCoreType(t *testing.T) {
	const source = `
	package P

	type Named int

	type A any
	type B interface{~int}
	type C interface{int}
	type D interface{Named}
	type E interface{~int|interface{Named}}
	type F interface{~int|~float32}
	type G interface{chan int|interface{chan int}}
	type H interface{chan int|chan float32}
	type I interface{chan<- int|chan int}
	type J interface{chan int|chan<- int}
	type K interface{<-chan int|chan int}
	type L interface{chan int|<-chan int}
	type M interface{chan int|chan Named}
	type N interface{<-chan int|chan<- int}
	type O interface{chan int|bool}
	type P struct{ Named }
	type Q interface{ Foo() }
	type R interface{ Foo() ; Named }
	type S interface{ Foo() ; ~int }

	type T interface{chan int|interface{chan int}|<-chan int}
`

	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "hello.go", source, 0)
	if err != nil {
		t.Fatal(err)
	}

	var conf types.Config
	pkg, err := conf.Check("P", fset, []*ast.File{f}, nil)
	if err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		expr string
		want string
	}{
		{"Named", "int"},
		{"A", "<nil>"},
		{"B", "int"},
		{"C", "int"},
		{"D", "int"},
		{"E", "int"},
		{"F", "<nil>"},
		{"G", "chan int"},
		{"H", "<nil>"},
		{"I", "chan<- int"},
		{"J", "chan<- int"},
		{"K", "<-chan int"},
		{"L", "<-chan int"},
		{"M", "<nil>"},
		{"N", "<nil>"},
		{"O", "<nil>"},
		{"P", "struct{P.Named}"},
		{"Q", "<nil>"},
		{"R", "int"},
		{"S", "int"},
		{"T", "<-chan int"},
	} {

		tv, err := types.Eval(fset, pkg, 0, test.expr)
		if err != nil {
			t.Fatalf("Eval(%s) failed: %v", test.expr, err)
		}

		ct := typeparams.CoreType(tv.Type)
		var got string
		if ct == nil {
			got = "<nil>"
		} else {
			got = ct.String()
		}
		if got != test.want {
			t.Errorf("CoreType(%s) = %v, want %v", test.expr, got, test.want)
		}
	}
}
