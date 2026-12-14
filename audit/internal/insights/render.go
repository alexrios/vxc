package insights

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// Write prints the health and its items as pretty, md, json or ai text.
func Write(w io.Writer, format string, h Health, items []Item) error {
	switch format {
	case "md":
		return writeMarkdown(w, h, items)
	case "json":
		return writeJSON(w, h, items)
	case "ai":
		return writeAI(w, items)
	}
	return writePretty(w, h, items)
}

func writePretty(w io.Writer, h Health, items []Item) error {
	var b strings.Builder
	fmt.Fprintf(&b, "runs: %d\nsuite median: %.0f ms (previous %.0f ms, %+.0f%%)\n\n", h.Runs, h.Suite.RecentMS, h.Suite.PreviousMS, h.Suite.TrendPct)
	fmt.Fprintln(&b, "slowest tests:")
	for _, s := range h.Slowest {
		fmt.Fprintf(&b, "  %8.0f ms %+6.0f%%  %s %s\n", s.RecentMS, s.TrendPct, s.Package, s.Name)
	}
	fmt.Fprintf(&b, "\nfindings: %d\n", len(items))
	for _, it := range items {
		fmt.Fprintf(&b, "  [%s] %s %s: %s\n", it.Kind, it.Package, it.Test, it.Detail)
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func writeMarkdown(w io.Writer, h Health, items []Item) error {
	var b strings.Builder
	fmt.Fprintf(&b, "# Test insights\n\nRuns: %d. Suite median %.0f ms (previous %.0f ms, %+.0f%%).\n\n", h.Runs, h.Suite.RecentMS, h.Suite.PreviousMS, h.Suite.TrendPct)
	fmt.Fprintln(&b, "| Test | Median ms | Trend |\n|---|---|---|")
	for _, s := range h.Slowest {
		fmt.Fprintf(&b, "| `%s` %s | %.0f | %+.0f%% |\n", s.Name, s.Package, s.RecentMS, s.TrendPct)
	}
	fmt.Fprintf(&b, "\n## Findings (%d)\n\n", len(items))
	for _, it := range items {
		fmt.Fprintf(&b, "- **%s** `%s` %s: %s\n", it.Kind, it.Test, it.Package, it.Detail)
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func writeJSON(w io.Writer, h Health, items []Item) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(struct {
		Health Health `json:"health"`
		Items  []Item `json:"items"`
	}{h, items}); err != nil {
		return fmt.Errorf("write json: %w", err)
	}
	return nil
}

func writeAI(w io.Writer, items []Item) error {
	var b strings.Builder
	for _, it := range items {
		fmt.Fprintf(&b, "KIND: %s\nTEST: %s %s\nDETAIL: %s\nFIX: %s\n\n", it.Kind, it.Package, it.Test, it.Detail, it.Prompt)
	}
	_, err := io.WriteString(w, b.String())
	return err
}
