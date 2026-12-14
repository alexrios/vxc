package rules

import (
	"fmt"
	"go/ast"
	"go/token"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// StringFormatRule checks string values against patterns in selected contexts.
type StringFormatRule struct {
	rules []stringFormatSubrule
}

// Apply reports strings that violate a pattern in its configured scope.
func (r *StringFormatRule) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, r, args)
}

// NewVisitor returns no visitor when no string patterns are configured.
func (r *StringFormatRule) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	var failures []lint.Failure

	onFailure := func(failure lint.Failure) {
		failures = append(failures, failure)
	}

	if len(r.rules) == 0 {
		return nil, nil
	}
	w := &lintStringFormatRule{rules: r.rules, onFailure: onFailure}

	return w, func() []lint.Failure { return failures }
}

// Name returns the revive rule name "string-format".
func (*StringFormatRule) Name() string {
	return "string-format"
}

var _ lint.ConfigurableRule = (*StringFormatRule)(nil)

// Configure parses scopes, regular expressions and custom failure messages.
func (r *StringFormatRule) Configure(arguments lint.Arguments) error {
	r.rules = nil
	for i, argument := range arguments {
		scopes, regex, negated, errorMessage, err := r.parseArgument(argument, i)
		if err != nil {
			return err
		}
		r.rules = append(r.rules, stringFormatSubrule{
			scopes:       scopes,
			regexp:       regex,
			negated:      negated,
			errorMessage: errorMessage,
		})
	}
	return nil
}

type lintStringFormatRule struct {
	onFailure func(lint.Failure)
	rules     []stringFormatSubrule
}

type stringFormatSubrule struct {
	scopes       stringFormatSubruleScopes
	regexp       *regexp.Regexp
	negated      bool
	errorMessage string
}

type stringFormatSubruleScopes []*stringFormatSubruleScope

type stringFormatSubruleScope struct {
	funcName string
	argument int
	field    string
}

const identRegex = "[_A-Za-z][_A-Za-z0-9]*"

var parseStringFormatScope = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(
		fmt.Sprintf("^(%s(?:\\.%s)?)(?:\\[([0-9]+)\\](?:\\.(%s))?)?$", identRegex, identRegex, identRegex))
})

func (r *StringFormatRule) parseArgument(argument any, ruleNum int) (scopes stringFormatSubruleScopes, regex *regexp.Regexp, negated bool, errorMessage string, err error) {
	g, ok := argument.([]any)
	if !ok {
		return stringFormatSubruleScopes{}, regex, false, "", r.configError("argument is not a slice", ruleNum, 0)
	}
	if len(g) < 2 {
		return stringFormatSubruleScopes{}, regex, false, "", r.configError("less than two slices found in argument, scope and regex are required", ruleNum, len(g)-1)
	}
	rule := make([]string, len(g))
	for i, obj := range g {
		val, ok := obj.(string)
		if !ok {
			return stringFormatSubruleScopes{}, regex, false, "", r.configError("unexpected value, string was expected", ruleNum, i)
		}
		rule[i] = val
	}

	if rule[0] == "" {
		return stringFormatSubruleScopes{}, regex, false, "", r.configError("empty scope provided", ruleNum, 0)
	} else if len(rule[1]) < 2 {
		return stringFormatSubruleScopes{}, regex, false, "", r.configError("regex is too small (regexes should begin and end with '/')", ruleNum, 1)
	}

	rawScopes := strings.Split(rule[0], ",")

	scopes = make([]*stringFormatSubruleScope, 0, len(rawScopes))
	for scopeNum, rawScope := range rawScopes {
		rawScope = strings.TrimSpace(rawScope)

		if rawScope == "" {
			return stringFormatSubruleScopes{}, regex, false, "", r.parseScopeError("empty scope in rule scopes:", ruleNum, 0, scopeNum)
		}

		scope := stringFormatSubruleScope{}
		matches := parseStringFormatScope().FindStringSubmatch(rawScope)
		if matches == nil {

			return stringFormatSubruleScopes{}, regex, false, "", r.parseScopeError("unable to parse rule scope", ruleNum, 0, scopeNum)
		} else if len(matches) != 4 {

			return stringFormatSubruleScopes{}, regex, false, "",
				r.parseScopeError(fmt.Sprintf("unexpected number of submatches when parsing scope: %d, expected 4", len(matches)), ruleNum, 0, scopeNum)
		}
		scope.funcName = matches[1]
		if matches[2] != "" {
			var err error
			scope.argument, err = strconv.Atoi(matches[2])
			if err != nil {
				return stringFormatSubruleScopes{}, regex, false, "", r.parseScopeError("unable to parse argument number in rule scope", ruleNum, 0, scopeNum)
			}
		}
		if matches[3] != "" {
			scope.field = matches[3]
		}

		scopes = append(scopes, &scope)
	}

	negated = rule[1][0] == '!'
	offset := 1
	if negated {
		offset++
	}
	regex, errr := regexp.Compile(rule[1][offset : len(rule[1])-1])
	if errr != nil {
		return stringFormatSubruleScopes{}, regex, false, "", r.parseError(fmt.Sprintf("unable to compile %s as regexp", rule[1]), ruleNum, 1)
	}

	if len(rule) == 3 {
		errorMessage = rule[2]
	}
	return scopes, regex, negated, errorMessage, nil
}

func (*StringFormatRule) configError(msg string, ruleNum, option int) error {
	return fmt.Errorf("invalid configuration for string-format: %s [argument %d, option %d]", msg, ruleNum, option)
}

func (*StringFormatRule) parseError(msg string, ruleNum, option int) error {
	return fmt.Errorf("failed to parse configuration for string-format: %s [argument %d, option %d]", msg, ruleNum, option)
}

func (*StringFormatRule) parseScopeError(msg string, ruleNum, option, scopeNum int) error {
	return fmt.Errorf("failed to parse configuration for string-format: %s [argument %d, option %d, scope index %d]", msg, ruleNum, option, scopeNum)
}

func (w *lintStringFormatRule) Visit(node ast.Node) ast.Visitor {

	call, ok := node.(*ast.CallExpr)
	if !ok {
		return w
	}

	callName, ok := w.getCallName(call)
	if !ok {
		return w
	}

	for _, rule := range w.rules {
		for _, scope := range rule.scopes {
			if scope.funcName == callName {
				rule.apply(call, scope, w.onFailure)
			}
		}
	}

	return w
}

func (*lintStringFormatRule) getCallName(call *ast.CallExpr) (callName string, ok bool) {
	if ident, ok := call.Fun.(*ast.Ident); ok {

		return ident.Name, true
	}

	if selector, ok := call.Fun.(*ast.SelectorExpr); ok {

		scope, ok := selector.X.(*ast.Ident)
		if ok {
			return scope.Name + "." + selector.Sel.Name, true
		}

		recv, ok := selector.X.(*ast.SelectorExpr)
		if ok {
			return recv.Sel.Name + "." + selector.Sel.Name, true
		}
	}

	return "", false
}

func (r *stringFormatSubrule) apply(call *ast.CallExpr, scope *stringFormatSubruleScope, report func(lint.Failure)) {
	if len(call.Args) <= scope.argument {
		return
	}

	arg := call.Args[scope.argument]
	var lit *ast.BasicLit
	if scope.field != "" {

		composite, ok := arg.(*ast.CompositeLit)
		if !ok {
			return
		}
		for _, el := range composite.Elts {
			kv, ok := el.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			key, ok := kv.Key.(*ast.Ident)
			if !ok || key.Name != scope.field {
				continue
			}

			lit, ok = kv.Value.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return
			}
		}
	} else {
		var ok bool

		lit, ok = arg.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return
		}
	}

	if lit == nil {
		return
	}

	unquoted := lit.Value[1 : len(lit.Value)-1]
	if r.stringIsOK(unquoted) {
		return
	}

	report(r.failure(lit))
}

func (r *stringFormatSubrule) stringIsOK(s string) bool {
	matches := r.regexp.MatchString(s)
	if r.negated {
		return !matches
	}

	return matches
}

func (r *stringFormatSubrule) failure(node ast.Node) lint.Failure {
	var failure string
	switch {
	case r.errorMessage != "":
		failure = r.errorMessage
	case r.negated:
		failure = fmt.Sprintf("string literal matches user defined regex /%s/", r.regexp.String())
	case !r.negated:
		failure = fmt.Sprintf("string literal doesn't match user defined regex /%s/", r.regexp.String())
	}

	return lint.Failure{
		Category:   lint.FailureCategoryContent,
		Confidence: 1,
		Failure:    failure,
		Node:       node,
	}
}
