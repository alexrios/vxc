package selecttest

import (
	"slices"
	"testing"
)

func runFailing(keys ...testKeyed) timedRun {
	o := runOutcome{failed: map[testKeyed]bool{}, present: map[testKeyed]bool{}}
	for _, k := range keys {
		o.failed[k], o.present[k] = true, true
	}
	return timedRun{out: o}
}

func TestUnseenFailuresListsSteadyFailuresTheCIPassNeverRan(t *testing.T) {
	steady := testKeyed{"p", "TestSteady"}
	changed := testKeyed{"p", "TestChanged"}
	seen := testKeyed{"q", "TestSeen"}
	fulls := []timedRun{runFailing(steady, changed, seen), runFailing(steady, changed, seen)}
	cis := []timedRun{runFailing(seen)}
	got := unseenFailures(map[testKeyed]bool{changed: true}, fulls, cis)
	if want := []string{"p.TestSteady"}; !slices.Equal(got, want) {
		t.Fatalf("unseen %v, want %v", got, want)
	}
}
