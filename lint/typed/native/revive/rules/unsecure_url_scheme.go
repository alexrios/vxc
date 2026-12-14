package rules

import (
	"fmt"
	"go/ast"
	"go/token"
	"strconv"
	"strings"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// UnsecureURLSchemeRule prefers secure URL schemes in string literals.
type UnsecureURLSchemeRule struct{}

// Apply suggests secure alternatives for URLs using insecure protocols.
func (r *UnsecureURLSchemeRule) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, r, args)
}

// NewVisitor creates a visitor that checks URL literals outside test files.
func (r *UnsecureURLSchemeRule) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	if file.IsTest() {
		return nil, nil
	}

	var failures []lint.Failure
	onFailure := func(failure lint.Failure) {
		failures = append(failures, failure)
	}

	w := lintUnsecureURLSchemeRule{
		onFailure: onFailure,
	}

	return &w, func() []lint.Failure { return failures }
}

// Name returns the revive rule name "unsecure-url-scheme".
func (*UnsecureURLSchemeRule) Name() string {
	return "unsecure-url-scheme"
}

type lintUnsecureURLSchemeRule struct {
	onFailure func(lint.Failure)
}

const (
	schemeSeparator  = "://"
	schemeHTTP       = "http"
	schemeWS         = "ws"
	urlPrefixHTTP    = schemeHTTP + schemeSeparator
	urlPrefixWS      = schemeWS + schemeSeparator
	lenURLPrefixHTTP = len(urlPrefixHTTP)
	lenURLPrefixWS   = len(urlPrefixWS)
)

func (w *lintUnsecureURLSchemeRule) Visit(node ast.Node) ast.Visitor {
	n, ok := node.(*ast.BasicLit)
	if !ok || n.Kind != token.STRING {
		return w
	}

	value, _ := strconv.Unquote(n.Value)

	var scheme string
	var lenURLPrefix int
	switch {
	case strings.HasPrefix(value, urlPrefixHTTP):
		scheme = schemeHTTP
		lenURLPrefix = lenURLPrefixHTTP
	case strings.HasPrefix(value, urlPrefixWS):
		scheme = schemeWS
		lenURLPrefix = lenURLPrefixWS
	default:
		return nil
	}

	if len(value) <= lenURLPrefix {
		return nil
	}

	if strings.Contains(value, "localhost") || strings.Contains(value, "127.0.0.1") || strings.Contains(value, "0.0.0.0") || strings.Contains(value, "//::") {
		return nil
	}

	w.onFailure(lint.Failure{
		Category:   lint.FailureCategoryBadPractice,
		Confidence: 1,
		Failure:    fmt.Sprintf("prefer secure protocol %s over %s in %s", scheme+"s", scheme, n.Value),
		Node:       n,
	})

	return nil
}
