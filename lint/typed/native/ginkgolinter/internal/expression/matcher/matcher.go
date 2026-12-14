package matcher

import (
	"go/ast"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/gomegahandler"
)

const (
	beEmpty        = "BeEmpty"
	beEquivalentTo = "BeEquivalentTo"
	beFalse        = "BeFalse"
	beIdenticalTo  = "BeIdenticalTo"
	beNil          = "BeNil"
	beNumerically  = "BeNumerically"
	beTrue         = "BeTrue"
	beZero         = "BeZero"
	equal          = "Equal"
	haveLen        = "HaveLen"
	haveValue      = "HaveValue"
	and            = "And"
	or             = "Or"
	withTransform  = "WithTransform"
	matchError     = "MatchError"
	haveOccurred   = "HaveOccurred"
	succeed        = "Succeed"
)

// Matcher is a gomega matcher of an assertion.
type Matcher struct {
	funcName      string
	Orig          *ast.CallExpr
	Clone         *ast.CallExpr
	info          Info
	reverseLogic  bool
	handler       *gomegahandler.Handler
	hasNotMatcher bool
}

// New returns a new .
func New(origMatcher, matcherClone *ast.CallExpr, pass *analysis.Pass, handler *gomegahandler.Handler) *Matcher {
	reverse := false
	hasNotMatcher := false

	var assertFuncName string
	for {
		info := handler.GetGomegaBasicInfo(origMatcher)
		if info == nil {
			return nil
		}

		if info.MethodName != "Not" {
			assertFuncName = info.MethodName
			break
		}

		hasNotMatcher = true
		reverse = !reverse
		var ok bool
		origMatcher, ok = origMatcher.Args[0].(*ast.CallExpr)
		if !ok {
			return nil
		}
		matcherClone = matcherClone.Args[0].(*ast.CallExpr)
	}

	return &Matcher{
		funcName:      assertFuncName,
		Orig:          origMatcher,
		Clone:         matcherClone,
		info:          getMatcherInfo(origMatcher, matcherClone, assertFuncName, pass, handler),
		reverseLogic:  reverse,
		hasNotMatcher: hasNotMatcher,
		handler:       handler,
	}
}

// ShouldReverseLogic returns the should reverse logic.
func (m *Matcher) ShouldReverseLogic() bool {
	return m.reverseLogic
}

// HasNotMatcher is the has not matcher of a gomega matcher.
func (m *Matcher) HasNotMatcher() bool {
	return m.hasNotMatcher
}

// GetMatcherInfo returns the matcher info.
func (m *Matcher) GetMatcherInfo() Info {
	return m.info
}

// ReplaceMatcherFuncName replaces the matcher func name.
func (m *Matcher) ReplaceMatcherFuncName(name string) {
	m.handler.ReplaceFunction(m.Clone, ast.NewIdent(name))
}

// ReplaceMatcherArgs replaces the matcher args.
func (m *Matcher) ReplaceMatcherArgs(newArgs []ast.Expr) {
	m.Clone.Args = newArgs
}
