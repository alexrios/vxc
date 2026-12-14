package mutate

import (
	"fmt"
	"io"
	"slices"
	"time"
)

type laneSegment struct {
	from, to time.Time
	busy     int
}

func laneSegments(procs []traceRecord) []laneSegment {
	type edge struct {
		at    time.Time
		delta int
	}
	var edges []edge
	for _, r := range procs {
		edges = append(edges, edge{r.start, 1}, edge{r.end, -1})
	}
	slices.SortStableFunc(edges, func(a, b edge) int { return a.at.Compare(b.at) })
	var out []laneSegment
	busy := 0
	for i, e := range edges {
		busy += e.delta
		if i+1 < len(edges) && edges[i+1].at.After(e.at) {
			out = append(out, laneSegment{from: e.at, to: edges[i+1].at, busy: busy})
		}
	}
	return out
}

func overlapOf(s0, s1, g0, g1 time.Time) time.Duration {
	lo, hi := s0, s1
	if g0.After(lo) {
		lo = g0
	}
	if g1.Before(hi) {
		hi = g1
	}
	return max(0, hi.Sub(lo))
}

func writeTimeline(w io.Writer, records []traceRecord) {
	var procs, spans []traceRecord
	for _, r := range records {
		if r.span {
			spans = append(spans, r)
		} else {
			procs = append(procs, r)
		}
	}
	if len(spans) == 0 || len(procs) == 0 {
		return
	}
	began := tracer.began
	segs := laneSegments(procs)
	slices.SortStableFunc(spans, func(a, b traceRecord) int { return a.start.Compare(b.start) })
	fmt.Fprintln(w, "trace-timeline: span start_ms end_ms mean_busy ms_below4 ms_idle")
	for _, sp := range spans {
		var weighted, below, idle time.Duration
		for _, sg := range segs {
			o := overlapOf(sp.start, sp.end, sg.from, sg.to)
			weighted += o * time.Duration(sg.busy)
			if sg.busy < 4 {
				below += o
			}
		}
		idle = sp.end.Sub(sp.start) - busyTimeWithin(segs, sp)
		dur := max(sp.end.Sub(sp.start), 1)
		fmt.Fprintf(w, "trace-timeline: %s %d %d %.2f %d %d\n", sp.phase, sp.start.Sub(began).Milliseconds(), sp.end.Sub(began).Milliseconds(), float64(weighted)/float64(dur), (below + idle).Milliseconds(), idle.Milliseconds())
	}
	for _, ph := range []string{"standalone-build", "standalone-vote"} {
		var rs []traceRecord
		for _, r := range procs {
			if r.phase == ph {
				rs = append(rs, r)
			}
		}
		if len(rs) == 0 {
			continue
		}
		first, last := rs[0].start, rs[0].end
		for _, r := range rs {
			if r.start.Before(first) {
				first = r.start
			}
			if r.end.After(last) {
				last = r.end
			}
		}
		fmt.Fprintf(w, "trace-timeline: %s %d %d procs=%d\n", ph, first.Sub(began).Milliseconds(), last.Sub(began).Milliseconds(), len(rs))
	}
}

func busyTimeWithin(segs []laneSegment, sp traceRecord) time.Duration {
	var total time.Duration
	for _, sg := range segs {
		if sg.busy > 0 {
			total += overlapOf(sp.start, sp.end, sg.from, sg.to)
		}
	}
	return total
}
