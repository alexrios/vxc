package mutate

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/engine"
)

func (p *pkgRun) schedule(n int, unsafe func(i int) bool, run func(i int) (confirm bool)) {
	var safe, serial []int
	for i := range n {
		if p.opts.Jobs > 1 && !unsafe(i) {
			safe = append(safe, i)
		} else {
			serial = append(serial, i)
		}
	}
	var mu sync.Mutex
	var again []int
	parallel(p.opts.Jobs, len(safe), func(k int) {
		if run(safe[k]) {
			mu.Lock()
			again = append(again, safe[k])
			mu.Unlock()
		}
	})
	for _, i := range append(serial, again...) {
		run(i)
	}
}

func (m *modRun) anyUnsafe(ids []testID) bool {
	for _, id := range ids {
		if m.unsafe[id] {
			return true
		}
	}
	return false
}

func (m *modRun) scratchDir(jobs int) (string, func()) {
	if jobs <= 1 {
		return "", func() {}
	}
	dir := filepath.Join(m.dir, "scratch", strconv.FormatInt(m.scratch.Add(1), 10))
	if os.MkdirAll(dir, 0o755) != nil {
		return "", func() {}
	}
	return dir, func() { os.RemoveAll(dir) }
}

const probeRounds = 3

func (p *pkgRun) probeConcurrency(ctx context.Context) {
	if p.opts.Jobs <= 1 || len(p.infos) == 0 {
		return
	}
	var sum time.Duration
	for _, in := range p.infos {
		sum += in.Proc
	}
	limit := max(30*time.Second, 20*(p.overhead+sum))
	concurrent := p.probeBinary(ctx, limit, p.opts.Jobs, "-test.count=2")
	if len(concurrent.names) == 0 && !concurrent.opaque {
		return
	}
	if concurrent.opaque {
		p.markUnsafe(nil)
		return
	}
	alone := p.probeBinary(ctx, limit, 1, "-test.count=2")
	if alone.opaque {
		p.markUnsafe(concurrent.list())
		return
	}
	var candidates []string
	for _, n := range concurrent.list() {
		if alone.names[n] {
			candidates = append(candidates, n)
		}
	}
	var single probeOutcome
	if len(candidates) > 0 {
		single = p.probeRounds(ctx, limit, candidates)
	}
	if single.opaque {
		p.markUnsafe(concurrent.list())
		return
	}
	unsafe, released := classifyUnsafe(concurrent.list(), alone.list(), single.list())
	traceNote(fmt.Sprintf("probe: %d of %d tests unsafe, %d released (fail only when repeated in one process)", len(unsafe), len(p.infos), len(released)))
	if len(unsafe) > 0 {
		p.markUnsafe(unsafe)
	}
}

func classifyUnsafe(concurrent, alone, single []string) (unsafe, released []string) {
	for _, n := range concurrent {
		switch {
		case !slices.Contains(alone, n), slices.Contains(single, n):
			unsafe = append(unsafe, n)
		default:
			released = append(released, n)
		}
	}
	return slices.Compact(unsafe), released
}

type probeOutcome struct {
	names  map[string]bool
	opaque bool
}

func (o probeOutcome) list() []string {
	return slices.Sorted(maps.Keys(o.names))
}

func (p *pkgRun) probeRounds(ctx context.Context, limit time.Duration, names []string) probeOutcome {
	out := probeOutcome{names: map[string]bool{}}
	for range probeRounds {
		round := p.probeBinary(ctx, limit, p.opts.Jobs, "-test.count=1", "-test.run", quoteNames(names))
		if round.opaque {
			return round
		}
		for n := range round.names {
			out.names[n] = true
		}
	}
	return out
}

func (p *pkgRun) probeBinary(ctx context.Context, limit time.Duration, copies int, args ...string) probeOutcome {
	results := make([]cmdResult, copies)
	var wg sync.WaitGroup
	for k := range results {
		wg.Go(func() {
			results[k] = runBinary(ctx, p.pkg.Dir, childEnv(p.opts.Env, engine.MutantEnv+"=0"), limit, p.mutBinary, args...)
		})
	}
	wg.Wait()
	out := probeOutcome{names: map[string]bool{}}
	for _, res := range results {
		if res.Err == nil && !res.Failed && !res.TimedOut {
			continue
		}
		names := failedTopLevel(res.Out)
		if len(names) == 0 {
			out.opaque = true
		}
		for _, n := range names {
			out.names[n] = true
		}
	}
	return out
}

func failedTopLevel(out []byte) []string {
	var names []string
	for _, m := range failLine.FindAllSubmatch(out, -1) {
		name, _, _ := strings.Cut(string(m[1]), "/")
		names = append(names, name)
	}
	return names
}

func (p *pkgRun) markUnsafe(names []string) {
	if p.mod.unsafe == nil {
		p.mod.unsafe = map[testID]bool{}
	}
	if len(names) == 0 {
		for _, in := range p.infos {
			p.mod.unsafe[testID{Pkg: p.pkg.ImportPath, Name: in.Name}] = true
		}
		return
	}
	for _, n := range names {
		p.mod.unsafe[testID{Pkg: p.pkg.ImportPath, Name: n}] = true
	}
}
