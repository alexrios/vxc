package report

import (
	"bufio"
	"fmt"
	"html"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const htmlStyle = `body{font:14px/1.4 sans-serif;margin:24px;color:#111}table{border-collapse:collapse;margin:8px 0}th,td{border:1px solid #bbb;padding:3px 6px;text-align:left;vertical-align:top}pre{margin:0;font:12px monospace;white-space:pre}`

const contextRadius = 2

type htmlPackage struct {
	name                  string
	mutants, killed, surv int
	findings              int
}

// WriteHTML writes one self-contained HTML page: summary, per-package table, findings and survivors with source context; full detail adds the killed mutants.
func WriteHTML(w io.Writer, r *Report, opts RenderOptions) error {
	view := opts.Apply(r)
	b := bufio.NewWriter(w)
	fmt.Fprintf(b, "<!DOCTYPE html>\n<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n<title>vxaudit report</title>\n<style>%s</style>\n</head>\n<body>\n", htmlStyle)
	fmt.Fprintf(b, "<h1>vxaudit report</h1>\n<p>root: %s</p>\n", html.EscapeString(view.Root))
	writeHTMLSummary(b, view)
	if opts.Detail != DetailSummary {
		writeHTMLPackages(b, view)
		writeHTMLFindings(b, view)
		writeHTMLSurvivors(b, view)
		if opts.Detail == DetailFull {
			writeHTMLKilled(b, view)
		}
	}
	b.WriteString("</body>\n</html>\n")
	return b.Flush()
}

func writeHTMLSummary(b *bufio.Writer, r *Report) {
	s := r.Summary
	score := "n/a"
	if r.Mutation != nil {
		score = fmt.Sprintf("%.1f%%", s.MutationScore*100)
	}
	rows := [][2]string{
		{"Mutation score", score},
		{"Mutants", fmt.Sprint(s.Mutants)},
		{"Killed", fmt.Sprint(s.Killed)},
		{"Survived", fmt.Sprint(s.Survived)},
	}
	for _, c := range []struct {
		label string
		n     int
	}{{"No verdict", s.NoVerdict}, {"Findings", s.Findings}, {"Pseudo-tested functions", s.PseudoTested}, {"Deletion candidates", s.Candidates}} {
		if c.n > 0 {
			rows = append(rows, [2]string{c.label, fmt.Sprint(c.n)})
		}
	}
	b.WriteString("<h2>Summary</h2>\n<table>\n")
	for _, row := range rows {
		fmt.Fprintf(b, "<tr><th>%s</th><td>%s</td></tr>\n", row[0], html.EscapeString(row[1]))
	}
	b.WriteString("</table>\n")
}

func packagesOf(r *Report) []htmlPackage {
	byName := map[string]*htmlPackage{}
	get := func(name string) *htmlPackage {
		p, ok := byName[name]
		if !ok {
			p = &htmlPackage{name: name}
			byName[name] = p
		}
		return p
	}
	if r.Mutation != nil {
		for i := range r.Mutation.Mutants {
			m := &r.Mutation.Mutants[i]
			p := get(packageOf(r.Root, m.Package, m.File))
			p.mutants++
			switch m.Status {
			case Killed:
				p.killed++
			case Survived:
				p.surv++
			}
		}
	}
	for _, f := range r.Findings {
		get(packageOf(r.Root, "", f.File)).findings++
	}
	out := make([]htmlPackage, 0, len(byName))
	for _, p := range byName {
		out = append(out, *p)
	}
	slices.SortFunc(out, func(a, b htmlPackage) int { return strings.Compare(a.name, b.name) })
	return out
}

func writeHTMLPackages(b *bufio.Writer, r *Report) {
	pkgs := packagesOf(r)
	if len(pkgs) == 0 {
		return
	}
	b.WriteString("<h2>Packages</h2>\n<table>\n<tr><th>Package</th><th>Mutants</th><th>Killed</th><th>Survived</th><th>Findings</th></tr>\n")
	for _, p := range pkgs {
		fmt.Fprintf(b, "<tr><td>%s</td><td>%d</td><td>%d</td><td>%d</td><td>%d</td></tr>\n",
			html.EscapeString(p.name), p.mutants, p.killed, p.surv, p.findings)
	}
	b.WriteString("</table>\n")
}

func writeHTMLFindings(b *bufio.Writer, r *Report) {
	if len(r.Findings) == 0 {
		return
	}
	b.WriteString("<h2>Findings</h2>\n<table>\n<tr><th>Rule</th><th>Severity</th><th>Location</th><th>Message</th><th>Hint</th></tr>\n")
	for _, f := range r.Findings {
		fmt.Fprintf(b, "<tr><td>%s</td><td>%s</td><td>%s:%d</td><td>%s</td><td>%s</td></tr>\n",
			html.EscapeString(f.Rule), html.EscapeString(string(f.Severity)), html.EscapeString(relPath(r.Root, f.File)), f.Line,
			html.EscapeString(f.Message), html.EscapeString(f.Hint))
	}
	b.WriteString("</table>\n")
}

func writeHTMLSurvivors(b *bufio.Writer, r *Report) {
	if r.Mutation == nil {
		return
	}
	cache := sourceCache{}
	header := false
	for i := range r.Mutation.Mutants {
		m := &r.Mutation.Mutants[i]
		if m.Status != Survived {
			continue
		}
		if !header {
			b.WriteString("<h2>Survived mutants</h2>\n<table>\n<tr><th>#</th><th>Function</th><th>Location</th><th>Operator</th><th>Covered by</th><th>Source</th></tr>\n")
			header = true
		}
		fmt.Fprintf(b, "<tr><td>%d</td><td>%s</td><td>%s:%d</td><td>%s</td><td>%s</td><td><pre>%s</pre></td></tr>\n",
			m.ID, html.EscapeString(m.Function), html.EscapeString(relPath(r.Root, m.File)), m.Line,
			html.EscapeString(m.Operator), html.EscapeString(strings.Join(m.Covering, ", ")),
			html.EscapeString(cache.context(r.Root, m.File, m.Line)))
	}
	if header {
		b.WriteString("</table>\n")
	}
}

func writeHTMLKilled(b *bufio.Writer, r *Report) {
	if r.Mutation == nil {
		return
	}
	header := false
	for i := range r.Mutation.Mutants {
		m := &r.Mutation.Mutants[i]
		if m.Status != Killed {
			continue
		}
		if !header {
			b.WriteString("<h2>Killed mutants</h2>\n<table>\n<tr><th>#</th><th>Function</th><th>Location</th><th>Operator</th><th>Killed by</th></tr>\n")
			header = true
		}
		fmt.Fprintf(b, "<tr><td>%d</td><td>%s</td><td>%s:%d</td><td>%s</td><td>%s</td></tr>\n",
			m.ID, html.EscapeString(m.Function), html.EscapeString(relPath(r.Root, m.File)), m.Line,
			html.EscapeString(m.Operator), html.EscapeString(strings.Join(m.KilledBy, ", ")))
	}
	if header {
		b.WriteString("</table>\n")
	}
}

type sourceCache map[string][]string

func (c sourceCache) context(root, file string, line int) string {
	if !filepath.IsAbs(file) && root != "" {
		file = filepath.Join(root, file)
	}
	lines, ok := c[file]
	if !ok {
		data, err := os.ReadFile(file)
		if err == nil {
			lines = strings.Split(string(data), "\n")
		}
		c[file] = lines
	}
	lo, hi := max(line-contextRadius, 1), min(line+contextRadius, len(lines))
	var sb strings.Builder
	for n := lo; n <= hi; n++ {
		mark := "  "
		if n == line {
			mark = "> "
		}
		text := lines[n-1]
		if len(text) > 200 {
			text = text[:200]
		}
		fmt.Fprintf(&sb, "%s%5d  %s\n", mark, n, text)
	}
	return sb.String()
}
