// Package recvcheck is the recvcheck analyzer of github.com/raeperd/recvcheck v0.3.1, owned by vxc: it reports a struct
// whose methods mix pointer and non-pointer receivers, with the settings of golangci-lint.
package recvcheck

import (
	"go/ast"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

// Analyzer reports the mixed receivers of the hosted recvcheck with its default settings.
var Analyzer = New(typedapi.RecvcheckSettings{})

// Configure builds the analyzer for the linters.settings.recvcheck keys.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeSettings[typedapi.RecvcheckSettings]("recvcheck", m)
	if err != nil {
		return nil, err
	}
	return New(s), nil
}

// New returns the analyzer; the built-in Unmarshal and Decode exclusions apply unless DisableBuiltin is set.
func New(s typedapi.RecvcheckSettings) *analysis.Analyzer {
	excluded := map[string]struct{}{}
	if !s.DisableBuiltin {
		for _, m := range []string{"UnmarshalText", "UnmarshalJSON", "UnmarshalYAML", "UnmarshalXML", "UnmarshalBinary", "GobDecode"} {
			excluded["*."+m] = struct{}{}
		}
	}
	for _, e := range s.Exclusions {
		excluded[e] = struct{}{}
	}
	return &analysis.Analyzer{
		Name:     "recvcheck",
		Doc:      "checks for receiver type consistency",
		Requires: []*analysis.Analyzer{inspect.Analyzer},
		Run: func(pass *analysis.Pass) (any, error) {
			run(pass, excluded)
			return nil, nil
		},
	}
}

type structType struct {
	starUsed bool
	typeUsed bool
}

func run(pass *analysis.Pass, excluded map[string]struct{}) {
	in := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	structs := map[string]*structType{}
	in.Preorder([]ast.Node{(*ast.FuncDecl)(nil)}, func(n ast.Node) {
		f := n.(*ast.FuncDecl)
		if f.Recv == nil || len(f.Recv.List) != 1 {
			return
		}
		recv, isStar := recvTypeIdent(f.Recv.List[0].Type)
		if recv == nil || isExcluded(excluded, recv, f) {
			return
		}
		st, ok := structs[recv.Name]
		if !ok {
			st = &structType{}
			structs[recv.Name] = st
		}
		if isStar {
			st.starUsed = true
		} else {
			st.typeUsed = true
		}
	})
	for recv, st := range structs {
		if st.starUsed && st.typeUsed {
			pass.Reportf(pass.Pkg.Scope().Lookup(recv).Pos(), "the methods of %q use pointer receiver and non-pointer receiver.", recv)
		}
	}
}

func isExcluded(excluded map[string]struct{}, recv *ast.Ident, f *ast.FuncDecl) bool {
	if f.Name == nil || f.Name.Name == "" {
		return true
	}
	if _, found := excluded[recv.Name+"."+f.Name.Name]; found {
		return true
	}
	_, found := excluded["*."+f.Name.Name]
	return found
}

func recvTypeIdent(r ast.Expr) (*ast.Ident, bool) {
	switch n := r.(type) {
	case *ast.StarExpr:
		if i, ok := n.X.(*ast.Ident); ok {
			return i, true
		}
	case *ast.Ident:
		return n, false
	}
	return nil, false
}
