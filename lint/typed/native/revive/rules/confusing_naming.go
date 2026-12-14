package rules

import (
	"fmt"
	"go/ast"
	"strings"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/astutils"
	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// ConfusingNamingRule detects names that differ only in capitalization.
type ConfusingNamingRule struct{}

// Apply reports case conflicts in function, method and field names.
func (r *ConfusingNamingRule) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, r, args)
}

// NewVisitor shares method names across files and checks field names per struct.
func (r *ConfusingNamingRule) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	var failures []lint.Failure
	if file.Pkg.MethodNames == nil {
		file.Pkg.MethodNames = make(map[string]map[string]lint.MethodName)
	}
	walker := lintConfusingNames{
		fileName: file.Name,
		methods:  file.Pkg.MethodNames,
		onFailure: func(failure lint.Failure) {
			failures = append(failures, failure)
		},
	}

	return &walker, func() []lint.Failure { return failures }
}

// Name returns the revive rule name "confusing-naming".
func (*ConfusingNamingRule) Name() string {
	return "confusing-naming"
}

func checkMethodName(holder string, id *ast.Ident, w *lintConfusingNames) {
	if id.Name == "init" && holder == defaultStructName {

		return
	}

	name := strings.ToUpper(id.Name)

	if w.methods[holder] != nil {
		if refMethod, ok := w.methods[holder][name]; ok {

			var kind string
			if holder == defaultStructName {
				kind = "function"
			} else {
				kind = "method"
			}
			var fileName string
			if w.fileName == refMethod.File {
				fileName = "the same source file"
			} else {
				fileName = refMethod.File
			}
			w.onFailure(lint.Failure{
				Failure:    fmt.Sprintf("Method '%s' differs only by capitalization to %s '%s' in %s", id.Name, kind, refMethod.Name, fileName),
				Confidence: 1,
				Node:       id,
				Category:   lint.FailureCategoryNaming,
			})

			return
		}
	} else {
		w.methods[holder] = make(map[string]lint.MethodName, 1)
	}

	w.methods[holder][name] = lint.MethodName{File: w.fileName, Name: id.Name}
}

type lintConfusingNames struct {
	fileName  string
	methods   map[string]map[string]lint.MethodName
	onFailure func(lint.Failure)
}

const defaultStructName = "_"

func getStructName(r *ast.FieldList) string {
	result := defaultStructName

	if r == nil || len(r.List) < 1 {
		return result
	}

	t := r.List[0].Type

	switch v := t.(type) {
	case *ast.StarExpr:
		return extractFromStarExpr(v)
	case *ast.IndexExpr:
		return extractFromIndexExpr(v)
	case *ast.Ident:
		return v.Name
	}

	return defaultStructName
}

func extractFromStarExpr(expr *ast.StarExpr) string {
	switch v := expr.X.(type) {
	case *ast.IndexExpr:
		return extractFromIndexExpr(v)
	case *ast.Ident:
		return v.Name
	}
	return defaultStructName
}

func extractFromIndexExpr(expr *ast.IndexExpr) string {
	if v, ok := expr.X.(*ast.Ident); ok {
		return v.Name
	}
	return defaultStructName
}

func checkStructFields(fields *ast.FieldList, structName string, w *lintConfusingNames) {
	bl := make(map[string]bool, len(fields.List))
	for _, f := range fields.List {
		for _, id := range f.Names {

			if id.Name == "_" {
				continue
			}

			normName := strings.ToUpper(id.Name)
			if bl[normName] {
				w.onFailure(lint.Failure{
					Failure:    fmt.Sprintf("Field '%s' differs only by capitalization to other field in the struct type %s", id.Name, structName),
					Confidence: 1,
					Node:       id,
					Category:   lint.FailureCategoryNaming,
				})
			} else {
				bl[normName] = true
			}
		}
	}
}

func (w *lintConfusingNames) Visit(n ast.Node) ast.Visitor {
	switch v := n.(type) {
	case *ast.FuncDecl:

		if ast.IsExported(v.Name.Name) || !astutils.IsCgoExported(v) {
			checkMethodName(getStructName(v.Recv), v.Name, w)
		}
	case *ast.TypeSpec:
		if s, ok := v.Type.(*ast.StructType); ok {
			checkStructFields(s.Fields, v.Name.Name, w)
		}

	default:

	}

	return w
}
