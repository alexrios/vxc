package report

import (
	"fmt"
	"io"
	"slices"
	"strings"
)

const (
	kindRedundant = "redundant"
	kindPseudo    = "pseudo"
)

type item struct {
	kind   string
	file   string
	line   int
	test   string
	fn     string
	gainMS int64
	sev    Severity
	why    string
	prompt string
}

// WriteText writes r as the pretty report without colour; it is the alias of the text format.
func WriteText(w io.Writer, r *Report) error {
	return WritePretty(w, r, false)
}

func actionItems(r *Report) []item {
	var items []item
	if r.Mutation != nil {
		items = append(items, candidateItems(r)...)
		items = append(items, pseudoItems(r)...)
	}
	items = append(items, findingItems(r)...)
	slices.SortStableFunc(items, func(a, b item) int { return int(b.gainMS - a.gainMS) })
	return items
}

func candidateItems(r *Report) []item {
	items := make([]item, 0, len(r.Mutation.Candidates))
	uri := candidateURIs(r)
	for _, c := range r.Mutation.Candidates {
		why := c.Reason
		prompt := fmt.Sprintf("delete %s: %s; run %s tests", c.Test, c.Reason, c.Package)
		if len(c.Subsumed) > 0 {
			by := strings.Join(c.Subsumed, ", ")
			why = "every kill is also made by " + by
			prompt = fmt.Sprintf("delete %s (subsumed by %s) or move its unique cases there; run %s tests", c.Test, by, c.Package)
		}
		items = append(items, item{
			kind: kindRedundant, file: uri(c), test: c.Test, gainMS: c.WallMS, sev: Warning,
			why: why, prompt: prompt,
		})
	}
	return items
}

func pseudoItems(r *Report) []item {
	var items []item
	for i := range r.Mutation.Mutants {
		m := &r.Mutation.Mutants[i]
		if m.Status != Survived {
			continue
		}
		it := item{
			kind: kindPseudo, file: relURI(r.Root, m.File), line: m.Line, fn: m.Function, sev: Error,
			test:   strings.Join(m.Covering, ","),
			why:    "survives with its body removed; covered by " + coveredBy(m.Covering),
			prompt: pseudoPrompt(m),
		}
		items = append(items, it)
	}
	return items
}

func pseudoPrompt(m *Mutant) string {
	if len(m.Covering) == 0 {
		return fmt.Sprintf("add a test that fails when %s returns zero values", m.Function)
	}
	return fmt.Sprintf("assert in %s that fails when %s returns zero values", m.Covering[0], m.Function)
}

func findingItems(r *Report) []item {
	sorted := slices.Clone(r.Findings)
	slices.SortStableFunc(sorted, func(a, b Finding) int { return severityRank(a.Severity) - severityRank(b.Severity) })
	items := make([]item, 0, len(sorted))
	for _, f := range sorted {
		prompt := f.Hint
		if prompt == "" && f.Fix != nil {
			prompt = f.Fix.Prompt
		}
		items = append(items, item{
			kind: f.Rule, file: relURI(r.Root, f.File), line: f.Line, test: f.Test, sev: f.Severity,
			why: f.Message, prompt: prompt,
		})
	}
	return items
}

func coveredBy(tests []string) string {
	if len(tests) == 0 {
		return "no test"
	}
	return strings.Join(tests, ", ")
}

func place(file string, line int) string {
	if line > 0 {
		return fmt.Sprintf("%s:%d", file, line)
	}
	return file
}

func duration(ms int64) string {
	switch {
	case ms < 1000:
		return fmt.Sprintf("%d ms", ms)
	case ms < 60000:
		return fmt.Sprintf("%.1f s", float64(ms)/1000)
	}
	return fmt.Sprintf("%dm%02ds", ms/60000, ms%60000/1000)
}

func usd(v float64) string {
	if v != 0 && v < 0.01 && v > -0.01 {
		return fmt.Sprintf("$%.4f", v)
	}
	return fmt.Sprintf("$%.2f", v)
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

func truncate(s string, width int) string {
	r := []rune(s)
	if len(r) <= width {
		return s
	}
	return string(r[:width-3]) + "..."
}

func align(rows [][]string) []string {
	widths := []int{}
	for _, row := range rows {
		for i, c := range row {
			if i >= len(widths) {
				widths = append(widths, 0)
			}
			widths[i] = max(widths[i], len([]rune(c)))
		}
	}
	lines := make([]string, len(rows))
	for i, row := range rows {
		var b strings.Builder
		for j, c := range row {
			b.WriteString(c)
			if j < len(row)-1 {
				b.WriteString(strings.Repeat(" ", widths[j]-len([]rune(c))+2))
			}
		}
		lines[i] = strings.TrimRight(b.String(), " ")
	}
	return lines
}
