package prof

import (
	"context"
	"strconv"
	"strings"
	"time"
)

const stableTimeMarker = "vxprof-stable-time "

// StableProcess times one stable-allocation process: its wall and the harness's own init, GC settle and profile read time.
type StableProcess struct {
	Stage    int     `json:"stage"`
	Heavy    bool    `json:"heavy,omitempty"`
	Tests    int     `json:"tests"`
	Count    int     `json:"count"`
	WallMS   float64 `json:"wall_ms"`
	InitMS   float64 `json:"init_ms"`
	SettleMS float64 `json:"settle_ms"`
	ReadMS   float64 `json:"read_ms"`
	Passes   int     `json:"passes"`
}

// PackageTiming is where the wall of one package went: build and link, the exact run, every stable process, and the whole.
type PackageTiming struct {
	Package  string          `json:"package"`
	BuildMS  float64         `json:"build_ms"`
	ExactMS  float64         `json:"exact_ms"`
	StableMS float64         `json:"stable_ms"`
	NativeMS float64         `json:"native_ms,omitempty"`
	TotalMS  float64         `json:"total_ms"`
	Stable   []StableProcess `json:"stable,omitempty"`

	start time.Time
	g     *gates
}

func startTiming(ctx context.Context, pkg string) *PackageTiming {
	g, _ := ctx.Value(gatesKey{}).(*gates)
	return &PackageTiming{Package: pkg, start: clock(), g: g}
}

func (t *PackageTiming) finish() {
	t.TotalMS = ms(clock().Sub(t.start))
	if t.g != nil {
		t.g.mu.Lock()
		t.g.timings = append(t.g.timings, *t)
		t.g.mu.Unlock()
	}
}

func parseStableTime(output string) (p StableProcess) {
	for _, line := range strings.Split(output, "\n") {
		rest, ok := strings.CutPrefix(line, stableTimeMarker)
		if !ok {
			continue
		}
		f := strings.Fields(rest)
		if len(f) != 4 {
			continue
		}
		v := make([]int64, 4)
		for i := range f {
			v[i], _ = strconv.ParseInt(f[i], 10, 64)
		}
		p.InitMS, p.SettleMS, p.ReadMS, p.Passes = float64(v[0])/1000, float64(v[1])/1000, float64(v[2])/1000, int(v[3])
	}
	return p
}
