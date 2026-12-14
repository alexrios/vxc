package rules

import (
	"fmt"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// DuplicatedImportsRule detects repeated imports in a file.
type DuplicatedImportsRule struct{}

// Apply reports subsequent imports of the same path.
func (*DuplicatedImportsRule) Apply(file *lint.File, _ lint.Arguments) []lint.Failure {
	var failures []lint.Failure

	impPaths := map[string]struct{}{}
	for _, imp := range file.AST.Imports {
		path := imp.Path.Value
		_, ok := impPaths[path]
		if ok {
			failures = append(failures, lint.Failure{
				Confidence: 1,
				Failure:    fmt.Sprintf("Package %s already imported", path),
				Node:       imp,
				Category:   lint.FailureCategoryImports,
			})
			continue
		}

		impPaths[path] = struct{}{}
	}

	return failures
}

// Name returns the revive rule name "duplicated-imports".
func (*DuplicatedImportsRule) Name() string {
	return "duplicated-imports"
}
