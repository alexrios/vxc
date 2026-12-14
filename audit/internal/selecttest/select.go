package selecttest

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/golist"
)

// Choice is one selected test and every reason it was selected.
type Choice struct {
	Package string   `json:"package"`
	Name    string   `json:"name"`
	Reasons []string `json:"reasons"`
}

// Result is the selection: the tests to run, out of the Total tests the map holds for the current packages.
type Result struct {
	Selected int      `json:"selected"`
	Total    int      `json:"total"`
	Tests    []Choice `json:"tests"`
	Fresh    []string `json:"fresh_packages,omitempty"`
}

type change struct {
	File   string
	Ranges []lineRange
	Exact  bool
}

// Select returns the tests of m that must run after the changes since the git ref in dir, with the reason of each.
// It selects more than necessary whenever the map cannot prove a change harmless.
func Select(ctx context.Context, dir string, m Map, since string, patterns []string) (Result, error) {
	return SelectWith(ctx, dir, m, since, patterns, Levers{})
}

// SelectWith is Select with the refinements of lv turned on.
func SelectWith(ctx context.Context, dir string, m Map, since string, patterns []string, lv Levers) (Result, error) {
	pkgs, err := loadPackages(ctx, dir, patterns)
	if err != nil {
		return Result{}, err
	}
	base, err := resolve(ctx, dir, since)
	if err != nil {
		return Result{}, err
	}
	git, err := gitChanges(ctx, dir, since)
	if err != nil {
		return Result{}, err
	}
	s, err := newSelector(dir, m, pkgs, nil)
	if err != nil {
		return Result{}, err
	}
	s.patterns = patterns
	changes, err := changedFiles(dir, m, base, git)
	if err != nil {
		return Result{}, err
	}
	s.ctx, s.lv, s.base, s.pkgs = ctx, lv, base, pkgs
	s.names = map[string]bool{}
	for _, c := range changes {
		s.names[c.File] = true
	}
	s.markFresh()
	for _, c := range changes {
		if err := s.apply(c); err != nil {
			return Result{}, err
		}
	}
	return s.result(), nil
}

func changedFiles(dir string, m Map, base string, git gitDiff) ([]change, error) {
	if m.Clean && base != "" && m.Base == base {
		out := make([]change, 0, len(git.names))
		for _, name := range git.names {
			out = append(out, change{File: name, Ranges: git.lines[name], Exact: true})
		}
		return out, nil
	}
	current, err := digestFiles(dir)
	if err != nil {
		return nil, err
	}
	return staleChanges(git.names, m.Digests, current), nil
}

func staleChanges(gitNames []string, recorded, current map[string]string) []change {
	names := map[string]bool{}
	for _, name := range gitNames {
		names[name] = true
	}
	for name, sum := range current {
		if recorded[name] != sum {
			names[name] = true
		}
	}
	for name := range recorded {
		if _, ok := current[name]; !ok {
			names[name] = true
		}
	}
	sorted := make([]string, 0, len(names))
	for name := range names {
		sorted = append(sorted, name)
	}
	sort.Strings(sorted)
	out := make([]change, 0, len(sorted))
	for _, name := range sorted {
		out = append(out, change{File: name})
	}
	return out
}

type selector struct {
	ctx       context.Context
	patterns  []string
	names     map[string]bool
	why       string
	texts     map[string]string
	tests     map[string]string
	lv        Levers
	base      string
	pkgs      []golist.Package
	fresh     map[string][]string
	freshPkgs map[string]bool
	dead      map[string]map[int]bool
	idx       *mentionIndex
	dir       string
	m         Map
	reverse   graph
	current   map[string]bool
	withTests map[string]bool
	dirPath   map[string]string
	mapped    map[string]int
	covered   map[string]map[int]bool
	all       []string
	perPkg    map[string][]string
	perTest   map[string][]string
}

func newSelector(dir string, m Map, pkgs []golist.Package, reverse graph) (*selector, error) {
	s := &selector{
		dir:       dir,
		m:         m,
		reverse:   reverse,
		current:   map[string]bool{},
		withTests: map[string]bool{},
		dirPath:   map[string]string{},
		mapped:    map[string]int{},
		covered:   map[string]map[int]bool{},
		perPkg:    map[string][]string{},
		perTest:   map[string][]string{},
		fresh:     map[string][]string{},
		freshPkgs: map[string]bool{},
		dead:      map[string]map[int]bool{},
	}
	for _, p := range pkgs {
		rel, err := filepath.Rel(dir, p.Dir)
		if err != nil {
			return nil, fmt.Errorf("package %s: %w", p.ImportPath, err)
		}
		s.current[p.ImportPath] = true
		if hasTests(p) {
			s.withTests[p.ImportPath] = true
		}
		s.dirPath[filepath.ToSlash(rel)] = p.ImportPath
	}
	for i, mp := range m.Packages {
		s.mapped[mp.Path] = i
		for _, t := range mp.Tests {
			for _, b := range t.Blocks {
				s.cover(b)
			}
		}
	}
	return s, nil
}

func (s *selector) cover(b Block) {
	lines := s.covered[b.File]
	if lines == nil {
		lines = map[int]bool{}
		s.covered[b.File] = lines
	}
	for l := b.StartLine; l <= b.EndLine; l++ {
		lines[l] = true
	}
}

func (s *selector) markFresh() {
	for importPath := range s.withTests {
		if _, ok := s.mapped[importPath]; !ok {
			s.freshPkgs[importPath] = true
		}
	}
	if !s.lv.Dead {
		return
	}
	for _, b := range s.m.Dead {
		lines := s.dead[b.File]
		if lines == nil {
			lines = map[int]bool{}
			s.dead[b.File] = lines
		}
		for l := b.StartLine; l <= b.EndLine; l++ {
			lines[l] = true
		}
	}
}

func (s *selector) apply(c change) error {
	switch {
	case isModFile(c.File):
		s.all = appendUnique(s.all, "go.mod or go.sum changed: "+c.File)
		return nil
	case s.lv.NonGo && inTestdata(c.File):
		s.testdataFile(c.File)
		return nil
	case strings.HasSuffix(c.File, "_test.go"):
		return s.testFile(c)
	case strings.HasSuffix(c.File, ".go"):
		s.goFile(c)
		return nil
	}
	s.otherFile(c.File)
	return nil
}

func isModFile(file string) bool {
	base := path.Base(file)
	return base == "go.mod" || base == "go.sum"
}

func (s *selector) testFile(c change) error {
	file := c.File
	importPath, ok := s.dirPath[path.Dir(file)]
	if !ok {
		s.all = appendUnique(s.all, "changed test file outside any package: "+file)
		return nil
	}
	names, err := declaredTests(filepath.Join(s.dir, filepath.FromSlash(file)))
	if err != nil {
		return err
	}
	for _, name := range names {
		if !s.freshPkgs[importPath] && !s.hasTest(importPath, name) {
			s.fresh[importPath] = appendUnique(s.fresh[importPath], name)
		}
	}
	s.why = ""
	if s.lv.TestDecl && c.Exact && s.testDecl(c, importPath) {
		return nil
	}
	reason := "test file changed: " + file
	if s.why != "" {
		reason += " (" + s.why + ")"
	}
	s.perPkg[importPath] = appendUnique(s.perPkg[importPath], reason)
	return nil
}

func (s *selector) hasTest(importPath, name string) bool {
	idx, ok := s.mapped[importPath]
	if !ok {
		return false
	}
	for _, t := range s.m.Packages[idx].Tests {
		if t.Name == name {
			return true
		}
	}
	return false
}

func declaredTests(file string) ([]string, error) {
	src, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", file, err)
	}
	f, err := parser.ParseFile(token.NewFileSet(), file, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", file, err)
	}
	var names []string
	for _, decl := range f.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && isTestDecl(fn) {
			names = append(names, fn.Name.Name)
		}
	}
	return names, nil
}

func isTestDecl(fn *ast.FuncDecl) bool {
	if fn.Recv != nil {
		return false
	}
	params := 0
	if fn.Type.Params != nil {
		params = len(fn.Type.Params.List)
	}
	name := fn.Name.Name
	switch {
	case name == "TestMain":
		return false
	case strings.HasPrefix(name, "Example"):
		return params == 0
	case strings.HasPrefix(name, "Test"), strings.HasPrefix(name, "Fuzz"):
		return params == 1
	}
	return false
}

func (s *selector) goFile(c change) {
	importPath, ok := s.dirPath[path.Dir(c.File)]
	if !ok {
		s.all = appendUnique(s.all, "changed file outside any package: "+c.File)
		return
	}
	if s.unsafe(c) {
		s.unresolved(c, importPath)
	}
	s.intersect(c)
}

func (s *selector) unresolved(c change, importPath string) {
	s.why = ""
	if s.lv.Decl && c.Exact && s.declChange(c, importPath) {
		return
	}
	reason := "changed lines outside covered blocks: " + c.File
	if s.why != "" {
		reason += " (" + s.why + ")"
	}
	s.dependents(importPath, reason)
}

func (s *selector) unsafe(c change) bool {
	if c.Ranges == nil {
		return true
	}
	covered, dead := s.covered[c.File], s.dead[c.File]
	for _, r := range c.Ranges {
		for l := r.Start; l <= r.End; l++ {
			if l < 1 || (!covered[l] && !dead[l]) {
				return true
			}
		}
	}
	return false
}

func (s *selector) intersect(c change) {
	ranges := c.Ranges
	if ranges == nil {
		ranges = []lineRange{{Start: 1, End: math.MaxInt}}
	}
	s.coverRanges(c.File, ranges, coversReason)
}

func (s *selector) coverRanges(file string, ranges []lineRange, reason func(string, lineRange) string) {
	for _, mp := range s.m.Packages {
		for _, t := range mp.Tests {
			key := testKey(mp.Path, t.Name)
			for _, b := range t.Blocks {
				if b.File != file {
					continue
				}
				for _, r := range ranges {
					if r.Start <= b.EndLine && b.StartLine <= r.End {
						s.perTest[key] = appendUnique(s.perTest[key], reason(file, r))
					}
				}
			}
		}
	}
}

func coversReason(file string, r lineRange) string {
	if r.End == math.MaxInt {
		return "covers changed " + file
	}
	return fmt.Sprintf("covers changed %s:%d-%d", file, r.Start, r.End)
}

func (s *selector) otherFile(file string) {
	if s.lv.NonGo && s.nonGoFile(file) {
		return
	}
	importPath, ok := s.containingPkg(path.Dir(file))
	if !ok {
		s.all = appendUnique(s.all, "changed file outside any package: "+file)
		return
	}
	s.dependents(importPath, "non-Go file changed: "+file)
}

func (s *selector) containingPkg(dir string) (string, bool) {
	bestKey, bestPath := "", ""
	for key, importPath := range s.dirPath {
		if (key == "." || dir == key || strings.HasPrefix(dir, key+"/")) && len(key) > len(bestKey) {
			bestKey, bestPath = key, importPath
		}
	}
	return bestPath, bestPath != ""
}

func (s *selector) dependents(importPath, reason string) {
	if s.reverse == nil {
		g, err := loadReverse(s.ctx, s.dir, s.patterns)
		if err != nil {
			s.all = appendUnique(s.all, "dependency graph unavailable: "+err.Error())
			return
		}
		s.reverse = g
	}
	set := reachable(s.reverse, importPath)
	for _, mp := range s.m.Packages {
		if set[mp.Path] || set[mp.Path+"_test"] {
			s.perPkg[mp.Path] = appendUnique(s.perPkg[mp.Path], reason)
		}
	}
}

func (s *selector) result() Result {
	r := Result{Tests: []Choice{}}
	for _, mp := range s.m.Packages {
		if !s.current[mp.Path] {
			continue
		}
		for _, t := range mp.Tests {
			r.add(mp.Path, t.Name, s.reasons(mp.Path, t.Name))
		}
		for _, name := range s.fresh[mp.Path] {
			r.add(mp.Path, name, appendUnique(s.reasons(mp.Path, name), "new test"))
		}
	}
	for importPath := range s.freshPkgs {
		r.Fresh = append(r.Fresh, importPath)
	}
	sort.Strings(r.Fresh)
	return r
}

func (r *Result) add(importPath, name string, reasons []string) {
	r.Total++
	if len(reasons) == 0 {
		return
	}
	r.Selected++
	r.Tests = append(r.Tests, Choice{Package: importPath, Name: name, Reasons: reasons})
}

func (s *selector) reasons(importPath, name string) []string {
	var out []string
	for _, group := range [][]string{s.all, s.perPkg[importPath], s.perTest[testKey(importPath, name)]} {
		for _, reason := range group {
			out = appendUnique(out, reason)
		}
	}
	return out
}

func testKey(importPath, name string) string {
	return importPath + " " + name
}

func appendUnique(list []string, v string) []string {
	if slices.Contains(list, v) {
		return list
	}
	return append(list, v)
}
