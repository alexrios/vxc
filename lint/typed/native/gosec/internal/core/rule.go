package core

import (
	"errors"
	"go/ast"
	"reflect"

	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/issue"
)

// ErrNoIssue is the error Match returns when the node it matched holds no issue.
var ErrNoIssue = errors.New("no issue")

// Rule is an AST rule: it matches the nodes it registered for and returns an issue, or ErrNoIssue when there is none.
type Rule interface {
	ID() string
	Match(ast.Node, *Context) (*issue.Issue, error)
}

// RuleBuilder builds a rule from its id and the configuration, with the node types it matches.
type RuleBuilder func(id string, c Config) (Rule, []ast.Node)

type ruleSet struct {
	Rules map[reflect.Type][]Rule
}

func newRuleSet() ruleSet {
	return ruleSet{map[reflect.Type][]Rule{}}
}

func (r ruleSet) Register(rule Rule, nodes ...ast.Node) {
	for _, n := range nodes {
		t := reflect.TypeOf(n)
		r.Rules[t] = append(r.Rules[t], rule)
	}
}

func (r ruleSet) RegisteredFor(n ast.Node) []Rule {
	return r.Rules[reflect.TypeOf(n)]
}
