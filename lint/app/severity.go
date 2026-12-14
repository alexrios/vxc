package app

import (
	"bytes"
	stdcmp "cmp"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/versatile-sh/vxc/kit/port"
	"github.com/versatile-sh/vxc/lint/migrate"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

const severityFromLinter = "@linter"

type severityKey struct {
	file, rule, text string
	line, column     int
}

type severityRule struct {
	linters                        []string
	text, source, path, pathExcept *regexp.Regexp
	severity                       string
	broken                         bool
}

func compileSeverityRules(in []migrate.SeverityRule) []severityRule {
	out := make([]severityRule, 0, len(in))
	for _, r := range in {
		rule := severityRule{linters: r.Linters, severity: r.Severity}
		for _, e := range []struct {
			re  string
			dst **regexp.Regexp
		}{{r.Text, &rule.text}, {r.Source, &rule.source}, {r.Path, &rule.path}, {r.PathExcept, &rule.pathExcept}} {
			if e.re == "" {
				continue
			}
			re, err := regexp.Compile(e.re)
			if err != nil {
				rule.broken = true
				continue
			}
			*e.dst = re
		}
		out = append(out, rule)
	}
	return out
}

func (r *severityRule) match(linter, rel, text string, line func() (string, bool)) bool {
	if r.broken || r.text == nil && r.source == nil && r.path == nil && r.pathExcept == nil && len(r.linters) == 0 {
		return false
	}
	if r.text != nil && !r.text.MatchString(text) {
		return false
	}
	if r.path != nil && !r.path.MatchString(rel) {
		return false
	}
	if r.pathExcept != nil && r.pathExcept.MatchString(rel) {
		return false
	}
	if len(r.linters) != 0 && !slices.Contains(r.linters, linter) {
		return false
	}
	if r.source != nil {
		l, ok := line()
		return ok && r.source.MatchString(l)
	}
	return true
}

func golangciSeverity(rules []severityRule, def, own, linter, rel, text string, line func() (string, bool)) string {
	if len(rules) == 0 && def == "" {
		return own
	}
	for i := range rules {
		if !rules[i].match(linter, rel, text, line) {
			continue
		}
		if rules[i].severity == severityFromLinter || rules[i].severity == "" && def == severityFromLinter {
			return own
		}
		return stdcmp.Or(rules[i].severity, def)
	}
	if def != severityFromLinter {
		return def
	}
	return own
}

func (d *delegation) severities(base string) func(port.Finding) string {
	o := d.output
	rules := compileSeverityRules(o.SeverityRules)
	files := map[string][][]byte{}
	memo := map[severityKey]string{}
	return func(f port.Finding) string {
		abs := sourcePath(o, base, f.Pos.Filename)
		if a, err := filepath.Abs(abs); err == nil {
			abs = a
		}
		k := severityKey{file: abs, rule: f.Rule, text: f.Message, line: f.Pos.Line, column: f.Pos.Column}
		if s, ok := memo[k]; ok {
			return s
		}
		rel, err := filepath.Rel(base, abs)
		if err != nil {
			rel = abs
		}
		line := func() (string, bool) {
			lines, seen := files[abs]
			if !seen {
				if src, err := readSource(abs); err == nil {
					lines = bytes.Split(src, []byte("\n"))
				}
				files[abs] = lines
			}
			n := max(f.Pos.Line, 1)
			if n > len(lines) {
				return "", false
			}
			return string(bytes.Trim(lines[n-1], "\r")), true
		}
		own := d.linterSeverity[k]
		if own == "" && f.Rule == "revive" && d.reviveSeverity != nil {
			own = d.reviveSeverity(f.Message)
		}
		s := golangciSeverity(rules, o.SeverityDefault, own, linterOf(o, f), rel, f.Message, line)
		memo[k] = s
		return s
	}
}

func reviveSeverity(s typedapi.ReviveSettings) func(string) string {
	levels := make(map[string]string, len(s.Rules)+len(s.Directives))
	for _, r := range s.Rules {
		levels[r.Name] = r.Severity
	}
	for _, d := range s.Directives {
		levels[d.Name] = d.Severity
	}
	return func(message string) string {
		name, _, _ := strings.Cut(message, ": ")
		if stdcmp.Or(levels[name], s.Severity) == "error" {
			return "error"
		}
		return "warning"
	}
}
