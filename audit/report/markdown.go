package report

import (
	"fmt"
	"io"
	"strings"
)

// Gate is the policy verdict shown next to the evidence; a nil Gate shows none.
type Gate struct {
	Fail        bool
	Reasons     []string
	Waived      int
	Fixed       int
	NewSurvived int
	NewFindings int
}

// WriteMarkdown writes the GitHub-flavored report for a pull request, a manager or an audit.
// It reads r.Summary, so call Summarize and ApplyCost first.
func WriteMarkdown(w io.Writer, r *Report) error {
	return WriteMarkdownGate(w, r, nil)
}

// WriteMarkdownGate is WriteMarkdown with the policy verdict g in the summary and the methodology.
func WriteMarkdownGate(w io.Writer, r *Report, g *Gate) error {
	return WriteMarkdownWith(w, r, g, RenderOptions{})
}

// WriteMarkdownWith is WriteMarkdownGate at the detail level of opts: summary is the executive summary only, full adds killed mutants.
func WriteMarkdownWith(w io.Writer, r *Report, g *Gate, opts RenderOptions) error {
	var b strings.Builder
	b.WriteString("# vxaudit report\n\n")
	mdIncomplete(&b, r)
	mdTestRun(&b, r)
	if opts.summaryOnly() {
		mdBrief(&b, r, g)
	} else {
		mdSummary(&b, r, g)
		items := actionItems(r)
		mdFixFirst(&b, items)
		mdRemovable(&b, items)
		mdPseudo(&b, items)
		if opts.listsKilled() {
			mdKilled(&b, r)
		}
		mdPrune(&b, r)
		mdSmells(&b, items)
		mdMethodology(&b, r, g)
		mdCost(&b, r)
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func mdBrief(b *strings.Builder, r *Report, g *Gate) {
	s := r.Summary
	var rows [][]string
	if r.Mutation != nil {
		rows = append(rows, []string{"Mutation score", scoreCell(s)})
	}
	if s.NoVerdict > 0 {
		rows = append(rows, []string{"Mutants without verdict", fmt.Sprint(s.NoVerdict)})
	}
	if s.Nondeterministic > 0 {
		rows = append(rows, []string{"Nondeterministic mutants", nondeterministicNote(s.Nondeterministic)})
	}
	if s.PseudoTested > 0 {
		rows = append(rows, []string{"Pseudo-tested functions", fmt.Sprint(s.PseudoTested)})
	}
	if s.Findings > 0 {
		rows = append(rows, []string{"Smells", fmt.Sprint(s.Findings)})
	}
	if g != nil {
		rows = append(rows, []string{"Policy verdict", gateText(g)})
	}
	if len(rows) == 0 {
		rows = [][]string{{"Status", "clean"}}
	}
	b.WriteString("## Executive summary\n\n")
	mdTable(b, []string{"Metric", "Value"}, rows)
}

func mdKilled(b *strings.Builder, r *Report) {
	var rows [][]string
	for _, m := range killedMutants(r) {
		rows = append(rows, []string{m.Function, mdCell(place(relURI(r.Root, m.File), m.Line)), mdCell(coveredBy(m.KilledBy))})
	}
	if len(rows) == 0 {
		return
	}
	b.WriteString("## Killed mutants\n\n")
	mdTable(b, []string{"Function", "Location", "Killed by"}, rows)
}

var cellEscapes = strings.NewReplacer("|", "\\|", "\n", " ", "\r", "")

func mdCell(s string) string {
	if !strings.ContainsAny(s, "|\n\r") {
		return s
	}
	return cellEscapes.Replace(s)
}

func mdTable(b *strings.Builder, header []string, rows [][]string) {
	b.WriteString("| " + strings.Join(header, " | ") + " |\n")
	b.WriteString("|" + strings.Repeat(" --- |", len(header)) + "\n")
	for _, row := range rows {
		b.WriteString("| ")
		for i, c := range row {
			if i > 0 {
				b.WriteString(" | ")
			}
			b.WriteString(mdCell(c))
		}
		b.WriteString(" |\n")
	}
	b.WriteString("\n")
}

func mdIncomplete(b *strings.Builder, r *Report) {
	m := r.Mutation
	if m != nil && m.Budget != nil && m.Budget.Partial {
		fmt.Fprintf(b, "> **PARTIAL: %d of %d mutants ran, %d skipped by the budget or an interruption.** The score covers the run mutants only.\n\n", m.Budget.Run, m.Budget.Planned, m.Budget.Skipped)
	}
	if m == nil || (m.NoVerdict == 0 && len(m.ErroredPackages()) == 0) {
		return
	}
	fmt.Fprintf(b, "> **INCOMPLETE: %s.** The mutation score does not cover them.\n\n", plural(m.NoVerdict, "mutant without verdict", "mutants without verdict"))
	var rows [][]string
	for _, pr := range m.ErroredPackages() {
		rows = append(rows, []string{pr.Path, pr.Errors[0]})
	}
	if len(rows) > 0 {
		mdTable(b, []string{"Package with errors", "First error"}, rows)
	}
}

func mdSummary(b *strings.Builder, r *Report, g *Gate) {
	s := r.Summary
	b.WriteString("## Executive summary\n\n")
	rows := [][]string{{"Smells", fmt.Sprint(s.Findings)}}
	if r.Mutation != nil {
		rows = [][]string{
			{"Mutation score", scoreCell(s)},
			{"Coverage inflation", fmt.Sprintf("%.0f%% (%d of %d covered functions proven by no test)", s.CoverageInflation*100, s.CoveredFunctions-s.ProvenFunctions, s.CoveredFunctions)},
			{"Filler tests", fmt.Sprint(s.FillerTests)},
			{"Pseudo-tested functions", fmt.Sprint(s.PseudoTested)},
			{"Removable tests", fmt.Sprintf("%d (%s per run)", s.Candidates, duration(s.CandidateWallMS))},
			{"CI time saved per run", duration(s.SavedPerRunMS)},
			{"CI cost per run", usd(s.CostPerRunUSD)},
			{"CI cost saved per month", usd(s.SavedPerMonthUSD)},
			{"Smells", fmt.Sprint(s.Findings)},
		}
	}
	if s.NoVerdict > 0 || s.ErroredPackages > 0 {
		rows = append([][]string{{"Mutants without verdict", fmt.Sprintf("%d (%d packages with errors)", s.NoVerdict, s.ErroredPackages)}}, rows...)
	}
	rows = append(rows, evidenceRows(r, g)...)
	mdTable(b, []string{"Metric", "Value"}, rows)
}

func mdFixFirst(b *strings.Builder, items []item) {
	if len(items) == 0 {
		return
	}
	var rows [][]string
	for i, it := range items[:min(len(items), fixFirstLimit)] {
		rows = append(rows, []string{fmt.Sprint(i + 1), itemSubject(it), gainText(it), it.prompt})
	}
	b.WriteString("## Fix first\n\n")
	mdTable(b, []string{"#", "Item", "Gain", "Action"}, rows)
}

func mdRemovable(b *strings.Builder, items []item) {
	var rows [][]string
	for _, it := range items {
		if it.kind == kindRedundant {
			rows = append(rows, []string{"`" + it.test + "`", it.file, duration(it.gainMS), it.why})
		}
	}
	if len(rows) == 0 {
		return
	}
	b.WriteString("## Tests that prove nothing new\n\n")
	mdTable(b, []string{"Test", "Package", "Wall", "Reason"}, rows)
}

func mdPseudo(b *strings.Builder, items []item) {
	var rows [][]string
	for _, it := range items {
		if it.kind == kindPseudo {
			rows = append(rows, []string{"`" + it.fn + "`", "`" + place(it.file, it.line) + "`", coveredBy(splitTests(it.test))})
		}
	}
	if len(rows) == 0 {
		return
	}
	b.WriteString("## Untested behaviour (pseudo-tested)\n\nFunctions whose body can be replaced by a zero-value return while every test still passes.\n\n")
	mdTable(b, []string{"Function", "Location", "Covered by"}, rows)
}

func mdPrune(b *strings.Builder, r *Report) {
	if r.Mutation == nil || r.Mutation.Prune == nil {
		return
	}
	pr := r.Mutation.Prune
	state := "proven"
	if !pr.Proven {
		state = "not proven"
	}
	b.WriteString("## Proven prune\n\n")
	mdTable(b, []string{"Metric", "Value"}, [][]string{
		{"Tests removed", fmt.Sprintf("%d of %d", len(pr.Removed), len(pr.Removed)+len(pr.Kept))},
		{"Mutants re-verified", fmt.Sprintf("%d of %d still killed (%s)", pr.StillKilled, pr.VerifiedMutants, state)},
		{"Wall time", duration(pr.WallBeforeMS) + " to " + duration(pr.WallAfterMS)},
		{"Saved per run", duration(r.Summary.SavedPerRunMS)},
		{"Saved per month", usd(r.Summary.SavedPerMonthUSD)},
	})
	if len(pr.Pinned) > 0 {
		fmt.Fprintf(b, "pinned %d regression tests (from fix commits)\n\n", len(pr.Pinned))
	}
	var rows [][]string
	for _, t := range pr.Removed {
		rows = append(rows, []string{"`" + t.Name + "`", t.Package, duration(t.WallMS)})
	}
	if len(rows) > 0 {
		mdTable(b, []string{"Removed test", "Package", "Wall"}, rows)
	}
}

func mdSmells(b *strings.Builder, items []item) {
	var rows [][]string
	for _, it := range items {
		if it.kind != kindRedundant && it.kind != kindPseudo {
			rows = append(rows, []string{it.kind, string(it.sev), "`" + place(it.file, it.line) + "`", it.why})
		}
	}
	if len(rows) == 0 {
		return
	}
	b.WriteString("## Smells\n\n")
	mdTable(b, []string{"Rule", "Severity", "Location", "Message"}, rows)
}

func mdMethodology(b *strings.Builder, r *Report, g *Gate) {
	m := r.Mutation
	if m == nil {
		return
	}
	b.WriteString("## Methodology\n\n")
	lines := []string{
		"- Operator: " + m.Operator,
		"- Selection: " + m.Selection,
		fmt.Sprintf("- Matrix: %t", m.Matrix),
		fmt.Sprintf("- Cache hits: %d", m.CacheHits),
	}
	if m.Since != "" {
		lines = append(lines, "- Changed since: "+m.Since)
	}
	if m.Prune != nil {
		lines = append(lines, "- Prune proof: a test is removed only when the remaining suite still kills every mutant the full suite kills, re-run on the pruned tree.")
	}
	for _, mm := range oracleMismatches(r) {
		lines = append(lines, "- Oracle mismatch: "+mm)
	}
	if g != nil {
		for _, reason := range g.Reasons {
			lines = append(lines, "- Gate: "+reason)
		}
	}
	b.WriteString(strings.Join(lines, "\n") + "\n\n")
}

func mdCost(b *strings.Builder, r *Report) {
	if len(r.Passes) == 0 {
		return
	}
	var rows [][]string
	for _, p := range r.Passes {
		rows = append(rows, []string{p.Name, duration(p.WallMS), duration(p.CPUMS + p.ChildCPUMS),
			fmt.Sprintf("%d MiB", max(p.MaxRSSKiB, p.ChildRSSKiB)/1024), fmt.Sprint(p.Items)})
	}
	b.WriteString("## Cost of this run\n\n")
	mdTable(b, []string{"Pass", "Wall", "CPU", "Peak RSS", "Items"}, rows)
}

func flakyExcluded(m *Mutation) int {
	var n int
	for _, p := range m.Packages {
		n += p.Flaky
	}
	return n
}

func oracleMismatches(r *Report) []string {
	if r.Mutation == nil || r.Mutation.Oracle == nil {
		return nil
	}
	return r.Mutation.Oracle.Mismatches
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func evidenceRows(r *Report, g *Gate) [][]string {
	var rows [][]string
	if m := r.Mutation; m != nil {
		if o := m.Oracle; o != nil {
			rows = append(rows, []string{"Oracle agreement", fmt.Sprintf("%d of %d verdicts agree", o.Agree, o.Checked)})
		}
		rows = append(rows, []string{"Flaky excluded", fmt.Sprint(flakyExcluded(m))}, []string{"Cache hits", fmt.Sprint(m.CacheHits)})
		if pr := m.Prune; pr != nil {
			rows = append(rows, []string{"Prune proof", fmt.Sprintf("%d mutants verified, %d still killed, proven %s", pr.VerifiedMutants, pr.StillKilled, yesNo(pr.Proven))})
		}
	}
	if g != nil {
		rows = append(rows, []string{"Policy verdict", gateText(g)})
	}
	return rows
}

func gateText(g *Gate) string {
	state := "pass"
	if g.Fail {
		state = "fail"
	}
	return fmt.Sprintf("%s (waived %d, fixed since baseline %d, new survived %d, new findings %d)", state, g.Waived, g.Fixed, g.NewSurvived, g.NewFindings)
}

func scoreCell(s Summary) string {
	if s.TimedOut > 0 {
		return fmt.Sprintf("%.1f%% (%d killed, %d timed out, %d survived)", s.MutationScore*100, s.Killed, s.TimedOut, s.Survived)
	}
	return fmt.Sprintf("%.1f%% (%d killed, %d survived)", s.MutationScore*100, s.Killed, s.Survived)
}
