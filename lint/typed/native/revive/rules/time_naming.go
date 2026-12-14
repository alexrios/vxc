package rules

import (
	"fmt"
	"go/ast"
	"go/types"
	"strings"
	"sync"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// TimeNamingRule lints the name of a time variable.
type TimeNamingRule struct{}

// Apply applies the rule to given file.
func (r *TimeNamingRule) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, r, args)
}

// NewVisitor creates a visitor that checks time variable names for redundant unit suffixes.
func (r *TimeNamingRule) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	var failures []lint.Failure

	onFailure := func(failure lint.Failure) {
		failures = append(failures, failure)
	}

	w := &lintTimeNames{file, onFailure}

	return w, func() []lint.Failure { return failures }
}

// Name returns the rule name.
func (*TimeNamingRule) Name() string {
	return "time-naming"
}

type lintTimeNames struct {
	file      *lint.File
	onFailure func(lint.Failure)
}

func (w *lintTimeNames) Visit(node ast.Node) ast.Visitor {
	v, ok := node.(*ast.ValueSpec)
	if !ok {
		return w
	}
	for _, name := range v.Names {
		origTyp := w.file.Pkg.TypeOf(name)

		typ := origTyp
		if pt, ok := typ.(*types.Pointer); ok {
			typ = pt.Elem()
		}
		if !isNamedType(typ, "time", "Duration") {
			continue
		}
		suffix := ""
		for _, suf := range timeSuffixes() {
			if strings.HasSuffix(name.Name, suf) {
				suffix = suf
				break
			}
		}
		if suffix == "" {
			continue
		}
		w.onFailure(lint.Failure{
			Category:   lint.FailureCategoryTime,
			Confidence: 0.9,
			Node:       v,
			Failure:    fmt.Sprintf("var %s is of type %v; don't use unit-specific suffix %q", name.Name, origTyp, suffix),
		})
	}
	return w
}

var timeSuffixes = sync.OnceValue(func() []string {
	return []string{
		"Hour", "Hours",
		"Min", "Mins", "Minutes", "Minute",
		"Sec", "Secs", "Seconds", "Second",
		"Msec", "Msecs",
		"Milli", "Millis", "Milliseconds", "Millisecond",
		"Usec", "Usecs", "Microseconds", "Microsecond",
		"MS", "Ms",
	}
})

func isNamedType(typ types.Type, importPath, name string) bool {
	n, ok := typ.(*types.Named)
	if !ok {
		return false
	}

	typeName := n.Obj()
	return typeName != nil && typeName.Pkg() != nil && typeName.Pkg().Path() == importPath && typeName.Name() == name
}
