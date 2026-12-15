package perf

import (
	"go/ast"
	"go/token"
	"slices"
)

type kind int

const (
	kindUnknown kind = iota
	kindString
	kindInteger
	kindOther
)

var integerTypes = []string{"int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64", "uintptr", "byte", "rune"}

var integerMethods = []string{"UnixNano", "Unix", "UnixMilli", "UnixMicro", "Len", "Cap"}

var stringMethods = []string{"String", "Error"}

func (rs *resolver) kindOfType(t ast.Expr) kind {
	switch t := t.(type) {
	case *ast.Ident:
		switch {
		case rs.object(t) != nil:
			return kindUnknown
		case t.Name == "string":
			return kindString
		case slices.Contains(integerTypes, t.Name):
			return kindInteger
		case t.Name == "bool" || t.Name == "float32" || t.Name == "float64" || t.Name == "error" || t.Name == "any":
			return kindOther
		}
	case *ast.ArrayType, *ast.MapType, *ast.ChanType, *ast.FuncType, *ast.StructType, *ast.InterfaceType, *ast.StarExpr:
		return kindOther
	}
	return kindUnknown
}

func hasKind(e ast.Expr) bool {
	switch unparen(e).(type) {
	case *ast.BasicLit, *ast.Ident, *ast.CallExpr, *ast.BinaryExpr, *ast.CompositeLit, *ast.FuncLit:
		return true
	}
	return false
}

func (rs *resolver) kindOfExpr(e ast.Expr) kind {
	switch e := unparen(e).(type) {
	case *ast.BasicLit:
		switch e.Kind {
		case token.STRING:
			return kindString
		case token.INT:
			return kindInteger
		}
		return kindOther
	case *ast.Ident:
		return rs.kindOfIdent(e)
	case *ast.CallExpr:
		return rs.kindOfCall(e)
	case *ast.BinaryExpr:
		return rs.kindOfBinary(e)
	case *ast.CompositeLit, *ast.FuncLit:
		return kindOther
	}
	return kindUnknown
}

func (rs *resolver) kindOfIdent(id *ast.Ident) kind {
	if rs.object(id) == nil {
		return kindUnknown
	}
	switch d := rs.decl(id).(type) {
	case *ast.Field:
		return rs.kindOfType(d.Type)
	case *ast.ValueSpec:
		if d.Type != nil {
			return rs.kindOfType(d.Type)
		}
		if len(d.Values) == len(d.Names) {
			return rs.kindOfExpr(d.Values[indexOfName(d.Names, id)])
		}
	case *ast.AssignStmt:
		if d.Tok == token.DEFINE && len(d.Lhs) == len(d.Rhs) {
			for i, l := range d.Lhs {
				if l == ast.Expr(id) || sameName(l, id) {
					return rs.kindOfExpr(d.Rhs[i])
				}
			}
		}
	}
	return kindUnknown
}

func indexOfName(names []*ast.Ident, id *ast.Ident) int {
	for i, n := range names {
		if n.Name == id.Name {
			return i
		}
	}
	return 0
}

func sameName(e ast.Expr, id *ast.Ident) bool {
	l, ok := e.(*ast.Ident)
	return ok && l.Name == id.Name
}

func (rs *resolver) kindOfCall(c *ast.CallExpr) kind {
	switch f := c.Fun.(type) {
	case *ast.Ident:
		if rs.object(f) != nil {
			return kindUnknown
		}
		if f.Name == "len" || f.Name == "cap" {
			return kindInteger
		}
		if len(c.Args) == 1 {
			return rs.kindOfType(f)
		}
	case *ast.SelectorExpr:
		if len(c.Args) != 0 {
			return kindUnknown
		}
		switch {
		case slices.Contains(stringMethods, f.Sel.Name):
			return kindString
		case slices.Contains(integerMethods, f.Sel.Name):
			return kindInteger
		}
	}
	return kindUnknown
}

func (rs *resolver) kindOfBinary(b *ast.BinaryExpr) kind {
	switch b.Op {
	case token.ADD:
		if l, r := rs.kindOfExpr(b.X), rs.kindOfExpr(b.Y); l == kindString || r == kindString {
			return kindString
		} else if l == kindInteger && r == kindInteger {
			return kindInteger
		}
	case token.SUB, token.MUL, token.QUO, token.REM:
		if rs.kindOfExpr(b.X) == kindInteger && rs.kindOfExpr(b.Y) == kindInteger {
			return kindInteger
		}
	}
	return kindUnknown
}
