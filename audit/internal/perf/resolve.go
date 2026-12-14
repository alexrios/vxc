package perf

import (
	"go/ast"
	"go/token"
	"go/types"
)

type resolver struct {
	info  *types.Info
	decls map[token.Pos]ast.Node
}

func newResolver(fset *token.FileSet, f *ast.File) *resolver {
	info := &types.Info{Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}}
	conf := types.Config{Importer: stubImporter{}, Error: func(error) {}}
	conf.Check(f.Name.Name, fset, []*ast.File{f}, info)
	rs := &resolver{info: info, decls: map[token.Pos]ast.Node{}}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Field:
			rs.declare(n, n.Names)
		case *ast.ValueSpec:
			rs.declare(n, n.Names)
		case *ast.AssignStmt:
			if n.Tok == token.DEFINE {
				rs.declare(n, identsOf(n.Lhs))
			}
		case *ast.FuncDecl:
			if n.Recv == nil {
				rs.declare(n, []*ast.Ident{n.Name})
			}
		case *ast.TypeSpec:
			rs.declare(n, []*ast.Ident{n.Name})
		}
		return true
	})
	return rs
}

func (rs *resolver) declare(n ast.Node, ids []*ast.Ident) {
	for _, id := range ids {
		if obj := rs.info.Defs[id]; obj != nil {
			rs.decls[obj.Pos()] = n
		}
	}
}

func (rs *resolver) object(id *ast.Ident) types.Object {
	obj := rs.info.Uses[id]
	if obj == nil {
		obj = rs.info.Defs[id]
	}
	if obj == nil || obj.Parent() == nil || obj.Parent() == types.Universe {
		return nil
	}
	if _, isPkg := obj.(*types.PkgName); isPkg {
		return nil
	}
	return obj
}

func (rs *resolver) decl(id *ast.Ident) ast.Node {
	obj := rs.object(id)
	if obj == nil {
		return nil
	}
	return rs.decls[obj.Pos()]
}

func identsOf(exprs []ast.Expr) []*ast.Ident {
	var ids []*ast.Ident
	for _, e := range exprs {
		if id, ok := e.(*ast.Ident); ok {
			ids = append(ids, id)
		}
	}
	return ids
}

type stubImporter struct{}

func (stubImporter) Import(path string) (*types.Package, error) {
	p := types.NewPackage(path, pathBase(path))
	p.MarkComplete()
	return p, nil
}
