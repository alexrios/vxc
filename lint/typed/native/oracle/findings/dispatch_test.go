package findings_test

import (
	"path/filepath"
	"sync"
	"testing"

	"github.com/versatile-sh/vxc/lint/typed/internal/oracletest"
	"github.com/versatile-sh/vxc/lint/typed/native"
	"github.com/versatile-sh/vxc/lint/typed/native/internal/callcheck"
)

func dispatched() []oracletest.Pair {
	var out []oracletest.Pair
	for _, a := range native.Checks {
		if walking := callcheck.Walking(a); walking != nil {
			out = append(out, oracletest.Pair{Want: walking, Got: a})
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
	assign := oracletest.CheckParts(oracletest.Fixtures(t), oracletest.Parts)
	pairs := dispatched()
	if len(pairs) == 0 {
		t.Fatal("no ported check is made with callcheck.New")
	}
	var mu sync.Mutex
	compared := map[string]int{}
	var cov oracletest.Coverage
	dispatchedChecks := map[string]bool{}
	for _, p := range pairs {
		dispatchedChecks[p.Want.Name] = true
	}
	t.Run("fixtures", func(t *testing.T) {
		t.Parallel()
		cov.List()
		for _, f := range oracletest.Fixtures(t) {
			if !oracletest.Selected(t, f.Check) || notCompared[filepath.Join(f.Set, f.Check)] != "" || assign[f.Check] != part {
				continue
			}
			cov.Plan("all")
			t.Run(filepath.Join(f.Set, f.Check, f.Version), func(t *testing.T) {
				cov.Start("all")
				t.Parallel()
				verdicts := f.CompareAs(t, pairs, false)
				for name, v := range verdicts {
					for _, d := range v.Diffs {
						t.Errorf("%s: %s", name, d)
					}
					mu.Lock()
					compared[name] += v.Compared
					mu.Unlock()
				}
				if dispatchedChecks[f.Check] {
					if err := f.Uncompared(verdicts); err != nil {
						t.Error(err)
					}
				}
			})
		}
	})
	t.Cleanup(func() {
		if !cov.Whole("all") {
			t.Log("only some of the fixtures ran in this process, so the check that every dispatched check compared a diagnostic is judged where they all ran")
			return
		}
		for _, p := range pairs {
			if !oracletest.Selected(t, p.Want.Name) || assign[p.Want.Name] != part {
				continue
			}
			if compared[p.Want.Name] == 0 {
				t.Errorf("%s reported nothing on the test data, so its dispatch was not compared", p.Want.Name)
			}
			t.Logf("%s: %d diagnostics compared, one walk per check against the shared dispatch", p.Want.Name, compared[p.Want.Name])
		}
	})
}
