// Code generated from golang.org/x/tools@v0.52.0/go/analysis/passes/printf/types.go; DO NOT EDIT.

// Copyright 2018 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package printf

import (
	"fmt"
	"go/ast"
	"go/types"

	"github.com/versatile-sh/vxc/lint/typed/native/internal/xtools/typeparams"
	"golang.org/x/tools/go/analysis"
)

var errorType = types.Universe.Lookup("error").Type().Underlying().(*types.Interface)

func matchArgType(pass *analysis.Pass, t printfArgType, arg ast.Expr) (reason string, ok bool) {
	if t == anyType {
		return "", true
	}

	typ := pass.TypesInfo.Types[arg].Type
	if typ == nil {
		return "", true
	}

	m := &argMatcher{t: t, seen: make(map[types.Type]bool)}
	ok = m.match(typ, true)
	return m.reason, ok
}

type argMatcher struct {
	t      printfArgType
	seen   map[types.Type]bool
	reason string
}

func (m *argMatcher) match(typ types.Type, topLevel bool) bool {
	if m.t == argError {
		return types.ConvertibleTo(typ, errorType)
	}

	if isFormatter(typ) {
		return true
	}

	if m.t&argString != 0 && isConvertibleToString(typ) {
		return true
	}

	if typ, _ := types.Unalias(typ).(*types.TypeParam); typ != nil {
		if m.seen[typ] {
			return true
		}
		m.seen[typ] = true
		terms, err := typeparams.StructuralTerms(typ)
		if err != nil {
			return true
		}

		if len(terms) == 0 {

			if m.t == anyType {
				panic("unexpected printfArgType")
			}
			return false
		}

		reportReason := len(m.seen) == 1

		for _, term := range terms {
			if !m.match(term.Type(), topLevel) {
				if reportReason {
					if term.Tilde() {
						m.reason = fmt.Sprintf("contains ~%s", term.Type())
					} else {
						m.reason = fmt.Sprintf("contains %s", term.Type())
					}
				}
				return false
			}
		}
		return true
	}

	typ = typ.Underlying()
	if m.seen[typ] {
		return true
	}
	m.seen[typ] = true

	switch typ := typ.(type) {
	case *types.Signature:
		return m.t == argPointer

	case *types.Map:
		if m.t == argPointer {
			return true
		}
		return m.match(typ.Key(), false) && m.match(typ.Elem(), false)

	case *types.Chan:
		return m.t&argPointer != 0

	case *types.Array:
		if types.Identical(typ.Elem().Underlying(), types.Typ[types.Byte]) && m.t&argString != 0 {
			return true
		}
		return m.match(typ.Elem(), false)

	case *types.Slice:
		if types.Identical(typ.Elem().Underlying(), types.Typ[types.Byte]) && m.t&argString != 0 {
			return true
		}
		if m.t == argPointer {
			return true
		}
		return m.match(typ.Elem(), false)

	case *types.Pointer:
		if typ.Elem() == types.Typ[types.Invalid] {
			return true
		}
		if m.t == argPointer {
			return true
		}

		if typeparams.IsTypeParam(typ.Elem()) {
			return true
		}

		under := typ.Elem().Underlying()
		switch under.(type) {
		case *types.Struct:
		case *types.Array:
		case *types.Slice:
		case *types.Map:
		default:
			if m.t&argPointer == 0 && m.t&argInt != 0 {
				m.reason = "use %p for a pointer"
			}
			return m.t&argPointer != 0
		}
		if !topLevel {
			return false
		}
		return m.match(under, false)

	case *types.Struct:
		for typf := range typ.Fields() {
			if !m.match(typf.Type(), false) {
				return false
			}
			if m.t&argString != 0 && !typf.Exported() && isConvertibleToString(typf.Type()) {
				return false
			}
		}
		return true

	case *types.Interface:
		return true

	case *types.Basic:
		switch typ.Kind() {
		case types.UntypedBool,
			types.Bool:
			return m.t&argBool != 0

		case types.Byte:
			return m.t&(argInt|argByte) != 0

		case types.Rune, types.UntypedRune:
			return m.t&(argInt|argRune) != 0

		case types.UntypedInt,
			types.Int,
			types.Int8,
			types.Int16,
			types.Int64,
			types.Uint,
			types.Uint16,
			types.Uint32,
			types.Uint64,
			types.Uintptr:
			return m.t&argInt != 0

		case types.UntypedFloat,
			types.Float32,
			types.Float64:
			return m.t&argFloat != 0

		case types.UntypedComplex,
			types.Complex64,
			types.Complex128:
			return m.t&argComplex != 0

		case types.UntypedString,
			types.String:
			return m.t&argString != 0

		case types.UnsafePointer:
			if m.t&argPointer == 0 && m.t&argInt != 0 {
				m.reason = "use %p for a pointer"
			}
			return m.t&argPointer != 0

		case types.UntypedNil:
			return false

		case types.Invalid:
			return true
		}
		panic("unreachable")
	}

	return false
}

func isConvertibleToString(typ types.Type) bool {
	if bt, ok := types.Unalias(typ).(*types.Basic); ok && bt.Kind() == types.UntypedNil {
		return false
	}
	if types.ConvertibleTo(typ, errorType) {
		return true
	}

	if obj, _, _ := types.LookupFieldOrMethod(typ, false, nil, "String"); obj != nil {
		if fn, ok := obj.(*types.Func); ok {
			sig := fn.Type().(*types.Signature)
			if sig.Params().Len() == 0 &&
				sig.Results().Len() == 1 &&
				sig.Results().At(0).Type() == types.Typ[types.String] {
				return true
			}
		}
	}

	return false
}
