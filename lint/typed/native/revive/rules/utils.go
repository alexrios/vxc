package rules

import (
	"go/token"
	"regexp"
	"sync"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/config"
	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

func srcLine(src []byte, p token.Position) string {

	lo, hi := p.Offset, p.Offset+1
	for lo > 0 && src[lo-1] != '\n' {
		lo--
	}
	for hi < len(src) && src[hi-1] != '\n' {
		hi++
	}
	return string(src[lo:hi])
}

func isRuleOption(arg, name string) bool {
	return config.NormalizeOption(arg) == config.NormalizeOption(name)
}

var directiveCommentRE = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile("^//(line |extern |export |[a-z0-9]+:[a-z0-9])") })

func isDirectiveComment(line string) bool {
	return directiveCommentRE().MatchString(line)
}

func newInternalFailureError(e error) []lint.Failure {
	return []lint.Failure{lint.NewInternalFailure(e.Error())}
}
