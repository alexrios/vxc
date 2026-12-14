package prof

import (
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/engine"
)

func TestLabelFileRoutesTopLevelParallelThroughTheHelper(t *testing.T) {
	src := []byte("package p\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {\n\tt.Parallel()\n\tt.Run(\"s\", func(t *testing.T) { t.Parallel() })\n}\n")
	out, _, n, err := labelFile("a_test.go", src)
	if err != nil || n == 0 {
		t.Fatalf("labelFile = %d, %v", n, err)
	}
	text := string(out)
	if !strings.Contains(text, "vxprofParallel(t)") {
		t.Errorf("top-level Parallel not rewritten:\n%s", text)
	}
	if strings.Count(text, "vxprofParallel(") != 1 || !strings.Contains(text, "t.Parallel() })") {
		t.Errorf("subtest Parallel must stay untouched:\n%s", text)
	}
}

func TestLabelFileWrapsOnlyArgumentlessGoLiteralsInTests(t *testing.T) {
	src := []byte("package p\n\nimport \"testing\"\n\nfunc helper() {\n\tgo func() {}()\n}\n\nfunc TestA(t *testing.T) {\n\tgo func() { _ = 1 }()\n\tgo func(n int) { _ = n }(2)\n\tgo helper()\n\tgo func() int { return 1 }()\n}\n")
	out, _, _, owners, err := labelFileOwners("a_test.go", src)
	if err != nil {
		t.Fatal(err)
	}
	text := string(out)
	if got := strings.Count(text, "vxprofOwner_TestA("); got != 1 {
		t.Errorf("wrapped %d go statements, want exactly the argumentless literal:\n%s", got, text)
	}
	if !strings.Contains(text, "go vxprofOwner_TestA(func() { _ = 1 })") {
		t.Errorf("literal not wrapped as a call:\n%s", text)
	}
	for _, keep := range []string{"go func(n int) { _ = n }(2)", "go helper()", "go func() int { return 1 }()", "func helper() {\n\tgo func() {}()"} {
		if !strings.Contains(text, keep) {
			t.Errorf("must stay untouched: %q\n%s", keep, text)
		}
	}
	if len(owners) != 1 || owners[0] != "TestA" {
		t.Errorf("owners = %v", owners)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "a_test.go", out, 0); err != nil {
		t.Errorf("rewrite does not parse: %v", err)
	}
}

func TestBlockOwnerReadsTheOwnerFrameOfASpawnedGoroutine(t *testing.T) {
	p := &Profile{
		Functions: []*Function{{ID: 1, Name: "pkg.vxprofOwner_TestX"}, {ID: 2, Name: "pkg.TestX.func1"}},
		Locations: []*Location{{ID: 1, Lines: []Line{{FuncID: 2}}}, {ID: 2, Lines: []Line{{FuncID: 1}}}},
	}
	s := Sample{LocationIDs: []uint64{1, 2}}
	if got := blockOwner(p, s, map[string]*TestProfile{"TestX": {}}); got != "TestX" {
		t.Errorf("owner = %q, want TestX", got)
	}
}

func TestAllocationsUnderTheOwnerFrameCountAndTopHidesIt(t *testing.T) {
	p := &Profile{
		SampleTypes: []ValueType{{Type: "cpu"}},
		Functions:   []*Function{{ID: 1, Name: "pkg.vxprofOwner_TestX"}, {ID: 2, Name: "pkg.Work"}},
		Locations:   []*Location{{ID: 1, Lines: []Line{{FuncID: 2}}}, {ID: 2, Lines: []Line{{FuncID: 1}}}},
		Samples:     []Sample{{LocationIDs: []uint64{1, 2}, Values: []int64{5}}},
	}
	if fromHarness(p, p.Samples[0]) {
		t.Error("a sample under the owner frame is the test's own goroutine and must count as its allocation")
	}
	for _, f := range p.Top(0) {
		if strings.Contains(f.Name, ownerPrefix) {
			t.Errorf("Top lists the owner frame: %+v", f)
		}
	}
}

func TestLabelHelperOpensATraceTaskOnlyWhileTracing(t *testing.T) {
	src := labelHelper("pkg")
	if _, err := parser.ParseFile(token.NewFileSet(), "h_test.go", src, 0); err != nil {
		t.Fatalf("helper does not parse: %v", err)
	}
	text := string(src)
	for _, want := range []string{"trace.IsEnabled()", "trace.NewTask(ctx, name)", "task.End()"} {
		if !strings.Contains(text, want) {
			t.Errorf("helper lacks %s", want)
		}
	}
}

func TestHookPathNeverTouchesFmt(t *testing.T) {
	for name, src := range map[string]string{
		"label": string(labelHelper("pkg")),
		"alloc": string(allocExtra.Helper("pkg")),
		"trace": string(traceExtra.Helper("pkg")),
	} {
		if strings.Contains(src, `"fmt"`) || strings.Contains(src, "fmt.") {
			t.Errorf("%s hook source uses fmt: its printer pool would be warm for the next test", name)
		}
	}
	root := fixtureRoot(t)
	pkgs, err := testedPackages(t.Context(), Options{Root: root, Patterns: []string{"./sleepy"}})
	if err != nil || len(pkgs) != 1 {
		t.Fatalf("packages = %v, %v", pkgs, err)
	}
	pkg := pkgs[0]
	extras := []labeledExtra{allocExtra, traceExtra}
	overlay, err := labelTests(pkg, labelDirFor(pkg, extras), extras)
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(t.TempDir(), "sleepy.test")
	if err := engine.BuildTest(t.Context(), root, pkg.ImportPath, "", overlay, bin); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	memFile := filepath.Join(dir, "mem.out")
	cmd := exec.CommandContext(t.Context(), bin, "-test.run=^Test", "-test.memprofile="+memFile, "-test.memprofilerate=1")
	cmd.Dir = pkg.Dir
	cmd.Env = append(os.Environ(), traceWindowsEnv+"="+filepath.Join(dir, "w.txt"))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("run: %v\n%s", err, out)
	}
	p, err := readProfile(memFile)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range p.Samples {
		var hook, fmtFrame bool
		for _, id := range s.LocationIDs {
			if loc := locationByID(p, id); loc != nil {
				for _, l := range loc.Lines {
					name := functionName(p, l.FuncID)
					hook = hook || strings.Contains(name, ".vxprof")
					fmtFrame = fmtFrame || strings.HasPrefix(name, "fmt.")
				}
			}
		}
		if hook && fmtFrame {
			t.Fatalf("the hook path allocated through fmt: %v", s.LocationIDs)
		}
	}
}

func tinyCounts(t *testing.T, bin, dir string, pkgDir string) []string {
	t.Helper()
	out := filepath.Join(dir, filepath.Base(bin)+".tiny")
	cmd := exec.CommandContext(t.Context(), bin, "-test.run=^Test")
	cmd.Dir = pkgDir
	cmd.Env = append(os.Environ(), "TINY_OUT="+out)
	if msg, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", bin, err, msg)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Fields(string(data))
}

func TestHookBinaryKeepsTheTinyAllocatorStateOfNative(t *testing.T) {
	root := fixtureRoot(t)
	pkgs, err := testedPackages(t.Context(), Options{Root: root, Patterns: []string{"./tinyprobe"}})
	if err != nil || len(pkgs) != 1 {
		t.Fatalf("packages = %v, %v", pkgs, err)
	}
	pkg := pkgs[0]
	dir := t.TempDir()
	native := filepath.Join(dir, "native.test")
	if err := engine.BuildTest(t.Context(), root, pkg.ImportPath, "", "", native); err != nil {
		t.Fatal(err)
	}
	extras := []labeledExtra{allocExactExtra}
	overlay, err := labelTests(pkg, labelDirFor(pkg, extras), extras)
	if err != nil {
		t.Fatal(err)
	}
	hooked := filepath.Join(dir, "hooked.test")
	if err := engine.BuildTest(t.Context(), root, pkg.ImportPath, "", overlay, hooked); err != nil {
		t.Fatal(err)
	}
	want, got := tinyCounts(t, native, dir, pkg.Dir), tinyCounts(t, hooked, dir, pkg.Dir)
	if len(want) != 8 || !slices.Equal(want, got) {
		t.Errorf("tiny allocation counts at each test start differ: native %v, hooked %v", want, got)
	}
}

func TestAllocationsInsideTestingParallelCountButTheHookDoesNot(t *testing.T) {
	p := &Profile{
		Functions: []*Function{{ID: 1, Name: "testing.(*T).Parallel"}, {ID: 2, Name: "pkg.vxprofParallel"}, {ID: 3, Name: "pkg.TestX"}, {ID: 4, Name: "pkg.hook"}},
		Locations: []*Location{{ID: 1, Lines: []Line{{FuncID: 1}}}, {ID: 2, Lines: []Line{{FuncID: 2}}}, {ID: 3, Lines: []Line{{FuncID: 3}}}, {ID: 4, Lines: []Line{{FuncID: 4}}}},
	}
	inside := Sample{LocationIDs: []uint64{1, 2, 3}}
	hook := Sample{LocationIDs: []uint64{4, 2, 3}}
	if fromHarness(p, inside) {
		t.Error("allocation inside testing.(*T).Parallel is the test's own and must count")
	}
	if !fromHarness(p, hook) {
		t.Error("allocation by the hook under vxprofParallel is the harness's")
	}
}

func TestLabeledSourcesParsesTheTestFilesOnlyOnce(t *testing.T) {
	root := fixtureRoot(t)
	pkgs, err := testedPackages(t.Context(), Options{Root: root, Patterns: []string{"./leaky"}})
	if err != nil || len(pkgs) != 1 {
		t.Fatalf("packages = %v, %v", pkgs, err)
	}
	pkg := pkgs[0]
	dir := t.TempDir()
	first, names, err := labeledSources(pkg, dir, nil)
	if err != nil || !slices.Contains(names, "TestLeaksGoroutine") {
		t.Fatalf("first = %q, %v, %v", first, names, err)
	}
	gone := pkg
	gone.TestGoFiles = []string{"missing_test.go"}
	again, got, err := labeledSources(gone, dir, nil)
	if err != nil {
		t.Fatalf("a warm directory parsed the sources again: %v", err)
	}
	if again != first || !slices.Equal(got, names) {
		t.Errorf("warm = %q %v, want %q %v", again, got, first, names)
	}
}

func TestLabelDirChangesWithTheSourcesAndTheTool(t *testing.T) {
	root := fixtureRoot(t)
	pkgs, err := testedPackages(t.Context(), Options{Root: root, Patterns: []string{"./leaky"}})
	if err != nil || len(pkgs) != 1 {
		t.Fatalf("packages = %v, %v", pkgs, err)
	}
	if selfStamp() == "" {
		t.Error("the tool stamp is empty, so a rebuilt vxprof would reuse a stale overlay")
	}
	if labelDir(pkgs[0]) == "" {
		t.Error("empty label dir")
	}
}

func TestLabelTestsNamedAgreesWithTheStandaloneTestNames(t *testing.T) {
	root := fixtureRoot(t)
	pkgs, err := testedPackages(t.Context(), Options{Root: root, Patterns: []string{"./leaky", "./tinyprobe", "."}})
	if err != nil || len(pkgs) == 0 {
		t.Fatalf("packages = %v, %v", pkgs, err)
	}
	for _, pkg := range pkgs {
		_, got, err := labelTestsNamed(pkg, t.TempDir(), nil)
		if err != nil {
			t.Fatal(err)
		}
		want, err := testNames(pkg)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: names %v, want %v", pkg.ImportPath, got, want)
		}
	}
}
