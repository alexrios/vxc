// Package lint is the file, package and failure model that the revive rules run on, fed by the typed engine's pass.
package lint

import (
	"go/ast"
	"go/token"
)

// Failure categories, as revive names them.
const (
	FailureCategoryArgOrder            FailureCategory = "arg-order"
	FailureCategoryBadPractice         FailureCategory = "bad practice"
	FailureCategoryCodeStyle           FailureCategory = "code-style"
	FailureCategoryComments            FailureCategory = "comments"
	FailureCategoryComplexity          FailureCategory = "complexity"
	FailureCategoryContent             FailureCategory = "content"
	FailureCategoryErrors              FailureCategory = "errors"
	FailureCategoryImports             FailureCategory = "imports"
	FailureCategoryLogic               FailureCategory = "logic"
	FailureCategoryMaintenance         FailureCategory = "maintenance"
	FailureCategoryNaming              FailureCategory = "naming"
	FailureCategoryOptimization        FailureCategory = "optimization"
	FailureCategoryStyle               FailureCategory = "style"
	FailureCategoryTime                FailureCategory = "time"
	FailureCategoryTypeInference       FailureCategory = "type-inference"
	FailureCategoryUnaryOp             FailureCategory = "unary-op"
	FailureCategoryUnexportedTypeInAPI FailureCategory = "unexported-type-in-api"
	FailureCategoryZeroValue           FailureCategory = "zero-value"
)

// FailureCategory classifies a failure.
type FailureCategory string

// Arguments are the arguments of a rule entry.
type Arguments = []any

// Failure is one finding of a rule; Node, when set, gives its position.
type Failure struct {
	Failure         string
	RuleName        string
	Category        FailureCategory
	Position        FailurePosition
	Node            ast.Node
	Confidence      float64
	ReplacementLine string
}

// FailurePosition is where a failure starts and ends.
type FailurePosition struct {
	Start token.Position
	End   token.Position
}

// ToFailurePosition converts a node range of file to a FailurePosition.
func ToFailurePosition(start, end token.Pos, file *File) FailurePosition {
	return FailurePosition{Start: file.ToPosition(start), End: file.ToPosition(end)}
}

// Rule is a revive rule.
type Rule interface {
	Name() string
	Apply(*File, Arguments) []Failure
}

// ConfigurableRule is a rule that reads its arguments once, before it runs.
type ConfigurableRule interface {
	Configure(Arguments) error
}

const failureCategoryInternal FailureCategory = "REVIVE_INTERNAL"

// NewInternalFailure returns a failure that reports a rule could not run, not a finding.
func NewInternalFailure(message string) Failure {
	return Failure{Category: failureCategoryInternal, Failure: message}
}

// IsInternal reports whether the failure is an internal one.
func (f *Failure) IsInternal() bool { return f.Category == failureCategoryInternal }
