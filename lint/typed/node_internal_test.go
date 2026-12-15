package typed

import (
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/kit/cache"
	"github.com/versatile-sh/vxc/kit/port"
)

func TestACgoFindingNamesTheSourceInThePackageDirectory(t *testing.T) {
	n := &node{pkg: &Package{Dir: "/work/m", CgoFiles: []string{"c.go"}, GoFiles: []string{"a.go"}}}
	for name, want := range map[string]string{
		"/other/m/c.go":       "/work/m/c.go",
		"/work/m/c.go":        "/work/m/c.go",
		"/other/m/a.go":       "/other/m/a.go",
		"/cache/go-build/x-d": "/cache/go-build/x-d",
	} {
		if got := n.sourcePath(name); got != want {
			t.Errorf("sourcePath(%q) = %q, want %q", name, got, want)
		}
	}
	plain := &node{pkg: &Package{Dir: "/work/m", GoFiles: []string{"a.go"}}}
	if got := plain.sourcePath("/other/m/a.go"); got != "/other/m/a.go" {
		t.Errorf("pure Go package rewrote %q", got)
	}
}

func TestAModuleWithoutAGoDirectiveIsCheckedAsGo116(t *testing.T) {
	for _, tc := range []struct {
		mod  *Module
		want string
	}{
		{&Module{Path: "m"}, "go1.16"},
		{&Module{Path: "m", GoVersion: "1.22"}, "go1.22"},
		{nil, release(runtime.Version())},
	} {
		if got := (&node{pkg: &Package{Module: tc.mod}}).goVersion(); got != tc.want {
			t.Errorf("goVersion(%+v) = %q, want %q", tc.mod, got, tc.want)
		}
	}
}

func TestAStandardLibraryPackageIsCheckedAtTheToolchainVersion(t *testing.T) {
	for _, tc := range []struct{ toolchain, built, want string }{
		{"go1.27.3", "go1.27.3", "go1.27.3"},
		{"go1.27.0", "go1.27.3", "go1.27.0"},
		{"go1.27.4 X:nocoverageredesign", "go1.27.3", "go1.27.4"},
		{"go1.28.0", "go1.27.3", "go1.27.3"},
		{"devel go1.28-abc Sat", "go1.27.3", "go1.27.3"},
		{"", "go1.27.3", "go1.27.3"},
	} {
		if got := toolchainVersion(tc.toolchain, tc.built); got != tc.want {
			t.Errorf("toolchainVersion(%q, %q) = %q, want %q", tc.toolchain, tc.built, got, tc.want)
		}
	}
	n := &node{g: &graph{env: Env{GoVersion: runtime.Version()}}, pkg: &Package{Standard: true}}
	if got, want := n.goVersion(), release(runtime.Version()); got != want {
		t.Errorf("goVersion of a standard library package = %q, want %q", got, want)
	}
}

func TestRelatedFindingsAreKeptPerMainAndDroppedWithADuplicateMain(t *testing.T) {
	at := func(line int, msg string) finding {
		return finding{File: "a.go", Line: line, Col: 1, Rule: "SA5011", Message: msg}
	}
	rel := "SA5011" + port.RelatedInfo + "this check suggests that the pointer can be nil"
	run := []finding{at(5, "m1"), at(2, rel), at(6, "m2"), at(2, rel), at(5, "m1"), at(2, rel)}
	var got []string
	for _, f := range appendUnique(nil, map[port.Finding]bool{}, run) {
		got = append(got, fmt.Sprintf("%d:%s", f.Pos.Line, f.Message))
	}
	want := []string{"5:m1", "2:" + rel, "6:m2", "2:" + rel}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestOnlyADependencyThatNoRunReportsOnHasItsBodiesStripped(t *testing.T) {
	for name, tc := range map[string]struct {
		n    *node
		want bool
	}{
		"module dependency":   {&node{mode: modeFacts, pkg: &Package{DepOnly: true, Module: &Module{Path: "m", Main: true}}}, true},
		"vendored dependency": {&node{mode: modeFacts, pkg: &Package{DepOnly: true, Dir: "/w/vendor/x", Module: &Module{Path: "x", Version: "v1.0.0"}}}, true},
		"root":                {&node{mode: modeFacts, root: true, pkg: &Package{Module: &Module{Path: "m"}}}, false},
		"tested variant":      {&node{mode: modeFacts, pkg: &Package{Module: &Module{Path: "m"}}}, false},
		"signature mode":      {&node{mode: modeSig, pkg: &Package{DepOnly: true, Module: &Module{Path: "m"}}}, false},
		"cgo":                 {&node{mode: modeFacts, pkg: &Package{DepOnly: true, CgoFiles: []string{"c.go"}, Module: &Module{Path: "m"}}}, false},
		"no module":           {&node{mode: modeFacts, pkg: &Package{DepOnly: true}}, false},
	} {
		tc.n.g = &graph{}
		if got := tc.n.strippable(); got != tc.want {
			t.Errorf("%s: strippable = %v, want %v", name, got, tc.want)
		}
	}
}

func TestNodeComputeKeyMemoizesDirScanAndExtraFileHashes(t *testing.T) {
	dir := t.TempDir()
	goSrc := []byte("package p\n\nfunc F() {}\n")
	ignSrc := []byte("//go:build ignore\n\npackage p\n")
	if err := os.WriteFile(filepath.Join(dir, "p.go"), goSrc, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ign.go"), ignSrc, 0o600); err != nil {
		t.Fatal(err)
	}
	g := &graph{
		env:        Env{GoVersion: "go1.22", GOOS: "linux", GOARCH: "amd64"},
		opts:       Options{Version: "v1", Settings: "s", Levers: AllLevers()},
		confs:      newConfDigests(true),
		dirKnownGo: map[string]map[string]bool{dir: {"p.go": true}},
	}
	mkNode := func(id string, m mode) *node {
		return &node{
			g:      g,
			mode:   m,
			runKey: "rk",
			pkg: &Package{
				ID:      id,
				Name:    "p",
				Dir:     dir,
				GoFiles: []string{"p.go"},
				Sums:    []cache.Key{{1}},
				Module:  &Module{Path: "example.com/p", Dir: dir, GoVersion: "1.22", Main: true},
			},
		}
	}
	n1 := mkNode("example.com/p", modeFull)
	n2 := mkNode("example.com/p [example.com/p.test]", modeFull)
	k1 := n1.computeKey(nil)
	k2 := n2.computeKey(nil)
	if k1 == k2 {
		t.Fatal("distinct package IDs produced identical keys")
	}
	if len(n1.ignoredFiles()) != 1 || filepath.Base(n1.ignoredFiles()[0]) != "ign.go" {
		t.Fatalf("ignoredFiles = %v, want [ign.go]", n1.ignoredFiles())
	}
	if err := os.WriteFile(filepath.Join(dir, "ign.go"), append(ignSrc, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	g2 := &graph{
		env:        g.env,
		opts:       g.opts,
		confs:      newConfDigests(true),
		dirKnownGo: map[string]map[string]bool{dir: {"p.go": true}},
	}
	n1After := &node{g: g2, mode: modeFull, runKey: "rk", pkg: n1.pkg}
	if kAfter := n1After.computeKey(nil); kAfter == k1 {
		t.Fatal("editing ignored file did not change computeKey")
	}
	cleanDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(cleanDir, "a.go"), goSrc, 0o600); err != nil {
		t.Fatal(err)
	}
	gClean := &graph{
		env:        g.env,
		opts:       g.opts,
		confs:      newConfDigests(true),
		dirKnownGo: map[string]map[string]bool{cleanDir: {"a.go": true}},
	}
	if got := gClean.dirIgnoredFiles(cleanDir); len(got) != 0 {
		t.Fatalf("dirIgnoredFiles(cleanDir) = %v, want empty", got)
	}
	de := gClean.dirExtra(cleanDir)
	if de.needIgnored || de.needOther {
		t.Fatalf("cleanDir unexpectedly flagged needIgnored=%v needOther=%v", de.needIgnored, de.needOther)
	}
	gSig := &graph{env: g.env, opts: g.opts, confs: newConfDigests(true)}
	nSig := &node{g: gSig, mode: modeSig, runKey: "rk", pkg: n1.pkg}
	_ = nSig.computeKey(nil)
	if nSig.ignoredOK || nSig.otherOK {
		t.Fatal("modeSig node scanned ignored/other files during computeKey")
	}
}

func BenchmarkNodeComputeKeyWarm(b *testing.B) {
	dir := b.TempDir()
	goSrc := []byte("package p\n\nfunc F() int { return 42 }\n")
	if err := os.WriteFile(filepath.Join(dir, "a.go"), goSrc, 0o600); err != nil {
		b.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a_test.go"), []byte("package p\n"), 0o600); err != nil {
		b.Fatal(err)
	}
	env := Env{GoVersion: "go1.22", GOOS: "linux", GOARCH: "amd64"}
	opts := Options{Version: "v1", Settings: "s", Levers: AllLevers()}
	pkg1 := &Package{ID: "example.com/p", Name: "p", Dir: dir, GoFiles: []string{"a.go"}, TestGoFiles: []string{"a_test.go"}, Sums: []cache.Key{{1}}, Module: &Module{Path: "example.com/p", Dir: dir, GoVersion: "1.22", Main: true}}
	pkg2 := &Package{ID: "example.com/p [example.com/p.test]", Name: "p", Dir: dir, GoFiles: []string{"a.go", "a_test.go"}, ForTest: "example.com/p", Sums: []cache.Key{{1}, {2}}, Module: pkg1.Module}
	b.ResetTimer()
	for b.Loop() {
		g := &graph{
			env:        env,
			opts:       opts,
			confs:      newConfDigests(true),
			dirKnownGo: map[string]map[string]bool{dir: {"a.go": true, "a_test.go": true}},
		}
		n1 := &node{g: g, mode: modeFull, runKey: "rk", pkg: pkg1}
		n2 := &node{g: g, mode: modeFull, runKey: "rk", pkg: pkg2}
		_ = n1.computeKey(nil)
		_ = n2.computeKey(nil)
	}
}

func TestLPTNodeOrderingPrioritizesHeavierFullRootsFirst(t *testing.T) {
	dummy := &analysis.Analyzer{Name: "dummy", Doc: "d", Run: func(*analysis.Pass) (any, error) { return nil, nil }}
	pkgs := []*Package{
		{ID: "example.com/dep", Name: "dep", DepOnly: true, GoFiles: []string{"d1.go", "d2.go", "d3.go", "d4.go"}},
		{ID: "example.com/small", Name: "small", Imports: []string{"example.com/dep"}, GoFiles: []string{"s.go"}},
		{ID: "example.com/big", Name: "big", Imports: []string{"example.com/dep"}, GoFiles: []string{"b1.go", "b2.go", "b3.go"}},
		{ID: "example.com/mid_b", Name: "midb", Imports: []string{"example.com/dep"}, GoFiles: []string{"m1.go", "m2.go"}},
		{ID: "example.com/mid_a", Name: "mida", Imports: []string{"example.com/dep"}, GoFiles: []string{"m1.go", "m2.go"}},
	}
	g, errs := newGraph(Env{GoVersion: "go1.22", GOOS: "linux", GOARCH: "amd64"}, pkgs, Options{
		Analyzers: []Analyzer{{Analyzer: dummy}},
		Levers:    AllLevers(),
	})
	if len(errs) > 0 {
		t.Fatalf("newGraph errors: %v", errs)
	}
	gotNodes := make([]string, len(g.nodes))
	for i, n := range g.nodes {
		gotNodes[i] = n.pkg.ID
	}
	wantNodes := []string{"example.com/big", "example.com/mid_a", "example.com/mid_b", "example.com/small", "example.com/dep"}
	if !slices.Equal(gotNodes, wantNodes) {
		t.Fatalf("g.nodes order = %v, want %v", gotNodes, wantNodes)
	}
	dep := g.byID["example.com/dep"]
	gotDeps := make([]string, len(dep.dependents))
	for i, d := range dep.dependents {
		gotDeps[i] = d.pkg.ID
	}
	wantDeps := []string{"example.com/big", "example.com/mid_a", "example.com/mid_b", "example.com/small"}
	if !slices.Equal(gotDeps, wantDeps) {
		t.Fatalf("dep.dependents order = %v, want %v", gotDeps, wantDeps)
	}
}

func TestAnalyzeParallelRespectsRequiresSemaphoreAndOrder(t *testing.T) {
	fset := token.NewFileSet()
	src := "package p\n\nfunc F() {}\n"
	file, err := parser.ParseFile(fset, "p.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	pkg := types.NewPackage("example.com/p", "p")
	info := &types.Info{
		Types: map[ast.Expr]types.TypeAndValue{},
		Defs:  map[*ast.Ident]types.Object{},
		Uses:  map[*ast.Ident]types.Object{},
	}

	var active, peak atomic.Int32
	enter := func() func() {
		cur := active.Add(1)
		for {
			prev := peak.Load()
			if cur <= prev || peak.CompareAndSwap(prev, cur) {
				break
			}
		}
		return func() { active.Add(-1) }
	}

	var baseDone atomic.Bool
	base := &analysis.Analyzer{
		Name: "base",
		Doc:  "base",
		Run: func(*analysis.Pass) (any, error) {
			defer enter()()
			baseDone.Store(true)
			return "base-ok", nil
		},
	}
	makeWorker := func(name string, delay time.Duration) *analysis.Analyzer {
		return &analysis.Analyzer{
			Name:     name,
			Doc:      name,
			Requires: []*analysis.Analyzer{base},
			Run: func(pass *analysis.Pass) (any, error) {
				defer enter()()
				if !baseDone.Load() || pass.ResultOf[base] != "base-ok" {
					return nil, fmt.Errorf("%s ran before base completed", name)
				}
				time.Sleep(delay)
				pass.Report(analysis.Diagnostic{Pos: file.Package, Message: "msg-" + name})
				return name, nil
			},
		}
	}
	a1 := makeWorker("a1", 25*time.Millisecond)
	a2 := makeWorker("a2", 15*time.Millisecond)
	a3 := makeWorker("a3", 5*time.Millisecond)
	a4 := &analysis.Analyzer{
		Name:     "a4",
		Doc:      "a4",
		Requires: []*analysis.Analyzer{a1, a2},
		Run: func(pass *analysis.Pass) (any, error) {
			defer enter()()
			if pass.ResultOf[a1] != "a1" || pass.ResultOf[a2] != "a2" {
				return nil, fmt.Errorf("a4 missing required results")
			}
			pass.Report(analysis.Diagnostic{Pos: file.Package, Message: "msg-a4"})
			return "a4", nil
		},
	}

	run := []*analysis.Analyzer{base, a1, a2, a3, a4}
	g := &graph{
		env:    Env{GOARCH: runtime.GOARCH},
		report: map[*analysis.Analyzer]string{a1: "a1", a2: "a2", a3: "a3", a4: "a4"},
		anSem:  make(chan struct{}, 2),
	}
	n := &node{
		g:       g,
		pkg:     &Package{ID: "example.com/p", Name: "p", Dir: t.TempDir(), GoFiles: []string{"p.go"}},
		mode:    modeFull,
		run:     run,
		reports: map[*analysis.Analyzer]bool{a1: true, a2: true, a3: true, a4: true},
	}
	if err := n.analyze(context.Background(), fset, []*ast.File{file}, pkg, info, nil, false); err != nil {
		t.Fatalf("analyze failed: %v", err)
	}
	if len(n.analyzerErrs) > 0 {
		t.Fatalf("unexpected analyzer errors: %v", n.analyzerErrs)
	}
	if got := peak.Load(); got != 2 {
		t.Fatalf("peak concurrent analyzers = %d, want 2 (bounded by anSem)", got)
	}
	gotMsgs := make([]string, len(n.findings))
	for i, f := range n.findings {
		gotMsgs[i] = f.Message
	}
	wantMsgs := []string{"msg-a1", "msg-a2", "msg-a3", "msg-a4"}
	if !slices.Equal(gotMsgs, wantMsgs) {
		t.Fatalf("finding order = %v, want %v", gotMsgs, wantMsgs)
	}
}
