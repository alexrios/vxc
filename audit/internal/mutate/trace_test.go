package mutate

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/engine"
)

func TestPhaseOfClassifiesEveryProcessKind(t *testing.T) {
	zero := []string{engine.MutantEnv + "=0"}
	for _, c := range []struct {
		name string
		args []string
		env  []string
		want string
	}{
		{"go", []string{"list", "-deps"}, nil, "go-list"},
		{"go", []string{"test", "-c", "-vet=off", "-overlay", "o"}, nil, "build-schemata"},
		{"go", []string{"test", "-c", "-cover", "-coverpkg=x"}, nil, "build-cover"},
		{"go", []string{"test", "-vet=off", "-run", "X"}, nil, "oracle-rebuild"},
		{"a.test", []string{"-test.list", "."}, zero, "list-tests"},
		{"a.test", []string{"-test.run", "X", "-test.coverprofile=p"}, nil, "coverage-runs"},
		{"a.test", []string{"-test.v", "-test.count=1"}, zero, "inproc-timing"},
		{"a.test", []string{"-test.count=1", "-test.failfast", "-test.run", "X"}, []string{engine.MutantEnv + "=7"}, "mutant-runs"},
		{"a.test", []string{"-test.count=1", "-test.run", "X"}, zero, "reduce-run"},
		{"a.test", []string{"-test.count=1"}, zero, "baseline-run"},
		{"a.test", []string{"-test.count=1", "-test.run", "X"}, []string{engine.MutantEnv + "=7"}, "prune-verify"},
	} {
		if got := phaseOf(c.name, c.args, c.env); got != c.want {
			t.Errorf("%s %v: %s, want %s", c.name, c.args, got, c.want)
		}
	}
}

func TestBusyTimeMergesOverlaps(t *testing.T) {
	t0 := time.Unix(0, 0)
	at := func(s, e int) traceRecord {
		return traceRecord{start: t0.Add(time.Duration(s) * time.Second), end: t0.Add(time.Duration(e) * time.Second)}
	}
	if got := busyTime([]traceRecord{at(0, 4), at(2, 6), at(10, 12)}); got != 8*time.Second {
		t.Fatalf("busy = %v, want 8s", got)
	}
}

func TestWriteTraceReportsPhases(t *testing.T) {
	EnableTrace(nil)
	traceSpan("rewrite", func() { time.Sleep(5 * time.Millisecond) })
	var buf bytes.Buffer
	WriteTrace(&buf)
	if !strings.Contains(buf.String(), "trace-phases: rewrite ") {
		t.Fatalf("trace = %q", buf.String())
	}
}

func TestWriteRSSSplitsPeakByKindAndPackage(t *testing.T) {
	t0 := time.Now()
	mb := int64(1 << 20)
	at := func(phase, dir string, s, e int, rss int64) traceRecord {
		return traceRecord{phase: phase, dir: dir, rss: rss * mb, start: t0.Add(time.Duration(s) * time.Second), end: t0.Add(time.Duration(e) * time.Second)}
	}
	records := []traceRecord{
		at("go-list", "/r", 0, 1, 40),
		at("build-schemata", "/r/a", 1, 5, 300),
		at("build-schemata", "/r/b", 2, 4, 200),
		at("mutant-runs", "/r/a", 6, 8, 50),
		at("mutant-runs", "/r/b", 7, 9, 70),
		at("mutant-runs", "/r/c", 7, 9, 10),
		at("mutant-runs", "/r/d", 7, 9, 5),
		at("other-process", "/r", 9, 10, 0),
	}
	stats := rssStats(records)
	got := map[string]rssStat{}
	for _, s := range stats {
		got[s.kind] = s
	}
	if b := got["test-build"]; b.maxRSS != 300*mb || b.concurrent != 500*mb || len(b.top) != 2 || b.top[0].dir != "/r/a" {
		t.Errorf("test-build = %+v", b)
	}
	if m := got["mutant-run"]; m.maxRSS != 70*mb || m.concurrent != 135*mb || len(m.top) != 3 || m.top[2].dir != "/r/c" {
		t.Errorf("mutant-run = %+v", m)
	}
	if a := got["all-children"]; a.maxRSS != 300*mb || a.procs != 7 {
		t.Errorf("all-children = %+v", a)
	}
	var buf strings.Builder
	writeRSS(&buf, records)
	if !strings.Contains(buf.String(), "trace-rss: go-list procs=1 max_mib=40.0") {
		t.Errorf("output = %q", buf.String())
	}
}
