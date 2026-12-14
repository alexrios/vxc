package mirror

import (
	"go/ast"
	"go/token"
	"path"
	"sort"
	"strings"

	"golang.org/x/tools/go/ast/inspector"
)

type importSpec struct {
	pkg  string
	name string
}

type imports map[string][]importSpec

const sortLowerLimit = 13

func loadImports(fset *token.FileSet, ins *inspector.Inspector) imports {
	m := make(imports)

	ins.Preorder([]ast.Node{(*ast.ImportSpec)(nil)}, func(node ast.Node) {
		spec := node.(*ast.ImportSpec)
		file := fset.Position(node.Pos()).Filename
		pkg := strings.Trim(spec.Path.Value, `"`)

		name := path.Base(pkg)
		if spec.Name != nil {
			name = spec.Name.String()
		}

		m[file] = append(m[file], importSpec{pkg: pkg, name: name})
	})

	m.sortByName()

	return m
}

func (m imports) sortByName() {
	for file := range m {
		specs := m[file]
		if len(specs) < sortLowerLimit {
			continue
		}

		sort.Slice(specs, func(left, right int) bool {
			return specs[left].name < specs[right].name
		})
	}
}

func (m imports) lookup(file, name string) (string, bool) {
	for _, spec := range m[file] {
		if spec.name == name {
			return spec.pkg, true
		}
	}

	return "", false
}
