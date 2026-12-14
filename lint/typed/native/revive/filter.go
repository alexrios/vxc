package revive

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
)

type fileFilter struct {
	raw            string
	rx             *regexp.Regexp
	matchesAll     bool
	matchesNothing bool
}

func parseFileFilter(rawFilter string) (*fileFilter, error) {
	rawFilter = strings.TrimSpace(rawFilter)
	result := new(fileFilter)
	result.raw = rawFilter
	result.matchesNothing = result.raw == ""
	result.matchesAll = result.raw == "*" || result.raw == "~"
	if !result.matchesAll && !result.matchesNothing {
		if err := result.prepareRegexp(); err != nil {
			return nil, err
		}
	}
	return result, nil
}

func (ff *fileFilter) MatchFileName(name string) bool {
	if ff.matchesAll {
		return true
	}
	if ff.matchesNothing {
		return false
	}
	name = strings.ReplaceAll(name, "\\", "/")
	return ff.rx.MatchString(name)
}

var fileFilterInvalidGlobRegexp = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`[^/]\*\*[^/]`) })

func (ff *fileFilter) prepareRegexp() error {
	var err error
	src := ff.raw
	if src == "TEST" {
		src = "~_test\\.go"
	}
	if strings.HasPrefix(src, "~") {
		ff.rx, err = regexp.Compile(src[1:])
		if err != nil {
			return fmt.Errorf("invalid file filter [%s], regexp compile error: [%w]", ff.raw, err)
		}
		return nil
	}
	src = strings.ReplaceAll(src, "\\", "/")

	if strings.Contains(src, "*") {
		if fileFilterInvalidGlobRegexp().MatchString(src) {
			return fmt.Errorf("invalid file filter [%s], invalid glob pattern", ff.raw)
		}
		var rxBuild strings.Builder
		rxBuild.WriteByte('^')
		wasStar := false
		justDirGlob := false
		for _, c := range src {
			if c == '*' {
				if wasStar {
					rxBuild.WriteString(`[\s\S]*`)
					wasStar = false
					justDirGlob = true
					continue
				}
				wasStar = true
				continue
			}
			if wasStar {
				rxBuild.WriteString("[^/]*")
				wasStar = false
			}
			rxBuild.WriteString(regexp.QuoteMeta(string(c)))
			if c == '/' && justDirGlob {
				rxBuild.WriteRune('?')
			}
			justDirGlob = false
		}
		if wasStar {
			rxBuild.WriteString("[^/]*")
		}
		rxBuild.WriteByte('$')
		ff.rx, err = regexp.Compile(rxBuild.String())
		if err != nil {
			return fmt.Errorf("invalid file filter [%s], regexp compile error after glob expand: [%w]", ff.raw, err)
		}
		return nil
	}

	ff.rx, err = regexp.Compile("^" + regexp.QuoteMeta(src) + "$")
	if err != nil {
		return fmt.Errorf("invalid file filter [%s], regexp compile full path: [%w]", ff.raw, err)
	}
	return nil
}

func exclusions(patterns []string) (func(string) bool, error) {
	if len(patterns) == 0 {
		return func(string) bool { return false }, nil
	}
	var filters []*fileFilter
	for _, raw := range patterns {
		f, err := parseFileFilter(raw)
		if err != nil {
			return nil, err
		}
		filters = append(filters, f)
	}
	return func(name string) bool {
		return slices.ContainsFunc(filters, func(f *fileFilter) bool { return f.MatchFileName(name) })
	}, nil
}
