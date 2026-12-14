package rules

import (
	"fmt"
	"go/ast"
	"strings"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// BannedCharsRule restricts the characters allowed in identifiers.
type BannedCharsRule struct {
	bannedCharList []string
}

const bannedCharsRuleName = "banned-characters"

var _ lint.ConfigurableRule = (*BannedCharsRule)(nil)

// Configure sets the list of characters to reject.
func (r *BannedCharsRule) Configure(arguments lint.Arguments) error {
	r.bannedCharList = nil
	if len(arguments) > 0 {
		list, err := r.getBannedCharsList(arguments)
		if err != nil {
			return err
		}

		r.bannedCharList = list
	}
	return nil
}

// Apply reports identifiers containing a banned character.
func (r *BannedCharsRule) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, r, args)
}

// NewVisitor returns the AST visitor and failure collector for "banned-characters".
func (r *BannedCharsRule) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	var failures []lint.Failure
	onFailure := func(failure lint.Failure) {
		failures = append(failures, failure)
	}

	w := lintBannedCharsRule{
		bannedChars: r.bannedCharList,
		onFailure:   onFailure,
	}

	return &w, func() []lint.Failure { return failures }
}

// Name returns the revive rule name "banned-characters".
func (*BannedCharsRule) Name() string {
	return "banned-characters"
}

func (r *BannedCharsRule) getBannedCharsList(args lint.Arguments) ([]string, error) {
	var bannedChars []string
	for _, char := range args {
		charStr, ok := char.(string)
		if !ok {
			return nil, fmt.Errorf("invalid argument for the %s rule: expecting a string, got %T", r.Name(), char)
		}
		bannedChars = append(bannedChars, charStr)
	}

	return bannedChars, nil
}

type lintBannedCharsRule struct {
	bannedChars []string
	onFailure   func(lint.Failure)
}

func (w *lintBannedCharsRule) Visit(node ast.Node) ast.Visitor {
	n, ok := node.(*ast.Ident)
	if !ok {
		return w
	}
	for _, c := range w.bannedChars {
		ok := strings.Contains(n.Name, c)
		if ok {
			w.onFailure(lint.Failure{
				Category:   lint.FailureCategoryContent,
				Confidence: 1,
				Failure:    fmt.Sprintf("banned character found: %s", c),
				RuleName:   bannedCharsRuleName,
				Node:       n,
			})
		}
	}

	return w
}
