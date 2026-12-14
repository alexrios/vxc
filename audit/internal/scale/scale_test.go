package scale

import (
	"bytes"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/report"
)

func fixture(t *testing.T) (string, []golist.Package) {
	t.Helper()
	t.Setenv("GOWORK", "off")
	dir, err := filepath.Abs(filepath.Join("testdata", "fx"))
	if err != nil {
		t.Fatal(err)
	}
	pkgs, err := golist.Load(t.Context(), dir, []string{"./..."})
	if err != nil {
		t.Fatal(err)
	}
	return dir, pkgs
}

func names(fs []report.Finding) []string {
	var out []string
	for _, f := range fs {
		fn, _, _ := strings.Cut(f.Evidence, ":")
		out = append(out, f.Rule+" "+fn)
	}
	slices.Sort(out)
	return out
}

func TestStaticCandidatesIncludeNearMisses(t *testing.T) {
	dir, pkgs := fixture(t)
	info, err := loadPkg(dir, pkgs[0])
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range findCandidates(info) {
		got = append(got, c.rule.id+" "+c.fn)
	}
	for _, want := range []string{"VXA211 HasDup", "VXA211 (*Store).AddAll", "VXA210 SumPairs", "VXA211 Intersect", "VXA212 Dedup", "VXA213 Join", "VXA214 SortEach", "VXA215 Snapshots", "VXA216 Weights", "VXA210 Window", "VXA212 Recent", "VXA210 Total", "VXA213 Label", "VXA218 (*Registry).Add", "VXA218 (*Index).Add", "VXA213 Lines"} {
		if !slices.Contains(got, want) {
			t.Errorf("missing static candidate %q in %v", want, got)
		}
	}
	for _, want := range []string{"Canon", "Logged"} {
		if !slices.ContainsFunc(got, func(g string) bool { return strings.HasSuffix(g, " "+want) }) {
			t.Errorf("pure net/http and log use must stay probeable: missing %s in %v", want, got)
		}
	}
	for _, bad := range []string{"Fetch", "Dies"} {
		if slices.ContainsFunc(got, func(g string) bool { return strings.HasSuffix(g, " "+bad) }) {
			t.Errorf("I/O and exit calls must not be probed: found %s in %v", bad, got)
		}
	}
	for _, bad := range []string{"Indexed", "Cross"} {
		for _, g := range got {
			if strings.HasSuffix(g, " "+bad) && !strings.HasPrefix(g, "VXA217") && !strings.HasPrefix(g, "VXA218") {
				t.Errorf("unexpected static candidate %q", g)
			}
		}
	}
}

type seededRun struct {
	found []report.Finding
	stats Stats
	err   error
}

var seededOnce sync.Once

var seededResult seededRun

func seededCheck(t *testing.T) ([]report.Finding, Stats, error) {
	t.Helper()
	dir, pkgs := fixture(t)
	seededOnce.Do(func() {
		seededResult.found, seededResult.stats, seededResult.err = Check(t.Context(), dir, pkgs, Options{Seed: true})
	})
	return seededResult.found, seededResult.stats, seededResult.err
}

func TestProvesTruePositivesAndNoNearMiss(t *testing.T) {
	found, stats, err := seededCheck(t)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"VXA211 HasDup", "VXA211 (*Store).AddAll", "VXA210 SumPairs", "VXA211 Intersect", "VXA212 Dedup", "VXA213 Join", "VXA214 SortEach", "VXA215 Snapshots", "VXA216 Snapshots", "VXA216 Weights", "VXA217 DropEvens", "VXA218 (*Registry).Add", "VXA213 Lines", "VXA212 Canon", "VXA211 Body", "VXA218 (*Queue).Push"}
	slices.Sort(want)
	if got := names(found); !slices.Equal(got, want) {
		t.Errorf("proven findings:\n got %v\nwant %v\nstats %+v", got, want, stats)
		for _, f := range found {
			t.Log(f.Rule, f.Fix.Explanation)
		}
	}
	for _, f := range found {
		if f.Fix == nil || !strings.Contains(f.Fix.Explanation, "n=") || f.Evidence == "" {
			t.Errorf("%s lacks proof: %+v", f.Rule, f)
		}
	}
}

func TestSeedingFixesFillerPanics(t *testing.T) {
	dir, pkgs := fixture(t)
	_, plain, err := Check(t.Context(), dir, pkgs, Options{})
	if err != nil {
		t.Fatal(err)
	}
	_, seeded, err := seededCheck(t)
	if err != nil {
		t.Fatal(err)
	}
	if plain.Panics == 0 || seeded.Panics >= plain.Panics || seeded.Seeded == 0 {
		t.Errorf("seeding did not remove panics: plain %+v seeded %+v", plain, seeded)
	}
}

func TestListStopsBeforeProbing(t *testing.T) {
	dir, pkgs := fixture(t)
	var log bytes.Buffer
	found, stats, err := Check(t.Context(), dir, pkgs, Options{List: true, Only: `Registry`, Log: &log})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 0 || stats.Probed != 0 || stats.Candidates == 0 {
		t.Errorf("list mode probed or found: %+v %v", stats, found)
	}
	if !strings.Contains(log.String(), "candidate VXA218 (*Registry).Add") || strings.Contains(log.String(), "HasDup") {
		t.Errorf("list output wrong: %q", log.String())
	}
}
