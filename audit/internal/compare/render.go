package compare

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"
)

type row struct {
	label  string
	before string
	after  string
	delta  string
}

// Write renders r as json, md, ai or, for any other format, the aligned pretty text.
func Write(w io.Writer, format string, r Result) error {
	switch format {
	case "json":
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(r)
	case "md":
		return writeMarkdown(w, r)
	case "ai":
		return writeAI(w, r)
	}
	return writePretty(w, r)
}

func verdict(r Result) string {
	if r.Worse() {
		return "WORSE"
	}
	return "NOT WORSE"
}

func writePretty(w io.Writer, r Result) error {
	var b strings.Builder
	tw := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	fmt.Fprintf(tw, "vxaudit compare\t%s\n", verdict(r))
	for _, rw := range r.rows() {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", rw.label, rw.before, rw.after, rw.delta)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	for _, d := range r.Rules {
		fmt.Fprintf(&b, "  %s  fixed %d  new %d  unchanged %d\n", d.Rule, d.Fixed, d.New, d.Unchanged)
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func writeMarkdown(w io.Writer, r Result) error {
	var b strings.Builder
	fmt.Fprintf(&b, "**vxaudit compare: %s**\n\n| metric | before | after | delta |\n|---|---|---|---|\n", verdict(r))
	for _, rw := range r.rows() {
		fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", rw.label, rw.before, rw.after, rw.delta)
	}
	if len(r.Rules) > 0 {
		b.WriteString("\n| rule | fixed | new | unchanged |\n|---|---|---|---|\n")
		for _, d := range r.Rules {
			fmt.Fprintf(&b, "| %s | %d | %d | %d |\n", d.Rule, d.Fixed, d.New, d.Unchanged)
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func writeAI(w io.Writer, r Result) error {
	var b strings.Builder
	fmt.Fprintf(&b, "verdict=%s\n", strings.ToLower(strings.ReplaceAll(verdict(r), " ", "_")))
	for _, rw := range r.rows() {
		fmt.Fprintf(&b, "%s before=%s after=%s delta=%s\n", strings.ReplaceAll(rw.label, " ", "_"), rw.before, rw.after, rw.delta)
	}
	for _, d := range r.Rules {
		fmt.Fprintf(&b, "rule %s fixed=%d new=%d unchanged=%d\n", d.Rule, d.Fixed, d.New, d.Unchanged)
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func (r Result) rows() []row {
	return []row{
		msRow("go test wall ("+r.WallSource+")", r.WallBeforeMS, r.WallAfterMS),
		pctRow("mutation score", r.ScoreBefore, r.ScoreAfter),
		intRow("killed", r.KilledBefore, r.KilledAfter),
		intRow("survived", r.SurvivedBefore, r.SurvivedAfter),
		intRow("pseudo-tested", r.PseudoBefore, r.PseudoAfter),
		pctRow("coverage inflation", r.InflationBefore, r.InflationAfter),
		intRow("filler tests", r.FillerBefore, r.FillerAfter),
		intRow("removable tests", r.RemovableBefore, r.RemovableAfter),
		intRow("findings", r.FindingsBefore, r.FindingsAfter),
		usdRow("cost per run", r.CostPerRunBefore, r.CostPerRunAfter),
		usdRow("saved per month", r.SavedPerMonthBefore, r.SavedPerMonthAfter),
	}
}

func intRow(label string, before, after int) row {
	return row{label, strconv.Itoa(before), strconv.Itoa(after), fmt.Sprintf("%+d", after-before)}
}

func msRow(label string, before, after int64) row {
	return row{label, fmt.Sprintf("%d ms", before), fmt.Sprintf("%d ms", after), fmt.Sprintf("%+d ms", after-before)}
}

func pctRow(label string, before, after float64) row {
	return row{label, fmt.Sprintf("%.1f%%", before*100), fmt.Sprintf("%.1f%%", after*100), fmt.Sprintf("%+.1f pt", (after-before)*100)}
}

func usdRow(label string, before, after float64) row {
	return row{label, fmt.Sprintf("$%.4f", before), fmt.Sprintf("$%.4f", after), fmt.Sprintf("%+.4f", after-before)}
}
