package prof

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/versatile-sh/vxc/audit/internal/golist"
)

const (
	stableMarker    = "vxprof-stable "
	stableWhyMarker = "vxprof-stable-why "
	stableEnv       = "VXPROF_STABLE"
	stableBudgetEnv = "VXPROF_STABLE_BUDGET"
	stableSeriesEnv = "VXPROF_STABLE_SERIES"
	stableProcesses = 2

	stableFirstCount = 3
	stableNextCount  = 3
	stableMoreCount  = 6
	stableHeavyCount = 3
	stableMoreHeavy  = 4
	stableStages     = 3
	stableMinSamples = 4

	stableSkipObjects  = 250000
	stableSingleObject = 25000
	stableSlowWallMS   = 500
	stableBudgetSecs   = 300
)

var stableBudget = stableBudgetSecs

const allocStableHelperSource = `package %[1]s

import (
	"os"
	"runtime"
	"runtime/metrics"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"
)

type vxprofStack [32]uintptr

type vxprofCount struct{ b, o int64 }

type vxprofHit struct {
	name string
	st   vxprofStack
	d    vxprofCount
}

type vxprofPass struct {
	b, o, gcs int64
	stacks    map[string]vxprofCount
}

var vxprofCycles = []metrics.Sample{{Name: "/gc/cycles/total:gc-cycles"}}

func vxprofCycleNow() int64 {
	metrics.Read(vxprofCycles)
	return int64(vxprofCycles[0].Value.Uint64())
}

func vxprofRead(buf []runtime.MemProfileRecord) []runtime.MemProfileRecord {
	for {
		n, ok := runtime.MemProfile(buf[:cap(buf)], true)
		if ok {
			return buf[:n]
		}
		buf = make([]runtime.MemProfileRecord, n+n/4+64)
	}
}

func vxprofSettle() {
	runtime.GC()
	runtime.GC()
}

var vxprofTiny *byte

func vxprofFill() {
	for range 16 {
		p := new(byte)
		vxprofTiny = p
		if uintptr(unsafe.Pointer(p))&15 == 15 {
			return
		}
	}
}

func vxprofDelta(base, cur []runtime.MemProfileRecord, visit func(st vxprofStack, c vxprofCount)) {
	shift := len(cur) - len(base)
	aligned := shift >= 0
	for i := 0; aligned && i < len(base); i++ {
		aligned = base[i].Stack0 == cur[i+shift].Stack0
	}
	var byStack map[vxprofStack]vxprofCount
	if !aligned {
		byStack = make(map[vxprofStack]vxprofCount, len(base))
		for i := range base {
			c := byStack[base[i].Stack0]
			byStack[base[i].Stack0] = vxprofCount{c.b + base[i].AllocBytes, c.o + base[i].AllocObjects}
		}
	}
	for i := range cur {
		var old vxprofCount
		if aligned {
			if i >= shift {
				old = vxprofCount{base[i-shift].AllocBytes, base[i-shift].AllocObjects}
			}
		} else {
			old = byStack[cur[i].Stack0]
		}
		if d := (vxprofCount{cur[i].AllocBytes - old.b, cur[i].AllocObjects - old.o}); d.o != 0 {
			visit(cur[i].Stack0, d)
		}
	}
}

func vxprofHead(f string) string {
	if strings.ContainsRune(f, '(') {
		return ""
	}
	f = f[strings.LastIndex(f, "/")+1:]
	i := strings.Index(f, ".")
	if i < 0 {
		return ""
	}
	f = f[i+1:]
	if j := strings.IndexAny(f, ".-"); j >= 0 {
		f = f[:j]
	}
	return strings.TrimPrefix(f, "vxprofOwner_")
}

var vxprofPCs = map[uintptr][]string{}

func vxprofFuncs(st vxprofStack) []string {
	var fns []string
	for _, pc := range st {
		if pc == 0 {
			break
		}
		names, ok := vxprofPCs[pc]
		if !ok {
			frames := runtime.CallersFrames([]uintptr{pc})
			for {
				f, more := frames.Next()
				if f.Function != "" {
					names = append(names, f.Function)
				}
				if !more {
					break
				}
			}
			vxprofPCs[pc] = names
		}
		fns = append(fns, names...)
	}
	return fns
}

func vxprofRandom(st vxprofStack) string {
	var callback, slice bool
	for _, fn := range vxprofFuncs(st) {
		for _, m := range [...]string{"os.nextRandom", "os.MkdirTemp", "os.CreateTemp", "math/rand", "crypto/rand", "cmp/internal/diff.Difference"} {
			if strings.Contains(fn, m) {
				return fn[strings.LastIndex(fn, "/")+1:]
			}
		}
		if strings.Contains(fn, "internal/sync.(*HashTrieMap[") {
			for _, m := range [...]string{").Swap", ").LoadOrStore", ").expand"} {
				if strings.HasSuffix(fn, m) {
					return "sync.HashTrieMap" + m
				}
			}
		}
		if strings.Contains(fn, "cmp.(*state).callTTBFunc") {
			callback = true
		}
		if strings.Contains(fn, "cmp.(*state).compareSlice") {
			slice = true
		}
	}
	if slice && callback {
		return "cmp.callTTBFunc<compareSlice"
	}
	return ""
}

func vxprofTiming(st vxprofStack) string {
	for _, fn := range vxprofFuncs(st) {
		for _, m := range [...]string{"runtime.acquireSudog", "runtime.newproc1", "runtime.malg", "(*outputWriter).write", "time.AfterFunc", "time.NewTimer", "time.NewTicker", "time.(*Timer)"} {
			if strings.Contains(fn, m) {
				return fn[strings.LastIndex(fn, "/")+1:]
			}
		}
	}
	return ""
}

func vxprofRuntimeCache(st vxprofStack) bool {
	for _, fn := range vxprofFuncs(st) {
		if fn == "runtime.buildTypeAssertCache" || fn == "runtime.buildInterfaceSwitchCache" {
			return true
		}
	}
	return false
}

func vxprofChain(st vxprofStack, name string) (string, bool) {
	fns := vxprofFuncs(st)
	own := -1
	for i, fn := range fns {
		if strings.Contains(fn, ".vxprof") && !strings.Contains(fn, ".vxprofOwner_") {
			return "", false
		}
		if vxprofHead(fn) == name {
			own = i
		}
	}
	if own < 0 || own > 0 && strings.HasPrefix(fns[own-1], "testing.") {
		return "", false
	}
	end := own + 1
	if end > 4 {
		end = 4
	}
	return strings.Join(fns[:end], "<"), true
}

func vxprofWhy(passes []vxprofPass) (string, string) {
	var gcs int64
	for _, p := range passes {
		gcs = max(gcs, p.gcs)
	}
	keys := map[string]bool{}
	for _, p := range passes {
		for k := range p.stacks {
			keys[k] = true
		}
	}
	best, span, tiny := "", int64(-1), true
	for k := range keys {
		lb, hb := passes[0].stacks[k].b, passes[0].stacks[k].b
		lo, ho := passes[0].stacks[k].o, passes[0].stacks[k].o
		for _, p := range passes {
			c := p.stacks[k]
			if c.b < lb {
				lb = c.b
			}
			if c.b > hb {
				hb = c.b
			}
			if c.o < lo {
				lo = c.o
			}
			if c.o > ho {
				ho = c.o
			}
		}
		if lb == hb && lo == ho {
			continue
		}
		if hb-lb != 16*(ho-lo) {
			tiny = false
		}
		if d := hb - lb; d > span || d == span && k < best {
			best, span = k, d
		}
	}
	if best == "" {
		return "", ""
	}
	if tiny {
		return "tiny", best
	}
	if gcs > 0 {
		return "gc", best
	}
	return "timing", best
}

func init() {
	if os.Getenv(%[2]q) == "" {
		return
	}
	vxprofSerial = true
	runtime.GOMAXPROCS(1)
	runtime.MemProfileRate = 0
	wantPasses := func() int {
		for _, a := range os.Args {
			if v, ok := strings.CutPrefix(a, "-test.count="); ok {
				if n, err := strconv.Atoi(v); err == nil && n > 1 {
					return n - 1
				}
			}
		}
		return %[3]d
	}
	budget := func() time.Duration {
		n, _ := strconv.Atoi(os.Getenv(%[6]q))
		return time.Duration(n) * time.Second
	}()
	initAt := time.Now()
	var initDur, settleDur, readDur time.Duration
	var began, passBegan time.Time
	var lastPass time.Duration
	var nPasses int
	report := func() {
		micro := func(d time.Duration) string { return strconv.FormatInt(d.Microseconds(), 10) }
		os.Stderr.WriteString("\n%[7]s" + micro(initDur) + " " + micro(settleDur) + " " + micro(readDur) + " " + strconv.Itoa(nPasses) + "\n")
	}
	var mu sync.Mutex
	seen := map[string]bool{}
	var order, ran []string
	var base, cur []runtime.MemProfileRecord
	var hits []vxprofHit
	var prev string
	var openCycles int64
	cycles := map[string]int64{}
	passes := map[string][]vxprofPass{}
	rnd := map[string]string{}
	risk := map[string]string{}
	called := map[string]bool{}
	settle := func() {
		t := time.Now()
		vxprofSettle()
		settleDur += time.Since(t)
	}
	collect := func(now int64) {
		t := time.Now()
		defer func() { readDur += time.Since(t) }()
		cur = vxprofRead(cur[:0])
		if prev != "" {
			name := prev
			cycles[name] = now - openCycles
			vxprofDelta(base, cur, func(st vxprofStack, d vxprofCount) {
				hits = append(hits, vxprofHit{name, st, d})
			})
			ran = append(ran, name)
		}
		base, cur = cur, base
	}
	emit := func(name string) {
		for _, p := range passes[name] {
			vxprofRecord(os.Stderr, "\n%[4]s", name, 3, p.b, p.o, p.gcs)
		}
		kind, key := vxprofWhy(passes[name])
		if r := rnd[name]; kind == "" && r != "" {
			kind, key = "random", r
		}
		delete(rnd, name)
		if called[name] {
			kind, key = "random", "t.TempDir"
		}
		delete(called, name)
		if r := risk[name]; kind == "" && r != "" {
			kind, key = "risky", r
		}
		delete(risk, name)
		if kind != "" {
			os.Stderr.WriteString("\n%[5]s" + name + " " + kind + " " + key + "\n")
		}
		delete(passes, name)
	}
	finish := func() {
		runtime.MemProfileRate = 0
		defer func() { runtime.MemProfileRate = 1 }()
		byName := map[string]*vxprofPass{}
		for _, name := range ran {
			byName[name] = &vxprofPass{gcs: cycles[name], stacks: map[string]vxprofCount{}}
		}
		for _, h := range hits {
			pass := byName[h.name]
			key, own := vxprofChain(h.st, h.name)
			if !own || vxprofRuntimeCache(h.st) {
				continue
			}
			if r := vxprofRandom(h.st); r != "" {
				rnd[h.name] = r
			}
			if r := vxprofTiming(h.st); r != "" {
				risk[h.name] = r
			}
			pass.b, pass.o, pass.gcs = pass.b+h.d.b, pass.o+h.d.o, cycles[h.name]
			v := pass.stacks[key]
			pass.stacks[key] = vxprofCount{v.b + h.d.b, v.o + h.d.o}
		}
		for _, name := range ran {
			passes[name] = append(passes[name], *byName[name])
			if len(passes[name]) < wantPasses() {
				continue
			}
			emit(name)
		}
		hits, ran = hits[:0], ran[:0]
	}
	vxprofStart = append(vxprofStart, func(name string) {
		mu.Lock()
		defer mu.Unlock()
		madeTemp := vxprofTempCalled.Swap(false)
		if !seen[name] {
			seen[name] = true
			order = append(order, name)
			return
		}
		runtime.MemProfileRate = 1
		if began.IsZero() {
			began = time.Now()
			passBegan = began
			initDur = began.Sub(initAt)
		}
		now := vxprofCycleNow()
		settle()
		collect(now)
		if madeTemp && prev != "" {
			called[prev] = true
		}
		prev = name
		vxprofFill()
		openCycles = vxprofCycleNow()
	})
	vxprofEnd = append(vxprofEnd, func(name string) {
		mu.Lock()
		defer mu.Unlock()
		if prev != name || name != order[len(order)-1] {
			return
		}
		now := vxprofCycleNow()
		settle()
		collect(now)
		if vxprofTempCalled.Swap(false) {
			called[name] = true
		}
		prev = ""
		finish()
		nPasses++
		report()
		tnow := time.Now()
		lastPass, passBegan = tnow.Sub(passBegan), tnow
		if len(passes) > 0 && budget > 0 && tnow.Sub(began)+lastPass > budget {
			for name := range passes {
				emit(name)
			}
			os.Exit(0)
		}
	})
}
`

var allocStableExtra = labeledExtra{
	Name:    "allocs",
	Enabled: func(o Options) bool { return allocExactOn(o) && o.AllocStable },
	Helper: func(pkgName string) []byte {
		return isolateImports(fmt.Appendf(nil, allocStableHelperSource, pkgName, stableEnv, stableFirstCount-1, stableMarker, stableWhyMarker, stableBudgetEnv, stableTimeMarker))
	},
	Own:     true,
	Env:     []string{stableEnv + "=1"},
	Collect: collectAllocStable,
}

func collectAllocStable(c *labeledCollect) error {
	last := c.Run < 0
	counted := map[string]bool{}
	passOf := map[string]int{}
	keepSeries := os.Getenv(stableSeriesEnv) != ""
	for _, line := range strings.Split(c.Output, "\n") {
		if rest, ok := strings.CutPrefix(line, stableWhyMarker); ok {
			if f := strings.Fields(rest); len(f) == 3 && c.Tests[f[0]] != nil {
				key := allocKey{c.Dir, "s:" + f[0]}
				v, _ := allocSeriesByKey.LoadOrStore(key, &allocSeries{})
				if f[1] == "risky" {
					v.(*allocSeries).risky = f[2]
				} else {
					v.(*allocSeries).why = stableWhy(f[1], f[2])
				}
			}
			continue
		}
		rest, ok := strings.CutPrefix(line, stableMarker)
		if !ok {
			continue
		}
		f := strings.Fields(rest)
		if len(f) != 4 {
			continue
		}
		b, err1 := strconv.ParseInt(f[1], 10, 64)
		o, err2 := strconv.ParseInt(f[2], 10, 64)
		g, err3 := strconv.ParseInt(f[3], 10, 64)
		t := c.Tests[f[0]]
		if err1 != nil || err2 != nil || err3 != nil || t == nil {
			continue
		}
		key := allocKey{c.Dir, "s:" + f[0]}
		v, _ := allocSeriesByKey.LoadOrStore(key, &allocSeries{})
		s := v.(*allocSeries)
		s.bytes = append(s.bytes, float64(b))
		s.objects = append(s.objects, float64(o))
		s.stages = append(s.stages, c.Run)
		s.gcs = max(s.gcs, g)
		passOf[f[0]]++
		if keepSeries {
			s.trace = append(s.trace, StableSample{Stage: c.Run, Pass: passOf[f[0]], Bytes: b, Objects: o, GCs: g})
		}
		if !counted[f[0]] {
			counted[f[0]] = true
			s.procs++
		}
	}
	if !last {
		return nil
	}
	for name, t := range c.Tests {
		key := allocKey{c.Dir, "s:" + name}
		v, ok := allocSeriesByKey.LoadAndDelete(key)
		if !ok {
			continue
		}
		v.(*allocSeries).applyStable(t)
	}
	return nil
}

type stableBatch struct {
	run   string
	count int
	heavy bool
}

func stableBatchesFor(tests map[string]*TestProfile, stage int, settled func(string) bool) []stableBatch {
	var light, heavy []string
	for name, t := range tests {
		if strings.HasPrefix(name, "(") {
			continue
		}
		skip := t.AllocObjects >= stableSkipObjects
		if skip {
			t.AllocStableSkipped = fmt.Sprintf("allocates %d objects, above the %d cap: the exact value stands", t.AllocObjects, stableSkipObjects)
		}
		switch {
		case skip, stage == 1 && settled(name), stage == 2 && !settled(name):
		case t.AllocObjects >= stableSingleObject || t.MedianWallMS() >= stableSlowWallMS:
			heavy = append(heavy, name)
		default:
			light = append(light, name)
		}
	}
	lightCount, heavyCount := stableFirstCount, stableHeavyCount
	switch stage {
	case 1:
		lightCount = stableNextCount
	case 2:
		lightCount, heavyCount = stableMoreCount, stableMoreHeavy
	}
	var out []stableBatch
	if len(light) > 0 {
		out = append(out, stableBatch{namesRegexp(light), lightCount, false})
	}
	if len(heavy) > 0 {
		out = append(out, stableBatch{namesRegexp(heavy), heavyCount, true})
	}
	return out
}

func namesRegexp(names []string) string {
	slices.Sort(names)
	quoted := make([]string, len(names))
	for i, n := range names {
		quoted[i] = regexp.QuoteMeta(n)
	}
	return "^(" + strings.Join(quoted, "|") + ")$"
}

func runStable(ctx context.Context, o Options, pkg golist.Package, bin, dir string, tests map[string]*TestProfile, extras []labeledExtra, tm *PackageTiming) error {
	env := append(extrasEnv(extras), stableBudgetEnv+"="+strconv.Itoa(stableBudget))
	settled := func(name string) bool {
		v, ok := allocSeriesByKey.Load(allocKey{dir, "s:" + name})
		return ok && v.(*allocSeries).stableVaries()
	}
	began := clock()
	type planned struct {
		stage int
		batch stableBatch
	}
	none := func(string) bool { return false }
	for _, group := range [][]int{{0, 1}, {2}} {
		var plan []planned
		for _, stage := range group {
			known := settled
			if stage == 1 && len(group) > 1 {
				known = none
			}
			for _, b := range stableBatchesFor(tests, stage, known) {
				plan = append(plan, planned{stage, b})
			}
		}
		results := make([]RunResult, len(plan))
		errs := make([]error, len(plan))
		var wg sync.WaitGroup
		for i, pl := range plan {
			wg.Add(1)
			go func() {
				defer wg.Done()
				release := holdStable(ctx)
				defer release()
				home, cleanup := freshHome(ctx)
				defer cleanup()
				results[i], errs[i] = Exec(ctx, RunSpec{Binary: bin, Dir: pkg.Dir, Run: pl.batch.run, Count: 1, CPUs: cpusFor(ctx, true), Timeout: o.Timeout, Env: append(slices.Clone(env), home...), Extra: []string{"-test.count=" + strconv.Itoa(pl.batch.count)}})
			}()
		}
		wg.Wait()
		for i, pl := range plan {
			if errs[i] != nil {
				return errs[i]
			}
			p := parseStableTime(results[i].Output)
			p.Stage, p.Heavy, p.Count, p.WallMS = pl.stage, pl.batch.heavy, pl.batch.count, ms(results[i].Wall)
			p.Tests = strings.Count(pl.batch.run, "|") + 1
			tm.Stable = append(tm.Stable, p)
			if err := collectExtras(extras, &labeledCollect{Options: o, Run: pl.stage, Dir: dir, Output: results[i].Output, Tests: tests}); err != nil {
				return err
			}
		}
	}
	tm.StableMS = ms(clock().Sub(began))
	if err := collectExtras(extras, &labeledCollect{Options: o, Run: -1, Dir: dir, Tests: tests}); err != nil {
		return err
	}
	flagChangesSinceLastExecution(bin, tests)
	return runNativeRanges(ctx, o, pkg, dir, tests, tm)
}

func stableWhy(kind, key string) string {
	if kind == "random" {
		return "random: allocation size depends on a generated name or value, at " + key
	}
	if kind == "gc" {
		return "gc: a garbage collection cycle ran inside the test; it flushes the tiny allocator block and empties sync.Pools, so where it lands moves a few small allocations, at " + key
	}
	if kind == "tiny" {
		return "tiny block: a 16-byte allocator block is shared with a timing-dependent allocation outside the test, at " + key
	}
	return "timing: allocation depends on scheduling or the clock, at " + key
}

func causeSite(cause string) string {
	_, site, _ := strings.Cut(cause, ": ")
	if size, rest, ok := strings.Cut(site, " < "); ok {
		if _, err := strconv.Atoi(size); err == nil {
			return rest
		}
	}
	return site
}

func (s *allocSeries) stableVaries() bool {
	return slices.Min(s.bytes) != slices.Max(s.bytes) || slices.Min(s.objects) != slices.Max(s.objects) || strings.HasPrefix(s.why, "random:")
}

func (s *allocSeries) stableMode() (float64, float64) {
	type pair struct{ b, o float64 }
	count := map[pair]int{}
	best, bestN := pair{s.bytes[0], s.objects[0]}, 0
	confirmed := slices.ContainsFunc(s.stages, func(st int) bool { return st < stableStages-1 }) && len(s.stages) == len(s.bytes)
	if confirmed {
		best = pair{}
		for i, st := range s.stages {
			if st < stableStages-1 {
				best = pair{s.bytes[i], s.objects[i]}
				break
			}
		}
	}
	for i := range s.bytes {
		if confirmed && s.stages[i] >= stableStages-1 {
			continue
		}
		p := pair{s.bytes[i], s.objects[i]}
		count[p]++
		if n := count[p]; n > bestN || n == bestN && (p.b < best.b || p.b == best.b && p.o < best.o) {
			best, bestN = p, n
		}
	}
	return best.b, best.o
}

func (s *allocSeries) applyStable(t *TestProfile) {
	t.AllocStable = true
	b, o := s.stableMode()
	t.AllocStableBytes, t.AllocStableObjs = int64(b), int64(o)
	t.AllocStableSamples = len(s.bytes)
	t.AllocStableSeries = s.trace
	t.AllocTiming = s.risky
	moved := s.stableVaries()
	t.AllocStableVaries = moved || s.procs < stableProcesses || len(s.bytes) < stableMinSamples
	if !t.AllocStableVaries {
		return
	}
	if moved {
		t.AllocStableBytesMax, t.AllocStableObjsMax = int64(slices.Max(s.bytes)), int64(slices.Max(s.objects))
	}
	t.AllocStableCause = s.why
	if t.AllocStableCause == "" && moved && s.gcs > 0 {
		t.AllocStableCause = stableWhy("gc", causeSite(t.AllocCause))
	}
	if t.AllocStableCause == "" && moved {
		t.AllocStableCause = t.AllocCause
	}
	if t.AllocStableCause == "" && moved {
		t.AllocStableCause = "process: allocation differs between executions of the same build, typically an address or random value formatted into a string"
	}
	if t.AllocStableCause == "" {
		t.AllocStableCause = "unverified: fewer than two executions or samples measured it, so a difference between executions cannot be excluded"
	}
}
