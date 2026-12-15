package typed

import (
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/versatile-sh/vxc/kit/cache"
	"github.com/versatile-sh/vxc/kit/port"
	"github.com/versatile-sh/vxc/lint/rule"
)

func memoInputs() (Env, []*Package, Options) {
	pkgs := []*Package{{ID: "example.com/m", Name: "m", Dir: "/src/m", GoFiles: []string{"/src/m/m.go"}, Sums: []cache.Key{{1}}}}
	opts := Options{Dir: "/src/m", Patterns: []string{"./..."}, Analyzers: []Analyzer{{Analyzer: Registry["printf"].Analyzer}}, Version: "v", Settings: "s"}
	return Env{GoVersion: "go1.27"}, pkgs, opts
}

func TestRunMemoKeyCoversEveryInput(t *testing.T) {
	env, pkgs, opts := memoInputs()
	base, ok := runMemoKey(env, pkgs, opts)
	if !ok {
		t.Fatal("no memo key for a plain package")
	}
	if again, _ := runMemoKey(env, pkgs, opts); again != base {
		t.Fatal("the key is not deterministic")
	}
	changes := map[string]func(*Env, []*Package, *Options){
		"analyzer": func(_ *Env, _ []*Package, o *Options) {
			o.Analyzers = []Analyzer{{Analyzer: Registry["lostcancel"].Analyzer}}
		},
		"settings": func(_ *Env, _ []*Package, o *Options) { o.Settings = "t" },
		"version":  func(_ *Env, _ []*Package, o *Options) { o.Version = "w" },
		"file sum": func(_ *Env, p []*Package, _ *Options) { p[0].Sums = []cache.Key{{2}} },
		"go":       func(e *Env, _ []*Package, _ *Options) { e.GoVersion = "go1.28" },
		"goos":     func(e *Env, _ []*Package, _ *Options) { e.GOOS = "plan9" },
		"goarch":   func(e *Env, _ []*Package, _ *Options) { e.GOARCH = "arm64" },
		"cgo":      func(e *Env, _ []*Package, _ *Options) { e.CgoEnabled = "1" },
		"goflags":  func(e *Env, _ []*Package, _ *Options) { e.GoFlags = "-tags=x" },
		"goexp":    func(e *Env, _ []*Package, _ *Options) { e.Experiment = "x" },
		"goroot":   func(e *Env, _ []*Package, _ *Options) { e.GOROOT = "/other" },
		"tags":     func(e *Env, _ []*Package, _ *Options) { e.Tags = []string{"x"} },
		"go files": func(_ *Env, p []*Package, _ *Options) { p[0].GoFiles = []string{"/src/m/n.go"} },
	}
	for name, change := range changes {
		e, p, o := memoInputs()
		change(&e, p, &o)
		if k, ok := runMemoKey(e, p, o); !ok || k == base {
			t.Errorf("%s: key unchanged (ok=%v)", name, ok)
		}
	}
	eFix, pFix, oFix := memoInputs()
	oFix.CollectFixes = true
	if k, ok := runMemoKey(eFix, pFix, oFix); !ok || k != base {
		t.Errorf("CollectFixes changed runMemoKey (ok=%v): got %x, want %x", ok, k, base)
	}
	e, p, o := memoInputs()
	p = append(p, &Package{ID: "net", Name: "net", Dir: "/goroot/src/net", Standard: true, GoFiles: []string{"net.go"}, CgoFiles: []string{"cgo_linux.go"}})
	cgo, ok := runMemoKey(e, p, o)
	if !ok {
		t.Fatal("a standard package with cgo files blocks the memo")
	}
	p[1].CgoFiles = []string{"cgo_bsd.go"}
	if k, _ := runMemoKey(e, p, o); k == cgo {
		t.Error("the cgo files of a standard package are not in the key")
	}
	eTest, pTest, oTest := memoInputs()
	pTest = append(pTest,
		&Package{ID: "example.com/m.test", Name: "main", Dir: "/src/m", GoFiles: []string{"_testmain.go"}},
		&Package{ID: "example.com/other.test", Name: "main", Dir: "/src/other", GoFiles: []string{"/cache/go-build/ab/cd-d"}},
		&Package{ID: "unsafe", Name: "unsafe", Standard: true},
	)
	if k, ok := runMemoKey(eTest, pTest, oTest); !ok || k != base {
		t.Fatalf("synthetic .test / unsafe packages broke runMemoKey (ok=%v): got %x, want %x", ok, k, base)
	}
	skips := map[string]func([]*Package){
		"cgo":           func(p []*Package) { p[0].CgoFiles = []string{"/src/m/c.go"} },
		"listing error": func(p []*Package) { p[0].Error = &struct{ Err string }{"x"} },
		"missing sums":  func(p []*Package) { p[0].Sums = nil },
	}
	for name, skip := range skips {
		e, p, o := memoInputs()
		skip(p)
		if _, ok := runMemoKey(e, p, o); ok {
			t.Errorf("%s: the run is memoised", name)
		}
	}
}

func TestRunMemoRoundTrips(t *testing.T) {
	s := cache.NewMemory()
	want := Result{Findings: []port.Finding{{Pos: token.Position{Filename: "/src/m/m.go", Line: 3, Column: 2, Offset: 20}, Rule: "printf", Message: "bad", Seq: 5}, {Pos: token.Position{Filename: "/src/m/m.go", Line: 29}, Rule: "revive", Message: "file-length-limit: x", Lines: port.LineRange{From: 29}}}, Stats: Stats{Packages: 4, Roots: 1}}
	k := cache.Key{9}
	if err := saveMemo(s, k, want, false); err != nil {
		t.Fatal(err)
	}
	got, ok := loadMemo(s, k, false)
	if !ok || !slices.Equal(got.Findings, want.Findings) || got.Stats.Packages != 4 || got.Stats.Hits != 4 {
		t.Fatalf("loadMemo = %+v, %v", got, ok)
	}
	if _, ok := loadMemo(s, k, true); ok {
		t.Fatal("loadMemo(wantFixes=true) hit without run-fixes sidecar")
	}
	if _, ok := loadMemo(s, cache.Key{8}, false); ok {
		t.Fatal("a missing memo loads")
	}
}

func TestRunMemoRoundTripsFixes(t *testing.T) {
	s := &fixSpyStore{Memory: cache.NewMemory()}
	want := Result{
		Findings: []port.Finding{{Pos: token.Position{Filename: "/src/m/m.go", Line: 3, Column: 2, Offset: 20}, Rule: "modernize", Message: "replace", Seq: 1}},
		Fixes: []port.FindingFix{{
			Finding: 0,
			Fixes: []port.SuggestedFix{{
				Message: "use any",
				Edits:   []port.TextEdit{{File: "/src/m/m.go", Start: 20, End: 31, NewText: []byte("any")}},
			}},
		}},
		PkgNames:   map[string]map[string]string{"/src/m": {"fmt": "fmt"}},
		FileHashes: map[string][32]byte{"/src/m/m.go": {1, 2, 3}},
		Stats:      Stats{Packages: 2, Roots: 1},
	}
	k := cache.Key{11}
	if err := saveMemo(s, k, want, true); err != nil {
		t.Fatal(err)
	}
	got, ok := loadMemo(s, k, true)
	if !ok || !slices.Equal(got.Findings, want.Findings) || !reflect.DeepEqual(got.Fixes, want.Fixes) || !reflect.DeepEqual(got.PkgNames, want.PkgNames) || !reflect.DeepEqual(got.FileHashes, want.FileHashes) {
		t.Fatalf("loadMemo(wantFixes=true) = %+v, %v", got, ok)
	}
	s.reset()
	plain, ok := loadMemo(s, k, false)
	if !ok || !slices.Equal(plain.Findings, want.Findings) || len(plain.Fixes) != 0 || len(plain.PkgNames) != 0 || len(plain.FileHashes) != 0 {
		t.Fatalf("loadMemo(wantFixes=false) = %+v, %v", plain, ok)
	}
	if slices.Contains(s.gets, part(k, "run-fixes")) {
		t.Fatal("loadMemo(wantFixes=false) read run-fixes sidecar")
	}
}

func TestRunMemoKeyChangesWithTheRuleVersion(t *testing.T) {
	env, pkgs, opts := memoInputs()
	name := Registry["printf"].Name
	rule.Typed{Name: name, Version: "1", Run: func(*rule.Pass) error { return nil }}.Analyzer()
	one, _ := runMemoKey(env, pkgs, opts)
	rule.Typed{Name: name, Version: "2", Run: func(*rule.Pass) error { return nil }}.Analyzer()
	two, _ := runMemoKey(env, pkgs, opts)
	rule.Typed{Name: name, Run: func(*rule.Pass) error { return nil }}.Analyzer()
	if one == two {
		t.Fatal("a new rule version leaves the memo key unchanged")
	}
}

func TestRunMemoSkipsEmptyRunFixesSidecar(t *testing.T) {
	s := &fixSpyStore{Memory: cache.NewMemory()}
	want := Result{
		Findings: []port.Finding{{Pos: token.Position{Filename: "/src/m/m.go", Line: 3, Column: 2, Offset: 20}, Rule: "printf", Message: "bad", Seq: 1}},
		Stats:    Stats{Packages: 3, Roots: 1},
	}
	k := cache.Key{12}
	if err := saveMemo(s, k, want, true); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(s.puts, part(k, "run-fixes")) {
		t.Fatal("saveMemo wrote empty run-fixes sidecar when len(Fixes) == 0")
	}
	s.reset()
	got, ok := loadMemo(s, k, true)
	if !ok || !slices.Equal(got.Findings, want.Findings) || len(got.Fixes) != 0 || got.Stats.Hits != 3 {
		t.Fatalf("loadMemo(wantFixes=true) = %+v, %v", got, ok)
	}
	if slices.Contains(s.gets, part(k, "run-fixes")) {
		t.Fatal("loadMemo(wantFixes=true) read run-fixes sidecar when memo had 0 fixes")
	}
}

func TestRunMemoHitsOnModuleWithTests(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.com/testmemo\n\ngo 1.22\n")
	write("p/p.go", "package p\n\nfunc Add(a, b int) int { return a + b }\n")
	write("p/p_test.go", "package p\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(1, 2) != 3 {\n\t\tt.Fatal(\"bad\")\n\t}\n}\n")
	write("p/p_ext_test.go", "package p_test\n\nimport (\n\t\"testing\"\n\n\t\"example.com/testmemo/p\"\n)\n\nfunc TestAddExt(t *testing.T) {\n\tif p.Add(2, 3) != 5 {\n\t\tt.Fatal(\"bad\")\n\t}\n}\n")

	for _, tc := range []struct {
		name   string
		lister Lister
	}{
		{"golist", GoList{}},
		{"kitload", KitLoad{Environ: os.Environ(), CacheDir: t.TempDir()}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &fixSpyStore{Memory: cache.NewMemory()}
			listStore := cache.NewMemory()
			as := []Analyzer{{Analyzer: Registry["printf"].Analyzer}}
			run := func(collect bool) Result {
				t.Helper()
				res, err := Run(t.Context(), Options{
					Dir:          dir,
					Patterns:     []string{"./..."},
					Analyzers:    as,
					Loader:       CachedList{List: tc.lister, Store: listStore},
					Store:        store,
					Workers:      2,
					Version:      "v1",
					Levers:       AllLevers(),
					CollectFixes: collect,
				})
				if err != nil || len(res.Errors) > 0 {
					t.Fatalf("Run err=%v errors=%v", err, res.Errors)
				}
				return res
			}

			r1 := run(false)
			if r1.Stats.Checked == 0 {
				t.Fatalf("cold run checked 0 packages: %+v", r1.Stats)
			}
			store.reset()
			r2 := run(true)
			if r2.Stats.Checked != 0 || r2.Stats.Hits != r2.Stats.Packages {
				t.Fatalf("warm run missed cache: %+v", r2.Stats)
			}
			store.mu.Lock()
			gets := len(store.gets)
			puts := len(store.puts)
			store.mu.Unlock()
			if gets != 1 || puts != 0 {
				t.Fatalf("warm run did not hit runMemo cleanly: gets=%d puts=%d (want gets=1 puts=0)", gets, puts)
			}
		})
	}
}
