package fixapply

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"maps"
	"slices"
	"strconv"
)

const printerNormalizeNumbers = 1 << 30

// FormatSourceRemoveImports removes unreferenced imports from src and formats the result like gofmt.
func FormatSourceRemoveImports(pkgNames map[string]string, src []byte) ([]byte, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "fixed.go", src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	ast.SortImports(fset, file)
	removeUnneededImports(fset, pkgNames, file)
	cfg := &printer.Config{
		Mode:     printer.UseSpaces | printer.TabIndent | printerNormalizeNumbers,
		Tabwidth: 8,
	}
	var buf bytes.Buffer
	if err := cfg.Fprint(&buf, fset, file); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func removeUnneededImports(fset *token.FileSet, pkgNames map[string]string, file *ast.File) {
	freenames := make(map[string]bool)
	for _, decl := range file.Decls {
		if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok == token.IMPORT {
			continue
		}
		maps.Copy(freenames, freeNames(decl, false))
	}

	type importDeletion struct {
		name string
		path string
	}
	var deletions []importDeletion
	for _, spec := range file.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil || path == "C" {
			continue
		}
		explicit := ""
		if spec.Name != nil {
			explicit = spec.Name.Name
		}
		name := explicit
		if name == "" {
			name = pkgNames[path]
		}
		switch name {
		case "", ".", "_":
			continue
		}
		if !freenames[name] {
			deletions = append(deletions, importDeletion{name: explicit, path: path})
		}
	}
	for _, del := range deletions {
		deleteNamedImport(fset, file, del.name, del.path)
	}
}

func deleteNamedImport(fset *token.FileSet, f *ast.File, name, path string) bool {
	delspecs := make(map[*ast.ImportSpec]bool)
	delcomments := make(map[*ast.CommentGroup]bool)
	dropDecls := make(map[ast.Decl]bool)
	deleted := false

	for _, decl := range f.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.IMPORT {
			continue
		}
		dropSpecs := make(map[ast.Spec]bool)
		var prevKept *ast.ImportSpec
		for _, spec := range gen.Specs {
			impspec := spec.(*ast.ImportSpec)
			if importName(impspec) != name || importPath(impspec) != path {
				prevKept = impspec
				continue
			}
			delspecs[impspec] = true
			dropSpecs[impspec] = true
			deleted = true
			if impspec.Doc != nil {
				delcomments[impspec.Doc] = true
			}
			if impspec.Comment != nil {
				delcomments[impspec.Comment] = true
			}
			for _, cg := range f.Comments {
				if cg.End() < impspec.Pos() && fset.PositionFor(cg.End(), false).Line == fset.PositionFor(impspec.Pos(), false).Line {
					delcomments[cg] = true
					break
				}
			}
			if prevKept != nil && gen.Rparen.IsValid() {
				lastLine := fset.PositionFor(prevKept.Path.ValuePos, false).Line
				line := fset.PositionFor(impspec.Path.ValuePos, false).Line
				if line-lastLine == 1 {
					safeMergeLine(fset, gen.Rparen, line)
				}
			}
		}
		if len(dropSpecs) == 0 {
			continue
		}
		gen.Specs = slices.DeleteFunc(gen.Specs, func(s ast.Spec) bool {
			return dropSpecs[s]
		})
		if len(gen.Specs) == 0 {
			dropDecls[gen] = true
			continue
		}
		if len(gen.Specs) == 1 {
			spec := gen.Specs[0].(*ast.ImportSpec)
			if spec.Doc != nil {
				mergeLinesTo(fset, gen.TokPos, fset.PositionFor(spec.Doc.Pos(), false).Line)
			}
			for _, cg := range f.Comments {
				if cg.End() < spec.Pos() && fset.PositionFor(cg.End(), false).Line == fset.PositionFor(spec.Pos(), false).Line {
					mergeLinesTo(fset, gen.TokPos, fset.PositionFor(spec.Pos(), false).Line)
					break
				}
			}
		}
		if gen.Lparen.IsValid() {
			next := gen.Specs[0].(*ast.ImportSpec)
			nextPos := next.Pos()
			if next.Doc != nil {
				nextPos = next.Doc.Pos()
			}
			mergeLinesTo(fset, gen.Lparen, fset.PositionFor(nextPos, false).Line)
		}
	}

	if len(dropDecls) > 0 {
		f.Decls = slices.DeleteFunc(f.Decls, func(d ast.Decl) bool {
			return dropDecls[d]
		})
	}
	f.Imports = slices.DeleteFunc(f.Imports, func(imp *ast.ImportSpec) bool {
		return delspecs[imp]
	})
	f.Comments = slices.DeleteFunc(f.Comments, func(cg *ast.CommentGroup) bool {
		return delcomments[cg]
	})
	return deleted
}

func mergeLinesTo(fset *token.FileSet, tokPos token.Pos, targetLine int) {
	tf := fset.File(tokPos)
	if tf == nil {
		return
	}
	for {
		tokLine := fset.PositionFor(tokPos, false).Line
		if tokLine+1 >= targetLine || tokLine < 1 || tokLine >= tf.LineCount() {
			return
		}
		tf.MergeLine(tokLine)
		targetLine--
	}
}

func safeMergeLine(fset *token.FileSet, pos token.Pos, line int) {
	tf := fset.File(pos)
	if tf == nil || line < 1 || line >= tf.LineCount() {
		return
	}
	tf.MergeLine(line)
}

func importName(s *ast.ImportSpec) string {
	if s.Name == nil {
		return ""
	}
	return s.Name.Name
}

func importPath(s *ast.ImportSpec) string {
	t, err := strconv.Unquote(s.Path.Value)
	if err != nil {
		return ""
	}
	return t
}

func freeNames(n ast.Node, includeComplitIdents bool) map[string]bool {
	v := &freeVisitor{
		free:                 make(map[string]bool),
		includeComplitIdents: includeComplitIdents,
	}
	v.openScope()
	ast.Walk(v, n)
	v.closeScope()
	return v.free
}

type freeVisitor struct {
	scope                *freeScope
	free                 map[string]bool
	includeComplitIdents bool
}

type freeScope struct {
	names map[string]bool
	outer *freeScope
}

func (s *freeScope) defined(name string) bool {
	for ; s != nil; s = s.outer {
		if s.names[name] {
			return true
		}
	}
	return false
}

func (v *freeVisitor) Visit(n ast.Node) ast.Visitor {
	switch n := n.(type) {
	case *ast.Ident:
		v.use(n)

	case *ast.FuncLit:
		v.openScope()
		defer v.closeScope()
		v.walkFuncType(nil, n.Type)
		v.walkBody(n.Body)

	case *ast.SelectorExpr:
		v.walk(n.X)

	case *ast.StructType:
		v.openScope()
		defer v.closeScope()
		v.walkFieldList(n.Fields)

	case *ast.FuncType:
		v.openScope()
		defer v.closeScope()
		v.walkFuncType(nil, n)

	case *ast.CompositeLit:
		v.walk(n.Type)
		for _, e := range n.Elts {
			if kv, _ := e.(*ast.KeyValueExpr); kv != nil {
				if ident, _ := kv.Key.(*ast.Ident); ident != nil {
					if v.includeComplitIdents {
						v.use(ident)
					}
				} else {
					v.walk(kv.Key)
				}
				v.walk(kv.Value)
			} else {
				v.walk(e)
			}
		}

	case *ast.InterfaceType:
		v.openScope()
		defer v.closeScope()
		v.walkFieldList(n.Methods)

	case *ast.AssignStmt:
		walkSlice(v, n.Rhs)
		if n.Tok == token.DEFINE {
			v.shortVarDecl(n.Lhs)
		} else {
			walkSlice(v, n.Lhs)
		}

	case *ast.LabeledStmt:
		v.walk(n.Stmt)

	case *ast.BranchStmt:

	case *ast.BlockStmt:
		v.openScope()
		defer v.closeScope()
		walkSlice(v, n.List)

	case *ast.IfStmt:
		v.openScope()
		defer v.closeScope()
		v.walk(n.Init)
		v.walk(n.Cond)
		v.walk(n.Body)
		v.walk(n.Else)

	case *ast.CaseClause:
		walkSlice(v, n.List)
		v.openScope()
		defer v.closeScope()
		walkSlice(v, n.Body)

	case *ast.SwitchStmt:
		v.openScope()
		defer v.closeScope()
		v.walk(n.Init)
		v.walk(n.Tag)
		v.walkBody(n.Body)

	case *ast.TypeSwitchStmt:
		v.openScope()
		defer v.closeScope()
		if n.Init != nil {
			v.walk(n.Init)
		}
		v.walk(n.Assign)
		v.walkBody(n.Body)

	case *ast.CommClause:
		v.openScope()
		defer v.closeScope()
		v.walk(n.Comm)
		walkSlice(v, n.Body)

	case *ast.SelectStmt:
		v.walkBody(n.Body)

	case *ast.ForStmt:
		v.openScope()
		defer v.closeScope()
		v.walk(n.Init)
		v.walk(n.Cond)
		v.walk(n.Post)
		v.walk(n.Body)

	case *ast.RangeStmt:
		v.openScope()
		defer v.closeScope()
		v.walk(n.X)
		var lhs []ast.Expr
		if n.Key != nil {
			lhs = append(lhs, n.Key)
		}
		if n.Value != nil {
			lhs = append(lhs, n.Value)
		}
		if len(lhs) > 0 {
			if n.Tok == token.DEFINE {
				v.shortVarDecl(lhs)
			} else {
				walkSlice(v, lhs)
			}
		}
		v.walk(n.Body)

	case *ast.GenDecl:
		switch n.Tok {
		case token.CONST, token.VAR:
			for _, spec := range n.Specs {
				vs := spec.(*ast.ValueSpec)
				walkSlice(v, vs.Values)
				v.walk(vs.Type)
				v.declare(vs.Names...)
			}
		case token.TYPE:
			for _, spec := range n.Specs {
				ts := spec.(*ast.TypeSpec)
				v.declare(ts.Name)
				if ts.TypeParams != nil {
					v.openScope()
					defer v.closeScope()
					v.walkTypeParams(ts.TypeParams)
				}
				v.walk(ts.Type)
			}
		case token.IMPORT:
			return nil
		}

	case *ast.FuncDecl:
		if n.Recv == nil && n.Name.Name != "init" {
			v.declare(n.Name)
		}
		v.openScope()
		defer v.closeScope()
		v.walkTypeParams(n.Type.TypeParams)
		v.walkFuncType(n.Recv, n.Type)
		v.walkBody(n.Body)

	default:
		return v
	}
	return nil
}

func (v *freeVisitor) openScope() {
	v.scope = &freeScope{names: map[string]bool{}, outer: v.scope}
}

func (v *freeVisitor) closeScope() {
	v.scope = v.scope.outer
}

func (v *freeVisitor) walk(n ast.Node) {
	if n != nil {
		ast.Walk(v, n)
	}
}

func (v *freeVisitor) walkFuncType(recv *ast.FieldList, typ *ast.FuncType) {
	v.walkRecvFieldType(recv)
	v.walkFieldTypes(typ.Params)
	v.walkFieldTypes(typ.Results)
	v.declareFieldNames(recv)
	v.declareFieldNames(typ.Params)
	v.declareFieldNames(typ.Results)
}

func (v *freeVisitor) walkRecvFieldType(list *ast.FieldList) {
	if list == nil {
		return
	}
	for _, f := range list.List {
		typ := f.Type
		if ptr, ok := typ.(*ast.StarExpr); ok {
			typ = ptr.X
		}
		var (
			base    ast.Expr
			indices []ast.Expr
		)
		switch typ := typ.(type) {
		case *ast.IndexExpr:
			base, indices = typ.X, []ast.Expr{typ.Index}
		case *ast.IndexListExpr:
			base, indices = typ.X, typ.Indices
		default:
			base = typ
		}
		for _, expr := range indices {
			if id, ok := expr.(*ast.Ident); ok {
				v.declare(id)
			}
		}
		v.walk(base)
	}
}

func (v *freeVisitor) walkTypeParams(list *ast.FieldList) {
	v.declareFieldNames(list)
	v.walkFieldTypes(list)
}

func (v *freeVisitor) walkBody(body *ast.BlockStmt) {
	if body == nil {
		return
	}
	walkSlice(v, body.List)
}

func (v *freeVisitor) walkFieldList(list *ast.FieldList) {
	if list == nil {
		return
	}
	v.walkFieldTypes(list)
	v.declareFieldNames(list)
}

func (v *freeVisitor) shortVarDecl(lhs []ast.Expr) {
	for _, x := range lhs {
		if id, ok := x.(*ast.Ident); ok {
			v.declare(id)
		}
	}
}

func walkSlice[S ~[]E, E ast.Node](r *freeVisitor, list S) {
	for _, e := range list {
		r.walk(e)
	}
}

func (v *freeVisitor) walkFieldTypes(list *ast.FieldList) {
	if list != nil {
		for _, f := range list.List {
			v.walk(f.Type)
		}
	}
}

func (v *freeVisitor) declareFieldNames(list *ast.FieldList) {
	if list != nil {
		for _, f := range list.List {
			v.declare(f.Names...)
		}
	}
}

func (v *freeVisitor) use(ident *ast.Ident) {
	if s := ident.Name; s != "_" && !v.scope.defined(s) {
		v.free[s] = true
	}
}

func (v *freeVisitor) declare(idents ...*ast.Ident) {
	for _, id := range idents {
		if id.Name != "_" {
			v.scope.names[id.Name] = true
		}
	}
}
