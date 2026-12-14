package mutate

import (
	"cmp"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const topPackages = 3

var rssKinds = []struct {
	kind   string
	phases []string
}{
	{"go-list", []string{"go-list"}},
	{"test-build", []string{"build-schemata", "build-cover"}},
	{"oracle-rebuild", []string{"oracle-rebuild"}},
	{"baseline-run", []string{"list-tests", "coverage-runs", "inproc-timing", "baseline-run"}},
	{"reduce-run", []string{"reduce-run"}},
	{"mutant-run", []string{"mutant-runs"}},
	{"prune-verify-run", []string{"prune-verify"}},
}

type rssStat struct {
	kind       string
	procs      int
	maxRSS     int64
	concurrent int64
	top        []rssPackage
}

type rssPackage struct {
	dir string
	rss int64
}

func rssStats(records []traceRecord) []rssStat {
	var out []rssStat
	for _, k := range rssKinds {
		var rs []traceRecord
		for _, r := range records {
			if slices.Contains(k.phases, r.phase) && r.rss > 0 {
				rs = append(rs, r)
			}
		}
		if len(rs) == 0 {
			continue
		}
		out = append(out, rssStat{kind: k.kind, procs: len(rs), maxRSS: maxRSS(rs), concurrent: concurrentRSS(rs), top: topByDir(rs)})
	}
	all := slices.DeleteFunc(slices.Clone(records), func(r traceRecord) bool { return r.rss == 0 })
	if len(all) > 0 {
		out = append(out, rssStat{kind: "all-children", procs: len(all), maxRSS: maxRSS(all), concurrent: concurrentRSS(all), top: topByDir(all)})
	}
	return out
}

func maxRSS(rs []traceRecord) int64 {
	var m int64
	for _, r := range rs {
		m = max(m, r.rss)
	}
	return m
}

type rssEdge struct {
	at    time.Time
	delta int64
}

func concurrentRSS(rs []traceRecord) int64 {
	edges := make([]rssEdge, 0, 2*len(rs))
	for _, r := range rs {
		edges = append(edges, rssEdge{r.start, r.rss}, rssEdge{r.end, -r.rss})
	}
	slices.SortFunc(edges, func(a, b rssEdge) int {
		if c := a.at.Compare(b.at); c != 0 {
			return c
		}
		return cmp.Compare(a.delta, b.delta)
	})
	var cur, peak int64
	for _, e := range edges {
		cur += e.delta
		peak = max(peak, cur)
	}
	return peak
}

func topByDir(rs []traceRecord) []rssPackage {
	by := map[string]int64{}
	for _, r := range rs {
		by[r.dir] = max(by[r.dir], r.rss)
	}
	var out []rssPackage
	for dir, rss := range by {
		out = append(out, rssPackage{dir, rss})
	}
	slices.SortFunc(out, func(a, b rssPackage) int {
		if c := cmp.Compare(b.rss, a.rss); c != 0 {
			return c
		}
		return strings.Compare(a.dir, b.dir)
	})
	return out[:min(len(out), topPackages)]
}

func relDir(dir string) string {
	wd, err := os.Getwd()
	if err != nil {
		return dir
	}
	rel, err := filepath.Rel(wd, dir)
	if err != nil || strings.HasPrefix(rel, "..") {
		return dir
	}
	return rel
}

func writeRSS(w io.Writer, records []traceRecord) {
	for _, st := range rssStats(records) {
		var tops []string
		for _, p := range st.top {
			tops = append(tops, fmt.Sprintf("%s=%.1f", relDir(p.dir), mib(p.rss)))
		}
		fmt.Fprintf(w, "trace-rss: %s procs=%d max_mib=%.1f concurrent_upper_mib=%.1f top=%s\n", st.kind, st.procs, mib(st.maxRSS), mib(st.concurrent), strings.Join(tops, ","))
	}
}

func mib(b int64) float64 {
	return float64(b) / (1 << 20)
}
