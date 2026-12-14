package rules

import (
	"fmt"
	"go/ast"
	"regexp"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/astutils"
	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// UnusedReceiverRule detects named method receivers that go unused.
type UnusedReceiverRule struct {
	allowRegex *regexp.Regexp
	failureMsg string
}

var _ lint.ConfigurableRule = (*UnusedReceiverRule)(nil)

// Configure sets the pattern for intentionally unused receiver names.
func (r *UnusedReceiverRule) Configure(args lint.Arguments) error {

	r.allowRegex = allowBlankIdentifierRegex()
	r.failureMsg = "method receiver '%s' is not referenced in method's body, consider removing or renaming it as _"
	if len(args) == 0 {
		return nil
	}

	options, ok := args[0].(map[string]any)
	if !ok {
		return nil
	}

	for k, v := range options {
		if !isRuleOption(k, "allowRegex") {
			return nil
		}

		allowRegexStr, ok := v.(string)
		if !ok {
			return fmt.Errorf("error configuring [unused-receiver] rule: allowRegex is not string but [%T]", v)
		}
		var err error
		r.allowRegex, err = regexp.Compile(allowRegexStr)
		if err != nil {
			return fmt.Errorf("error configuring [unused-receiver] rule: allowRegex is not valid regex [%s]: %w", allowRegexStr, err)
		}
		r.failureMsg = "method receiver '%s' is not referenced in method's body, consider removing or renaming it to match " + r.allowRegex.String()
	}
	return nil
}

// Apply reports receiver names unused in the method body.
func (r *UnusedReceiverRule) Apply(file *lint.File, _ lint.Arguments) []lint.Failure {
	var failures []lint.Failure

	for _, decl := range file.AST.Decls {
		funcDecl, ok := decl.(*ast.FuncDecl)
		isMethod := ok && funcDecl.Recv != nil
		if !isMethod {
			continue
		}

		rec := funcDecl.Recv.List[0]
		if len(rec.Names) < 1 {
			continue
		}

		recID := rec.Names[0]
		if recID.Name == "_" {
			continue
		}

		if r.allowRegex != nil && r.allowRegex.FindStringIndex(recID.Name) != nil {
			continue
		}

		selectReceiverUses := func(n ast.Node) bool {
			ident, isAnID := n.(*ast.Ident)

			return isAnID && ident.Obj == recID.Obj
		}
		receiverUse := astutils.SeekNode[ast.Node](funcDecl.Body, selectReceiverUses)
		if receiverUse != nil {
			continue
		}

		failures = append(failures, lint.Failure{
			Confidence: 1,
			Node:       recID,
			Category:   lint.FailureCategoryBadPractice,
			Failure:    fmt.Sprintf(r.failureMsg, recID.Name),
		})
	}

	return failures
}

// Name returns the revive rule name "unused-receiver".
func (*UnusedReceiverRule) Name() string {
	return "unused-receiver"
}
