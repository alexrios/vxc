package native_test

import (
	"path/filepath"
	"sync"
	"testing"

	"github.com/versatile-sh/vxc/lint/typed/native"
	"github.com/versatile-sh/vxc/lint/typed/native/internal/callcheck"
)

func dispatched() []pair {
	var out []pair
	for _, a := range native.Checks {
		if walking := callcheck.Walking(a); walking != nil {
			out = append(out, pair{want: walking, got: a})
		}
	}
	return out
}

func TestSharedCallDispatchMatchesOneWalkPerCheckPart1of4(t *testing.T) { dispatchMatches(t, 0) }
func TestSharedCallDispatchMatchesOneWalkPerCheckPart2of4(t *testing.T) { dispatchMatches(t, 1) }
func TestSharedCallDispatchMatchesOneWalkPerCheckPart3of4(t *testing.T) { dispatchMatches(t, 2) }
func TestSharedCallDispatchMatchesOneWalkPerCheckPart4of4(t *testing.T) { dispatchMatches(t, 3) }

func dispatchMatches(t *testing.T, part int) {
	t.Helper()
	t.Parallel()
	assign := checkParts(fixtures(t), oracleParts)
	pairs := dispatched()
	if len(pairs) == 0 {
		t.Fatal("no ported check is made with callcheck.New")
	}
	var mu sync.Mutex
	compared := map[string]int{}
	var cov coverage
	dispatchedChecks := map[string]bool{}
	for _, p := range pairs {
		dispatchedChecks[p.want.Name] = true
	}
	t.Run("fixtures", func(t *testing.T) {
		t.Parallel()
		cov.list()
		for _, f := range fixtures(t) {
			if !selected(t, f.check) || assign[f.check] != part {
				continue
			}
			cov.plan("all")
			t.Run(filepath.Join(f.set, f.check, f.version), func(t *testing.T) {
				cov.start("all")
				t.Parallel()
				verdicts := f.compareAs(t, pairs, false)
				for name, v := range verdicts {
					for _, d := range v.diffs {
						t.Errorf("%s: %s", name, d)
					}
					mu.Lock()
					compared[name] += v.compared
					mu.Unlock()
				}
				if dispatchedChecks[f.check] {
					if err := f.uncompared(verdicts); err != nil {
						t.Error(err)
					}
				}
			})
		}
	})
	t.Cleanup(func() {
		if !cov.whole("all") {
			t.Log("only some of the fixtures ran in this process, so the check that every dispatched check compared a diagnostic is judged where they all ran")
			return
		}
		for _, p := range pairs {
			if !selected(t, p.want.Name) || assign[p.want.Name] != part {
				continue
			}
			if compared[p.want.Name] == 0 {
				t.Errorf("%s reported nothing on the test data, so its dispatch was not compared", p.want.Name)
			}
			t.Logf("%s: %d diagnostics compared, one walk per check against the shared dispatch", p.want.Name, compared[p.want.Name])
		}
	})
}
