package rules

import (
	"fmt"
	"go/version"
	"strings"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// RedundantBuildTagRule detects build constraints made redundant by the package's Go version.
type RedundantBuildTagRule struct{}

// Apply reports obsolete build tags for the target Go version.
func (*RedundantBuildTagRule) Apply(file *lint.File, _ lint.Arguments) []lint.Failure {
	for _, group := range file.AST.Comments {
		hasGoBuild := false
		for _, comment := range group.List {
			if ver, ok := strings.CutPrefix(comment.Text, "//go:build "); ok {
				hasGoBuild = true

				goVersion := version.Lang("go" + file.Pkg.GoVersion())

				if file.Pkg.IsAtLeastGoVersion(lint.Go121) && version.IsValid(ver) && version.Compare(goVersion, ver) >= 0 {
					return []lint.Failure{{
						Category:   lint.FailureCategoryStyle,
						Confidence: 1,
						Node:       comment,
						Failure:    fmt.Sprintf("The build tag %q is redundant for Go %s and can be removed", comment.Text, strings.TrimPrefix(goVersion, "go")),
					}}
				}

				continue
			}

			const oldGoBuildPrefix = "// +build"
			if hasGoBuild && strings.HasPrefix(comment.Text, oldGoBuildPrefix) {
				return []lint.Failure{{
					Category:   lint.FailureCategoryStyle,
					Confidence: 1,
					Node:       comment,
					Failure:    fmt.Sprintf("The build tag %q is redundant since Go 1.17 and can be removed", oldGoBuildPrefix),
				}}
			}
		}
	}

	return []lint.Failure{}
}

// Name returns the revive rule name "redundant-build-tag".
func (*RedundantBuildTagRule) Name() string {
	return "redundant-build-tag"
}
