package lint

import (
	"go/ast"
	"math"
	"regexp"
	"strings"
	"sync"
)

// Entry is an enabled rule with the arguments it runs with and the files it skips.
type Entry struct {
	Rule        Rule
	Arguments   Arguments
	MustExclude func(name string) bool
}

// Config is what a run reads besides its rules: the confidence floor and the directives revive checks.
type Config struct {
	Confidence float64
	Directives map[string]bool
}

const (
	directiveSpecifyDisableReason = "specify-disable-reason"
	directiveSpecifyDisableRule   = "specify-disable-rule"
)

type interval struct{ from, to int }

type enableDisable struct {
	enabled bool
	line    int
}

var directiveRegexp = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(`^//[\s]*revive:(enable|disable)(?:-(line|next-line))?(?::([^\s]+))?[\s]*(?: (.+))?$`)
})

const (
	directivePos = 1
	modifierPos  = 2
	rulesPos     = 3
	reasonPos    = 4
)

// Lint runs the entries on the file, in order, and returns what survives the revive directives, the exclusions and the
// confidence floor.
func (f *File) Lint(entries []Entry, cfg Config) []Failure {
	var out []Failure
	disabled := f.disabledIntervals(entries, cfg, &out)
	results := f.applyRules(entries)
	for i, failures := range results {
		name := entries[i].Rule.Name()
		for _, failure := range failures {
			if failure.IsInternal() {
				continue
			}
			if failure.RuleName == "" {
				failure.RuleName = name
			}
			if failure.Node != nil {
				failure.Position = ToFailurePosition(failure.Node.Pos(), failure.Node.End(), f)
			}
			if inInterval(failure, disabled[failure.RuleName]) || failure.Confidence < cfg.Confidence {
				continue
			}
			out = append(out, failure)
		}
	}
	return out
}

func inInterval(failure Failure, intervals []interval) bool {
	start, end := failure.Position.Start.Line, failure.Position.End.Line
	for _, iv := range intervals {
		if (start >= iv.from && start <= iv.to) || (end >= iv.from && end <= iv.to) {
			return true
		}
	}
	return false
}

func (f *File) disabledIntervals(entries []Entry, cfg Config, out *[]Failure) map[string][]interval {
	states := map[string][]enableDisable{}
	handle := func(enabled bool, line int, name string) bool {
		existing := states[name]
		if (len(existing) == 0 || existing[len(existing)-1].enabled) == enabled {
			states[name] = existing
			return false
		}
		states[name] = append(existing, enableDisable{enabled: enabled, line: line})
		return true
	}
	apply := func(modifier string, enabled bool, line int, names []string) {
		for _, name := range names {
			switch modifier {
			case "line":
				if handle(enabled, line, name) {
					handle(!enabled, line, name)
				}
			case "next-line":
				if handle(enabled, line+1, name) {
					handle(!enabled, line+1, name)
				}
			default:
				handle(enabled, line, name)
			}
		}
	}
	for _, group := range f.AST.Comments {
		line := f.ToPosition(group.End()).Line
		for _, c := range group.List {
			f.directive(c, line, entries, cfg, out, apply)
		}
	}
	result := map[string][]interval{}
	for name, list := range states {
		var ivs []interval
		for i, s := range list {
			if i%2 == 0 {
				ivs = append(ivs, interval{from: s.line, to: math.MaxInt32})
			} else {
				ivs[len(ivs)-1].to = s.line
			}
		}
		result[name] = ivs
	}
	return result
}

func (f *File) directive(c *ast.Comment, line int, entries []Entry, cfg Config, out *[]Failure, apply func(string, bool, int, []string)) {
	match := directiveRegexp().FindStringSubmatch(c.Text)
	if len(match) == 0 {
		return
	}
	var names []string
	for name := range strings.SplitSeq(match[rulesPos], ",") {
		if name = strings.Trim(name, "\n"); name != "" {
			names = append(names, name)
		}
	}
	isDisable := match[directivePos] == "disable"
	if cfg.Directives[directiveSpecifyDisableReason] && isDisable && strings.Trim(match[reasonPos], " ") == "" {
		*out = append(*out, f.directiveFailure(c, directiveSpecifyDisableReason, "reason of lint disabling not found"))
		return
	}
	if cfg.Directives[directiveSpecifyDisableRule] && isDisable && len(names) == 0 {
		*out = append(*out, f.directiveFailure(c, directiveSpecifyDisableRule, "rule name for lint disabling not found"))
		return
	}
	if len(names) == 0 {
		for _, e := range entries {
			names = append(names, e.Rule.Name())
		}
	}
	apply(match[modifierPos], match[directivePos] == "enable", line, names)
}

func (f *File) directiveFailure(c *ast.Comment, rule, message string) Failure {
	return Failure{
		Category:   FailureCategoryComments,
		Confidence: 1,
		RuleName:   rule,
		Failure:    message,
		Position:   ToFailurePosition(c.Pos(), c.End(), f),
		Node:       c,
	}
}
