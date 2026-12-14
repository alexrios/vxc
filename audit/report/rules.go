package report

import "strings"

const (
	formerRulePrefix = "VXP"
	ruleDigits       = 3
)

// CanonicalRule maps a rule id issued under the former tool name (VXPnnn) to its current id (VXAnnn); any other id is returned unchanged.
func CanonicalRule(id string) string {
	if len(id) != len(formerRulePrefix)+ruleDigits || !strings.EqualFold(id[:len(formerRulePrefix)], formerRulePrefix) {
		return id
	}
	return "VXA" + id[len(formerRulePrefix):]
}

// CanonicalizeRules rewrites the former rule ids in r to their current ids.
func (r *Report) CanonicalizeRules() {
	for i := range r.Findings {
		r.Findings[i].Rule = CanonicalRule(r.Findings[i].Rule)
	}
	for i := range r.Perf {
		r.Perf[i].Rule = CanonicalRule(r.Perf[i].Rule)
	}
}
