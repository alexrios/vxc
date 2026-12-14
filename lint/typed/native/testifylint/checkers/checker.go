package checkers

import (
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ast/inspector"
)

// Checker identifies a Testify check by its configuration name.
type Checker interface {
	Name() string
}

// RegularChecker examines one assertion call and returns at most one diagnostic.
type RegularChecker interface {
	Checker
	Check(pass *analysis.Pass, call *CallMeta) *analysis.Diagnostic
}

// AdvancedChecker examines a package with an AST inspector and may return multiple diagnostics.
type AdvancedChecker interface {
	Checker
	Check(pass *analysis.Pass, insp *inspector.Inspector) []analysis.Diagnostic
}
