package shard

import (
	"fmt"
	"slices"
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/golist"
)

func corpus(n int) []golist.Package {
	pkgs := make([]golist.Package, n)
	for i := range pkgs {
		pkgs[i] = golist.Package{ImportPath: fmt.Sprintf("example.com/m/p%03d", i), GoFiles: make([]string, 1+(i*7)%13)}
	}
	return pkgs
}

func TestParse(t *testing.T) {
	i, n, err := Parse("2/5")
	if err != nil || i != 2 || n != 5 {
		t.Fatalf("got %d %d %v", i, n, err)
	}
	for _, bad := range []string{"", "2", "0/5", "6/5", "a/5", "2/b", "2/0", "-1/3"} {
		if _, _, err := Parse(bad); err == nil {
			t.Errorf("Parse(%q) accepted", bad)
		}
	}
}

func TestSelectUnionIsAllAndDisjoint(t *testing.T) {
	pkgs := corpus(57)
	const total = 5
	seen := map[string]int{}
	for i := 1; i <= total; i++ {
		for _, p := range Select(pkgs, i, total) {
			seen[p.ImportPath]++
		}
	}
	if len(seen) != len(pkgs) {
		t.Fatalf("union has %d packages, want %d", len(seen), len(pkgs))
	}
	for path, n := range seen {
		if n != 1 {
			t.Errorf("%s in %d shards", path, n)
		}
	}
}

func TestSelectIsOrderIndependentAndSorted(t *testing.T) {
	pkgs := corpus(40)
	reversed := slices.Clone(pkgs)
	slices.Reverse(reversed)
	a, b := Select(pkgs, 2, 4), Select(reversed, 2, 4)
	if len(a) != len(b) {
		t.Fatalf("len %d vs %d", len(a), len(b))
	}
	for i := range a {
		if a[i].ImportPath != b[i].ImportPath {
			t.Fatalf("differs at %d: %s vs %s", i, a[i].ImportPath, b[i].ImportPath)
		}
		if i > 0 && a[i-1].ImportPath >= a[i].ImportPath {
			t.Fatalf("not sorted at %d", i)
		}
	}
}

func TestSelectBalancesByGoFiles(t *testing.T) {
	pkgs := corpus(60)
	loads := make([]int, 4)
	for i := range loads {
		for _, p := range Select(pkgs, i+1, 4) {
			loads[i] += len(p.GoFiles)
		}
	}
	lo, hi := slices.Min(loads), slices.Max(loads)
	if hi-lo > 13 {
		t.Fatalf("unbalanced loads %v", loads)
	}
}

func TestSelectInvalid(t *testing.T) {
	if Select(corpus(3), 0, 2) != nil || Select(corpus(3), 3, 2) != nil || Select(corpus(3), 1, 0) != nil {
		t.Fatal("invalid shard selected packages")
	}
	if got := Select(corpus(3), 1, 1); len(got) != 3 {
		t.Fatalf("1/1 selected %d", len(got))
	}
}
