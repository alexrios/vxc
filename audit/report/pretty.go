package report

import (
	"fmt"
	"io"
	"strings"
)

const (
	prettyWidth   = 100
	fixFirstLimit = 5
	listLimit     = 10
)

type painter struct{ on bool }

func (p painter) wrap(code, s string) string {
	if !p.on {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

func (p painter) bold(s string) string   { return p.wrap("1", s) }
func (p painter) red(s string) string    { return p.wrap("31", s) }
func (p painter) yellow(s string) string { return p.wrap("33", s) }
func (p painter) green(s string) string  { return p.wrap("32", s) }
func (p painter) dim(s string) string    { return p.wrap("2", s) }

// WritePretty writes the terminal report for a developer; colour adds ANSI bold and colours, never emoji.
// It reads r.Summary, so call Summarize and ApplyCost first.
func WritePretty(w io.Writer, r *Report, colour bool) error {
	return WritePrettyGate(w, r, colour, nil)
}

// WritePrettyGate is WritePretty with an evidence section that carries the policy verdict g.
func WritePrettyGate(w io.Writer, r *Report, colour bool, g *Gate) error {
	return WritePrettyWith(w, r, colour, g, RenderOptions{})
}

// WritePrettyWith is WritePrettyGate at the detail level of opts: summary keeps the header and incomplete warnings, full adds killed mutants.
func WritePrettyWith(w io.Writer, r *Report, colour bool, g *Gate, opts RenderOptions) error {
	p := painter{on: colour}
	var b strings.Builder
	b.WriteString(prettyHeader(p, r) + "\n")
	items := actionItems(r)
	sections := []func(painter, *Report, []item) []string{incomplete, func(_ painter, r *Report, _ []item) []string { return prettyTestRun(r) }}
	if !opts.summaryOnly() {
		sections = append(sections, fixFirst, proveNothing, pseudoTested)
		if opts.listsKilled() {
			sections = append(sections, killedSection)
		}
		sections = append(sections, provenPrune, smells, evidence(g), runCost)
	}
	for _, s := range sections {
		if lines := s(p, r, items); len(lines) > 0 {
			b.WriteString("\n" + strings.Join(lines, "\n") + "\n")
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func killedSection(p painter, r *Report, _ []item) []string {
	var lines []string
	for _, m := range killedMutants(r) {
		lines = append(lines, "  "+m.Function+"  "+place(relURI(r.Root, m.File), m.Line)+"  killed by "+coveredBy(m.KilledBy))
	}
	if len(lines) == 0 {
		return nil
	}
	return append([]string{heading(p, "Killed mutants")}, clip(lines)...)
}

func incomplete(p painter, r *Report, _ []item) []string {
	if r.Mutation == nil {
		return nil
	}
	lines := []string{}
	if n := r.Mutation.NoVerdict; n > 0 {
		lines = append(lines, p.red(plural(n, "mutant without verdict", "mutants without verdict")))
	}
	if b := r.Mutation.Budget; b != nil && b.Partial {
		lines = append(lines, p.red(fmt.Sprintf("partial: %d of %d mutants ran, %d skipped by the budget or an interruption", b.Run, b.Planned, b.Skipped)))
	}
	for _, pr := range r.Mutation.ErroredPackages() {
		lines = append(lines, "  "+pr.Path+": "+pr.Errors[0])
	}
	if len(lines) == 0 {
		return nil
	}
	return append([]string{heading(p, "INCOMPLETE: the mutation score does not cover these")}, clip(lines)...)
}

func verdictLabel(r *Report) (string, func(painter) func(string) string) {
	if r.Mutation != nil && (r.Mutation.NoVerdict > 0 || len(r.Mutation.ErroredPackages()) > 0) {
		return "INCOMPLETE", func(p painter) func(string) string { return p.red }
	}
	hard := r.Summary.PseudoTested > 0
	for _, f := range r.Findings {
		hard = hard || f.Severity == Error
	}
	switch {
	case hard:
		return "ACTION NEEDED", func(p painter) func(string) string { return p.red }
	case r.Summary.Findings > 0 || r.Summary.Candidates > 0:
		return "CAN IMPROVE", func(p painter) func(string) string { return p.yellow }
	}
	return "CLEAN", func(p painter) func(string) string { return p.green }
}

func prettyHeader(p painter, r *Report) string {
	label, colour := verdictLabel(r)
	s := r.Summary
	var parts []string
	if s.Findings > 0 {
		parts = append(parts, plural(s.Findings, "smell", "smells"))
	}
	if r.Mutation != nil {
		if s.NoVerdict > 0 {
			parts = append([]string{plural(s.NoVerdict, "mutant without verdict", "mutants without verdict")}, parts...)
		}
		if s.Nondeterministic > 0 {
			parts = append(parts, nondeterministicNote(s.Nondeterministic))
		}
		parts = append(parts, fmt.Sprintf("score %.0f%%", s.MutationScore*100))
		if s.PseudoTested > 0 {
			parts = append(parts, plural(s.PseudoTested, "pseudo-tested function", "pseudo-tested functions"))
		}
		if s.Candidates > 0 {
			parts = append(parts, plural(s.Candidates, "removable test", "removable tests"))
		}
		if s.CoveredFunctions > 0 {
			parts = append(parts, fmt.Sprintf("coverage inflation %.0f%%", s.CoverageInflation*100))
		}
	}
	head := p.bold("vxaudit") + "  " + colour(p)(label)
	if len(parts) == 0 {
		return head
	}
	return head + "  " + truncate(strings.Join(parts, " | "), prettyWidth-24)
}

func heading(p painter, title string) string {
	return p.bold(title)
}

func clip(lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = truncate(l, prettyWidth)
	}
	return out
}

func fixFirst(p painter, _ *Report, items []item) []string {
	if len(items) == 0 {
		return nil
	}
	rows := [][]string{}
	for i, it := range items[:min(len(items), fixFirstLimit)] {
		rows = append(rows, []string{fmt.Sprintf("%d.", i+1), itemSubject(it), gainText(it)})
	}
	return append([]string{heading(p, "Fix first")}, clip(indent(align(rows)))...)
}

func itemSubject(it item) string {
	switch it.kind {
	case kindRedundant:
		return "remove " + it.test + " (" + it.file + ")"
	case kindPseudo:
		return "assert " + it.fn + " (" + place(it.file, it.line) + ")"
	}
	return it.kind + " " + place(it.file, it.line)
}

func gainText(it item) string {
	if it.gainMS > 0 {
		return "saves " + duration(it.gainMS) + " per run"
	}
	return ""
}

func indent(lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = "  " + l
	}
	return out
}

func proveNothing(p painter, r *Report, items []item) []string {
	var rows [][]string
	for _, it := range items {
		if it.kind == kindRedundant {
			rows = append(rows, []string{it.test, it.file, it.why, gainText(it)})
		}
		if it.kind != kindRedundant && it.kind != kindPseudo && it.sev == Error {
			rows = append(rows, []string{place(it.file, it.line), it.kind, it.why})
		}
	}
	if len(rows) == 0 {
		return nil
	}
	return append([]string{heading(p, "Tests that prove nothing")}, clip(indent(align(capRows(rows))))...)
}

func capRows(rows [][]string) [][]string {
	if len(rows) <= listLimit {
		return rows
	}
	rest := []string{fmt.Sprintf("... and %d more", len(rows)-listLimit)}
	return append(rows[:listLimit:listLimit], rest)
}

func pseudoTested(p painter, _ *Report, items []item) []string {
	var rows [][]string
	for _, it := range items {
		if it.kind == kindPseudo {
			rows = append(rows, []string{it.fn, place(it.file, it.line), "covered by " + coveredBy(splitTests(it.test))})
		}
	}
	if len(rows) == 0 {
		return nil
	}
	return append([]string{heading(p, "Untested behaviour (pseudo-tested)")}, clip(indent(align(capRows(rows))))...)
}

func splitTests(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, ",")
}

func provenPrune(p painter, r *Report, _ []item) []string {
	if r.Mutation == nil || r.Mutation.Prune == nil {
		return nil
	}
	pr := r.Mutation.Prune
	state := "proven"
	if !pr.Proven {
		state = "NOT proven"
	}
	lines := []string{
		heading(p, "Proven prune"),
		fmt.Sprintf("  %s removed, %d of %d mutants still killed (%s)",
			plural(len(pr.Removed), "test", "tests"), pr.StillKilled, pr.VerifiedMutants, state),
		fmt.Sprintf("  wall %s -> %s", duration(pr.WallBeforeMS), duration(pr.WallAfterMS)),
		fmt.Sprintf("  saves %s per run, %s per month", duration(r.Summary.SavedPerRunMS), usd(r.Summary.SavedPerMonthUSD)),
	}
	if len(pr.Pinned) > 0 {
		lines = append(lines, fmt.Sprintf("  pinned %d regression tests (from fix commits)", len(pr.Pinned)))
	}
	for _, t := range pr.Removed[:min(len(pr.Removed), listLimit)] {
		lines = append(lines, "  - "+t.Name+" ("+duration(t.WallMS)+")")
	}
	return clip(lines)
}

func smells(p painter, _ *Report, items []item) []string {
	var rows [][]string
	for _, it := range items {
		if it.kind != kindRedundant && it.kind != kindPseudo && it.sev != Error {
			rows = append(rows, []string{place(it.file, it.line), it.kind, it.why})
		}
	}
	if len(rows) == 0 {
		return nil
	}
	return append([]string{heading(p, "Smells")}, clip(indent(align(capRows(rows))))...)
}

func runCost(p painter, r *Report, _ []item) []string {
	if len(r.Passes) == 0 {
		return nil
	}
	rows := [][]string{}
	for _, ps := range r.Passes {
		rows = append(rows, []string{ps.Name, duration(ps.WallMS), "cpu " + duration(ps.CPUMS+ps.ChildCPUMS), fmt.Sprintf("rss %d MiB", max(ps.MaxRSSKiB, ps.ChildRSSKiB)/1024)})
	}
	lines := clip(indent(align(rows)))
	for i := range lines {
		lines[i] = p.dim(lines[i])
	}
	return append([]string{heading(p, "Cost of this run")}, lines...)
}

func evidence(g *Gate) func(painter, *Report, []item) []string {
	return func(p painter, r *Report, _ []item) []string {
		rows := evidenceRows(r, g)
		if len(rows) == 0 {
			return nil
		}
		lines := append([]string{heading(p, "Evidence")}, clip(indent(align(rows)))...)
		for _, mm := range oracleMismatches(r) {
			lines = append(lines, truncate("  oracle mismatch: "+mm, prettyWidth))
		}
		return lines
	}
}

func nondeterministicNote(n int) string {
	return plural(n, "mutant covered only by random or time-based tests", "mutants covered only by random or time-based tests") + ": verdict not reproducible"
}
