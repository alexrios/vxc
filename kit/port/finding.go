package port

import (
	"cmp"
	"fmt"
	"go/token"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Severity is how a finding counts: an Error fails the run, a Warn is reported only.
type Severity uint8

const (
	// Error is the default severity; a run with an Error finding exits 1.
	Error Severity = iota
	// Warn is reported but does not fail the run.
	Warn
)

// String returns "error" or "warning".
func (s Severity) String() string {
	if s == Warn {
		return "warning"
	}
	return "error"
}

// String renders a finding as file:line:col: message, the format golangci-lint and vlint print.
func (f Finding) String() string {
	return fmt.Sprintf("%s: %s", f.Pos, f.Message)
}

// SortFindings orders findings by file, line, column, rule and message (related findings at one position keep their input order), so the output never depends on scheduling.
func SortFindings(fs []Finding) { sort.Stable(byPosition(fs)) }

// SortFindingsStable is SortFindings keeping the input order of findings that compare equal.
func SortFindingsStable(fs []Finding) { sort.Stable(byPosition(fs)) }

// CompareFindings orders two findings as SortFindings does: by file, line, column, main before related, rule, emission sequence and message; two related findings at one position keep their input order.
func CompareFindings(a, b *Finding) int {
	if c := strings.Compare(a.Pos.Filename, b.Pos.Filename); c != 0 {
		return c
	}
	if c := cmp.Compare(a.Pos.Line, b.Pos.Line); c != 0 {
		return c
	}
	if c := cmp.Compare(a.Pos.Column, b.Pos.Column); c != 0 {
		return c
	}
	if ar, br := a.IsRelated(), b.IsRelated(); ar != br {
		if ar {
			return 1
		}
		return -1
	} else if ar {
		return 0
	}
	if c := strings.Compare(a.Rule, b.Rule); c != 0 {
		return c
	}
	if a.Seq > 0 && b.Seq > 0 && a.Seq != b.Seq {
		return cmp.Compare(a.Seq, b.Seq)
	}
	return strings.Compare(a.Message, b.Message)
}

type byPosition []Finding

func (s byPosition) Len() int           { return len(s) }
func (s byPosition) Less(i, j int) bool { return CompareFindings(&s[i], &s[j]) < 0 }
func (s byPosition) Swap(i, j int)      { s[i], s[j] = s[j], s[i] }

// CapSameText keeps the first n findings of each message in golangci-lint's cold-cache order (see CapPerLinter) and
// returns the survivors in the order of fs. A nil variant treats every file as a plain package file.
func CapSameText(fs []Finding, n int, variant PackageVariant) []Finding {
	idx := make([]int, len(fs))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(i, j int) bool { return capLess(&fs[idx[i]], &fs[idx[j]], variant) })
	seen := make(map[string]int, len(fs))
	drop := make([]bool, len(fs))
	for _, i := range idx {
		if seen[fs[i].Message]++; seen[fs[i].Message] > n {
			drop[i] = true
		}
	}
	out := fs[:0]
	for i, f := range fs {
		if !drop[i] {
			out = append(out, f)
		}
	}
	return out
}

// UniqByLine keeps one finding per file and line, as golangci-lint's issues.uniq-by-line does: the finding golangci-lint
// emits first wins, linters that report issues themselves before those that report diagnostics, each by name.
func UniqByLine(fs []Finding) []Finding { return UniqByLineAs(fs, nil) }

// UniqByLineAs is UniqByLine ranking each finding by the linter name that linter returns for its rule; a nil linter uses the rule.
// A diagnostic precedes its related entries, findings of one govet or staticcheck analyzer or of gocritic or unqueryvet keep their emission order, goconst orders by its string, and nolintlint (sorted last by golangci-lint's nolint filter) loses to every linter.
func UniqByLineAs(fs []Finding, linter func(rule string) string) []Finding {
	before := func(a, b *Finding) bool {
		ra, rb := a.Rule, b.Rule
		if linter != nil {
			ra, rb = linter(ra), linter(rb)
		}
		if ta, tb := ruleTier(ra), ruleTier(rb); ta != tb {
			return ta < tb
		}
		if ra != rb {
			return ra < rb
		}
		na, nb := analyzerOf(a), analyzerOf(b)
		if na != nb && na != "" && nb != "" {
			return na < nb
		}
		if ar, br := a.IsRelated(), b.IsRelated(); ar != br {
			return br
		}
		if ra == "goconst" {
			return goconstString(a) < goconstString(b)
		}
		return (na != "" && na == nb || emissionOrdered[ra]) && a.Seq > 0 && b.Seq > 0 && a.Seq < b.Seq
	}
	if lines, ok := sortedLines(fs); ok {
		if lines == len(fs) {
			return fs
		}
		out := fs[:0]
		for i := 0; i < len(fs); {
			best, j := i, i+1
			for ; j < len(fs) && sameLine(&fs[i], &fs[j]); j++ {
				if before(&fs[j], &fs[best]) {
					best = j
				}
			}
			out = append(out, fs[best])
			i = j
		}
		return out
	}
	type key struct {
		file string
		line int
	}
	best := map[key]int{}
	for i, f := range fs {
		k := key{f.Pos.Filename, f.Pos.Line}
		if j, ok := best[k]; !ok || before(&f, &fs[j]) {
			best[k] = i
		}
	}
	out := fs[:0:0]
	for i, f := range fs {
		if best[key{f.Pos.Filename, f.Pos.Line}] == i {
			out = append(out, f)
		}
	}
	return out
}

var emissionOrdered = map[string]bool{"gocritic": true, "unqueryvet": true}

var issueReporters = map[string]bool{"dupl": true, "errcheck": true, "goconst": true, "gocognit": true, "gocyclo": true, "gomoddirectives": true, "gomodguard": true, "gomodguard_v2": true, "gosec": true, "promlinter": true, "revive": true, "unconvert": true, "unused": true}

func goconstString(f *Finding) string {
	rest, ok := strings.CutPrefix(f.Message, "string ")
	i := strings.LastIndex(rest, " has ")
	if !ok || i < 0 {
		return ""
	}
	str := rest[:i]
	if u, err := strconv.Unquote(str); err == nil {
		return u
	}
	return str
}

func ruleTier(rule string) int {
	switch {
	case rule == "nolintlint":
		return 3
	case issueReporters[rule]:
		return 0
	}
	return 2
}

func sameLine(a, b *Finding) bool {
	return a.Pos.Line == b.Pos.Line && a.Pos.Filename == b.Pos.Filename
}

func sortedLines(fs []Finding) (lines int, ok bool) {
	if len(fs) == 0 {
		return 0, false
	}
	lines = 1
	for i := 1; i < len(fs); i++ {
		a, b := &fs[i-1], &fs[i]
		if sameLine(a, b) {
			continue
		}
		if a.Pos.Filename != b.Pos.Filename && a.Pos.Filename > b.Pos.Filename || a.Pos.Filename == b.Pos.Filename && a.Pos.Line > b.Pos.Line {
			return 0, false
		}
		lines++
	}
	return lines, true
}

// RelatedInfo separates an analyzer name from the message of one of a diagnostic's related entries, which are reported
// as findings of their own.
const RelatedInfo = "(related information): "

// IsRelated reports whether the finding is one of a diagnostic's related entries: its message starts with an analyzer
// name followed by RelatedInfo.
func (f Finding) IsRelated() bool {
	i := strings.Index(f.Message, RelatedInfo)
	return i > 0 && !strings.ContainsAny(f.Message[:i], " :")
}

// PackageVariant tells which compilation unit golangci-lint lints a file in: 0 for a plain package, 1 for a package
// that has in-package test files (its test variant), 2 for an external test package.
type PackageVariant func(file string) int

func (v PackageVariant) of(file string) int {
	if v == nil {
		return 0
	}
	return v(file)
}

func capLess(a, b *Finding, variant PackageVariant) bool {
	if c := strings.Compare(analyzerOf(a), analyzerOf(b)); c != 0 {
		return c < 0
	}
	ap, bp := a.capPos(), b.capPos()
	av, bv := variant.of(ap.Filename), variant.of(bp.Filename)
	if (av == 0) != (bv == 0) {
		return av == 0
	}
	if c := compareDirs(filepath.Dir(ap.Filename), filepath.Dir(bp.Filename)); c != 0 {
		return c < 0
	}
	if av != bv {
		return av < bv
	}
	if at, bt := strings.HasSuffix(ap.Filename, "_test.go"), strings.HasSuffix(bp.Filename, "_test.go"); at != bt {
		return bt
	}
	if c := strings.Compare(ap.Filename, bp.Filename); c != 0 {
		return c < 0
	}
	if c := cmp.Compare(a.capSeq(), b.capSeq()); c != 0 {
		return c < 0
	}
	if c := cmp.Compare(ap.Line, bp.Line); c != 0 {
		return c < 0
	}
	if c := cmp.Compare(ap.Column, bp.Column); c != 0 {
		return c < 0
	}
	if a.Nth != b.Nth {
		return a.Nth < b.Nth
	}
	if a.Nth != 0 {
		return false
	}
	return CompareFindings(a, b) < 0
}

func (f *Finding) capSeq() int {
	if f.Rule == "gocritic" {
		return f.Seq
	}
	return 0
}

func compareDirs(a, b string) int {
	as, bs := strings.Split(a, "/"), strings.Split(b, "/")
	if a == "." {
		as = nil
	}
	if b == "." {
		bs = nil
	}
	return slices.Compare(as, bs)
}

// CapPerLinter keeps the first n findings of each linter in golangci-lint's cold-cache order: analyzer by analyzer, then
// plain packages before test variants, package directory by path element, package files before test files, then file, gocritic emission sequence, line and column. A related entry counts against the cap and follows its main, in emission order, wherever it is located. It cuts before the output sort and returns the survivors in output order. A nil variant treats every file as a plain package file.
func CapPerLinter(fs []Finding, n int, variant PackageVariant) []Finding {
	sort.SliceStable(fs, func(i, j int) bool { return capLess(&fs[i], &fs[j], variant) })
	seen := make(map[string]int)
	out := fs[:0]
	for _, f := range fs {
		if seen[f.Rule]++; seen[f.Rule] <= n {
			out = append(out, f)
		}
	}
	SortFindings(out)
	return out
}

func (f *Finding) capPos() token.Position {
	if f.Nth > 0 && f.Main.Filename != "" {
		return f.Main
	}
	return f.Pos
}

var staticcheckGroups = []string{"SA", "ST", "S", "QF"}

func analyzerOf(f *Finding) string {
	if f.Rule != "govet" && f.Rule != "staticcheck" {
		return ""
	}
	name, _, ok := strings.Cut(f.Message, ":")
	name = strings.TrimSuffix(name, strings.TrimSuffix(RelatedInfo, ": "))
	if !ok || strings.ContainsAny(name, " \t(") {
		return ""
	}
	if f.Rule == "govet" {
		return name
	}
	for i, g := range staticcheckGroups {
		if rest, ok := strings.CutPrefix(name, g); ok && rest != "" && rest[0] >= '0' && rest[0] <= '9' {
			return string(rune('0'+i)) + name
		}
	}
	return ""
}

// FirstPerFile keeps, for each rule named in rules, only its first finding in each file, as golangci-lint's
// max-per-file-from-linter does for its formatters; the findings must be in position order.
func FirstPerFile(fs []Finding, rules []string) []Finding {
	if len(rules) == 0 {
		return fs
	}
	type key struct{ file, rule string }
	seen := map[key]bool{}
	return slices.DeleteFunc(fs, func(f Finding) bool {
		if !slices.Contains(rules, f.Rule) {
			return false
		}
		k := key{f.Pos.Filename, f.Rule}
		dup := seen[k]
		seen[k] = true
		return dup
	})
}
