package ci

import (
	"fmt"
	"slices"
	"testing"
)

func selectedPlan() Plan {
	return Plan{Mode: ModeSelected, Targets: []Target{
		{Package: "m/a", Tests: []string{"TestA1", "TestA2", "TestA3"}},
		{Package: "m/b", Tests: []string{"TestB1", "TestB2"}},
		{Package: "m/c"},
		{Package: "m/d"},
	}}
}

func unitsOf(p Plan) []string {
	var out []string
	for _, t := range p.Targets {
		for _, n := range unitNames(t) {
			out = append(out, unitKey(t.Package, n))
		}
	}
	slices.Sort(out)
	return out
}

func TestShardPlanUnionEqualsThePlanWithAndWithoutHistory(t *testing.T) {
	costs := map[string]int64{"m/a#TestA1": 900, "m/a#TestA2": 100, "m/b#TestB1": 500, "m/c#": 400}
	cost := func(pkg, name string) (int64, bool) { v, ok := costs[unitKey(pkg, name)]; return v, ok }
	for _, count := range []int{2, 3, 5, 11} {
		for name, fn := range map[string]CostFunc{"history": cost, "no history": nil} {
			t.Run(fmt.Sprintf("%s/%d", name, count), func(t *testing.T) {
				plan := selectedPlan()
				var union []string
				digest := ""
				for i := 1; i <= count; i++ {
					got, d := ShardPlan(plan, ShardSpec{Index: i, Count: count, Cost: fn})
					if digest != "" && d != digest {
						t.Fatalf("shard %d digest %s differs from %s", i, d, digest)
					}
					digest = d
					union = append(union, unitsOf(got)...)
				}
				slices.Sort(union)
				if want := unitsOf(plan); !slices.Equal(union, want) {
					t.Fatalf("union of %d shards = %v, want %v", count, union, want)
				}
			})
		}
	}
}

func TestShardPlanBalancesByRecordedTime(t *testing.T) {
	plan := Plan{Targets: []Target{{Package: "m/a", Tests: []string{"Big", "S1", "S2", "S3", "S4"}}}}
	cost := func(_, name string) (int64, bool) {
		if name == "Big" {
			return 400, true
		}
		return 100, true
	}
	first, _ := ShardPlan(plan, ShardSpec{Index: 1, Count: 2, Cost: cost})
	second, _ := ShardPlan(plan, ShardSpec{Index: 2, Count: 2, Cost: cost})
	if len(unitsOf(first)) != 1 || len(unitsOf(second)) != 4 {
		t.Fatalf("split %v | %v, want the 400ms test alone against the four 100ms tests", unitsOf(first), unitsOf(second))
	}
}

func TestShardPlanIsIndependentOfTargetOrder(t *testing.T) {
	plan := selectedPlan()
	flipped := selectedPlan()
	slices.Reverse(flipped.Targets)
	a, da := ShardPlan(plan, ShardSpec{Index: 1, Count: 3})
	b, db := ShardPlan(flipped, ShardSpec{Index: 1, Count: 3})
	if da != db || !slices.Equal(unitsOf(a), unitsOf(b)) {
		t.Fatalf("order changed the split: %v vs %v", unitsOf(a), unitsOf(b))
	}
}
