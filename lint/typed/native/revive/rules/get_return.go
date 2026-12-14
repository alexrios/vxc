package rules

import (
	"fmt"
	"go/ast"
	"strings"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/astutils"
	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// GetReturnRule requires getter functions to return a value.
type GetReturnRule struct{}

// Apply reports functions named like getters that return no value.
func (*GetReturnRule) Apply(file *lint.File, _ lint.Arguments) []lint.Failure {
	var failures []lint.Failure

	for _, decl := range file.AST.Decls {
		fd, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}

		if !isGetter(fd.Name.Name) {
			continue
		}

		if hasResults(fd.Type.Results) {
			continue
		}

		if isHTTPHandler(fd.Type.Params) {
			continue
		}

		failures = append(failures, lint.Failure{
			Confidence: 0.8,
			Node:       fd,
			Category:   lint.FailureCategoryLogic,
			Failure:    fmt.Sprintf("function '%s' seems to be a getter but it does not return any result", fd.Name.Name),
		})
	}

	return failures
}

// Name returns the revive rule name "get-return".
func (*GetReturnRule) Name() string {
	return "get-return"
}

const getterPrefix = "GET"

var lenGetterPrefix = len(getterPrefix)

func isGetter(name string) bool {
	nameHasGetterPrefix := strings.HasPrefix(strings.ToUpper(name), getterPrefix)
	if !nameHasGetterPrefix {
		return false
	}

	isJustGet := len(name) == lenGetterPrefix
	if isJustGet {
		return false
	}

	c := name[lenGetterPrefix]
	lowerCaseAfterGetterPrefix := c >= 'a' && c <= 'z'

	return !lowerCaseAfterGetterPrefix
}

func hasResults(rs *ast.FieldList) bool {
	return rs != nil && len(rs.List) > 0
}

func isHTTPHandler(params *ast.FieldList) bool {
	typeNames := astutils.GetTypeNames(params)
	if len(typeNames) < 2 {
		return false
	}

	return typeNames[0] == "http.ResponseWriter" && typeNames[1] == "*http.Request"
}
