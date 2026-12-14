package prof

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

var allocExactExtra = func() labeledExtra {
	x := allocExactExtraFor(0)
	x.Bind = func(o Options) labeledExtra { return allocExactExtraFor(o.AllocTestBudget) }
	return x
}()

func allocExactExtraFor(budget time.Duration) labeledExtra {
	return labeledExtra{
		Name:    "allocx",
		Enabled: allocExactOn,
		Helper:  func(pkgName string) []byte { return allocExactHelper(pkgName, budget) },
		Args:    allocExactArgs,
		Collect: collectAllocExact,
	}
}

func allocExactHelper(pkgName string, budget time.Duration) []byte {
	return isolateImports(fmt.Appendf(nil, allocExactHelperSource, pkgName, rate1CutMarker, max(budget.Milliseconds(), 0)))
}

func allocExactOn(o Options) bool { return !o.NoAlloc && !o.AllocFast && !o.Isolate }

func allocExactArgs(o Options, dir string, run int) []string {
	args := []string{"-test.memprofile=" + allocExactFile(dir, run), "-test.memprofilerate=1"}
	return args
}

func allocExactFile(dir string, run int) string {
	return filepath.Join(dir, "alloc."+strconv.Itoa(run)+".mem")
}

const harnessName = "(harness)"

const otherStacksRow = "(other stacks)"

// AllocStack is one stack row of a test's exact allocation; the rows sum to the test's total.
type AllocStack struct {
	Stack   string `json:"stack"`
	Bytes   int64  `json:"bytes"`
	Objects int64  `json:"objects"`
}

type exactRow struct{ bytes, objects int64 }

type exactBucket struct {
	exactRow
	rows   map[string]*exactRow
	stacks map[string]int64
}

func (b *exactBucket) add(rowKey, sizeKey string, bytes, objects int64) {
	b.bytes += bytes
	b.objects += objects
	if b.rows == nil {
		b.rows, b.stacks = map[string]*exactRow{}, map[string]int64{}
	}
	r := b.rows[rowKey]
	if r == nil {
		r = &exactRow{}
		b.rows[rowKey] = r
	}
	r.bytes += bytes
	r.objects += objects
	b.stacks[sizeKey] += bytes
}

type exactRun struct {
	owned   map[string]*exactBucket
	harness map[string]*exactRow
}

var exactSeriesByKey sync.Map

var exactCutByKey sync.Map

const (
	rate1CutMarker     = "vxprof-rate1-cut "
	defaultRate1Budget = time.Minute
	rate1CutReasonFmt  = "not measured: the test ran past the %s rate-1 budget, so the heap profile rate was lowered while it ran; its allocation is unknown"
)

const allocExactHelperSource = `package %[1]s

import (
	"flag"
	"runtime"
	"strconv"
	"sync"
	"time"
)

type vxprofRate1Gate interface {
	Begin(name string)
	End(name string) bool
}

type vxprofRate1State struct {
	mu       sync.Mutex
	budget   int64
	live     map[string]*time.Timer
	tripped  map[string]bool
	cut      map[string]bool
	degraded int
}

func (s *vxprofRate1State) String() string { return strconv.FormatInt(s.budget, 10) }

func (s *vxprofRate1State) Set(v string) (err error) {
	s.budget, err = strconv.ParseInt(v, 10, 64)
	return err
}

func (s *vxprofRate1State) trip(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.live[name]; !ok || s.tripped[name] {
		return
	}
	s.tripped[name] = true
	s.degraded++
	runtime.MemProfileRate = 512 * 1024
	for n := range s.live {
		s.cut[n] = true
	}
}

func (s *vxprofRate1State) Begin(name string) {
	if s.budget <= 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.degraded > 0 {
		s.cut[name] = true
	}
	s.live[name] = time.AfterFunc(time.Duration(s.budget)*time.Millisecond, func() { s.trip(name) })
}

func (s *vxprofRate1State) End(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	tm, ok := s.live[name]
	if !ok {
		return false
	}
	tm.Stop()
	delete(s.live, name)
	cut := s.cut[name]
	delete(s.cut, name)
	if s.tripped[name] {
		delete(s.tripped, name)
		if s.degraded--; s.degraded == 0 {
			runtime.MemProfileRate = 1
		}
	}
	return cut
}

func init() {
	const flagName = "vxprof.rate1budget_ms"
	if flag.Lookup(flagName) == nil {
		flag.Var(&vxprofRate1State{budget: %[3]d, live: map[string]*time.Timer{}, tripped: map[string]bool{}, cut: map[string]bool{}}, flagName, "")
	}
	gate := flag.Lookup(flagName).Value.(vxprofRate1Gate)
	vxprofStart = append(vxprofStart, gate.Begin)
	vxprofEnd = append(vxprofEnd, func(name string) {
		if gate.End(name) {
			vxprofRecord(vxprofErr, "\n%[2]s", name, 0, 0, 0, 0)
		}
	})
}
`

func parseRate1Cuts(output string) []string {
	var names []string
	for _, line := range strings.Split(output, "\n") {
		if name, ok := strings.CutPrefix(strings.TrimSpace(line), rate1CutMarker); ok && name != "" {
			names = append(names, name)
		}
	}
	return names
}

func ownerOfSample(p *Profile, s Sample, tests map[string]*TestProfile) (owner string, harness bool) {
	return frameOwner(p, s, tests), fromHarness(p, s)
}

func collectAllocExact(c *labeledCollect) error {
	path := allocExactFile(c.Dir, c.Run)
	p, err := readProfile(path)
	_ = os.Remove(path)
	if err != nil {
		return err
	}
	bi, oi := p.TypeIndex("alloc_space"), p.TypeIndex("alloc_objects")
	if bi < 0 || oi < 0 {
		return nil
	}
	run := splitExact(p, bi, oi, c.Tests)
	key := allocKey{c.Dir, "x"}
	if cuts := parseRate1Cuts(c.Output); len(cuts) > 0 {
		v, _ := exactCutByKey.LoadOrStore(key, &sync.Map{})
		for _, n := range cuts {
			v.(*sync.Map).Store(n, true)
		}
	}
	v, _ := exactSeriesByKey.LoadOrStore(key, &[]exactRun{})
	runs := v.(*[]exactRun)
	*runs = append(*runs, run)
	if c.Run != max(c.Options.Runs, 1)-1 {
		return nil
	}
	exactSeriesByKey.Delete(key)
	cuts, _ := exactCutByKey.LoadAndDelete(key)
	top := c.Options.TopN
	if top <= 0 {
		top = defaultTopN
	}
	for name, t := range c.Tests {
		applyExact(t, name, *runs, top)
		if cuts == nil {
			continue
		}
		if _, cut := cuts.(*sync.Map).Load(name); cut {
			clearExactAlloc(t, fmt.Sprintf(rate1CutReasonFmt, c.Options.AllocTestBudget))
		}
	}
	return nil
}

func clearExactAlloc(t *TestProfile, reason string) {
	t.AllocBytes, t.AllocObjects, t.AllocBytesMax, t.AllocObjectsMax = 0, 0, 0, 0
	t.AllocVaries, t.AllocCause, t.AllocStacks = false, "", nil
	t.AllocHarnessBytes, t.AllocHarnessObjs = 0, 0
	t.AllocExactSkipped = reason
}

func splitExact(p *Profile, bi, oi int, tests map[string]*TestProfile) exactRun {
	run := exactRun{owned: map[string]*exactBucket{}, harness: map[string]*exactRow{}}
	bucket := func(name string) *exactBucket {
		b := run.owned[name]
		if b == nil {
			b = &exactBucket{}
			run.owned[name] = b
		}
		return b
	}
	for _, s := range p.Samples {
		owner, harness := ownerOfSample(p, s, tests)
		bytes, objects := s.Values[bi], s.Values[oi]
		target := owner
		switch {
		case harness:
			target = harnessName
			if tests[harnessName] == nil {
				target = sharedName
			}
			if owner != "" {
				h := run.harness[owner]
				if h == nil {
					h = &exactRow{}
					run.harness[owner] = h
				}
				h.bytes += bytes
				h.objects += objects
			}
		case owner == "":
			target = sharedName
		}
		bucket(target).add(stackRow(p, s), stackKey(p, s, bytes), bytes, objects)
	}
	return run
}

func applyExact(t *TestProfile, name string, runs []exactRun, top int) {
	empty := &exactBucket{}
	at := func(i int) *exactBucket {
		if b := runs[i].owned[name]; b != nil {
			return b
		}
		return empty
	}
	best := 0
	for i := range runs {
		if b, o := at(i), at(best); b.bytes < o.bytes || b.bytes == o.bytes && b.objects < o.objects {
			best = i
		}
	}
	chosen := at(best)
	t.AllocBytes, t.AllocObjects = chosen.bytes, chosen.objects
	t.AllocRuns = len(runs)
	t.AllocVaries, t.AllocBytesMax, t.AllocObjectsMax = false, 0, 0
	t.AllocCause = ""
	var stacks []map[string]int64
	maxB, maxO := chosen.bytes, chosen.objects
	for i := range runs {
		b := at(i)
		stacks = append(stacks, b.stacks)
		maxB, maxO = max(maxB, b.bytes), max(maxO, b.objects)
		if b.bytes != chosen.bytes || b.objects != chosen.objects {
			t.AllocVaries = true
		}
	}
	if t.AllocVaries {
		t.AllocBytesMax, t.AllocObjectsMax = maxB, maxO
		t.AllocCause = variesCause(stacks)
	}
	t.AllocStacks = foldRows(chosen.rows, top)
	if h := runs[best].harness[name]; h != nil {
		t.AllocHarnessBytes, t.AllocHarnessObjs = h.bytes, h.objects
	}
}

func foldRows(rows map[string]*exactRow, top int) []AllocStack {
	out := make([]AllocStack, 0, len(rows))
	for k, r := range rows {
		out = append(out, AllocStack{Stack: k, Bytes: r.bytes, Objects: r.objects})
	}
	slices.SortFunc(out, func(a, b AllocStack) int {
		return cmp.Or(cmp.Compare(b.Bytes, a.Bytes), cmp.Compare(b.Objects, a.Objects), strings.Compare(a.Stack, b.Stack))
	})
	if len(out) <= top {
		return out
	}
	rest := AllocStack{Stack: otherStacksRow}
	for _, r := range out[top:] {
		rest.Bytes += r.Bytes
		rest.Objects += r.Objects
	}
	return append(out[:top], rest)
}

func stackRow(p *Profile, s Sample) string {
	var b strings.Builder
	n := 0
	for _, id := range s.LocationIDs {
		loc := locationByID(p, id)
		if loc == nil {
			continue
		}
		for _, l := range loc.Lines {
			if n == stackKeyFrames {
				return b.String()
			}
			if n > 0 {
				b.WriteString(" < ")
			}
			b.WriteString(functionName(p, l.FuncID))
			n++
		}
	}
	return b.String()
}

const stackKeyFrames = 6

func stackKey(p *Profile, s Sample, size int64) string {
	var b strings.Builder
	b.WriteString(strconv.FormatInt(size, 10))
	n := 0
	for _, id := range s.LocationIDs {
		loc := locationByID(p, id)
		if loc == nil {
			continue
		}
		for _, l := range loc.Lines {
			if n == stackKeyFrames {
				return b.String()
			}
			b.WriteString(" < ")
			b.WriteString(functionName(p, l.FuncID))
			n++
		}
	}
	return b.String()
}

var (
	poolFrames = regexp.MustCompile(`sync\.\(\*Pool\)|regexp\.(newBitState|newOnePassMachine|\(\*Regexp\)\.(doOnePass|backtrack|doExecute|get|put))|(^| < )fmt\.|crypto/tls|bufio\.`)
	lazyFrames = regexp.MustCompile(`internal/sync\.|sync\.\(\*(Once|Map)\)|testing\.\(\*matcher\)`)
)

func variesCause(runs []map[string]int64) string {
	keys := map[string]bool{}
	for _, r := range runs {
		for k := range r {
			keys[k] = true
		}
	}
	best, bestSpread := "", int64(-1)
	for k := range keys {
		lo, hi := int64(1<<62), int64(0)
		for _, r := range runs {
			lo, hi = min(lo, r[k]), max(hi, r[k])
		}
		if spread := hi - lo; spread > bestSpread || (spread == bestSpread && k < best) {
			best, bestSpread = k, spread
		}
	}
	if bestSpread <= 0 {
		return ""
	}
	class := "other"
	switch {
	case poolFrames.MatchString(best):
		class = "pool"
	case lazyFrames.MatchString(best):
		class = "lazy-init or map layout"
	case strings.HasPrefix(best, "16 ") || strings.HasPrefix(best, "8 "):
		class = "tiny block"
	}
	return class + ": " + best
}

func fromHarness(p *Profile, s Sample) bool {
	inParallel := false
	for _, id := range s.LocationIDs {
		loc := locationByID(p, id)
		if loc == nil {
			continue
		}
		for _, l := range loc.Lines {
			name := functionName(p, l.FuncID)
			switch {
			case name == "testing.(*T).Parallel":
				inParallel = true
			case strings.HasSuffix(name, ".vxprofParallel") && inParallel:
			case strings.Contains(name, ".vxprof") && !strings.Contains(name, "."+ownerPrefix):
				return true
			}
		}
	}
	return false
}
