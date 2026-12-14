package mutate

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/report"
)

func runBound(t *testing.T, opts Options) *report.Mutation {
	t.Helper()
	t.Setenv("GOWORK", "off")
	root, err := filepath.Abs("testdata/bound")
	if err != nil {
		t.Fatal(err)
	}
	pkgs, err := golist.Load(context.Background(), root, []string{"."})
	if err != nil {
		t.Fatal(err)
	}
	opts.Root, opts.Jobs, opts.Selection = root, 2, "cover"
	res, err := Run(context.Background(), opts, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func operatorCounts(res *report.Mutation) map[string]int {
	out := map[string]int{}
	for _, m := range res.Mutants {
		out[m.Operator]++
	}
	return out
}

func find(res *report.Mutation, function, operator string) []report.Mutant {
	var out []report.Mutant
	for _, m := range res.Mutants {
		if m.Function == function && m.Operator == operator {
			out = append(out, m)
		}
	}
	return out
}

func TestAllOperatorsBuildOnGo115AndOracleAgrees(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	res := runBound(t, Options{Operators: "all", Matrix: true, Oracle: 1000})
	if res.Operator != allCanonical(t) {
		t.Fatalf("operator = %q", res.Operator)
	}
	if pr := res.Packages[0]; pr.Skipped != "" || pr.Builds != 2 {
		t.Fatalf("package = %+v", pr)
	}
	counts := operatorCounts(res)
	t.Logf("mutants per operator: %v", counts)
	for _, op := range []string{engine.Extreme, engine.Cond, engine.Boundary, engine.Arith, engine.Logic, engine.IncDec} {
		if counts[op] == 0 {
			t.Errorf("no %s mutant: %v", op, counts)
		}
	}
	for _, m := range res.Mutants {
		if m.Status == report.CompileError || m.Status == report.Skipped {
			t.Errorf("%s %s %s: %s", m.Function, m.Operator, m.Original, m.Status)
		}
	}
	if len(find(res, "Label", "arith")) != 0 {
		t.Error("string concatenation was mutated")
	}
	if o := res.Oracle; o == nil || o.Checked == 0 || o.Disagree != 0 || o.Agree != o.Checked {
		t.Fatalf("oracle = %+v", res.Oracle)
	}
	t.Logf("oracle: %+v", *res.Oracle)
	assertVerdicts(t, res)
}

func assertVerdicts(t *testing.T, res *report.Mutation) {
	t.Helper()
	for _, c := range []struct {
		function, operator string
		status             report.Status
		by                 []string
	}{
		{"Adult", "boundary", report.Killed, []string{"TestAdultEdge"}},
		{"Total", "arith", report.Killed, []string{"TestTotal"}},
		{"Scale", "arith", report.Killed, []string{"TestScale"}},
		{"Rate", "arith", report.Killed, []string{"TestRate"}},
		{"Pick", "logic", report.Killed, []string{"TestPick"}},
		{"Below", "boundary", report.Killed, []string{"TestBelow"}},
	} {
		ms := find(res, c.function, c.operator)
		if len(ms) == 0 {
			t.Errorf("%s %s: no mutant", c.function, c.operator)
			continue
		}
		if ms[0].Status != c.status || !slices.Equal(ms[0].KilledBy, c.by) {
			t.Errorf("%s %s = %s by %v, want %s by %v", c.function, c.operator, ms[0].Status, ms[0].KilledBy, c.status, c.by)
		}
	}
}

func prunedNames(refs []report.TestRef) []string {
	var names []string
	for _, r := range refs {
		names = append(names, r.Name)
	}
	return names
}

func TestPruneKeepsBoundaryTestOnlyWithBoundaryOperator(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	extreme := runBound(t, Options{Prune: true}).Prune
	if extreme == nil || !extreme.Proven || !slices.Contains(prunedNames(extreme.Removed), "TestAdultEdge") {
		t.Fatalf("extreme prune = %+v", extreme)
	}
	all := runBound(t, Options{Prune: true, Operators: "all"}).Prune
	if all == nil || !all.Proven || !slices.Contains(prunedNames(all.Kept), "TestAdultEdge") || all.Operator != allCanonical(t) {
		t.Fatalf("all-operators prune = %+v", all)
	}
	t.Logf("extreme kept %v removed %v; all kept %v removed %v", prunedNames(extreme.Kept), prunedNames(extreme.Removed), prunedNames(all.Kept), prunedNames(all.Removed))
}

func allCanonical(t *testing.T) string {
	t.Helper()
	return allOperators(t).Canonical()
}

func allOperators(t *testing.T) engine.OpSet {
	t.Helper()
	ops, err := engine.ParseOperators("all")
	if err != nil {
		t.Fatal(err)
	}
	return ops
}
