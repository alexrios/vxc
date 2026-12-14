package mutate

import (
	"fmt"
	"io"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/clock"
	"github.com/versatile-sh/vxc/audit/internal/engine"
)

type traceRecord struct {
	phase      string
	start, end time.Time
	cpu        time.Duration
	rss        int64
	dir        string
	span       bool
}

var tracer struct {
	mu      sync.Mutex
	on      bool
	clk     clock.Clock
	began   time.Time
	records []traceRecord
	notes   []string
}

// EnableTrace starts recording every spawned process and timed span by phase, reading time from clk.
func EnableTrace(clk clock.Clock) {
	tracer.mu.Lock()
	defer tracer.mu.Unlock()
	tracer.on = true
	tracer.clk = clk
	tracer.began = clk.Now()
}

func traceNow() time.Time {
	tracer.mu.Lock()
	defer tracer.mu.Unlock()
	return tracer.clk.Now()
}

func traceNote(line string) {
	tracer.mu.Lock()
	defer tracer.mu.Unlock()
	if tracer.on {
		tracer.notes = append(tracer.notes, line)
	}
}

func traceEnabled() bool {
	tracer.mu.Lock()
	defer tracer.mu.Unlock()
	return tracer.on
}

func traceAdd(r traceRecord) {
	tracer.mu.Lock()
	defer tracer.mu.Unlock()
	if tracer.on {
		tracer.records = append(tracer.records, r)
	}
}

func traceSpan(phase string, f func()) {
	start := traceNow()
	f()
	traceAdd(traceRecord{phase: phase, start: start, end: traceNow(), span: true})
}

func recordProcess(dir, name string, args, env []string, start time.Time, state *os.ProcessState) {
	if !traceEnabled() {
		return
	}
	r := traceRecord{phase: phaseOf(name, args, env), start: start, end: traceNow(), dir: dir, rss: peakResident(state)}
	if state != nil {
		r.cpu = state.UserTime() + state.SystemTime()
	}
	traceAdd(r)
}

func phaseOf(name string, args []string, env []string) string {
	joined := strings.Join(args, " ")
	switch {
	case name == "go" && len(args) > 0 && args[0] == "list":
		return "go-list"
	case name == "go" && len(args) > 1 && args[0] == "test" && slices.Contains(args, "-c"):
		if strings.Contains(joined, "-cover") {
			return "build-cover"
		}
		if strings.Contains(joined, "/standalone/") {
			return "standalone-build"
		}
		return "build-schemata"
	case name == "nice" && strings.Contains(joined, "/standalone/"):
		return "standalone-build"
	case len(args) > 0 && args[0] == "-test.count=1" && (len(args) == 1 || len(args) == 2 && args[1] == "-test.failfast") && !slices.Contains(env, engine.MutantEnv+"=0"):
		return "standalone-vote"
	case name == "go":
		return "oracle-rebuild"
	case strings.Contains(joined, "-test.list"):
		return "list-tests"
	case strings.Contains(joined, "-test.coverprofile"):
		return "coverage-runs"
	case strings.Contains(joined, "-test.v"):
		return "inproc-timing"
	case strings.Contains(joined, "-test.failfast"):
		return "mutant-runs"
	case slices.Contains(env, engine.MutantEnv+"=0") && strings.Contains(joined, "-test.run"):
		return "reduce-run"
	case slices.Contains(env, engine.MutantEnv+"=0"):
		return "baseline-run"
	case strings.Contains(joined, "-test.run"):
		return "prune-verify"
	}
	return "other-process"
}

type phaseStat struct {
	phase string
	procs int
	busy  time.Duration
	cpu   time.Duration
}

func busyTime(rs []traceRecord) time.Duration {
	sorted := slices.Clone(rs)
	slices.SortFunc(sorted, func(a, b traceRecord) int { return a.start.Compare(b.start) })
	var total time.Duration
	var curEnd time.Time
	for _, r := range sorted {
		if r.start.After(curEnd) {
			total += r.end.Sub(r.start)
			curEnd = r.end
		} else if r.end.After(curEnd) {
			total += r.end.Sub(curEnd)
			curEnd = r.end
		}
	}
	return total
}

func collectStats(records []traceRecord) []phaseStat {
	by := map[string][]traceRecord{}
	var order []string
	for _, r := range records {
		if _, ok := by[r.phase]; !ok {
			order = append(order, r.phase)
		}
		by[r.phase] = append(by[r.phase], r)
	}
	var stats []phaseStat
	for _, p := range order {
		st := phaseStat{phase: p, procs: len(by[p]), busy: busyTime(by[p])}
		for _, r := range by[p] {
			st.cpu += r.cpu
		}
		stats = append(stats, st)
	}
	return stats
}

// WriteTrace prints, per phase, busy wall, share of the run, process count and CPU idle on this machine.
func WriteTrace(w io.Writer) {
	tracer.mu.Lock()
	records := slices.Clone(tracer.records)
	notes := slices.Clone(tracer.notes)
	total := tracer.clk.Since(tracer.began)
	tracer.mu.Unlock()
	cpus := float64(runtime.NumCPU())
	stats := collectStats(records)

	fmt.Fprintf(w, "trace-phases: phase busy_ms share_pct procs cpu_ms cpu_idle_pct (total %d ms, %d cpus)\n", total.Milliseconds(), runtime.NumCPU())
	for _, st := range stats {
		idle := 100.0
		if st.busy > 0 {
			idle = max(0, 100*(1-float64(st.cpu)/(float64(st.busy)*cpus)))
		}
		fmt.Fprintf(w, "trace-phases: %s %d %.1f %d %d %.1f\n", st.phase, st.busy.Milliseconds(), 100*float64(st.busy)/float64(total), st.procs, st.cpu.Milliseconds(), idle)
	}
	for _, n := range notes {
		fmt.Fprintf(w, "trace-phases: note %s\n", n)
	}
	writeTimeline(w, records)
	writeRSS(w, records)
	rest := total - busyTime(records)
	fmt.Fprintf(w, "trace-phases: unaccounted %d %.1f 0 0 0\n", rest.Milliseconds(), 100*float64(rest)/float64(total))
}
