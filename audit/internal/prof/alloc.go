package prof

import (
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/versatile-sh/vxc/audit/internal/stats"
)

const allocMarker = "vxprof-alloc "

const allocHelperSource = `package %s

import (
	"os"
	"runtime"
	"runtime/metrics"
)

var vxprofAllocMem runtime.MemStats

var vxprofAllocBase [2]uint64

var vxprofAllocGCs uint32

var vxprofAllocTiny = []metrics.Sample{{Name: "/gc/heap/tiny/allocs:objects"}}

func vxprofAllocRead() (uint64, uint64) {
	runtime.ReadMemStats(&vxprofAllocMem)
	metrics.Read(vxprofAllocTiny)
	return vxprofAllocMem.TotalAlloc, vxprofAllocMem.Mallocs - vxprofAllocTiny[0].Value.Uint64()
}

func vxprofAllocDelta(now, base uint64) uint64 {
	if now < base {
		return 0
	}
	return now - base
}

func init() {
	vxprofStart = append(vxprofStart, func(string) {
		runtime.GC()
		runtime.GC()
		vxprofAllocBase[0], vxprofAllocBase[1] = vxprofAllocRead()
		vxprofAllocGCs = vxprofAllocMem.NumGC
	})
	vxprofEnd = append(vxprofEnd, func(name string) {
		b, o := vxprofAllocRead()
		vxprofRecord(os.Stderr, "\n%s", name, 3, int64(vxprofAllocDelta(b, vxprofAllocBase[0])), int64(vxprofAllocDelta(o, vxprofAllocBase[1])), int64(vxprofAllocDelta(uint64(vxprofAllocMem.NumGC), uint64(vxprofAllocGCs))))
	})
}
`

var allocExtra = labeledExtra{
	Name:    "alloc",
	Enabled: func(o Options) bool { return !o.NoAlloc && o.AllocFast },
	Helper: func(pkgName string) []byte {
		return isolateImports(fmt.Appendf(nil, allocHelperSource, pkgName, allocMarker))
	},
	Args:    allocArgs,
	Collect: collectAlloc,
}

func allocArgs(o Options, _ string, _ int) []string {
	if o.Block || o.Mutex {
		return nil
	}
	return []string{"-test.parallel=1"}
}

type allocKey struct{ dir, name string }

type allocSeries struct {
	bytes, objects []float64
	approx         bool
	gcs            int64
	why            string
	risky          string
	procs          int
	trace          []StableSample
	stages         []int
}

var allocSeriesByKey sync.Map

func parseAllocOutput(out string) (bytes, objects map[string]int64, parallel map[string]bool, gcs map[string]int64) {
	bytes, objects, parallel, gcs = map[string]int64{}, map[string]int64{}, map[string]bool{}, map[string]int64{}
	for _, line := range strings.Split(out, "\n") {
		if name, ok := strings.CutPrefix(line, "=== PAUSE "); ok {
			parallel[strings.TrimSpace(name)] = true
			continue
		}
		rest, ok := strings.CutPrefix(line, allocMarker)
		if !ok {
			continue
		}
		f := strings.Fields(rest)
		if len(f) != 3 && len(f) != 4 {
			continue
		}
		b, errB := strconv.ParseInt(f[1], 10, 64)
		o, errO := strconv.ParseInt(f[2], 10, 64)
		if errB != nil || errO != nil {
			continue
		}
		bytes[f[0]] += b
		objects[f[0]] += o
		if len(f) == 4 {
			if g, err := strconv.ParseInt(f[3], 10, 64); err == nil {
				gcs[f[0]] += g
			}
		}
	}
	return bytes, objects, parallel, gcs
}

func collectAlloc(c *labeledCollect) error {
	bytes, objects, parallel, gcs := parseAllocOutput(c.Output)
	repeat := float64(max(c.Options.Repeat, 1))
	last := c.Run == max(c.Options.Runs, 1)-1
	for name, t := range c.Tests {
		key := allocKey{c.Dir, name}
		v, _ := allocSeriesByKey.LoadOrStore(key, &allocSeries{})
		s := v.(*allocSeries)
		if n, ok := bytes[name]; ok {
			s.bytes = append(s.bytes, float64(n)/repeat)
			s.objects = append(s.objects, float64(objects[name])/repeat)
		}
		s.approx = s.approx || (parallel[name] && (c.Options.Block || c.Options.Mutex))
		s.gcs = max(s.gcs, gcs[name])
		if last {
			s.apply(t)
			allocSeriesByKey.Delete(key)
		}
	}
	return nil
}

func (s *allocSeries) apply(t *TestProfile) {
	if len(s.bytes) == 0 {
		return
	}
	t.AllocBytes = int64(stats.Median(s.bytes))
	t.AllocObjects = int64(stats.Median(s.objects))
	t.AllocApprox = s.approx
	t.AllocGCs = s.gcs
}
