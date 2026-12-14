package dupl

import (
	"go/ast"
	"go/parser"
	"go/token"
)

const (
	kindBad = iota
	kindFile
	kindArrayType
	kindAssignStmt
	kindBasicLit
	kindBinaryExpr
	kindBlockStmt
	kindBranchStmt
	kindCallExpr
	kindCaseClause
	kindChanType
	kindCommClause
	kindCompositeLit
	kindDeclStmt
	kindDeferStmt
	kindEllipsis
	kindEmptyStmt
	kindExprStmt
	kindField
	kindFieldList
	kindForStmt
	kindFuncDecl
	kindFuncLit
	kindFuncType
	kindGenDecl
	kindGoStmt
	kindIdent
	kindIfStmt
	kindIncDecStmt
	kindIndexExpr
	kindIndexListExpr
	kindInterfaceType
	kindKeyValueExpr
	kindLabeledStmt
	kindMapType
	kindParenExpr
	kindRangeStmt
	kindReturnStmt
	kindSelectStmt
	kindSelectorExpr
	kindSendStmt
	kindSliceExpr
	kindStarExpr
	kindStructType
	kindSwitchStmt
	kindTypeAssertExpr
	kindTypeSpec
	kindTypeSwitchStmt
	kindUnaryExpr
	kindValueSpec
)

func fileASTs(fset *token.FileSet, files []*ast.File) map[string]*ast.File {
	out := make(map[string]*ast.File, len(files))
	for _, f := range files {
		if f == nil {
			continue
		}
		tf := fset.File(f.Pos())
		if tf == nil || tf.LineCount() == 0 || redirected(tf) {
			continue
		}
		out[tf.Name()] = f
	}
	return out
}

func transformAST(fset *token.FileSet, filename string, file *ast.File) *node {
	t := &transformer{fileset: fset, filename: filename}
	return t.trans(file)
}

func parseFile(filename string) (*node, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, nil, 0)
	if err != nil {
		return nil, err
	}
	t := &transformer{fileset: fset, filename: filename}
	return t.trans(file), nil
}

type transformer struct {
	fileset  *token.FileSet
	filename string
}

func (t *transformer) trans(n ast.Node) *node {
	o := &node{Filename: t.filename}
	st, end := n.Pos(), n.End()
	o.Pos, o.End = t.fileset.File(st).Offset(st), t.fileset.File(end).Offset(end)

	if !t.exprs(o, n) && !t.stmts(o, n) {
		o.Typ = kindBad
	}

	return o
}

func (t *transformer) exprs(o *node, n ast.Node) bool {
	switch n := n.(type) {
	case *ast.ArrayType:
		o.Typ = kindArrayType
		if n.Len != nil {
			o.add(t.trans(n.Len))
		}
		o.add(t.trans(n.Elt))

	case *ast.BasicLit:
		o.Typ = kindBasicLit

	case *ast.BinaryExpr:
		o.Typ = kindBinaryExpr
		o.add(t.trans(n.X), t.trans(n.Y))

	case *ast.CallExpr:
		o.Typ = kindCallExpr
		o.add(t.trans(n.Fun))
		for _, arg := range n.Args {
			o.add(t.trans(arg))
		}

	case *ast.ChanType:
		o.Typ = kindChanType
		o.add(t.trans(n.Value))

	case *ast.CompositeLit:
		o.Typ = kindCompositeLit
		if n.Type != nil {
			o.add(t.trans(n.Type))
		}
		for _, e := range n.Elts {
			o.add(t.trans(e))
		}

	case *ast.Ellipsis:
		o.Typ = kindEllipsis
		if n.Elt != nil {
			o.add(t.trans(n.Elt))
		}

	case *ast.Field:
		o.Typ = kindField
		for _, name := range n.Names {
			o.add(t.trans(name))
		}
		o.add(t.trans(n.Type))

	case *ast.FieldList:
		o.Typ = kindFieldList
		for _, field := range n.List {
			o.add(t.trans(field))
		}

	case *ast.FuncLit:
		o.Typ = kindFuncLit
		o.add(t.trans(n.Type), t.trans(n.Body))

	case *ast.FuncType:
		o.Typ = kindFuncType
		if n.TypeParams != nil {
			o.add(t.trans(n.TypeParams))
		}
		o.add(t.trans(n.Params))
		if n.Results != nil {
			o.add(t.trans(n.Results))
		}

	case *ast.Ident:
		o.Typ = kindIdent

	case *ast.IndexExpr:
		o.Typ = kindIndexExpr
		o.add(t.trans(n.X), t.trans(n.Index))

	case *ast.IndexListExpr:
		o.Typ = kindIndexListExpr
		o.add(t.trans(n.X))
		for _, idx := range n.Indices {
			o.add(t.trans(idx))
		}

	case *ast.InterfaceType:
		o.Typ = kindInterfaceType
		o.add(t.trans(n.Methods))

	case *ast.KeyValueExpr:
		o.Typ = kindKeyValueExpr
		o.add(t.trans(n.Key), t.trans(n.Value))

	case *ast.MapType:
		o.Typ = kindMapType
		o.add(t.trans(n.Key), t.trans(n.Value))

	case *ast.ParenExpr:
		o.Typ = kindParenExpr
		o.add(t.trans(n.X))

	case *ast.SelectorExpr:
		o.Typ = kindSelectorExpr
		o.add(t.trans(n.X), t.trans(n.Sel))

	case *ast.SliceExpr:
		o.Typ = kindSliceExpr
		o.add(t.trans(n.X))
		if n.Low != nil {
			o.add(t.trans(n.Low))
		}
		if n.High != nil {
			o.add(t.trans(n.High))
		}
		if n.Max != nil {
			o.add(t.trans(n.Max))
		}

	case *ast.StarExpr:
		o.Typ = kindStarExpr
		o.add(t.trans(n.X))

	case *ast.StructType:
		o.Typ = kindStructType
		o.add(t.trans(n.Fields))

	case *ast.TypeAssertExpr:
		o.Typ = kindTypeAssertExpr
		o.add(t.trans(n.X))
		if n.Type != nil {
			o.add(t.trans(n.Type))
		}

	case *ast.UnaryExpr:
		o.Typ = kindUnaryExpr
		o.add(t.trans(n.X))

	default:
		return false
	}
	return true
}

func (t *transformer) stmts(o *node, n ast.Node) bool {
	switch n := n.(type) {
	case *ast.AssignStmt:
		o.Typ = kindAssignStmt
		for _, e := range n.Rhs {
			o.add(t.trans(e))
		}
		for _, e := range n.Lhs {
			o.add(t.trans(e))
		}

	case *ast.BlockStmt:
		o.Typ = kindBlockStmt
		for _, stmt := range n.List {
			o.add(t.trans(stmt))
		}

	case *ast.BranchStmt:
		o.Typ = kindBranchStmt
		if n.Label != nil {
			o.add(t.trans(n.Label))
		}

	case *ast.CaseClause:
		o.Typ = kindCaseClause
		for _, e := range n.List {
			o.add(t.trans(e))
		}
		for _, stmt := range n.Body {
			o.add(t.trans(stmt))
		}

	case *ast.CommClause:
		o.Typ = kindCommClause
		if n.Comm != nil {
			o.add(t.trans(n.Comm))
		}
		for _, stmt := range n.Body {
			o.add(t.trans(stmt))
		}

	case *ast.DeclStmt:
		o.Typ = kindDeclStmt
		o.add(t.trans(n.Decl))

	case *ast.DeferStmt:
		o.Typ = kindDeferStmt
		o.add(t.trans(n.Call))

	case *ast.EmptyStmt:
		o.Typ = kindEmptyStmt

	case *ast.ExprStmt:
		o.Typ = kindExprStmt
		o.add(t.trans(n.X))

	case *ast.File:
		o.Typ = kindFile
		for _, decl := range n.Decls {
			if genDecl, ok := decl.(*ast.GenDecl); ok && genDecl.Tok == token.IMPORT {
				continue
			}
			o.add(t.trans(decl))
		}

	case *ast.ForStmt:
		o.Typ = kindForStmt
		if n.Init != nil {
			o.add(t.trans(n.Init))
		}
		if n.Cond != nil {
			o.add(t.trans(n.Cond))
		}
		if n.Post != nil {
			o.add(t.trans(n.Post))
		}
		o.add(t.trans(n.Body))

	case *ast.FuncDecl:
		o.Typ = kindFuncDecl
		if n.Recv != nil {
			o.add(t.trans(n.Recv))
		}
		o.add(t.trans(n.Name), t.trans(n.Type))
		if n.Body != nil {
			o.add(t.trans(n.Body))
		}

	case *ast.GenDecl:
		o.Typ = kindGenDecl
		for _, spec := range n.Specs {
			o.add(t.trans(spec))
		}

	case *ast.GoStmt:
		o.Typ = kindGoStmt
		o.add(t.trans(n.Call))

	case *ast.IfStmt:
		o.Typ = kindIfStmt
		if n.Init != nil {
			o.add(t.trans(n.Init))
		}
		o.add(t.trans(n.Cond), t.trans(n.Body))
		if n.Else != nil {
			o.add(t.trans(n.Else))
		}

	case *ast.IncDecStmt:
		o.Typ = kindIncDecStmt
		o.add(t.trans(n.X))

	case *ast.LabeledStmt:
		o.Typ = kindLabeledStmt
		o.add(t.trans(n.Label), t.trans(n.Stmt))

	case *ast.RangeStmt:
		o.Typ = kindRangeStmt
		if n.Key != nil {
			o.add(t.trans(n.Key))
		}
		if n.Value != nil {
			o.add(t.trans(n.Value))
		}
		o.add(t.trans(n.X), t.trans(n.Body))

	case *ast.ReturnStmt:
		o.Typ = kindReturnStmt
		for _, e := range n.Results {
			o.add(t.trans(e))
		}

	case *ast.SelectStmt:
		o.Typ = kindSelectStmt
		o.add(t.trans(n.Body))

	case *ast.SendStmt:
		o.Typ = kindSendStmt
		o.add(t.trans(n.Chan), t.trans(n.Value))

	case *ast.SwitchStmt:
		o.Typ = kindSwitchStmt
		if n.Init != nil {
			o.add(t.trans(n.Init))
		}
		if n.Tag != nil {
			o.add(t.trans(n.Tag))
		}
		o.add(t.trans(n.Body))

	case *ast.TypeSpec:
		o.Typ = kindTypeSpec
		o.add(t.trans(n.Name))
		if n.TypeParams != nil {
			o.add(t.trans(n.TypeParams))
		}
		o.add(t.trans(n.Type))

	case *ast.TypeSwitchStmt:
		o.Typ = kindTypeSwitchStmt
		if n.Init != nil {
			o.add(t.trans(n.Init))
		}
		o.add(t.trans(n.Assign), t.trans(n.Body))

	case *ast.ValueSpec:
		o.Typ = kindValueSpec
		for _, name := range n.Names {
			o.add(t.trans(name))
		}
		if n.Type != nil {
			o.add(t.trans(n.Type))
		}
		for _, val := range n.Values {
			o.add(t.trans(val))
		}

	default:
		return false
	}
	return true
}

func (n *node) add(children ...*node) {
	n.Children = append(n.Children, children...)
}
