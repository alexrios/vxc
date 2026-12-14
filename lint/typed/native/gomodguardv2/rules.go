package gomodguardv2

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/Masterminds/semver/v3"
)

type matchType string

const (
	exactMatch  matchType = "exact"
	prefixMatch matchType = "prefix"
	regexMatch  matchType = "regex"
)

type matcher func(moduleName string) bool

func compileMatcher(t matchType, pattern string) (matcher, error) {
	pattern = strings.TrimSpace(pattern)
	switch t {
	case prefixMatch:
		prefix := strings.ToLower(pattern)
		return func(name string) bool { return strings.HasPrefix(strings.ToLower(strings.TrimSpace(name)), prefix) }, nil
	case regexMatch:
		re, err := regexp.Compile(pattern)
		if err != nil {
			return nil, err
		}
		return func(name string) bool { return re.MatchString(strings.TrimSpace(name)) }, nil
	case exactMatch, "":
		return func(name string) bool { return strings.TrimSpace(name) == pattern }, nil
	default:
		return nil, fmt.Errorf("unknown match-type %q for pattern %q", t, pattern)
	}
}

type allowedModule struct {
	module    string
	matchType matchType
	version   *semver.Constraints
	matcher   matcher
}

func (r *allowedModule) checkVersion(moduleVersion string) (bool, error) {
	if r.version == nil {
		return true, nil
	}
	version, err := semver.NewVersion(moduleVersion)
	if err != nil {
		return false, err
	}
	return r.version.Check(version), nil
}

func (r *allowedModule) notAllowedReason(moduleVersion string) string {
	if r == nil || r.version == nil {
		return "the module is not in the allowed modules list."
	}
	return fmt.Sprintf("version `%s` does not meet the allowed version constraint `%s`.", moduleVersion, r.version)
}

type blockedModule struct {
	module          string
	matchType       matchType
	recommendations []string
	reason          string
	version         *semver.Constraints
	matcher         matcher
}

func (r *blockedModule) checkVersion(moduleVersion string) (bool, error) {
	if r.version == nil {
		return true, nil
	}
	version, err := semver.NewVersion(moduleVersion)
	if err != nil {
		return true, err
	}
	return r.version.Check(version), nil
}

func (r *blockedModule) blockReason(currentModuleVersion string) string {
	var sb strings.Builder
	if r.version != nil {
		_, _ = fmt.Fprintf(&sb, "version `%s` is blocked because it does not meet the version constraint `%s`.", currentModuleVersion, r.version)
	}
	if len(r.recommendations) > 0 {
		if sb.Len() > 0 {
			sb.WriteString(" ")
		}
		for i := range r.recommendations {
			switch {
			case len(r.recommendations) == 1:
				_, _ = fmt.Fprintf(&sb, "`%s` is a recommended module.", r.recommendations[i])
			case (i+1) != len(r.recommendations) && (i+1) == (len(r.recommendations)-1):
				_, _ = fmt.Fprintf(&sb, "`%s` ", r.recommendations[i])
			case (i + 1) != len(r.recommendations):
				_, _ = fmt.Fprintf(&sb, "`%s`, ", r.recommendations[i])
			default:
				_, _ = fmt.Fprintf(&sb, "and `%s` are recommended modules.", r.recommendations[i])
			}
		}
	}
	if r.reason != "" {
		if sb.Len() > 0 {
			_, _ = fmt.Fprintf(&sb, " %s.", strings.TrimRight(r.reason, "."))
		} else {
			_, _ = fmt.Fprintf(&sb, "%s.", strings.TrimRight(r.reason, "."))
		}
	}
	return sb.String()
}

func (r *blockedModule) recommends(currentModuleName string) bool {
	return r != nil && slices.ContainsFunc(r.recommendations, func(rec string) bool {
		return strings.TrimSpace(currentModuleName) == strings.TrimSpace(rec)
	})
}

type ruleIndex[R any] struct {
	exact   map[string]string
	prefix  []string
	regex   []string
	rules   map[string]R
	matcher func(R) matcher
}

func newRuleIndex[R any](rules []R, module func(R) string, kind func(R) matchType, match func(R) matcher) *ruleIndex[R] {
	idx := &ruleIndex[R]{exact: make(map[string]string, len(rules)), rules: make(map[string]R, len(rules)), matcher: match}
	keys := make([]string, 0, len(rules))
	kinds := make(map[string]matchType, len(rules))
	for _, r := range rules {
		k := module(r)
		keys = append(keys, k)
		kinds[k] = kind(r)
		idx.rules[k] = r
	}
	for _, k := range keys {
		switch kinds[k] {
		case prefixMatch:
			idx.prefix = append(idx.prefix, k)
		case regexMatch:
			idx.regex = append(idx.regex, k)
		default:
			idx.exact[strings.TrimSpace(k)] = k
		}
	}
	slices.SortFunc(idx.prefix, func(a, b string) int { return cmp.Compare(len(b), len(a)) })
	slices.Sort(idx.regex)
	return idx
}

func (idx *ruleIndex[R]) best(moduleName string) (R, bool) {
	if key, ok := idx.exact[strings.TrimSpace(moduleName)]; ok {
		return idx.rules[key], true
	}
	for _, key := range idx.prefix {
		if idx.matcher(idx.rules[key])(moduleName) {
			return idx.rules[key], true
		}
	}
	for _, key := range idx.regex {
		if idx.matcher(idx.rules[key])(moduleName) {
			return idx.rules[key], true
		}
	}
	var zero R
	return zero, false
}
