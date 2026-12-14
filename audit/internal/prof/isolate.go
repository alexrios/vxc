package prof

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"strconv"
)

const importAliasPrefix = "vxprof_"

func isolateImports(src []byte) []byte {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "helper.go", src, parser.ParseComments)
	if err != nil {
		return src
	}
	local := map[string]string{}
	var edits []edit
	for _, imp := range f.Imports {
		p, err := strconv.Unquote(imp.Path.Value)
		if err != nil || imp.Name != nil {
			continue
		}
		name := path.Base(p)
		local[name] = importAliasPrefix + name
		off := fset.Position(imp.Path.Pos()).Offset
		edits = append(edits, edit{off, off, importAliasPrefix + name + " "})
	}
	ast.Inspect(f, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		id, ok := sel.X.(*ast.Ident)
		if !ok || id.Obj != nil {
			return true
		}
		if alias, known := local[id.Name]; known {
			off := fset.Position(id.Pos()).Offset
			edits = append(edits, edit{off, off + len(id.Name), alias})
		}
		return true
	})
	return applyEdits(src, edits)
}
