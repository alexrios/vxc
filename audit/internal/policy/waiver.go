package policy

import (
	"fmt"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/versatile-sh/vxc/audit/report"
)

// ExpiredRule is the rule id of the finding a lapsed waiver turns into.
const ExpiredRule = "VXA900"

func (p Policy) waivers(today time.Time) (active, expired []Waiver) {
	day := today.Format(dateLayout)
	for _, w := range p.Ignore {
		if w.Expires != "" && w.Expires < day {
			expired = append(expired, w)
		} else {
			active = append(active, w)
		}
	}
	return active, expired
}

func expiredFindings(expired []Waiver) []report.Finding {
	out := make([]report.Finding, 0, len(expired))
	for _, w := range expired {
		out = append(out, report.Finding{
			Rule:     ExpiredRule,
			Name:     "expired-waiver",
			Severity: report.Error,
			File:     FileName,
			Message:  fmt.Sprintf("waiver %s expired on %s and no longer applies", w.describe(), w.Expires),
			Hint:     "fix what the waiver covered, or renew or remove it in " + FileName,
			Evidence: w.describe(),
		})
	}
	return out
}

func (w Waiver) describe() string {
	return fmt.Sprintf("rule=%q path=%q test=%q key=%q reason=%q", w.Rule, w.Path, w.Test, w.Key, w.Reason)
}

func (w Waiver) coversFinding(f report.Finding) bool {
	if w.Line > 0 || w.Column > 0 || w.Operator != "" {
		return false
	}
	if w.Rule != "" && !strings.EqualFold(w.Rule, f.Rule) {
		return false
	}
	if w.Test != "" && w.Test != f.Test {
		return false
	}
	if w.Key != "" && w.Key != Fingerprint(f) {
		return false
	}
	return w.Path == "" || globMatch(w.Path, f.File)
}

func (w Waiver) coversMutant(m report.Mutant) bool {
	if w.Rule != "" || w.Test != "" {
		return false
	}
	if w.Key != "" && w.Key != m.Key {
		return false
	}
	if (w.Line > 0 && w.Line != m.Line) || (w.Column > 0 && w.Column != m.Column) || (w.Operator != "" && w.Operator != m.Operator) {
		return false
	}
	return w.Path == "" || globMatch(w.Path, m.File)
}

func removeWaived(r *report.Report, active []Waiver) int {
	waived := 0
	kept := r.Findings[:0:0]
	for _, f := range r.Findings {
		if anyCovers(active, func(w Waiver) bool { return w.coversFinding(f) }) {
			waived++
			continue
		}
		kept = append(kept, f)
	}
	r.Findings = kept
	if r.Mutation == nil {
		return waived
	}
	mutants := r.Mutation.Mutants[:0:0]
	for _, m := range r.Mutation.Mutants {
		if anyCovers(active, func(w Waiver) bool { return w.coversMutant(m) }) {
			waived++
			continue
		}
		mutants = append(mutants, m)
	}
	r.Mutation.Mutants = mutants
	return waived
}

func anyCovers(ws []Waiver, covers func(Waiver) bool) bool {
	for _, w := range ws {
		if covers(w) {
			return true
		}
	}
	return false
}

// Match reports whether the slash path name matches the glob pattern: a pattern without a slash matches the base name, one with slashes matches segments, and ** spans any number of them.
func Match(pattern, name string) bool {
	return globMatch(pattern, name)
}

func globMatch(pattern, name string) bool {
	name = strings.TrimPrefix(filepath.ToSlash(name), "./")
	pattern = strings.TrimPrefix(filepath.ToSlash(pattern), "./")
	if !strings.Contains(pattern, "/") {
		ok, _ := path.Match(pattern, path.Base(name))
		return ok
	}
	return matchSegments(strings.Split(pattern, "/"), strings.Split(name, "/"))
}

func matchSegments(pat, name []string) bool {
	if len(pat) == 0 {
		return len(name) == 0
	}
	if pat[0] == "**" {
		for i := 0; i <= len(name); i++ {
			if matchSegments(pat[1:], name[i:]) {
				return true
			}
		}
		return false
	}
	if len(name) == 0 {
		return false
	}
	ok, _ := path.Match(pat[0], name[0])
	return ok && matchSegments(pat[1:], name[1:])
}
