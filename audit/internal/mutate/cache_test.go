package mutate

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/report"
)

type spawnLog struct {
	mu    sync.Mutex
	calls []string
}

func (s *spawnLog) record(name string, args []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, name+" "+strings.Join(args, " "))
}

func recordSpawns(t *testing.T) *spawnLog {
	t.Helper()
	log := &spawnLog{}
	spawnHook = log.record
	t.Cleanup(func() { spawnHook = nil })
	return log
}

func (s *spawnLog) builtsOrTestBinaries() []string {
	var out []string
	for _, c := range s.calls {
		name, rest, _ := strings.Cut(c, " ")
		if strings.HasPrefix(rest, "test -c") || strings.HasSuffix(filepath.Base(name), ".test") {
			out = append(out, c)
		}
	}
	return out
}

func TestCachedRunBuildsAndExecutesNothing(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	root, err := filepath.Abs("testdata/sample")
	if err != nil {
		t.Fatal(err)
	}
	pkgs := loadSample(t, root)
	ctx := context.Background()
	opts := Options{Root: root, Jobs: 2, Selection: "cover", CacheDir: t.TempDir()}
	first, err := Run(ctx, opts, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	log := recordSpawns(t)
	second, err := Run(ctx, opts, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	if extra := log.builtsOrTestBinaries(); len(extra) > 0 {
		t.Errorf("cached run built or executed: %q", extra)
	}
	if second.CacheHits != len(second.Mutants) {
		t.Errorf("cache hits = %d of %d", second.CacheHits, len(second.Mutants))
	}
	if statusByFunction(first)["Add"] != report.Killed || statusByFunction(second)["Add"] != report.Killed {
		t.Errorf("verdicts changed: first %v second %v", statusByFunction(first), statusByFunction(second))
	}
}

func TestCachedTimedOutMutantIsReused(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	root, pkgs := loadFixtureDir(t, "testdata/hang", ".")
	opts := Options{Root: root, Jobs: 2, Selection: "cover", CacheDir: t.TempDir(), MinTimeout: 300 * time.Millisecond, TimeoutFactor: 10}
	ctx := context.Background()
	first, err := Run(ctx, opts, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	if got := statusByFunction(first)["Step"]; got != report.TimedOut {
		t.Fatalf("first Step = %q, want timed_out", got)
	}
	log := recordSpawns(t)
	second, err := Run(ctx, opts, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	if extra := log.builtsOrTestBinaries(); len(extra) > 0 {
		t.Errorf("cached run built or executed: %q", extra)
	}
	if got := statusByFunction(second)["Step"]; got != report.TimedOut {
		t.Errorf("second Step = %q, want timed_out", got)
	}
}

func TestTimeoutFloorsAndScalesCoverElapsed(t *testing.T) {
	m := &modRun{
		opts:  Options{Selection: "cover", MinTimeout: 100 * time.Millisecond, TimeoutFactor: 10},
		procs: map[testID]time.Duration{{Pkg: "p", Name: "TestA"}: 50 * time.Millisecond, {Pkg: "p", Name: "TestB"}: 100 * time.Millisecond},
	}
	pr := &pkgRun{pkg: golist.Package{ImportPath: "p"}, overhead: 200 * time.Millisecond}
	for _, tc := range []struct {
		name  string
		names []string
		min   time.Duration
		want  time.Duration
	}{
		{"floor applies to cheap test", []string{"TestA"}, 2 * time.Second, 2 * time.Second},
		{"factor and overhead", []string{"TestA"}, 100 * time.Millisecond, 700 * time.Millisecond},
		{"sums covering tests", []string{"TestA", "TestB"}, 100 * time.Millisecond, 1700 * time.Millisecond},
	} {
		m.opts.MinTimeout = tc.min
		if got := m.timeout(stage{pkg: pr, names: tc.names}); got != tc.want {
			t.Errorf("%s: timeout = %s, want %s", tc.name, got, tc.want)
		}
	}
}
