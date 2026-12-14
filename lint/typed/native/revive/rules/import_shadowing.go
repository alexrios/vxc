package rules

import (
	"fmt"
	"go/ast"
	"go/token"
	"strings"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// ImportShadowingRule detects declarations that hide imports.
type ImportShadowingRule struct{}

// Apply reports names that shadow an imported package.
func (r *ImportShadowingRule) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, r, args)
}

// NewVisitor returns the AST visitor and failure collector for "import-shadowing".
func (r *ImportShadowingRule) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	var failures []lint.Failure

	importNames := map[string]struct{}{}
	for _, imp := range file.AST.Imports {
		importNames[r.getName(imp)] = struct{}{}
	}

	fileAst := file.AST
	walker := importShadowing{
		packageNameIdent: fileAst.Name,
		importNames:      importNames,
		onFailure: func(failure lint.Failure) {
			failures = append(failures, failure)
		},
		alreadySeen: map[*ast.Object]struct{}{},
		skipIdents:  map[*ast.Ident]struct{}{},
	}

	return &walker, func() []lint.Failure { return failures }
}

// Name returns the revive rule name "import-shadowing".
func (*ImportShadowingRule) Name() string {
	return "import-shadowing"
}

func (r *ImportShadowingRule) getName(imp *ast.ImportSpec) string {
	const pathSep = "/"
	const strDelim = `"`
	if imp.Name != nil {
		return imp.Name.Name
	}

	path := strings.Trim(imp.Path.Value, strDelim)
	parts := strings.Split(path, pathSep)

	lastSegment := parts[len(parts)-1]
	if r.isVersion(lastSegment) && len(parts) >= 2 {

		return parts[len(parts)-2]
	}

	return lastSegment
}

type importShadowing struct {
	packageNameIdent *ast.Ident
	importNames      map[string]struct{}
	onFailure        func(lint.Failure)
	alreadySeen      map[*ast.Object]struct{}
	skipIdents       map[*ast.Ident]struct{}
}

func (w *importShadowing) Visit(n ast.Node) ast.Visitor {
	switch n := n.(type) {
	case *ast.AssignStmt:
		if n.Tok == token.DEFINE {
			return w
		}

		return nil
	case *ast.CallExpr,
		*ast.ImportSpec,
		*ast.KeyValueExpr,
		*ast.ReturnStmt,
		*ast.SelectorExpr,
		*ast.StructType:
		return nil
	case *ast.FuncDecl:
		if n.Recv != nil {
			w.skipIdents[n.Name] = struct{}{}
		}
	case *ast.Ident:
		if n == w.packageNameIdent {
			return nil
		}

		id := n.Name
		if id == "_" {
			return w
		}

		_, isImportName := w.importNames[id]
		_, alreadySeen := w.alreadySeen[n.Obj]
		_, skipIdent := w.skipIdents[n]
		if isImportName && !alreadySeen && !skipIdent {
			w.onFailure(lint.Failure{
				Confidence: 1,
				Node:       n,
				Category:   lint.FailureCategoryNaming,
				Failure:    fmt.Sprintf("The name '%s' shadows an import name", id),
			})

			w.alreadySeen[n.Obj] = struct{}{}
		}
	}

	return w
}

func (*ImportShadowingRule) isVersion(name string) bool {
	if len(name) < 2 || (name[0] != 'v' && name[0] != 'V') {
		return false
	}

	for i := 1; i < len(name); i++ {
		if name[i] < '0' || name[i] > '9' {
			return false
		}
	}

	return true
}
