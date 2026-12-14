package insights

import (
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"
)

// WriteBudget prints the budget as list, go-test, json or ai text; go-test prints one go test command per package.
func WriteBudget(w io.Writer, format string, b Budget) error {
	switch format {
	case "go-test":
		return writeGoTest(w, b)
	case "json":
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(b)
	case "ai":
		return writeBudgetAI(w, b)
	}
	return writeBudgetList(w, b)
}

func writeBudgetList(w io.Writer, b Budget) error {
	var sb strings.Builder
	fmt.Fprintf(&sb, "budget %d ms, selected %d ms in %d tests, kills %d of %d (%.1f%%)\n", b.BudgetMS, b.SelectedMS, len(b.Selected), b.Killed, b.Universe, b.Percent)
	for _, p := range b.Selected {
		fmt.Fprintf(&sb, "%s %s %d ms +%d kills\n", p.Package, p.Name, p.WallMS, p.NewKills)
	}
	writeCurve(&sb, b.Curve)
	_, err := io.WriteString(w, sb.String())
	return err
}

func writeCurve(sb *strings.Builder, curve []CurvePoint) {
	fmt.Fprintln(sb, "\nwall_ms\ttests\tkilled%")
	for _, p := range curve {
		fmt.Fprintf(sb, "%d\t%d\t%.1f\n", p.WallMS, p.Tests, p.Percent)
	}
}

func writeGoTest(w io.Writer, b Budget) error {
	byPkg := map[string][]string{}
	var order []string
	for _, p := range b.Selected {
		if _, seen := byPkg[p.Package]; !seen {
			order = append(order, p.Package)
		}
		byPkg[p.Package] = append(byPkg[p.Package], regexp.QuoteMeta(p.Name))
	}
	var sb strings.Builder
	for _, pkg := range order {
		fmt.Fprintf(&sb, "go test -count=1 -run '^(%s)$' %s\n", strings.Join(byPkg[pkg], "|"), pkg)
	}
	_, err := io.WriteString(w, sb.String())
	return err
}

func writeBudgetAI(w io.Writer, b Budget) error {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Run only these %d tests to fit %d ms (they take %d ms and still kill %.1f%% of the mutants the full suite kills).\n", len(b.Selected), b.BudgetMS, b.SelectedMS, b.Percent)
	for _, p := range b.Selected {
		fmt.Fprintf(&sb, "- %s %s (%d ms, +%d kills)\n", p.Package, p.Name, p.WallMS, p.NewKills)
	}
	writeCurve(&sb, b.Curve)
	_, err := io.WriteString(w, sb.String())
	return err
}
