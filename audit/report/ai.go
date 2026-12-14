package report

import (
	"fmt"
	"io"
	"strconv"
	"strings"
)

const (
	aiLegend    = "# vxaudit ai v1 k=kind f=file:line t=test fn=function g=gain_ms p=prompt"
	aiPromptMax = 160
)

// WriteAI writes the lowest-token handoff for an AI agent: a legend line, then one key=value line per item by gain.
func WriteAI(w io.Writer, r *Report) error {
	return WriteAIWith(w, r, RenderOptions{})
}

// WriteAIWith is WriteAI at the detail level of opts: summary is the legend and the score line, full adds killed mutants.
func WriteAIWith(w io.Writer, r *Report, opts RenderOptions) error {
	var b strings.Builder
	b.WriteString(aiLegend + "\n")
	if opts.summaryOnly() {
		b.WriteString(aiSummary(r) + "\n")
		_, err := io.WriteString(w, b.String())
		return err
	}
	for _, line := range aiErrors(r) {
		b.WriteString(line + "\n")
	}
	if line := aiProof(r); line != "" {
		b.WriteString(line + "\n")
	}
	for _, it := range actionItems(r) {
		b.WriteString(aiLine(it))
		b.WriteString("\n")
	}
	if opts.listsKilled() {
		for _, m := range killedMutants(r) {
			it := item{kind: "killed", file: relURI(r.Root, m.File), line: m.Line, test: strings.Join(m.KilledBy, ","), fn: m.Function}
			b.WriteString(aiLine(it) + "\n")
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func aiSummary(r *Report) string {
	s := r.Summary
	score := "n/a"
	if r.Mutation != nil {
		score = fmt.Sprintf("%.1f%%", s.MutationScore*100)
	}
	line := fmt.Sprintf("k=summary score=%s mutants=%d killed=%d survived=%d findings=%d", score, s.Mutants, s.Killed, s.Survived, s.Findings)
	if s.Nondeterministic > 0 {
		line += fmt.Sprintf(" nondeterministic=%d fix=%s", s.Nondeterministic, aiValue("covered only by random or time-based tests; make them deterministic with a fixed seed or a fake clock"))
	}
	return line
}

func aiLine(it item) string {
	fields := []string{"k=" + aiValue(it.kind), "f=" + aiValue(place(it.file, it.line))}
	if it.test != "" {
		fields = append(fields, "t="+aiValue(it.test))
	}
	if it.fn != "" {
		fields = append(fields, "fn="+aiValue(it.fn))
	}
	if it.gainMS > 0 {
		fields = append(fields, "g="+strconv.FormatInt(it.gainMS, 10))
	}
	if it.prompt != "" {
		fields = append(fields, "p="+aiValue(truncate(it.prompt, aiPromptMax)))
	}
	return strings.Join(fields, " ")
}

func aiValue(v string) string {
	if strings.ContainsAny(v, " \t\"\n") {
		return fmt.Sprintf("%q", v)
	}
	return v
}

func aiErrors(r *Report) []string {
	m := r.Mutation
	if m == nil || (m.NoVerdict == 0 && len(m.ErroredPackages()) == 0) {
		return nil
	}
	lines := []string{fmt.Sprintf("k=error no_verdict=%d packages=%d", m.NoVerdict, len(m.ErroredPackages()))}
	for _, pr := range m.ErroredPackages() {
		lines = append(lines, "k=error pkg="+aiValue(pr.Path)+" e="+aiValue(truncate(pr.Errors[0], aiPromptMax)))
	}
	return lines
}

func aiProof(r *Report) string {
	m := r.Mutation
	if m == nil || (m.Oracle == nil && m.Prune == nil && flakyExcluded(m) == 0) {
		return ""
	}
	fields := []string{"k=proof"}
	if o := m.Oracle; o != nil {
		fields = append(fields, fmt.Sprintf("oracle=%d/%d", o.Agree, o.Checked))
	}
	fields = append(fields, fmt.Sprintf("flaky=%d", flakyExcluded(m)))
	if pr := m.Prune; pr != nil {
		state := "unproven"
		if pr.Proven {
			state = "proven"
		}
		fields = append(fields, "prune="+state)
		if len(pr.Pinned) > 0 {
			fields = append(fields, "pinned="+strconv.Itoa(len(pr.Pinned)))
		}
	}
	fields = append(fields, "saved_ms="+strconv.FormatInt(r.Summary.SavedPerRunMS, 10))
	if r.Summary.CoveredFunctions > 0 {
		fields = append(fields, "inflation="+strconv.FormatFloat(r.Summary.CoverageInflation, 'f', 2, 64), "filler="+strconv.Itoa(r.Summary.FillerTests))
	}
	return strings.Join(fields, " ")
}
