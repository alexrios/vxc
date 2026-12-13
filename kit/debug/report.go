package debug

import (
	"fmt"
	"io"
	"math"
	"runtime"
	"runtime/metrics"
	"time"
)

// CounterRow is one non-zero counter of a report.
type CounterRow struct {
	Name string `json:"name"`
	Sum  int64  `json:"sum"`
	Max  int64  `json:"max"`
}

// SpanRow is one recorded span of a report.
type SpanRow struct {
	Name   string  `json:"name"`
	Count  int64   `json:"count"`
	TotalS float64 `json:"total_s"`
	MaxS   float64 `json:"max_s"`
}

// ReportSchema is the schema string of report.json.
const ReportSchema = "vxc.debug.report/1"

// Report is the snapshot of one run: time, CPU, memory, runtime settings, counters and spans.
type Report struct {
	Schema       string       `json:"schema"`
	WallS        float64      `json:"wall_s"`
	CPUSelfS     float64      `json:"cpu_self_s"`
	CPUChildrenS float64      `json:"cpu_children_s"`
	RSSSelfB     int64        `json:"peak_rss_self_bytes"`
	RSSChildrenB int64        `json:"peak_rss_children_bytes"`
	AllocBytes   uint64       `json:"alloc_bytes"`
	AllocObjects uint64       `json:"alloc_objects"`
	GCCycles     uint64       `json:"gc_cycles"`
	GOMAXPROCS   int          `json:"gomaxprocs"`
	GOGC         int64        `json:"gogc_percent"`
	GOMEMLIMIT   int64        `json:"gomemlimit_bytes"`
	Counters     []CounterRow `json:"counters"`
	Spans        []SpanRow    `json:"spans"`
}

var began time.Time

func snapshot() Report {
	samples := []metrics.Sample{
		{Name: "/gc/heap/allocs:bytes"},
		{Name: "/gc/heap/allocs:objects"},
		{Name: "/gc/cycles/total:gc-cycles"},
		{Name: "/gc/gogc:percent"},
		{Name: "/gc/gomemlimit:bytes"},
	}
	metrics.Read(samples)
	u := func(i int) uint64 {
		if samples[i].Value.Kind() == metrics.KindUint64 {
			return samples[i].Value.Uint64()
		}
		return 0
	}
	self, children := usage()
	return Report{
		Schema:       ReportSchema,
		WallS:        since(began).Seconds(),
		CPUSelfS:     self.cpu,
		CPUChildrenS: children.cpu,
		RSSSelfB:     self.rss,
		RSSChildrenB: children.rss,
		AllocBytes:   u(0),
		AllocObjects: u(1),
		GCCycles:     u(2),
		GOMAXPROCS:   runtime.GOMAXPROCS(0),
		GOGC:         int64(u(3)),
		GOMEMLIMIT:   int64(u(4)),
		Counters:     counterRows(),
		Spans:        spanRows(),
	}
}

func (r Report) print(w io.Writer) {
	limit := "off"
	if r.GOMEMLIMIT != math.MaxInt64 {
		limit = fmt.Sprintf("%d MiB", r.GOMEMLIMIT>>20)
	}
	fmt.Fprintf(w, "vxc debug\n  wall %.3fs  cpu self %.3fs  cpu children %.3fs\n", r.WallS, r.CPUSelfS, r.CPUChildrenS)
	fmt.Fprintf(w, "  peak rss self %d MiB  children %d MiB\n", r.RSSSelfB>>20, r.RSSChildrenB>>20)
	fmt.Fprintf(w, "  allocs %d MiB in %d objects  gc cycles %d\n", r.AllocBytes>>20, r.AllocObjects, r.GCCycles)
	fmt.Fprintf(w, "  GOMAXPROCS %d  GOGC %d  GOMEMLIMIT %s\n", r.GOMAXPROCS, r.GOGC, limit)
	for _, c := range r.Counters {
		fmt.Fprintf(w, "  counter %-28s sum %d  max %d\n", c.Name, c.Sum, c.Max)
	}
	for _, s := range r.Spans {
		fmt.Fprintf(w, "  span    %-28s n %d  total %.3fs  max %.3fs\n", s.Name, s.Count, s.TotalS, s.MaxS)
	}
}
