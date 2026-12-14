package matcher

import (
	"go/ast"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/gomegahandler"
)

// MultipleMatchersMatcher is the multiple matchers matcher of a gomega matcher.
type MultipleMatchersMatcher struct {
	matherType Type
	matchers   []*Matcher
}

// Type is the kind of an expression.
func (m *MultipleMatchersMatcher) Type() Type {
	return m.matherType
}

// MatcherName returns the matcher name.
func (m *MultipleMatchersMatcher) MatcherName() string {
	if m.matherType.Is(OrMatherType) {
		return or
	}
	return and
}

func newMultipleMatchersMatcher(matherType Type, orig, clone []ast.Expr, pass *analysis.Pass, handler *gomegahandler.Handler) *MultipleMatchersMatcher {
	matchers := make([]*Matcher, len(orig))

	for i := range orig {
		nestedOrig, ok := orig[i].(*ast.CallExpr)
		if !ok {
			return nil
		}

		m := New(nestedOrig, clone[i].(*ast.CallExpr), pass, handler)
		if m == nil {
			return nil
		}

		m.reverseLogic = false

		matchers[i] = m
	}

	return &MultipleMatchersMatcher{
		matherType: matherType,
		matchers:   matchers,
	}
}

// Len returns the len.
func (m *MultipleMatchersMatcher) Len() int {
	return len(m.matchers)
}

// At returns the at.
func (m *MultipleMatchersMatcher) At(i int) *Matcher {
	if i >= len(m.matchers) {
		panic("index out of range")
	}

	return m.matchers[i]
}
