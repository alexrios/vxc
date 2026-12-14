// Code generated from golang.org/x/tools@v0.52.0/internal/typesinternal/types.go; DO NOT EDIT.

// Copyright 2020 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package typesinternal

import (
	"go/ast"
	"go/token"
	"go/types"
	"iter"
	"reflect"

	"golang.org/x/tools/go/ast/inspector"
)

func SetUsesCgo(conf *types.Config) bool {
	v := reflect.ValueOf(conf).Elem()

	f := v.FieldByName("go115UsesCgo")
	if !f.IsValid() {
		f = v.FieldByName("UsesCgo")
		if !f.IsValid() {
			return false
		}
	}

	*(*bool)(f.Addr().UnsafePointer()) = true

	return true
}

func ErrorCodeStartEnd(err types.Error) (code ErrorCode, start, end token.Pos, ok bool) {
	var data [3]int

	v := reflect.ValueOf(err)
	for i, name := range []string{"go116code", "go116start", "go116end"} {
		f := v.FieldByName(name)
		if !f.IsValid() {
			return 0, 0, 0, false
		}
		data[i] = int(f.Int())
	}
	return ErrorCode(data[0]), token.Pos(data[1]), token.Pos(data[2]), true
}

func NameRelativeTo(pkg *types.Package) types.Qualifier {
	return func(other *types.Package) string {
		if pkg != nil && pkg == other {
			return ""
		}
		return other.Name()
	}
}

func TypeNameFor(t types.Type) *types.TypeName {
	switch t := t.(type) {
	case *types.Alias:
		return t.Obj()
	case *types.Named:
		return t.Obj()
	case *types.TypeParam:
		return t.Obj()
	case *types.Basic:

		if tname, ok := types.Universe.Lookup(t.Name()).(*types.TypeName); ok {
			return tname
		}
	}
	return nil
}

type NamedOrAlias interface {
	types.Type
	Obj() *types.TypeName
	TypeArgs() *types.TypeList
	TypeParams() *types.TypeParamList
	SetTypeParams(tparams []*types.TypeParam)
}

var (
	_ NamedOrAlias = (*types.Alias)(nil)
	_ NamedOrAlias = (*types.Named)(nil)
)

func Origin(t NamedOrAlias) NamedOrAlias {
	switch t := t.(type) {
	case *types.Alias:
		return t.Origin()
	case *types.Named:
		return t.Origin()
	}
	return t
}

func IsPackageLevel(obj types.Object) bool {
	return obj.Pkg() != nil && obj.Parent() == obj.Pkg().Scope()
}

func NewTypesInfo() *types.Info {
	return &types.Info{
		Types:        map[ast.Expr]types.TypeAndValue{},
		Instances:    map[*ast.Ident]types.Instance{},
		Defs:         map[*ast.Ident]types.Object{},
		Uses:         map[*ast.Ident]types.Object{},
		Implicits:    map[ast.Node]types.Object{},
		Selections:   map[*ast.SelectorExpr]*types.Selection{},
		Scopes:       map[ast.Node]*types.Scope{},
		FileVersions: map[*ast.File]string{},
	}
}

func EnclosingScope(info *types.Info, cur inspector.Cursor) *types.Scope {
	for cur := range cur.Enclosing() {
		n := cur.Node()

		switch f := n.(type) {
		case *ast.FuncDecl:
			n = f.Type
		case *ast.FuncLit:
			n = f.Type
		}
		if b := info.Scopes[n]; b != nil {
			return b
		}
	}
	panic("no Scope for *ast.File")
}

func Imports(pkg *types.Package, path string) bool {
	for _, imp := range pkg.Imports() {
		if imp.Path() == path {
			return true
		}
	}
	return false
}

func ObjectKind(obj types.Object) string {
	switch obj := obj.(type) {
	case *types.PkgName:
		return "package name"
	case *types.Const:
		return "constant"
	case *types.TypeName:
		if obj.IsAlias() {
			return "type alias"
		} else if _, ok := obj.Type().(*types.TypeParam); ok {
			return "type parameter"
		} else {
			return "defined type"
		}
	case *types.Var:
		switch obj.Kind() {
		case types.PackageVar:
			return "package-level variable"
		case types.LocalVar:
			return "local variable"
		case types.RecvVar:
			return "receiver"
		case types.ParamVar:
			return "parameter"
		case types.ResultVar:
			return "result variable"
		case types.FieldVar:
			return "struct field"
		}
	case *types.Func:
		if obj.Signature().Recv() != nil {
			return "method"
		} else {
			return "function"
		}
	case *types.Label:
		return "label"
	case *types.Builtin:
		return "built-in function"
	case *types.Nil:
		return "untyped nil"
	}
	return "unknown symbol"
}

func ImplicitFieldSelections(seln *types.Selection) iter.Seq2[*types.Var, bool] {
	return func(yield func(*types.Var, bool) bool) {
		var (
			t       = seln.Recv()
			indices = seln.Index()
		)
		for _, idx := range indices[:len(indices)-1] {
			ptr, isPtr := t.Underlying().(*types.Pointer)
			if isPtr {
				t = ptr.Elem()
			}
			structType, ok := t.Underlying().(*types.Struct)
			if !ok {
				break
			}
			field := structType.Field(idx)
			if !yield(field, isPtr) {
				break
			}
			t = field.Type()
		}
	}
}

func TupleOf(elems ...types.Type) *types.Tuple {
	params := make([]*types.Var, len(elems))
	for i, elem := range elems {
		params[i] = types.NewParam(token.NoPos, nil, "", elem)
	}
	return types.NewTuple(params...)
}
