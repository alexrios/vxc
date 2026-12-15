// Package smell finds bad Go tests by reading their syntax: tests that assert nothing, compare a value with itself or sleep.
package smell

import (
	"cmp"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/report"
)

type fileUnit struct {
	set  *fileSet
	path string
	rel  string
	ctx  *fileCtx
	file *ast.File
}

type fileSet struct {
	dir     string
	goFiles []string
	units   []*fileUnit
	left    atomic.Int32
	found   []report.Finding
}

// Check parses the test files of pkgs and returns the test smells found, sorted by file, line, column and rule.
// The in-package and the external test files of a package are each analysed together, so a helper resolves across their files.
func Check(root string, pkgs []golist.Package) ([]report.Finding, error) {
	sets := collectSets(root, pkgs)
	var units []*fileUnit
	for _, s := range sets {
		units = append(units, s.units...)
	}
	if err := parallel(len(units), func(i int) error {
		u := units[i]
		units[i] = nil
		if err := parseUnit(u); err != nil {
			return err
		}
		if s := u.set; s.left.Add(-1) == 0 {
			s.found = analyzeSet(s)
			s.units = nil
		}
		return nil
	}); err != nil {
		return nil, err
	}
	all := []report.Finding{}
	for _, s := range sets {
		all = append(all, s.found...)
	}
	slices.SortFunc(all, compareFindings)
	return all, nil
}

func parallel(n int, fn func(i int) error) error {
	workers := max(1, min(runtime.NumCPU(), n))
	queue := make(chan int, n)
	for i := range n {
		queue <- i
	}
	close(queue)
	errs := make([]error, workers)
	var wg sync.WaitGroup
	for w := range workers {
		wg.Go(func() {
			for i := range queue {
				if err := fn(i); err != nil {
					errs[w] = err
					return
				}
			}
		})
	}
	wg.Wait()
	return errors.Join(errs...)
}

func collectSets(root string, pkgs []golist.Package) []*fileSet {
	var sets []*fileSet
	for _, p := range pkgs {
		for _, names := range [][]string{p.TestGoFiles, p.XTestGoFiles} {
			if len(names) == 0 {
				continue
			}
			set := &fileSet{dir: p.Dir, goFiles: p.GoFiles}
			for _, name := range names {
				path := filepath.Join(p.Dir, name)
				rel, err := filepath.Rel(root, path)
				if err != nil {
					rel = path
				}
				set.units = append(set.units, &fileUnit{set: set, path: path, rel: filepath.ToSlash(rel)})
			}
			set.left.Store(int32(len(set.units)))
			sets = append(sets, set)
		}
	}
	return sets
}

func parseUnit(u *fileUnit) error {
	src, err := os.ReadFile(u.path)
	if err != nil {
		return fmt.Errorf("smell: read %s: %w", u.rel, err)
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, u.path, src, parser.SkipObjectResolution)
	if err != nil {
		return fmt.Errorf("smell: parse %s: %w", u.rel, err)
	}
	u.file = f
	u.ctx = newFileCtx(u.rel, fset, f, src)
	return nil
}

func analyzeSet(set *fileSet) []report.Finding {
	newPkgInfo(set)
	var out []report.Finding
	for _, u := range set.units {
		u.ctx.analyze(u.file)
		out = append(out, u.ctx.out...)
	}
	return out
}

func compareFindings(a, b report.Finding) int {
	return cmp.Or(
		cmp.Compare(a.File, b.File),
		cmp.Compare(a.Line, b.Line),
		cmp.Compare(a.Column, b.Column),
		cmp.Compare(a.Rule, b.Rule),
	)
}

func (c *fileCtx) analyze(f *ast.File) {
	for _, d := range f.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok {
			c.funcDecl(fd)
			continue
		}
		c.walk(d, &scope{bound: map[string]bool{}})
	}
}
