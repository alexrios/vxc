package forbidigo

import (
	"fmt"
	"regexp"
	"regexp/syntax"
	"strings"
	"sync"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

const defaultPattern = `^(fmt\.Print(|f|ln)|print|println)$`

var defaultPatterns = sync.OnceValue(func() []pattern {
	ps, err := compilePatterns(nil)
	if err != nil {
		panic(err)
	}
	return ps
})

type pattern struct {
	re, pkgRe *regexp.Regexp
	pkg, msg  string
}

func compilePatterns(forbid []typedapi.ForbidigoPattern) ([]pattern, error) {
	if len(forbid) == 0 {
		forbid = []typedapi.ForbidigoPattern{{Pattern: defaultPattern}}
	}
	out := make([]pattern, 0, len(forbid))
	for _, f := range forbid {
		re, err := regexp.Compile(f.Pattern)
		if err != nil {
			return nil, fmt.Errorf("unable to compile source code pattern `%s`: %w", f.Pattern, err)
		}
		parsed, err := syntax.Parse(f.Pattern, syntax.Perl)
		if err != nil {
			return nil, fmt.Errorf("unable to parse source code pattern `%s`: %w", f.Pattern, err)
		}
		p := pattern{re: re, pkg: f.Pkg, msg: f.Msg}
		if msg := extractComment(parsed); msg != "" {
			p.msg = msg
		}
		if f.Pkg != "" {
			pkgRe, err := regexp.Compile(f.Pkg)
			if err != nil {
				return nil, fmt.Errorf("unable to compile package pattern `%s`: %w", f.Pkg, err)
			}
			p.pkgRe = pkgRe
		}
		out = append(out, p)
	}
	return out, nil
}

func (p pattern) matches(texts []string) bool {
	for _, t := range texts {
		if p.re.MatchString(t) {
			return true
		}
	}
	return false
}

func extractComment(re *syntax.Regexp) string {
	for _, sub := range re.Sub {
		s := sub.String()
		if strings.HasPrefix(s, "#") {
			return strings.TrimSpace(strings.TrimPrefix(s, "#"))
		}
		if len(sub.Sub) > 0 {
			if c := extractComment(sub); c != "" {
				return c
			}
		}
	}
	return ""
}
