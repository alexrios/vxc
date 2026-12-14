package gocritic

import (
	"go/ast"
	"go/token"
	"go/types"
)

func zeroValueOf(typeExpr ast.Expr, typ types.Type) ast.Expr {
	switch utyp := typ.Underlying().(type) {
	case *types.Basic:
		info := utyp.Info()
		var zv ast.Expr
		switch {
		case info&types.IsInteger != 0:
			zv = &ast.BasicLit{Kind: token.INT, Value: "0"}
		case info&types.IsFloat != 0:
			zv = &ast.BasicLit{Kind: token.FLOAT, Value: "0.0"}
		case info&types.IsString != 0:
			zv = &ast.BasicLit{Kind: token.STRING, Value: `""`}
		case info&types.IsBoolean != 0:
			zv = &ast.Ident{Name: "false"}
		}
		if isDefaultLiteralType(typ) {
			return zv
		}
		return &ast.CallExpr{Fun: typeExpr, Args: []ast.Expr{zv}}
	case *types.Slice, *types.Map, *types.Pointer, *types.Interface:
		return &ast.CallExpr{Fun: typeExpr, Args: []ast.Expr{&ast.Ident{Name: "nil"}}}
	case *types.Array, *types.Struct:
		return &ast.CompositeLit{Type: typeExpr}
	default:
		return nil
	}
}

func isDefaultLiteralType(typ types.Type) bool {
	btyp, ok := typ.(*types.Basic)
	if !ok {
		return false
	}
	switch btyp.Kind() {
	case types.Bool, types.Int, types.Float64, types.String:
		return true
	default:
		return false
	}
}
