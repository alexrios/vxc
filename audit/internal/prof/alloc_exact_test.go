package prof

import (
	"path/filepath"

	"github.com/versatile-sh/vxc/audit/internal/engine"
	"slices"
	"strings"
	"testing"
	"time"
)

type synthProfile struct {
	p     *Profile
	funcs map[string]uint64
}

func newSynth() *synthProfile {
	return &synthProfile{p: &Profile{SampleTypes: []ValueType{{"alloc_objects", "count"}, {"alloc_space", "bytes"}}}, funcs: map[string]uint64{}}
}

func (s *synthProfile) loc(frames ...string) uint64 {
	var lines []Line
	for _, f := range frames {
		id, ok := s.funcs[f]
		if !ok {
			id = uint64(len(s.p.Functions) + 1)
			s.funcs[f] = id
			s.p.Functions = append(s.p.Functions, &Function{ID: id, Name: f})
		}
		lines = append(lines, Line{FuncID: id})
	}
	id := uint64(len(s.p.Locations) + 1)
	s.p.Locations = append(s.p.Locations, &Location{ID: id, Lines: lines})
	return id
}

func (s *synthProfile) add(bytes, objects int64, leafFirst ...[]string) {
	var ids []uint64
	for _, l := range leafFirst {
		ids = append(ids, s.loc(l...))
	}
	s.p.Samples = append(s.p.Samples, Sample{LocationIDs: ids, Values: []int64{objects, bytes}})
}

func exactTests(names ...string) map[string]*TestProfile {
	m := map[string]*TestProfile{sharedName: {}, harnessName: {}}
	for _, n := range names {
		m[n] = &TestProfile{Name: n}
	}
	return m
}

func ownerOf(t *testing.T, tests map[string]*TestProfile, frames ...[]string) string {
	t.Helper()
	s := newSynth()
	s.add(8, 1, frames...)
	return frameOwner(s.p, s.p.Samples[0], tests)
}

func TestOwnerRuleMatchesNativeFrameHead(t *testing.T) {
	tests := exactTests("TestX", "TestY")
	root := []string{"testing.tRunner"}
	cases := []struct {
		name   string
		frames [][]string
		want   string
	}{
		{"plain test frame", [][]string{{"mallocgc"}, {"pkg.TestX"}, root}, "TestX"},
		{"closure counts to its test", [][]string{{"mallocgc"}, {"pkg.TestX.func1.2"}, root}, "TestX"},
		{"deep package path", [][]string{{"mallocgc"}, {"github.com/o/r/internal/pkg.TestY.func3"}, root}, "TestY"},
		{"subtest closure under t.Run", [][]string{{"mallocgc"}, {"pkg.TestX.func1"}, {"testing.tRunner"}, {"testing.(*T).Run.gowrap1"}}, "TestX"},
		{"goroutine started by the test", [][]string{{"mallocgc"}, {"pkg.TestX.func2"}, {"pkg.vxprofOwner_TestX"}}, "TestX"},
		{"method frames never own", [][]string{{"mallocgc"}, {"pkg.(*S).TestX"}, root}, ""},
		{"unknown test name", [][]string{{"mallocgc"}, {"pkg.TestZ"}, root}, ""},
		{"similar prefix is not the test", [][]string{{"mallocgc"}, {"pkg.TestXY"}, root}, ""},
		{"fm suffix stops at dash", [][]string{{"mallocgc"}, {"pkg.TestX-fm"}, root}, "TestX"},
		{"dotted last path element hides the head", [][]string{{"mallocgc"}, {"gopkg.in/yaml.v3.TestX"}, root}, ""},
		{"inlined frames: outermost wins over leaf", [][]string{{"pkg.TestY", "pkg.TestX"}, root}, "TestX"},
		{"inlined test frame inside a helper", [][]string{{"mallocgc"}, {"pkg.helper", "pkg.TestX"}, root}, "TestX"},
		{"root-most known frame owns", [][]string{{"mallocgc"}, {"pkg.TestY"}, {"pkg.TestX"}, root}, "TestX"},
		{"no test frame", [][]string{{"mallocgc"}, {"runtime.gcBgMarkWorker"}}, ""},
	}
	for _, c := range cases {
		if got := ownerOf(t, tests, c.frames...); got != c.want {
			t.Errorf("%s: owner = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestExactRowsSumToTheTotalAndHarnessIsItsOwnRow(t *testing.T) {
	s := newSynth()
	root := []string{"testing.tRunner"}
	s.add(100, 2, []string{"mallocgc"}, []string{"pkg.work"}, []string{"pkg.TestX"}, root)
	s.add(50, 1, []string{"mallocgc"}, []string{"pkg.other"}, []string{"pkg.TestX"}, root)
	s.add(30, 3, []string{"mallocgc"}, []string{"pkg.third"}, []string{"pkg.TestX"}, root)
	s.add(20, 1, []string{"mallocgc"}, []string{"pkg.vxprofLabel"}, []string{"pkg.TestX"}, root)
	s.add(7, 1, []string{"mallocgc"}, []string{"pkg.vxprofLabel"}, []string{"pkg.TestY"}, root)
	s.add(5, 1, []string{"mallocgc"}, []string{"pkg.vxprofParallel"})
	s.add(64, 4, []string{"mallocgc"}, []string{"runtime.main"})
	s.add(9, 1, []string{"mallocgc"}, []string{"testing.(*T).Parallel"}, []string{"pkg.vxprofParallel"}, []string{"pkg.TestY"}, root)
	tests := exactTests("TestX", "TestY")
	run := splitExact(s.p, 1, 0, tests)
	for name, t0 := range tests {
		applyExact(t0, name, []exactRun{run}, 2)
	}
	x := tests["TestX"]
	if x.AllocBytes != 180 || x.AllocObjects != 6 {
		t.Fatalf("TestX total = %d/%d, want 180/6 without the harness sample", x.AllocBytes, x.AllocObjects)
	}
	if x.AllocHarnessBytes != 20 || x.AllocHarnessObjs != 1 {
		t.Errorf("TestX harness = %d/%d, want 20/1", x.AllocHarnessBytes, x.AllocHarnessObjs)
	}
	if y := tests["TestY"]; y.AllocBytes != 9 || y.AllocObjects != 1 || y.AllocHarnessBytes != 7 {
		t.Errorf("TestY = %d/%d harness %d, want the testing.Parallel sample only, harness 7", y.AllocBytes, y.AllocObjects, y.AllocHarnessBytes)
	}
	if h := tests[harnessName]; h.AllocBytes != 32 || h.AllocObjects != 3 {
		t.Errorf("harness row = %d/%d, want 32/3", h.AllocBytes, h.AllocObjects)
	}
	if sh := tests[sharedName]; sh.AllocBytes != 64 || sh.AllocObjects != 4 {
		t.Errorf("shared row = %d/%d, want 64/4 and no harness sample", sh.AllocBytes, sh.AllocObjects)
	}
	for name, t0 := range tests {
		var b, o int64
		for _, r := range t0.AllocStacks {
			b, o = b+r.Bytes, o+r.Objects
		}
		if b != t0.AllocBytes || o != t0.AllocObjects {
			t.Errorf("%s: stack rows sum %d/%d, total %d/%d", name, b, o, t0.AllocBytes, t0.AllocObjects)
		}
	}
	rows := x.AllocStacks
	if len(rows) != 3 || rows[2].Stack != otherStacksRow || rows[2].Bytes != 30 || rows[2].Objects != 3 {
		t.Errorf("TestX rows = %+v, want two top rows and the folded remainder 30/3", rows)
	}
	if !strings.HasPrefix(rows[0].Stack, "mallocgc < pkg.work") {
		t.Errorf("top row = %q", rows[0].Stack)
	}
}

func TestExactKeepsOneRunWhoseRowsAndTotalAgree(t *testing.T) {
	mk := func(bytes, objects int64, stack string) exactRun {
		s := newSynth()
		s.add(bytes, objects, []string{"mallocgc"}, []string{stack}, []string{"pkg.TestX"}, []string{"testing.tRunner"})
		return splitExact(s.p, 1, 0, exactTests("TestX"))
	}
	runs := []exactRun{mk(200, 5, "pkg.a"), mk(100, 9, "pkg.b"), mk(100, 7, "pkg.c")}
	tp := &TestProfile{Name: "TestX"}
	applyExact(tp, "TestX", runs, 5)
	if tp.AllocBytes != 100 || tp.AllocObjects != 7 {
		t.Fatalf("value = %d/%d, want the pair 100/7 of one run", tp.AllocBytes, tp.AllocObjects)
	}
	if !tp.AllocVaries || tp.AllocBytesMax != 200 || tp.AllocObjectsMax != 9 || tp.AllocRuns != 3 {
		t.Errorf("varies = %v max %d/%d runs %d", tp.AllocVaries, tp.AllocBytesMax, tp.AllocObjectsMax, tp.AllocRuns)
	}
	if len(tp.AllocStacks) != 1 || !strings.Contains(tp.AllocStacks[0].Stack, "pkg.c") || tp.AllocStacks[0].Bytes != 100 {
		t.Errorf("rows = %+v, want the stacks of the chosen run", tp.AllocStacks)
	}
	if tp.AllocCause == "" {
		t.Error("varying run has no cause")
	}
	same := &TestProfile{Name: "TestX"}
	applyExact(same, "TestX", []exactRun{mk(100, 7, "pkg.c"), mk(100, 7, "pkg.c")}, 5)
	if same.AllocVaries || same.AllocBytesMax != 0 || same.AllocCause != "" {
		t.Errorf("identical runs flagged: %+v", same)
	}
}

func TestNativeRunUsesTheArgumentsOfGoTest(t *testing.T) {
	spec := RunSpec{Dir: "/pkg", Run: "^Test", Count: 1, Native: true, Extra: []string{"-test.memprofile=/m", "-test.memprofilerate=1"}}
	want := []string{"-test.paniconexit0", "-test.timeout=10m0s", "-test.outputdir=/pkg", "-test.count=1", "-test.run=^Test", "-test.memprofile=/m", "-test.memprofilerate=1"}
	if got := spec.args(); !slices.Equal(got, want) {
		t.Errorf("args = %v, want %v", got, want)
	}
	spec.Timeout = 3 * time.Minute
	if got := spec.args(); got[1] != "-test.timeout=3m0s" {
		t.Errorf("timeout arg = %q", got[1])
	}
}

func nativeExact(t *testing.T, root, pattern string) map[string][2]int64 {
	t.Helper()
	pkgs, err := testedPackages(t.Context(), Options{Root: root, Patterns: []string{pattern}})
	if err != nil || len(pkgs) != 1 {
		t.Fatalf("packages = %v, %v", pkgs, err)
	}
	pkg := pkgs[0]
	dir := t.TempDir()
	bin := filepath.Join(dir, "native.test")
	if err := engine.BuildTest(t.Context(), root, pkg.ImportPath, "", "", bin); err != nil {
		t.Fatal(err)
	}
	names, err := ListTests(t.Context(), bin, pkg.Dir)
	if err != nil {
		t.Fatal(err)
	}
	mem := filepath.Join(dir, "native.mem")
	spec, cleanHome := nativeSeriesSpec(t.Context(), Options{Root: root, Timeout: time.Hour}, bin, pkg.Dir, "^Test", mem)
	defer cleanHome()
	if res, err := Exec(t.Context(), spec); err != nil {
		t.Fatalf("native run: %v\n%s", err, res.Output)
	}
	p, err := readProfile(mem)
	if err != nil {
		t.Fatal(err)
	}
	tests := map[string]*TestProfile{}
	for _, n := range names {
		tests[n] = &TestProfile{Name: n}
	}
	run := splitExact(p, p.TypeIndex("alloc_space"), p.TypeIndex("alloc_objects"), tests)
	out := map[string][2]int64{}
	for n, b := range run.owned {
		out[n] = [2]int64{b.bytes, b.objects}
	}
	return out
}

func TestExactTotalsAgreeWithANativeRunOfTheSameBinarySource(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs fixture binaries")
	}
	root := fixtureRoot(t)
	for _, pattern := range []string{"./lab", "./allocs"} {
		low, high := nativeExact(t, root, pattern), map[string][2]int64{}
		for name, v := range low {
			high[name] = v
		}
		for range 2 {
			for name, v := range nativeExact(t, root, pattern) {
				l, h := low[name], high[name]
				low[name] = [2]int64{min(l[0], v[0]), min(l[1], v[1])}
				high[name] = [2]int64{max(h[0], v[0]), max(h[1], v[1])}
			}
		}
		res, err := ProfileTests(t.Context(), Options{Root: root, Patterns: []string{pattern}, Jobs: 1, Runs: 1})
		if err != nil {
			t.Fatal(err)
		}
		for _, tp := range res.Tests {
			lo, hi := low[tp.Name], high[tp.Name]
			t.Logf("%s %s vx %d/%d native %d/%d..%d/%d", pattern, tp.Name, tp.AllocBytes, tp.AllocObjects, lo[0], lo[1], hi[0], hi[1])
			outside := tp.AllocBytes < lo[0]-256 || tp.AllocBytes > hi[0]+256 || tp.AllocObjects < lo[1]-2 || tp.AllocObjects > hi[1]+2
			if outside || tp.Name == "TestGoroutine" && (tp.AllocBytes != lo[0] || tp.AllocObjects != lo[1] || lo != hi) {
				t.Errorf("%s %s: vxprof %d/%d, native %d/%d..%d/%d", pattern, tp.Name, tp.AllocBytes, tp.AllocObjects, lo[0], lo[1], hi[0], hi[1])
				for _, r := range tp.AllocStacks {
					t.Logf("  %d/%d %s", r.Bytes, r.Objects, r.Stack)
				}
			}
			var b int64
			for _, r := range tp.AllocStacks {
				b += r.Bytes
			}
			if b != tp.AllocBytes {
				t.Errorf("%s %s: rows sum %d, total %d", pattern, tp.Name, b, tp.AllocBytes)
			}
		}
	}
}

func TestExactRunSpawnsGoroutinesWithoutTheOwnerWrapper(t *testing.T) {
	src := []byte("package p\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) { go func() { _ = 1 }() }\n")
	plain, _, _, owners, err := labelFileWith("a_test.go", src, false)
	if err != nil || len(owners) != 0 || strings.Contains(string(plain), ownerPrefix) {
		t.Errorf("exact-only file wrapped a go statement: owners %v, err %v\n%s", owners, err, plain)
	}
	wrapped, _, _, owners, err := labelFileWith("a_test.go", src, true)
	if err != nil || len(owners) != 1 || !strings.Contains(string(wrapped), "go "+ownerPrefix+"TestA(") {
		t.Errorf("block run lost the owner wrapper: owners %v, err %v\n%s", owners, err, wrapped)
	}
}
