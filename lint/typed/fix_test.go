package typed

import (
	"bytes"
	"crypto/sha256"
	"go/ast"
	"go/parser"
	"go/token"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/kit/cache"
	"github.com/versatile-sh/vxc/kit/port"
)

func TestValidateFixesMirrorsDriverutil(t *testing.T) {
	fset := token.NewFileSet()
	srcA := "package p\n\nfunc f() { _ = 1 }\n"
	srcB := "package p\n\nfunc g() { _ = 2 }\n"
	fA := fset.AddFile("/m/a.go", fset.Base(), len(srcA))
	fB := fset.AddFile("/m/b.go", fset.Base(), len(srcB))
	baseA := token.Pos(fA.Base())
	endA := token.Pos(fA.Base() + fA.Size())
	baseB := token.Pos(fB.Base())

	t.Run("stable sort and invalid end becomes insertion", func(t *testing.T) {
		in := []analysis.SuggestedFix{{
			Message: "reorder",
			TextEdits: []analysis.TextEdit{
				{Pos: baseA + 10, End: baseA + 15, NewText: []byte("del")},
				{Pos: baseA + 5, End: baseA + 5, NewText: []byte("ins1")},
				{Pos: baseA + 5, End: baseA + 5, NewText: []byte("ins2")},
				{Pos: baseA + 10, End: token.NoPos, NewText: []byte("insBeforeDel")},
			},
		}}
		got, ok := validateFixes(fset, in)
		if !ok || len(got) != 1 || len(got[0].TextEdits) != 4 {
			t.Fatalf("validateFixes = %+v, %v", got, ok)
		}
		e := got[0].TextEdits
		if string(e[0].NewText) != "ins1" || string(e[1].NewText) != "ins2" || string(e[2].NewText) != "insBeforeDel" || string(e[3].NewText) != "del" {
			t.Fatalf("unexpected edit order: %+v", e)
		}
		if e[2].End != e[2].Pos {
			t.Fatalf("invalid End was not normalized to Pos: %+v", e[2])
		}
		if in[0].TextEdits[3].End != token.NoPos {
			t.Fatal("validateFixes mutated input slice")
		}
	})

	t.Run("eof clamp into next file and past last file", func(t *testing.T) {
		endB := token.Pos(fB.Base() + fB.Size())
		for _, tc := range []struct {
			name    string
			pos     token.Pos
			end     token.Pos
			wantEnd token.Pos
		}{
			{"into next file", endA - 2, endA + 3, endA},
			{"past last file", endB - 2, endB + 9, endB},
		} {
			got, ok := validateFixes(fset, []analysis.SuggestedFix{{
				Message: tc.name,
				TextEdits: []analysis.TextEdit{
					{Pos: tc.pos, End: tc.end, NewText: []byte("x")},
				},
			}})
			if !ok || len(got) != 1 || got[0].TextEdits[0].End != tc.wantEnd {
				t.Errorf("%s: got %+v, %v; want End=%d", tc.name, got, ok, tc.wantEnd)
			}
		}
	})

	t.Run("rejects invalid fixes", func(t *testing.T) {
		endB := token.Pos(fB.Base() + fB.Size())
		cases := []struct {
			name  string
			fixes []analysis.SuggestedFix
		}{
			{"invalid pos", []analysis.SuggestedFix{{Message: "m", TextEdits: []analysis.TextEdit{{Pos: token.NoPos, End: baseA + 1}}}}},
			{"pos greater than end", []analysis.SuggestedFix{{Message: "m", TextEdits: []analysis.TextEdit{{Pos: baseA + 5, End: baseA + 3}}}}},
			{"cross file span", []analysis.SuggestedFix{{Message: "m", TextEdits: []analysis.TextEdit{{Pos: baseA + 1, End: baseB + 15}}}}},
			{"out of bounds end", []analysis.SuggestedFix{{Message: "m", TextEdits: []analysis.TextEdit{{Pos: endB - 1, End: endB + 10}}}}},
			{"overlapping edits", []analysis.SuggestedFix{{Message: "m", TextEdits: []analysis.TextEdit{
				{Pos: baseA + 2, End: baseA + 8},
				{Pos: baseA + 6, End: baseA + 10},
			}}}},
			{"overlap with eof clamped edit", []analysis.SuggestedFix{{Message: "m", TextEdits: []analysis.TextEdit{
				{Pos: endA - 5, End: endA - 1},
				{Pos: endA - 3, End: endA + 2},
			}}}},
			{"duplicate message", []analysis.SuggestedFix{
				{Message: "same", TextEdits: []analysis.TextEdit{{Pos: baseA + 1, End: baseA + 2}}},
				{Message: "same", TextEdits: []analysis.TextEdit{{Pos: baseA + 3, End: baseA + 4}}},
			}},
			{"duplicate empty message", []analysis.SuggestedFix{
				{Message: "", TextEdits: []analysis.TextEdit{{Pos: baseA + 1, End: baseA + 2}}},
				{Message: "", TextEdits: []analysis.TextEdit{{Pos: baseA + 3, End: baseA + 4}}},
			}},
		}
		for _, tc := range cases {
			if got, ok := validateFixes(fset, tc.fixes); ok {
				t.Errorf("%s: unexpectedly accepted: %+v", tc.name, got)
			}
		}
	})

	t.Run("allows adjacent edits and multi file fix", func(t *testing.T) {
		got, ok := validateFixes(fset, []analysis.SuggestedFix{{
			Message: "ok",
			TextEdits: []analysis.TextEdit{
				{Pos: baseA + 2, End: baseA + 5},
				{Pos: baseA + 5, End: baseA + 8},
				{Pos: baseB + 1, End: baseB + 3},
			},
		}})
		if !ok || len(got) != 1 || len(got[0].TextEdits) != 3 {
			t.Fatalf("got %+v, %v", got, ok)
		}
	})
}

func TestFixSidecarCodecRoundTripsAndRejectsGarbage(t *testing.T) {
	want := fixSidecar{
		Fixes: []port.FindingFix{
			{
				Finding: 2,
				Fixes: []port.SuggestedFix{
					{
						Message: "replace interface{}",
						Edits: []port.TextEdit{
							{File: "/m/a.go", Start: 12, End: 23, NewText: []byte("any")},
							{File: "/m/a.go", Start: 30, End: 35, NewText: nil},
						},
					},
					{
						Message: "alt",
						Edits:   []port.TextEdit{{File: "/m/b.go", Start: 0, End: 0, NewText: []byte("// x\n")}},
					},
				},
			},
		},
		PkgNames: map[string]string{
			"fmt":             "fmt",
			"example.com/m/q": "customq",
		},
		FileHashes: map[string][32]byte{
			"/m/a.go": sha256.Sum256([]byte("a")),
			"/m/b.go": sha256.Sum256([]byte("b")),
		},
	}
	raw, err := encodeFixes(want)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := decodeFixes(raw)
	if !ok || !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded %+v, %v; want %+v", got, ok, want)
	}
	for i := range raw {
		if _, ok := decodeFixes(raw[:i]); ok {
			t.Fatalf("a %d-byte prefix of a %d-byte fix sidecar decoded", i, len(raw))
		}
	}
	empty, err := encodeFixes(fixSidecar{})
	if err != nil {
		t.Fatal(err)
	}
	gotEmpty, ok := decodeFixes(empty)
	if !ok || !reflect.DeepEqual(gotEmpty, fixSidecar{}) {
		t.Fatalf("empty sidecar = %+v, %v", gotEmpty, ok)
	}
	if _, err := encodeFixes(fixSidecar{Fixes: []port.FindingFix{{Finding: -1}}}); err == nil {
		t.Fatal("negative finding index encoded")
	}
	r := rand.New(rand.NewPCG(7, 11))
	for range 20000 {
		b := make([]byte, r.IntN(96))
		for i := range b {
			b[i] = byte(r.Uint32())
		}
		decodeFixes(b)
	}
}

func TestFixCollectorGuards(t *testing.T) {
	dir := t.TempDir()
	fset := token.NewFileSet()
	normalPath := filepath.Join(dir, "normal.go")
	genPath := filepath.Join(dir, "gen.go")
	linePath := filepath.Join(dir, "line.go")
	cgoCachePath := filepath.Join(t.TempDir(), "ab123-d")

	normalSrc := "package p\n\nfunc F() { _ = 1 }\n"
	genSrc := "// Code generated by tool. DO NOT EDIT.\n\npackage p\n\nfunc G() { _ = 2 }\n"
	lineSrc := "package p\n\n//line fake.go:40\nfunc H() { _ = 3 }\n"
	cgoSrc := "//line " + filepath.Join(dir, "cgo.go") + ":1\npackage p\n\nfunc C() { _ = 4 }\n"

	parse := func(name, src string) *ast.File {
		t.Helper()
		f, err := parser.ParseFile(fset, name, src, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	syntax := []*ast.File{
		parse(normalPath, normalSrc),
		parse(genPath, genSrc),
		parse(linePath, lineSrc),
		parse(cgoCachePath, cgoSrc),
	}
	n := &node{
		g: &graph{},
		pkg: &Package{
			ID:       "example.com/m/p",
			Name:     "p",
			Dir:      dir,
			GoFiles:  []string{"normal.go", "gen.go", "line.go"},
			CgoFiles: []string{"cgo.go"},
			Compiled: []string{normalPath, genPath, linePath, cgoCachePath},
			Module:   &Module{Path: "example.com/m", Dir: dir, Main: true},
		},
	}
	fc := newFixCollector(n, fset, syntax)

	editOf := func(f *ast.File, substr string) analysis.TextEdit {
		t.Helper()
		tf := fset.File(f.FileStart)
		var src string
		switch tf.Name() {
		case normalPath:
			src = normalSrc
		case genPath:
			src = genSrc
		case linePath:
			src = lineSrc
		case cgoCachePath:
			src = cgoSrc
		}
		off := strings.Index(src, substr)
		if off < 0 {
			t.Fatalf("%q not found", substr)
		}
		return analysis.TextEdit{
			Pos:     tf.Pos(off),
			End:     tf.Pos(off + len(substr)),
			NewText: []byte("9"),
		}
	}

	got := fc.collect([]analysis.SuggestedFix{
		{Message: "normal", TextEdits: []analysis.TextEdit{editOf(syntax[0], "1")}},
		{Message: "generated", TextEdits: []analysis.TextEdit{editOf(syntax[1], "2")}},
		{Message: "line-redirect", TextEdits: []analysis.TextEdit{editOf(syntax[2], "3")}},
		{Message: "cgo-cache", TextEdits: []analysis.TextEdit{editOf(syntax[3], "4")}},
	})
	if len(got) != 1 || got[0].Message != "normal" {
		t.Fatalf("got %+v; want only normal fix", got)
	}
	ed := got[0].Edits[0]
	if ed.File != normalPath || normalSrc[ed.Start:ed.End] != "1" || string(ed.NewText) != "9" {
		t.Fatalf("unexpected resolved edit: %+v", ed)
	}

	for _, tc := range []struct {
		name string
		mod  func(*node)
	}{
		{"standard", func(x *node) { x.pkg.Standard = true }},
		{"nil module", func(x *node) { x.pkg.Module = nil }},
		{"non-main module", func(x *node) { x.pkg.Module = &Module{Path: "example.com/dep", Version: "v1.0.0", Main: false} }},
		{"vendor dir", func(x *node) {
			x.g.vendorDirs = []string{filepath.Join(dir, "vendor") + string(filepath.Separator)}
			x.pkg.Dir = filepath.Join(dir, "vendor", "example.com", "v")
		}},
	} {
		x := &node{
			g: &graph{},
			pkg: &Package{
				ID:     "example.com/m/p",
				Dir:    dir,
				Module: &Module{Path: "example.com/m", Dir: dir, Main: true},
			},
		}
		tc.mod(x)
		if x.fixable() {
			t.Errorf("%s: node should not be fixable", tc.name)
		}
	}
}

type fixSpyStore struct {
	*cache.Memory
	mu   sync.Mutex
	gets []cache.Key
	puts []cache.Key
}

func (s *fixSpyStore) Get(k cache.Key) ([]byte, bool, error) {
	s.mu.Lock()
	s.gets = append(s.gets, k)
	s.mu.Unlock()
	return s.Memory.Get(k)
}

func (s *fixSpyStore) Put(k cache.Key, v []byte) error {
	s.mu.Lock()
	s.puts = append(s.puts, k)
	s.mu.Unlock()
	return s.Memory.Put(k, v)
}

func (s *fixSpyStore) reset() {
	s.mu.Lock()
	s.gets = nil
	s.puts = nil
	s.mu.Unlock()
}

func (s *fixSpyStore) hasFixesPart(keys []cache.Key) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	all := make(map[cache.Key]bool, len(keys))
	for _, k := range keys {
		all[k] = true
	}
	for _, k := range s.puts {
		if all[part(k, "fixes")] {
			return true
		}
	}
	return false
}

var testFixAnalyzer = &analysis.Analyzer{
	Name: "testfix",
	Doc:  "reports calls to Old and suggests replacing Old with New",
	Run: func(pass *analysis.Pass) (any, error) {
		for _, f := range pass.Files {
			ast.Inspect(f, func(n ast.Node) bool {
				id, ok := n.(*ast.Ident)
				if !ok {
					return true
				}
				switch id.Name {
				case "Old":
					pass.Report(analysis.Diagnostic{
						Pos:     id.Pos(),
						End:     id.End(),
						Message: "replace Old",
						Related: []analysis.RelatedInformation{{Pos: id.Pos(), Message: "here"}},
						SuggestedFixes: []analysis.SuggestedFix{{
							Message: "use New",
							TextEdits: []analysis.TextEdit{{
								Pos:     id.Pos(),
								End:     id.End(),
								NewText: []byte("New"),
							}},
						}},
					})
				case "NoFix":
					pass.Reportf(id.Pos(), "no fix here")
				}
				return true
			})
		}
		return nil, nil
	},
}

func TestCollectFixesSortingSidecarCacheAndMetadata(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"go.mod": "module example.com/fixmod\n\ngo 1.22\n",
		"dep/dep.go": `package customdep

func New() {}
func Old() {}
`,
		"a/z.go": `package a

import (
	"fmt"

	"example.com/fixmod/dep"
)

func Z() {
	fmt.Println()
	customdep.Old()
}
`,
		"a/a.go": `package a

import "example.com/fixmod/dep"

func NoFix() {}

func A() {
	NoFix()
	customdep.Old()
}
`,
		"clean/clean.go": `package clean

func Clean() {}
`,
	}
	for rel, body := range files {
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	store := &fixSpyStore{Memory: cache.NewMemory()}
	depStore := cache.NewMemory()
	as := []Analyzer{{Analyzer: testFixAnalyzer}}
	runWith := func(collect bool, patterns ...string) Result {
		t.Helper()
		res, err := Run(t.Context(), Options{
			Dir:          dir,
			Patterns:     patterns,
			Analyzers:    as,
			Loader:       GoList{},
			Store:        store,
			DepStore:     depStore,
			Workers:      2,
			Version:      "v1",
			Levers:       AllLevers(),
			CollectFixes: collect,
		})
		if err != nil || len(res.Errors) > 0 {
			t.Fatalf("Run(collect=%v) err=%v errors=%v", collect, err, res.Errors)
		}
		return res
	}

	ro := runWith(false, "./a", "./clean")
	if len(ro.Fixes) != 0 || len(ro.PkgNames) != 0 || len(ro.FileHashes) != 0 {
		t.Fatalf("read-only run returned fixes metadata: fixes=%v pkgNames=%v hashes=%v", ro.Fixes, ro.PkgNames, ro.FileHashes)
	}
	if !store.hasFixesPart(store.puts) {
		t.Fatal("read-only run with Store != nil did not write fixes sidecar")
	}

	roKeys := make(map[cache.Key]bool)
	store.mu.Lock()
	for _, k := range store.puts {
		roKeys[part(k, "fixes")] = true
	}
	store.mu.Unlock()

	store.reset()
	fix1 := runWith(true, "./a", "./clean")
	if fix1.Stats.Checked != 0 || fix1.Stats.Hits != fix1.Stats.Packages {
		t.Fatalf("-fix after plain lint did not reuse 100%% of cached packages: checked=%v stats=%+v", fix1.Checked, fix1.Stats)
	}
	if len(fix1.Fixes) != 2 {
		t.Fatalf("got %d FindingFixes, want 2: %+v", len(fix1.Fixes), fix1.Fixes)
	}
	for i, ff := range fix1.Fixes {
		if i > 0 && ff.Finding <= fix1.Fixes[i-1].Finding {
			t.Fatalf("Fixes not strictly ordered by Finding index: %+v", fix1.Fixes)
		}
		f := fix1.Findings[ff.Finding]
		if f.Rule != "testfix" || f.Message != "replace Old" || f.IsRelated() {
			t.Fatalf("FindingFix[%d] points to wrong finding %+v", i, f)
		}
		ed := ff.Fixes[0].Edits[0]
		if ed.File != f.Pos.Filename {
			t.Fatalf("edit file %s != finding file %s", ed.File, f.Pos.Filename)
		}
		src, err := os.ReadFile(ed.File)
		if err != nil {
			t.Fatal(err)
		}
		if got := string(src[ed.Start:ed.End]); got != "Old" {
			t.Fatalf("edit slice %s[%d:%d] = %q, want Old", ed.File, ed.Start, ed.End, got)
		}
		if sum := sha256.Sum256(src); fix1.FileHashes[ed.File] != sum {
			t.Fatalf("FileHashes[%s] mismatch", ed.File)
		}
	}
	aDir := filepath.Clean(filepath.Join(dir, "a"))
	if got := fix1.PkgNames[aDir]["example.com/fixmod/dep"]; got != "customdep" {
		t.Fatalf("PkgNames[%s][dep] = %q, want customdep (full=%v)", aDir, got, fix1.PkgNames)
	}
	if got := fix1.PkgNames[aDir]["fmt"]; got != "fmt" {
		t.Fatalf("PkgNames[%s][fmt] = %q, want fmt", aDir, got)
	}

	fix2 := runWith(true, "./a", "./clean")
	if fix2.Stats.Checked != 0 || fix2.Stats.Hits != fix2.Stats.Packages {
		t.Fatalf("second -fix run did not hit cache for all packages (including clean): checked=%v stats=%+v", fix2.Checked, fix2.Stats)
	}
	if !reflect.DeepEqual(fix2.Fixes, fix1.Fixes) || !reflect.DeepEqual(fix2.PkgNames, fix1.PkgNames) || !reflect.DeepEqual(fix2.FileHashes, fix1.FileHashes) {
		t.Fatalf("cached -fix run differed:\ngot  %+v\nwant %+v", fix2, fix1)
	}

	store.reset()
	ro2 := runWith(false, "./a", "./clean")
	if ro2.Stats.Checked != 0 || len(ro2.Fixes) != 0 || len(ro2.PkgNames) != 0 || len(ro2.FileHashes) != 0 {
		t.Fatalf("read-only after -fix: checked=%d fixes=%v pkgNames=%v hashes=%v", ro2.Stats.Checked, ro2.Fixes, ro2.PkgNames, ro2.FileHashes)
	}
	store.mu.Lock()
	for _, k := range store.gets {
		if roKeys[k] {
			store.mu.Unlock()
			t.Fatal("read-only run read fixes sidecar")
		}
	}
	store.mu.Unlock()
}

func TestNodeComputeKeyUnchangedByCollectFixes(t *testing.T) {
	dir := t.TempDir()
	src := []byte("package p\n\nfunc F() {}\n")
	if err := os.WriteFile(filepath.Join(dir, "p.go"), src, 0o600); err != nil {
		t.Fatal(err)
	}
	makeNode := func(collect bool) *node {
		g := &graph{
			env:   Env{GoVersion: "go1.22", GOOS: "linux", GOARCH: "amd64"},
			opts:  Options{Version: "v1", Settings: "s", Levers: AllLevers(), CollectFixes: collect},
			confs: newConfDigests(true),
		}
		return &node{
			g:      g,
			mode:   modeFull,
			runKey: "rk",
			pkg: &Package{
				ID:      "example.com/p",
				Name:    "p",
				Dir:     dir,
				GoFiles: []string{"p.go"},
				Module:  &Module{Path: "example.com/p", Dir: dir, GoVersion: "1.22", Main: true},
			},
		}
	}
	kFalse := makeNode(false).computeKey([][]byte{src})
	kTrue := makeNode(true).computeKey([][]byte{src})
	if kFalse != kTrue {
		t.Fatalf("computeKey differed by CollectFixes: false=%x true=%x", kFalse, kTrue)
	}
}

func TestUnifiedCacheWithRunMemoAndIncrementalEdit(t *testing.T) {
	dir := t.TempDir()
	writeFile := func(rel, body string) {
		t.Helper()
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeFile("go.mod", "module example.com/memomod\n\ngo 1.22\n")
	writeFile("a/a.go", "package a\n\nfunc Old() {}\nfunc UseA() { Old() }\n")
	writeFile("b/b.go", "package b\n\nfunc Old() {}\nfunc UseB() { Old() }\n")

	store := &fixSpyStore{Memory: cache.NewMemory()}
	listStore := cache.NewMemory()
	as := []Analyzer{{Analyzer: testFixAnalyzer}}
	run := func(collect bool) Result {
		t.Helper()
		res, err := Run(t.Context(), Options{
			Dir:          dir,
			Patterns:     []string{"./a", "./b"},
			Analyzers:    as,
			Loader:       CachedList{List: GoList{}, Store: listStore},
			Store:        store,
			Workers:      2,
			Version:      "v1",
			Levers:       AllLevers(),
			CollectFixes: collect,
		})
		if err != nil || len(res.Errors) > 0 {
			t.Fatalf("Run(collect=%v) err=%v errors=%v", collect, err, res.Errors)
		}
		return res
	}

	ro1 := run(false)
	if len(ro1.Fixes) != 0 || len(ro1.PkgNames) != 0 || len(ro1.FileHashes) != 0 {
		t.Fatalf("plain run returned fixes: %+v", ro1.Fixes)
	}

	fix1 := run(true)
	if fix1.Stats.Checked != 0 || fix1.Stats.Hits != fix1.Stats.Packages {
		t.Fatalf("-fix after cold plain lint rechecked packages: checked=%v stats=%+v", fix1.Checked, fix1.Stats)
	}
	if len(fix1.Fixes) != 4 {
		t.Fatalf("got %d fixes, want 4: %+v", len(fix1.Fixes), fix1.Fixes)
	}

	writeFile("b/b.go", "package b\n\nfunc Old() {}\nfunc UseB2() { Old() }\n")
	ro2 := run(false)
	if len(ro2.Fixes) != 0 {
		t.Fatalf("plain run after edit returned fixes: %+v", ro2.Fixes)
	}
	if !slices.Equal(ro2.Checked, []string{"example.com/memomod/b"}) {
		t.Fatalf("expected only pkg b to recheck after edit, got %v", ro2.Checked)
	}

	fix2 := run(true)
	if fix2.Stats.Checked != 0 || fix2.Stats.Hits != fix2.Stats.Packages {
		t.Fatalf("-fix after incremental plain lint rechecked packages: checked=%v stats=%+v", fix2.Checked, fix2.Stats)
	}
	if len(fix2.Fixes) != 4 {
		t.Fatalf("got %d fixes after incremental plain lint, want 4: %+v", len(fix2.Fixes), fix2.Fixes)
	}
	aFile := filepath.Join(dir, "a", "a.go")
	bFile := filepath.Join(dir, "b", "b.go")
	if _, ok := fix2.FileHashes[aFile]; !ok {
		t.Fatalf("missing FileHash for unchanged pkg a (%s): %v", aFile, fix2.FileHashes)
	}
	if _, ok := fix2.FileHashes[bFile]; !ok {
		t.Fatalf("missing FileHash for edited pkg b (%s): %v", bFile, fix2.FileHashes)
	}
}

func TestCleanPackagesSkipFixesSidecarWritesAndReads(t *testing.T) {
	dir := t.TempDir()
	writeFile := func(rel, body string) {
		t.Helper()
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeFile("go.mod", "module example.com/cleanmod\n\ngo 1.22\n")
	writeFile("a/a.go", "package a\n\nfunc CleanA() {}\n")
	writeFile("b/b.go", "package b\n\nfunc CleanB() {}\n")

	store := &fixSpyStore{Memory: cache.NewMemory()}
	as := []Analyzer{{Analyzer: testFixAnalyzer}}
	run := func(collect bool) Result {
		t.Helper()
		res, err := Run(t.Context(), Options{
			Dir:          dir,
			Patterns:     []string{"./a", "./b"},
			Analyzers:    as,
			Loader:       GoList{},
			Store:        store,
			Workers:      2,
			Version:      "v1",
			Levers:       AllLevers(),
			CollectFixes: collect,
		})
		if err != nil || len(res.Errors) > 0 {
			t.Fatalf("Run(collect=%v) err=%v errors=%v", collect, err, res.Errors)
		}
		return res
	}

	_ = run(false)
	if store.hasFixesPart(store.puts) {
		t.Fatal("cold run wrote empty fixes sidecar for clean packages")
	}
	store.reset()
	fix := run(true)
	if fix.Stats.Checked != 0 || fix.Stats.Hits != fix.Stats.Packages {
		t.Fatalf("warm -fix run on clean packages missed cache: checked=%v stats=%+v", fix.Checked, fix.Stats)
	}
	if len(fix.Fixes) != 0 {
		t.Fatalf("got unexpected fixes: %+v", fix.Fixes)
	}
	if store.hasFixesPart(store.gets) || store.hasFixesPart(store.puts) {
		t.Fatal("warm -fix run on clean packages read or wrote fixes sidecar")
	}
}

func TestCollectFixesWithModernize(t *testing.T) {
	dir := t.TempDir()
	src := "package p\n\nfunc F(x interface{}) interface{} { return x }\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/mod\n\ngo 1.22\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	pFile := filepath.Join(dir, "p.go")
	if err := os.WriteFile(pFile, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	as, err := Select([]string{"modernize"})
	if err != nil {
		t.Fatal(err)
	}
	res, err := Run(t.Context(), Options{
		Dir:          dir,
		Patterns:     []string{"./..."},
		Analyzers:    as,
		Loader:       GoList{},
		Store:        cache.NewMemory(),
		Workers:      2,
		Version:      "v1",
		Levers:       AllLevers(),
		CollectFixes: true,
	})
	if err != nil || len(res.Errors) > 0 {
		t.Fatalf("Run err=%v errors=%v", err, res.Errors)
	}
	if len(res.Fixes) == 0 {
		t.Fatalf("expected modernize fixes for interface{}, findings=%+v", res.Findings)
	}
	for _, ff := range res.Fixes {
		f := res.Findings[ff.Finding]
		if f.Pos.Filename != pFile {
			t.Fatalf("unexpected finding file %s", f.Pos.Filename)
		}
		for _, ed := range ff.Fixes[0].Edits {
			if got := src[ed.Start:ed.End]; got != "interface{}" {
				t.Fatalf("edit slice = %q, want interface{}", got)
			}
			if !bytes.Equal(ed.NewText, []byte("any")) {
				t.Fatalf("edit NewText = %q, want any", ed.NewText)
			}
		}
	}
}

func TestMissingOrCorruptFixesSidecarRecomputes(t *testing.T) {
	for name, mutate := range map[string]func([]byte) ([]byte, bool){
		"missing": func([]byte) ([]byte, bool) { return nil, false },
		"corrupt": func([]byte) ([]byte, bool) { return []byte{0xff, 0xff}, true },
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/c\n\ngo 1.22\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "c.go"), []byte("package c\n\nfunc Old() {}\nfunc Use() { Old() }\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			store := &fixTamperStore{Memory: cache.NewMemory(), puts: map[cache.Key]bool{}, mutate: mutate}
			as := []Analyzer{{Analyzer: testFixAnalyzer}}
			opts := Options{Dir: dir, Patterns: []string{"./..."}, Analyzers: as, Loader: GoList{}, Store: store, Workers: 2, Version: "v1", Levers: AllLevers(), CollectFixes: true}
			first, err := Run(t.Context(), opts)
			if err != nil || len(first.Errors) > 0 || len(first.Fixes) == 0 {
				t.Fatalf("first run: fixes=%d err=%v errs=%v", len(first.Fixes), err, first.Errors)
			}
			store.armed = true
			second, err := Run(t.Context(), opts)
			if err != nil || len(second.Errors) > 0 {
				t.Fatalf("second run: err=%v errs=%v", err, second.Errors)
			}
			if !reflect.DeepEqual(second.Fixes, first.Fixes) || second.Stats.Checked == 0 {
				t.Fatalf("second run: checked=%d fixes=%+v; want recomputed %+v", second.Stats.Checked, second.Fixes, first.Fixes)
			}
		})
	}
}

type fixTamperStore struct {
	*cache.Memory
	mu     sync.Mutex
	puts   map[cache.Key]bool
	mutate func([]byte) ([]byte, bool)
	armed  bool
}

func (s *fixTamperStore) Put(k cache.Key, v []byte) error {
	s.mu.Lock()
	s.puts[k] = true
	s.mu.Unlock()
	return s.Memory.Put(k, v)
}

func (s *fixTamperStore) Get(k cache.Key) ([]byte, bool, error) {
	raw, ok, err := s.Memory.Get(k)
	if !s.armed || err != nil || !ok {
		return raw, ok, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for e := range s.puts {
		if part(e, "fixes") == k {
			out, keep := s.mutate(raw)
			return out, keep, nil
		}
	}
	return raw, ok, nil
}

func TestAppendUniqueAndSortRemapsFixIndices(t *testing.T) {
	seen := map[port.Finding]bool{}
	fs1 := []finding{
		{File: "/m/z.go", Line: 10, Col: 2, Rule: "r", Message: "msgZ", Seq: 1},
		{File: "/m/z.go", Line: 10, Col: 2, Rule: "r", Message: "r" + port.RelatedInfo + "rel", MainFile: "/m/z.go", MainLine: 10, MainCol: 2, Nth: 1},
		{File: "/m/a.go", Line: 5, Col: 1, Rule: "r", Message: "msgA", Seq: 2},
	}
	fixes1 := []port.FindingFix{
		{Finding: 0, Fixes: []port.SuggestedFix{{Message: "fixZ", Edits: []port.TextEdit{{File: "/m/z.go", Start: 1, End: 2}}}}},
		{Finding: 2, Fixes: []port.SuggestedFix{{Message: "fixA", Edits: []port.TextEdit{{File: "/m/a.go", Start: 3, End: 4}}}}},
	}
	fs2 := []finding{
		{File: "/m/a.go", Line: 5, Col: 1, Rule: "r", Message: "msgA", Seq: 1},
		{File: "/m/b.go", Line: 1, Col: 1, Rule: "r", Message: "msgB", Seq: 2},
	}
	fixes2 := []port.FindingFix{
		{Finding: 0, Fixes: []port.SuggestedFix{{Message: "dupA", Edits: []port.TextEdit{{File: "/m/a.go", Start: 3, End: 4}}}}},
		{Finding: 1, Fixes: []port.SuggestedFix{{Message: "fixB", Edits: []port.TextEdit{{File: "/m/b.go", Start: 5, End: 6}}}}},
	}
	var out []port.Finding
	var fixes []port.FindingFix
	out, fixes = appendUniqueWithFixes(out, fixes, seen, fs1, fixes1)
	out, fixes = appendUniqueWithFixes(out, fixes, seen, fs2, fixes2)
	out, fixes = sortFindingsWithFixes(out, fixes)
	if len(out) != 4 || len(fixes) != 3 {
		t.Fatalf("out=%d fixes=%d; want 4 findings (incl related) and 3 fixes", len(out), len(fixes))
	}
	wantByMsg := map[string]string{"msgA": "fixA", "msgB": "fixB", "msgZ": "fixZ"}
	for i, ff := range fixes {
		if i > 0 && ff.Finding <= fixes[i-1].Finding {
			t.Fatalf("fixes not ordered by post-sort index: %+v", fixes)
		}
		f := out[ff.Finding]
		if got := ff.Fixes[0].Message; got != wantByMsg[f.Message] {
			t.Fatalf("finding[%d] (%s) mapped to %q, want %q", ff.Finding, f.Message, got, wantByMsg[f.Message])
		}
	}
}
