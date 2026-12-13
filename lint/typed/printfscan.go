package typed

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"reflect"
	"sync"
	"sync/atomic"

	"golang.org/x/tools/go/analysis"
)

const printfName = "printf"

const printfFactType = "*printf.isWrapper"

var notInterface = map[string]bool{
	"bool": true, "byte": true, "complex64": true, "complex128": true, "error": true, "float32": true, "float64": true,
	"int": true, "int8": true, "int16": true, "int32": true, "int64": true, "rune": true, "string": true,
	"uint": true, "uint8": true, "uint16": true, "uint32": true, "uint64": true, "uintptr": true,
}

func printfFactsOnly(facts []*analysis.Analyzer) bool {
	found := false
	for _, a := range facts {
		if len(a.FactTypes) == 0 {
			continue
		}
		if a.Name != printfName || len(a.FactTypes) != 1 || reflect.TypeOf(a.FactTypes[0]).String() != printfFactType {
			return false
		}
		found = true
	}
	return found
}

func (g *graph) scanPrintf(workers int) {
	var todo []*node
	for _, n := range g.nodes {
		if n.mode == modeFacts {
			todo = append(todo, n)
		}
	}
	if !g.opts.Levers.PrintfScan || !printfFactsOnly(g.facts) {
		g.stats.Facts = len(todo)
		return
	}
	plain := make([]bool, len(todo))
	var next atomic.Int64
	var wg sync.WaitGroup
	for range min(workers, len(todo)) {
		wg.Go(func() {
			for {
				i := int(next.Add(1)) - 1
				if i >= len(todo) {
					return
				}
				plain[i] = !todo[i].mayWrapPrintf()
			}
		})
	}
	wg.Wait()
	key := runKey(nil, nil)
	for i, n := range todo {
		if plain[i] {
			n.mode, n.run, n.runKey = modeSig, nil, key
			g.stats.Skipped++
		}
	}
	g.stats.Facts = len(todo) - g.stats.Skipped
}

func (n *node) mayWrapPrintf() bool {
	var files []*ast.File
	fset := token.NewFileSet()
	for _, name := range n.files() {
		src, err := n.readSource(name)
		if err != nil {
			return true
		}
		if !bytes.Contains(src, []byte("...")) {
			continue
		}
		f, err := parser.ParseFile(fset, name, src, parser.SkipObjectResolution)
		if err != nil {
			return true
		}
		files = append(files, f)
	}
	return wrapperCandidate(files)
}

func wrapperCandidate(files []*ast.File) bool {
	declared := map[string]bool{}
	for _, f := range files {
		for _, d := range f.Decls {
			if gd, ok := d.(*ast.GenDecl); ok {
				for _, s := range gd.Specs {
					if ts, ok := s.(*ast.TypeSpec); ok {
						declared[ts.Name.Name] = true
					}
				}
			}
		}
	}
	found := false
	for _, f := range files {
		ast.Inspect(f, func(node ast.Node) bool {
			if found {
				return false
			}
			switch x := node.(type) {
			case *ast.FuncDecl:
				found = x.Body != nil && forwardsVariadic(x.Type, x.Body, declared)
			case *ast.FuncLit:
				found = forwardsVariadic(x.Type, x.Body, declared)
			case *ast.InterfaceType:
				found = hasVariadicMethod(x, declared)
			}
			return !found
		})
		if found {
			return true
		}
	}
	return false
}

func variadicParam(ft *ast.FuncType, declared map[string]bool) (name string, ok bool) {
	if ft.Params == nil || len(ft.Params.List) == 0 {
		return "", false
	}
	last := ft.Params.List[len(ft.Params.List)-1]
	ell, isEll := last.Type.(*ast.Ellipsis)
	if !isEll || !mayBeEmptyInterface(ell.Elt, declared) {
		return "", false
	}
	if len(last.Names) == 1 {
		return last.Names[0].Name, true
	}
	return "", true
}

func forwardsVariadic(ft *ast.FuncType, body *ast.BlockStmt, declared map[string]bool) bool {
	name, ok := variadicParam(ft, declared)
	if !ok || name == "" || name == "_" || body == nil {
		return false
	}
	found := false
	ast.Inspect(body, func(node ast.Node) bool {
		if call, ok := node.(*ast.CallExpr); ok && len(call.Args) > 0 {
			if id, ok := call.Args[len(call.Args)-1].(*ast.Ident); ok && id.Name == name {
				found = true
			}
		}
		return !found
	})
	return found
}

func hasVariadicMethod(it *ast.InterfaceType, declared map[string]bool) bool {
	if it.Methods == nil {
		return false
	}
	for _, m := range it.Methods.List {
		if ft, ok := m.Type.(*ast.FuncType); ok && len(m.Names) > 0 {
			if _, variadic := variadicParam(ft, declared); variadic {
				return true
			}
		}
	}
	return false
}

func mayBeEmptyInterface(t ast.Expr, declared map[string]bool) bool {
	switch x := t.(type) {
	case *ast.ParenExpr:
		return mayBeEmptyInterface(x.X, declared)
	case *ast.Ident:
		return !notInterface[x.Name] || declared[x.Name]
	case *ast.InterfaceType:
		if x.Methods != nil {
			for _, m := range x.Methods.List {
				if len(m.Names) > 0 {
					return false
				}
			}
		}
		return true
	case *ast.StarExpr, *ast.ArrayType, *ast.MapType, *ast.ChanType, *ast.FuncType, *ast.StructType:
		return false
	}
	return true
}
