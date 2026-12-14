package gocritic

import (
	"go/ast"
	"go/types"

	"github.com/go-toolsmith/astcast"
	"github.com/go-toolsmith/astcopy"
	"github.com/go-toolsmith/astequal"
)

type hugeParam struct{ c *context }

func newHugeParam(c *context) walker { return funcDeclWalker{&hugeParam{c: c}} }

func (v *hugeParam) visitFuncDecl(decl *ast.FuncDecl) {
	if v.isImplementStringer(decl) {
		return
	}
	if decl.Recv != nil {
		v.checkParams(decl.Recv.List)
	}
	v.checkParams(decl.Type.Params.List)
}

func (*hugeParam) isImplementStringer(decl *ast.FuncDecl) bool {
	return decl.Recv != nil &&
		decl.Name.Name == "String" &&
		decl.Type != nil &&
		len(decl.Type.Params.List) == 0 &&
		decl.Type.Results != nil &&
		len(decl.Type.Results.List) == 1 &&
		astcast.ToIdent(decl.Type.Results.List[0].Type).Name == "string"
}

func (v *hugeParam) checkParams(params []*ast.Field) {
	for _, p := range params {
		for _, id := range p.Names {
			size, ok := v.c.sizeOf(v.c.typeOf(id))
			if ok && size >= int64(v.c.params.Int("sizeThreshold")) {
				v.c.report(id, "%s is heavy (%d bytes); consider passing it by pointer", id, size)
			}
		}
	}
}

type paramTypeCombine struct{ c *context }

func newParamTypeCombine(c *context) walker { return allFuncDeclWalker{&paramTypeCombine{c: c}} }

func (v *paramTypeCombine) visitFuncDecl(decl *ast.FuncDecl) {
	typ := v.optimizeFuncType(decl.Type)
	if !astequal.Expr(typ, decl.Type) {
		v.c.report(decl.Type, "%s could be replaced with %s", decl.Type, typ)
	}
}

func (v *paramTypeCombine) optimizeFuncType(f *ast.FuncType) *ast.FuncType {
	out := astcopy.FuncType(f)
	out.Params = v.optimizeParams(f.Params)
	out.Results = v.optimizeParams(f.Results)
	return out
}

func (v *paramTypeCombine) optimizeParams(params *ast.FieldList) *ast.FieldList {
	if params == nil || len(params.List) < 2 || len(params.List[0].Names) == 0 || v.multiLine(params) {
		return params
	}
	names := make([]*ast.Ident, len(params.List[0].Names))
	copy(names, params.List[0].Names)
	list := []*ast.Field{{Names: names, Type: params.List[0].Type}}
	for i, p := range params.List[1:] {
		names = make([]*ast.Ident, len(p.Names))
		copy(names, p.Names)
		if astequal.Expr(p.Type, params.List[i].Type) {
			list[len(list)-1].Names = append(list[len(list)-1].Names, names...)
		} else {
			list = append(list, &ast.Field{Names: names, Type: params.List[i+1].Type})
		}
	}
	return &ast.FieldList{List: list}
}

func (v *paramTypeCombine) multiLine(params *ast.FieldList) bool {
	return v.c.fset.Position(params.Opening).Line != v.c.fset.Position(params.Closing).Line
}

type unnamedResult struct{ c *context }

func newUnnamedResult(c *context) walker { return funcDeclWalker{&unnamedResult{c: c}} }

func (v *unnamedResult) visitFuncDecl(decl *ast.FuncDecl) {
	if v.c.params.Bool("checkExported") && !decl.Name.IsExported() {
		return
	}
	results := decl.Type.Results
	switch {
	case results == nil:
		return
	case len(results.List) != 0 && results.List[0].Names != nil:
		return
	}
	typeName := func(x ast.Expr) string { return v.typeName(v.c.typeOf(x)) }
	isError := func(x ast.Expr) bool { return qualifiedName(x) == "error" }
	isBool := func(x ast.Expr) bool { return qualifiedName(x) == "bool" }

	if results.NumFields() == 2 {
		typ1, typ2 := results.List[0].Type, results.List[1].Type
		name1, name2 := typeName(typ1), typeName(typ2)
		cond := (name1 != name2 && name2 != "") ||
			(!isError(typ1) && isError(typ2)) ||
			(!isBool(typ1) && isBool(typ2))
		if !cond {
			v.c.report(decl, "consider giving a name to these results")
		}
		return
	}

	seen := make(map[string]bool, len(results.List))
	for i := range results.List {
		typ := results.List[i].Type
		name := typeName(typ)
		isLast := i == len(results.List)-1
		if seen[name] && (!isLast || (!isError(typ) && !isBool(typ))) {
			v.c.report(decl, "consider giving a name to these results")
			return
		}
		seen[name] = true
	}
}

func (v *unnamedResult) typeName(typ types.Type) string {
	switch typ := typ.(type) {
	case *types.Array:
		return v.typeName(typ.Elem())
	case *types.Pointer:
		return v.typeName(typ.Elem())
	case *types.Slice:
		return v.typeName(typ.Elem())
	case *types.Named:
		return typ.Obj().Name()
	default:
		return ""
	}
}

type ptrToRefParam struct{ c *context }

func newPtrToRefParam(c *context) walker { return funcDeclWalker{&ptrToRefParam{c: c}} }

func (v *ptrToRefParam) visitFuncDecl(fn *ast.FuncDecl) {
	v.checkParams(fn.Type.Params.List)
	if fn.Type.Results != nil {
		v.checkParams(fn.Type.Results.List)
	}
}

func (v *ptrToRefParam) checkParams(params []*ast.Field) {
	for _, param := range params {
		ptr, ok := v.c.typeOf(param.Type).(*types.Pointer)
		if !ok || !v.isRefType(ptr.Elem()) {
			continue
		}
		if len(param.Names) == 0 {
			v.c.report(param, "consider to make non-pointer type for `%s`", param.Type)
			continue
		}
		for _, id := range param.Names {
			v.c.report(id, "consider `%s' to be of non-pointer type", id)
		}
	}
}

func (v *ptrToRefParam) isRefType(x types.Type) bool {
	switch typ := x.(type) {
	case *types.Map, *types.Chan, *types.Interface:
		return true
	case *types.Named:
		_, ok := typ.Underlying().(*types.Interface)
		return ok
	}
	return false
}
