package prof

import (
	"context"
	"github.com/versatile-sh/vxc/audit/internal/hostenv"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
)

type gates struct {
	build, run, exact, stable chan struct{}
	exactCPUs, stableCPUs     string
	mu                        sync.Mutex
	timings                   []PackageTiming
}

type gatesKey struct{}

func newGates(o Options) *gates {
	g := &gates{
		build: make(chan struct{}, min(max(o.Jobs, 2), max(runtime.NumCPU(), 2))),
		run:   make(chan struct{}, o.Jobs),
	}
	if allocExactOn(o) {
		g.exact = make(chan struct{}, 1)
		g.exactCPUs, g.stableCPUs, g.stable = splitCPUs(allowedCPUs())
	}
	return g
}

func withGates(ctx context.Context, g *gates) context.Context {
	return context.WithValue(ctx, gatesKey{}, g)
}

func hold(ctx context.Context, pick func(*gates) chan struct{}) func() {
	g, _ := ctx.Value(gatesKey{}).(*gates)
	if g == nil || pick(g) == nil {
		return func() {}
	}
	ch := pick(g)
	select {
	case ch <- struct{}{}:
		return sync.OnceFunc(func() { <-ch })
	case <-ctx.Done():
		return func() {}
	}
}

func holdBuild(ctx context.Context) func() {
	return hold(ctx, func(g *gates) chan struct{} { return g.build })
}

func holdRun(ctx context.Context) func() {
	return hold(ctx, func(g *gates) chan struct{} { return g.run })
}

func holdExact(ctx context.Context) func() {
	return hold(ctx, func(g *gates) chan struct{} { return g.exact })
}

func allowedCPUs() []int {
	data, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return nil
	}
	for _, line := range strings.Split(string(data), "\n") {
		list, ok := strings.CutPrefix(line, "Cpus_allowed_list:")
		if !ok {
			continue
		}
		var out []int
		for _, part := range strings.Split(strings.TrimSpace(list), ",") {
			lo, hi, isRange := strings.Cut(part, "-")
			a, err1 := strconv.Atoi(lo)
			b := a
			var err2 error
			if isRange {
				b, err2 = strconv.Atoi(hi)
			}
			if err1 != nil || err2 != nil {
				return nil
			}
			for c := a; c <= b; c++ {
				out = append(out, c)
			}
		}
		return out
	}
	return nil
}

func joinCPUs(cpus []int) string {
	parts := make([]string, len(cpus))
	for i, c := range cpus {
		parts[i] = strconv.Itoa(c)
	}
	return strings.Join(parts, ",")
}

func splitCPUs(cpus []int) (exact, stable string, gate chan struct{}) {
	if len(cpus) < 2 {
		return "", "", nil
	}
	half := (len(cpus) + 1) / 2
	return joinCPUs(cpus[:half]), joinCPUs(cpus[half:]), make(chan struct{}, len(cpus)-half)
}

func cpusFor(ctx context.Context, stable bool) string {
	g, _ := ctx.Value(gatesKey{}).(*gates)
	if g == nil {
		return ""
	}
	if stable {
		return g.stableCPUs
	}
	return g.exactCPUs
}

func holdStable(ctx context.Context) func() {
	if g, _ := ctx.Value(gatesKey{}).(*gates); g != nil && g.stable == nil {
		return holdRun(ctx)
	}
	return hold(ctx, func(g *gates) chan struct{} { return g.stable })
}

func exactEnv(ctx context.Context) []string {
	if cpusFor(ctx, false) == "" || hostenv.From(ctx).Get("GOMAXPROCS") != "" {
		return nil
	}
	return []string{"GOMAXPROCS=" + strconv.Itoa(len(allowedCPUs()))}
}
