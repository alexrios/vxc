package rules

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

// FileHeaderRule checks source file headers against a pattern.
type FileHeaderRule struct {
	header     *regexp.Regexp
	compileErr error
}

var _ lint.ConfigurableRule = (*FileHeaderRule)(nil)

// Configure compiles the regular expression for the required header.
func (r *FileHeaderRule) Configure(arguments lint.Arguments) error {
	r.header, r.compileErr = nil, nil
	if len(arguments) < 1 {
		return nil
	}

	header, ok := arguments[0].(string)
	if !ok {
		return fmt.Errorf(`invalid argument for "file-header" rule: argument should be a string, got %T`, arguments[0])
	}
	if header != "" {
		r.header, r.compileErr = regexp.Compile(header)
	}
	return nil
}

// Apply reports a missing or mismatched file header.
func (r *FileHeaderRule) Apply(file *lint.File, _ lint.Arguments) []lint.Failure {
	if r.header == nil && r.compileErr == nil {
		return nil
	}

	failure := []lint.Failure{
		{
			Category:   lint.FailureCategoryComments,
			Node:       file.AST,
			Confidence: 1,
			Failure:    "the file doesn't have an appropriate header",
		},
	}

	if len(file.AST.Comments) == 0 {
		return failure
	}

	g := file.AST.Comments[0]
	if g == nil {
		return failure
	}
	var comment strings.Builder
	for _, c := range g.List {
		text := c.Text
		if strings.HasPrefix(text, "/*") {
			text = text[2 : len(text)-2]
		} else if strings.HasPrefix(text, "//") {
			text = text[2:]
		}
		comment.WriteString(text)
	}

	if r.compileErr != nil {
		return newInternalFailureError(r.compileErr)
	}

	if !r.header.MatchString(comment.String()) {
		return failure
	}
	return nil
}

// Name returns the revive rule name "file-header".
func (*FileHeaderRule) Name() string {
	return "file-header"
}
