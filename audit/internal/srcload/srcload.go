// Package srcload type-checks the dependencies of a package from source, on demand and in parallel, without compiling them.
package srcload

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"path/filepath"
	"sort"
	"sync"
)

// Package is one entry of go list -deps: where a package lives, which files build it and how its imports resolve.
type Package struct {
	ImportPath string
	Dir        string
	GoFiles    []string
	CgoFiles   []string
	Standard   bool
	Imports    []string
	ImportMap  map[string]string
	Error      *struct{ Err string }
}

// ListFields is the -json field list that Decode needs from go list.
const ListFields = "ImportPath,Dir,GoFiles,CgoFiles,Standard,Imports,ImportMap,Error"

// UserCgo reports whether a package outside the standard library has cgo files; its C types cannot be faked soundly, so callers fall back to compiled export data.
func UserCgo(pkgs []Package) bool {
	for _, p := range pkgs {
		if !p.Standard && len(p.CgoFiles) > 0 {
			return true
		}
	}
	return false
}

// Decode reads the stream go list -json prints.
func Decode(out []byte) ([]Package, error) {
	var pkgs []Package
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var p Package
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			return pkgs, nil
		} else if err != nil {
			return nil, fmt.Errorf("go list output: %w", err)
		}
		pkgs = append(pkgs, p)
	}
}

type entry struct {
	pkg  Package
	once sync.Once
	typ  *types.Package
	err  error
}

// Importer resolves import paths to packages type-checked from source with function bodies skipped.
type Importer struct {
	fset    *token.FileSet
	entries map[string]*entry
}

// New returns an Importer over pkgs; every package is parsed into fset.
func New(fset *token.FileSet, pkgs []Package) *Importer {
	im := &Importer{fset: fset, entries: make(map[string]*entry, len(pkgs))}
	for _, p := range pkgs {
		im.entries[p.ImportPath] = &entry{pkg: p}
	}
	return im
}

// Import implements types.Importer.
func (im *Importer) Import(path string) (*types.Package, error) {
	return im.resolve(path, nil)
}

func (im *Importer) resolve(path string, importMap map[string]string) (*types.Package, error) {
	if path == "unsafe" {
		return types.Unsafe, nil
	}
	if mapped, ok := importMap[path]; ok {
		path = mapped
	}
	e := im.entries[path]
	if e == nil {
		e = im.entries["vendor/"+path]
	}
	if e == nil {
		return nil, fmt.Errorf("no source for %s", path)
	}
	e.once.Do(func() { im.check(e) })
	return e.typ, e.err
}

type scoped struct {
	im *Importer
	m  map[string]string
}

func (s scoped) Import(path string) (*types.Package, error) { return s.im.resolve(path, s.m) }

func (im *Importer) check(e *entry) {
	names := append(append([]string(nil), e.pkg.GoFiles...), e.pkg.CgoFiles...)
	sort.Strings(names)
	files := make([]*ast.File, 0, len(names))
	for _, name := range names {
		f, _ := parser.ParseFile(im.fset, filepath.Join(e.pkg.Dir, name), nil, parser.SkipObjectResolution)
		if f != nil {
			files = append(files, f)
		}
	}
	if len(files) == 0 {
		e.err = fmt.Errorf("no go files in %s", e.pkg.ImportPath)
		return
	}
	conf := types.Config{
		Importer:                 scoped{im, e.pkg.ImportMap},
		Error:                    func(error) {},
		FakeImportC:              true,
		IgnoreFuncBodies:         true,
		DisableUnusedImportCheck: true,
	}
	e.typ, _ = conf.Check(e.pkg.ImportPath, im.fset, files, nil)
}

// Warm type-checks every package that the roots import, directly or not (not the roots themselves), with workers goroutines; it returns when all are done.
func (im *Importer) Warm(roots []string, workers int) {
	order := im.order(roots)
	var wg sync.WaitGroup
	next := make(chan *entry)
	for range max(workers, 1) {
		wg.Go(func() {
			for e := range next {
				e.once.Do(func() { im.check(e) })
			}
		})
	}
	for _, e := range order {
		next <- e
	}
	close(next)
	wg.Wait()
}

func (im *Importer) order(roots []string) []*entry {
	seen := map[string]bool{}
	var out []*entry
	var visit func(path string, m map[string]string)
	visit = func(path string, m map[string]string) {
		if mapped, ok := m[path]; ok {
			path = mapped
		}
		e := im.entries[path]
		if e == nil {
			e = im.entries["vendor/"+path]
		}
		if e == nil || seen[e.pkg.ImportPath] {
			return
		}
		seen[e.pkg.ImportPath] = true
		for _, dep := range e.pkg.Imports {
			visit(dep, e.pkg.ImportMap)
		}
		out = append(out, e)
	}
	for _, r := range roots {
		if e := im.entries[r]; e != nil {
			for _, dep := range e.pkg.Imports {
				visit(dep, e.pkg.ImportMap)
			}
		}
	}
	return out
}
