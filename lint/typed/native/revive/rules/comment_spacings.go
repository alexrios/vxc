package rules

import (
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

var defaultAllowList = sync.OnceValue(func() []string {
	return []string{
		"//#nosec",
	}
})

// CommentSpacingsRule requires a space after comment delimiters.
type CommentSpacingsRule struct {
	allowList []string
}

var _ lint.ConfigurableRule = (*CommentSpacingsRule)(nil)

// Configure adds exempt comment prefixes to the built-in list.
func (r *CommentSpacingsRule) Configure(arguments lint.Arguments) error {
	r.allowList = slices.Clone(defaultAllowList())
	for _, arg := range arguments {
		allow, ok := arg.(string)
		if !ok {
			return fmt.Errorf("invalid argument %v for %s; expected string but got %T", arg, r.Name(), arg)
		}
		r.allowList = append(r.allowList, `//`+allow)
	}
	return nil
}

// Apply reports comments that lack a space after the delimiter.
func (r *CommentSpacingsRule) Apply(file *lint.File, _ lint.Arguments) []lint.Failure {
	var failures []lint.Failure

	for _, cg := range file.AST.Comments {
		for _, comment := range cg.List {
			commentLine := comment.Text
			if len(commentLine) < 3 {
				continue
			}

			isMultiLineComment := commentLine[1] == '*'
			isOK := commentLine[2] == '\n'
			if isMultiLineComment && isOK {
				continue
			}

			isOK = (commentLine[2] == ' ') || (commentLine[2] == '\t')
			if isOK {
				continue
			}

			if r.isAllowed(commentLine) {
				continue
			}

			failures = append(failures, lint.Failure{
				Node:       comment,
				Confidence: 1,
				Category:   lint.FailureCategoryStyle,
				Failure:    "no space between comment delimiter and comment text",
			})
		}
	}
	return failures
}

// Name returns the revive rule name "comment-spacings".
func (*CommentSpacingsRule) Name() string {
	return "comment-spacings"
}

func (r *CommentSpacingsRule) isAllowed(line string) bool {
	for _, allow := range r.allowList {
		if strings.HasPrefix(line, allow) {
			return true
		}
	}

	return isDirectiveComment(line)
}
