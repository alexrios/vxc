package mutate

import (
	"context"
	"path/filepath"
	"reflect"
	"slices"
	"sync"
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/golist"
)

func statuses(t *testing.T, opts Options) map[string]string {
	t.Helper()
	t.Setenv("GOWORK", "off")
	root, err := filepath.Abs("testdata/multi")
	if err != nil {
		t.Fatal(err)
	}
	pkgs, err := golist.Load(context.Background(), root, []string{"./..."})
	if err != nil {
		t.Fatal(err)
	}
	opts.Root, opts.Jobs, opts.Selection, opts.Operators = root, 2, "cover", "all"
	res, err := Run(context.Background(), opts, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, m := range res.Mutants {
		out[m.Key] = string(m.Status)
	}
	for _, p := range res.Packages {
		if p.Builds != 2 {
			t.Errorf("%s: builds = %d, want 2", p.Path, p.Builds)
		}
	}
	return out
}

func countBuilds(t *testing.T, opts Options) int {
	t.Helper()
	var mu sync.Mutex
	n := 0
	spawnHook = func(name string, args []string) {
		if name == "go" && len(args) > 1 && args[0] == "test" && slices.Contains(args, "-c") {
			mu.Lock()
			n++
			mu.Unlock()
		}
	}
	defer func() { spawnHook = nil }()
	statuses(t, opts)
	return n
}

func TestBatchBuildSpawnsOneCompilePerKind(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	if batch, each := countBuilds(t, Options{}), countBuilds(t, Options{EachBuild: true}); batch != 2 || each != 4 {
		t.Fatalf("go test -c spawns: batch %d (want 2), each %d (want 4)", batch, each)
	}
}

func TestBuildModesGiveTheSameVerdicts(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	each := statuses(t, Options{EachBuild: true, Serial: true})
	piped := statuses(t, Options{EachBuild: true})
	batch := statuses(t, Options{})
	if len(each) == 0 || !reflect.DeepEqual(each, piped) || !reflect.DeepEqual(each, batch) {
		t.Fatalf("each %v\npipelined %v\nbatch %v", each, piped, batch)
	}
}
