package typed

import (
	"bytes"
	"errors"
	"go/ast"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/kit/cache"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

type auditFact struct{ Name string }

func (*auditFact) AFact() {}

var auditMark = &analysis.Analyzer{
	Name:      "auditmark",
	Doc:       "marks every function and reports calls to marked functions of other packages",
	FactTypes: []analysis.Fact{new(auditFact)},
	Run: func(pass *analysis.Pass) (any, error) {
		for _, f := range pass.Files {
			ast.Inspect(f, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.FuncDecl:
					if obj := pass.TypesInfo.Defs[n.Name]; obj != nil {
						pass.ExportObjectFact(obj, &auditFact{Name: obj.Name()})
					}
				case *ast.SelectorExpr:
					var m auditFact
					if obj := pass.TypesInfo.Uses[n.Sel]; obj != nil && obj.Pkg() != pass.Pkg && pass.ImportObjectFact(obj, &m) {
						pass.Reportf(n.Pos(), "calls marked %s", m.Name)
					}
				}
				return true
			})
		}
		return nil, nil
	},
}

var auditPackages = &analysis.Analyzer{
	Name: "auditpkgs",
	Doc:  "reports the name of every package",
	Run: func(pass *analysis.Pass) (any, error) {
		pass.Reportf(pass.Files[0].Package, "package %s", pass.Pkg.Name())
		return nil, nil
	},
}

var auditBoom = &analysis.Analyzer{
	Name: "auditboom",
	Doc:  "panics on every package",
	Run: func(pass *analysis.Pass) (any, error) {
		panic("boom")
	},
}

func auditFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"go.mod":    "module example.com/audit\n\ngo 1.22\n",
		"a/a.go":    "package a\n\nfunc F() {}\n",
		"b/b.go":    "package b\n\nimport \"example.com/audit/a\"\n\nfunc G() { a.F() }\n",
		"main/m.go": "package main\n\nfunc main() {}\n",
	}
	for name, body := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func auditRun(t *testing.T, dir string, store cache.Store, as ...*analysis.Analyzer) Result {
	t.Helper()
	var list []Analyzer
	for _, a := range as {
		list = append(list, Analyzer{Analyzer: a})
	}
	res, err := Run(t.Context(), Options{Dir: dir, Patterns: []string{"./..."}, Analyzers: list, Loader: GoList{}, Store: store, Workers: 2, Version: "v1", Levers: AllLevers()})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func auditMessages(res Result) []string {
	var out []string
	for _, f := range res.Findings {
		out = append(out, filepath.Base(f.Pos.Filename)+": "+f.Message)
	}
	return out
}

type tamperStore struct {
	*cache.Memory
	mu     sync.Mutex
	puts   map[cache.Key]bool
	mutate func(raw []byte) ([]byte, bool)
	armed  bool
}

func (s *tamperStore) Put(k cache.Key, v []byte) error {
	s.mu.Lock()
	s.puts[k] = true
	s.mu.Unlock()
	return s.Memory.Put(k, v)
}

func (s *tamperStore) Get(k cache.Key) ([]byte, bool, error) {
	raw, ok, err := s.Memory.Get(k)
	if !s.armed || err != nil || !ok {
		return raw, ok, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for e := range s.puts {
		if part(e, "facts") == k {
			out, keep := s.mutate(raw)
			return out, keep, nil
		}
	}
	return raw, ok, nil
}

func newTamper(mutate func([]byte) ([]byte, bool)) *tamperStore {
	return &tamperStore{Memory: cache.NewMemory(), puts: map[cache.Key]bool{}, mutate: mutate}
}

func touchB(t *testing.T, dir string) {
	t.Helper()
	path := filepath.Join(dir, "b/b.go")
	if err := os.WriteFile(path, []byte("package b\n\nimport \"example.com/audit/a\"\n\nfunc G() { a.F(); _ = 1 }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestAMissingOrUndecodableFactsPartIsACacheMiss(t *testing.T) {
	for name, mutate := range map[string]func([]byte) ([]byte, bool){
		"missing":   func([]byte) ([]byte, bool) { return nil, false },
		"undecoded": func([]byte) ([]byte, bool) { return []byte{0xff}, true },
	} {
		t.Run(name, func(t *testing.T) {
			dir := auditFixture(t)
			store := newTamper(mutate)
			auditRun(t, dir, store, auditMark)
			touchB(t, dir)
			cold := auditRun(t, dir, nil, auditMark)
			if !slices.Contains(auditMessages(cold), "b.go: calls marked F") {
				t.Fatalf("the cold run does not report the call: %v", auditMessages(cold))
			}
			store.armed = true
			warm := auditRun(t, dir, store, auditMark)
			if len(warm.Errors) > 0 {
				t.Fatal(warm.Errors)
			}
			if got, want := auditMessages(warm), auditMessages(cold); !slices.Equal(got, want) {
				t.Fatalf("with the facts part %s: %v, cold run %v", name, got, want)
			}
		})
	}
}

func TestFactsThatDoNotDecodeFailTheRunInsteadOfBeingDropped(t *testing.T) {
	for name, mutate := range map[string]func([]byte) ([]byte, bool){
		"garbled stream": func(raw []byte) ([]byte, bool) {
			set, ok := decodeFactSet(raw)
			if !ok {
				return raw, true
			}
			set.Stream = bytes.Repeat([]byte{0xff}, len(set.Stream)+8)
			out, _ := set.encode()
			return out, true
		},
		"unknown type": func(raw []byte) ([]byte, bool) {
			set, ok := decodeFactSet(raw)
			if !ok {
				return raw, true
			}
			set.Heads[0].Type = "*typed.noSuchFact"
			out, _ := set.encode()
			return out, true
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := auditFixture(t)
			store := newTamper(mutate)
			auditRun(t, dir, store, auditMark)
			touchB(t, dir)
			store.armed = true
			res := auditRun(t, dir, store, auditMark)
			if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Error(), "facts") {
				t.Fatalf("errors %v, want one about the facts of a", res.Errors)
			}
		})
	}
}

func TestOneFailingAnalyzerKeepsTheFindingsAndFactsOfTheOthers(t *testing.T) {
	dir := auditFixture(t)
	for _, store := range []cache.Store{nil, cache.NewMemory()} {
		for range 2 {
			res := auditRun(t, dir, store, auditBoom, auditMark, auditPackages)
			got := auditMessages(res)
			for _, want := range []string{"a.go: package a", "b.go: package b", "m.go: package main", "b.go: calls marked F"} {
				if !slices.Contains(got, want) {
					t.Errorf("findings %v lack %q", got, want)
				}
			}
			if len(res.Errors) != 3 {
				t.Fatalf("errors %v, want one per package", res.Errors)
			}
			for _, e := range res.Errors {
				ae, ok := errors.AsType[*AnalyzerError](e)
				if !ok || ae.Analyzer != "auditboom" {
					t.Fatalf("error %v is not the failure of auditboom", e)
				}
				p, ok := errors.AsType[*typedapi.AnalyzerPanicError](e)
				if !ok || p.Analyzer != ae.Analyzer || p.Package != filepath.Base(ae.Package) || !p.Initial || p.Message != "boom" || p.Stack == "" {
					t.Errorf("wrong panic detail: %+v", p)
				}
				if !strings.Contains(e.Error(), "panic: boom") || !strings.Contains(e.Error(), "goroutine") {
					t.Errorf("the failure lost its message or its stack: %v", e)
				}
			}
		}
	}
}
