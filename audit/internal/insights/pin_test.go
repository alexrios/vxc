package insights

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/audit/report"
)

func oldPicks(mutants []report.Mutant, cands []candidate, budgetMS int64) []Pick {
	kills := make([]map[int]bool, len(cands))
	index := map[Key]int{}
	for i, c := range cands {
		kills[i] = map[int]bool{}
		index[Key{c.pkg, c.name}] = i
	}
	for m, mu := range mutants {
		for _, e := range mu.KilledBy {
			if i, ok := index[resolveKiller(mu.Package, e)]; ok {
				kills[i][m] = true
			}
		}
	}
	covered := map[int]bool{}
	used := make([]bool, len(cands))
	var picks []Pick
	var spent int64
	for {
		best, bestScore, bestNew := -1, -1.0, 0
		for i, c := range cands {
			if used[i] || (budgetMS >= 0 && spent+c.wall > budgetMS) {
				continue
			}
			added := 0
			for m := range kills[i] {
				if !covered[m] {
					added++
				}
			}
			if added == 0 {
				continue
			}
			if score := float64(added) / float64(max(c.wall, 1)); score > bestScore {
				best, bestScore, bestNew = i, score, added
			}
		}
		if best < 0 {
			return picks
		}
		used[best] = true
		spent += cands[best].wall
		for m := range kills[best] {
			covered[m] = true
		}
		picks = append(picks, Pick{Package: cands[best].pkg, Name: cands[best].name, WallMS: cands[best].wall, NewKills: bestNew})
	}
}

func randomSuite(r *rand.Rand, tests, mutants int) ([]report.Mutant, []report.TestResult) {
	suite := make([]report.TestResult, tests)
	for i := range suite {
		suite[i] = report.TestResult{Package: fmt.Sprintf("ex/p%d", r.IntN(3)), Name: fmt.Sprintf("Test%d", r.IntN(tests*2)), WallMS: int64(r.IntN(9) - 1)}
	}
	ms := make([]report.Mutant, mutants)
	for i := range ms {
		ms[i].Package = fmt.Sprintf("ex/p%d", r.IntN(3))
		for range r.IntN(5) {
			name := fmt.Sprintf("Test%d", r.IntN(tests*2))
			if r.IntN(2) == 0 {
				name = fmt.Sprintf("ex/p%d.%s", r.IntN(3), name)
			}
			ms[i].KilledBy = append(ms[i].KilledBy, name)
		}
	}
	return ms, suite
}

func TestGreedyMatchesTheRecountingGreedy(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for round := range 400 {
		mutants, tests := randomSuite(r, 1+r.IntN(25), r.IntN(60))
		cands, universe := coverage(mutants, tests)
		killers := killersOf(cands, universe)
		for _, budget := range []int64{-1, 0, int64(r.IntN(60))} {
			got, want := greedy(cands, killers, budget), oldPicks(mutants, cands, budget)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("round %d budget %d:\n got %+v\nwant %+v", round, budget, got, want)
			}
		}
	}
}

func BenchmarkPlanBudget(b *testing.B) {
	mutants, tests := randomSuite(rand.New(rand.NewPCG(3, 4)), 400, 4000)
	b.ReportAllocs()
	for b.Loop() {
		PlanBudget(mutants, tests, 200)
	}
}

func oldAppended(stored []byte, line []byte) string {
	var lines []string
	for l := range strings.SplitSeq(string(stored), "\n") {
		if l = strings.TrimSuffix(l, "\r"); l != "" {
			lines = append(lines, l)
		}
	}
	if len(lines) < MaxRuns {
		return string(stored) + string(line) + "\n"
	}
	return strings.Join(append(lines[len(lines)-MaxRuns+1:], string(line)), "\n") + "\n"
}

func TestAppendMatchesKeepingEveryLine(t *testing.T) {
	line, err := json.Marshal(Run{Commit: "new"})
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{0, 1, MaxRuns - 1, MaxRuns, MaxRuns + 1, 2*MaxRuns + 7} {
		for _, end := range []string{"\n", "\r\n", "\n\n"} {
			var stored bytes.Buffer
			for i := range n {
				fmt.Fprintf(&stored, `{"wall_ms":%d}%s`, i, end)
			}
			path := filepath.Join(t.TempDir(), "h.jsonl")
			if err := os.WriteFile(path, stored.Bytes(), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := Append(path, Run{Commit: "new"}); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if want := oldAppended(stored.Bytes(), line); string(got) != want {
				t.Errorf("%d lines ending %q: got %d bytes, want %d", n, end, len(got), len(want))
			}
		}
	}
}

func TestLoadNamesTheFirstMalformedLineAfterReadingTheWholeStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "h.jsonl")
	if err := os.WriteFile(path, []byte("{}\n\n{bad\n{worse\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "line 2:") {
		t.Fatalf("err = %v, want line 2", err)
	}
	if err := os.WriteFile(path, append([]byte("{bad\n"), bytes.Repeat([]byte("x"), 16<<20)...), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "token too long") {
		t.Fatalf("err = %v, want the read error first", err)
	}
}
