// Package selection picks the packages whose tests a change can affect: the packages that own a changed file and
// every package whose test binary imports one of them, with a reason per package. It is pure: no git, no go command.
package selection

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/versatile-sh/vxc/kit/load"
)

// Class is the trigger class of a changed file, the reason a package is selected.
type Class string

// The trigger classes. Module and Orphan select every package, Outside only with OutsideAll, Ignored none, Require
// the importers of a go.mod or go.sum change that touches only named modules, TestInput the file's readers, Unrecorded tested packages with no read record.
const (
	Go         Class = "go"
	Test       Class = "test"
	Embed      Class = "embed"
	Testdata   Class = "testdata"
	Data       Class = "data"
	Cgo        Class = "cgo"
	Constraint Class = "build-constraint"
	Exec       Class = "exec"
	Module     Class = "module"
	Orphan     Class = "orphan-go"
	Outside    Class = "outside"
	Require    Class = "require"
	TestInput  Class = "test-input"
	Unrecorded Class = "unrecorded"
	Ignored    Class = "ignored"
)

// Change is one changed file: its absolute path and whether the change deleted it.
type Change struct {
	Path    string
	Deleted bool
}

// Input is a change against one load; Bumps maps a go.mod or go.sum whose change touches only named modules to them, TestInputs a path to the
// packages that read it, Unrecorded the packages any non-Go file selects, Inert those whose binary starts no process.
type Input struct {
	Root       string
	Packages   []*load.Package
	Universe   []*load.Package
	Changes    []Change
	Ignore     []string
	OutsideAll bool
	Bumps      map[string][]string
	TestInputs map[string][]string
	Unrecorded []string
	Inert      map[string]bool
}

// Trigger is why a file counts: its class, its path relative to Root and the package that owns it.
type Trigger struct {
	Class   Class  `json:"class"`
	File    string `json:"file"`
	Package string `json:"package,omitempty"`
}

// Selected is one selected package and the first trigger that reached it.
type Selected struct {
	Package string  `json:"package"`
	Trigger Trigger `json:"trigger"`
}

// Result is the selection: All with the triggers that forced it, or the selected packages in Universe order;
// Files classifies every changed file.
type Result struct {
	All      bool       `json:"all"`
	Why      []Trigger  `json:"why,omitempty"`
	Selected []Selected `json:"selected"`
	Exec     []string   `json:"exec,omitempty"`
	Total    int        `json:"total"`
	Files    []Trigger  `json:"files"`
}

type graph struct {
	byPath  map[string]*load.Package
	byDir   map[string]*load.Package
	embeds  map[string][]embedOwner
	edges   map[string][]string
	reverse map[string][]string
}

type embedOwner struct {
	pkg  string
	test bool
}

var cFamily = map[string]bool{
	".c": true, ".h": true, ".cc": true, ".cpp": true, ".cxx": true, ".hh": true, ".hpp": true, ".hxx": true,
	".m": true, ".s": true, ".S": true, ".sx": true, ".syso": true, ".f": true, ".F": true, ".for": true,
	".f90": true, ".swig": true, ".swigcxx": true,
}

var moduleFiles = map[string]bool{"go.mod": true, "go.sum": true, "go.work": true, "go.work.sum": true}

// Select classifies every change and returns the packages of in.Universe a full go test run could fail on because of it.
func Select(in Input) Result {
	g := build(in)
	res := Result{Total: len(in.Universe), Selected: []Selected{}, Files: []Trigger{}}
	lib := map[string]Trigger{}
	tests := map[string]Trigger{}
	for _, c := range in.Changes {
		owners := g.embeds[c.Path]
		t := g.classify(in, c, len(owners) > 0)
		for _, o := range owners {
			e := Trigger{Class: Embed, File: t.File, Package: o.pkg}
			res.Files = append(res.Files, e)
			if o.test {
				keep(tests, o.pkg, e)
			} else {
				keep(lib, o.pkg, e)
			}
		}
		for _, pkg := range readers(in.TestInputs, c.Path) {
			r := Trigger{Class: TestInput, File: t.File, Package: pkg}
			res.Files = append(res.Files, r)
			keep(tests, pkg, r)
		}
		if c.Deleted && len(owners) == 0 && path.Ext(c.Path) != ".go" {
			for _, o := range g.embedders(in.Root, c.Path) {
				e := Trigger{Class: Embed, File: t.File, Package: o.pkg}
				if o.test {
					keep(tests, o.pkg, e)
				} else {
					keep(lib, o.pkg, e)
				}
			}
		}
		moduleNoop := t.Class == Require && len(in.Bumps[filepath.Join(in.Root, filepath.FromSlash(t.File))]) == 0
		if t.Class != Ignored && !moduleNoop && path.Ext(c.Path) != ".go" {
			for _, pkg := range in.Unrecorded {
				keep(tests, pkg, Trigger{Class: Unrecorded, File: t.File, Package: pkg})
			}
		}
		res.Files = append(res.Files, t)
		switch t.Class {
		case Ignored:
		case Require:
			for k := range g.byPath {
				if slices.ContainsFunc(in.Bumps[filepath.Join(in.Root, filepath.FromSlash(t.File))], func(m string) bool { return k == m || strings.HasPrefix(k, m+"/") }) {
					keep(lib, k, Trigger{Class: Require, File: t.File, Package: k})
				}
			}
		case Module, Orphan:
			res.Why = append(res.Why, t)
		case Outside:
			if in.OutsideAll {
				res.Why = append(res.Why, t)
			}
		case Test:
			keep(tests, t.Package, t)
		default:
			keep(lib, t.Package, t)
			if t.Class == Cgo {
				for _, p := range in.Packages {
					if p.Cgo && p.ForTest == "" {
						keep(lib, p.ImportPath, t)
					}
				}
			}
		}
	}
	if len(res.Why) > 0 {
		res.All = true
		for _, p := range in.Universe {
			res.Selected = append(res.Selected, Selected{Package: p.ImportPath, Trigger: res.Why[0]})
		}
		return res
	}
	affected := g.dependents(lib)
	execs := g.execConsumers(in, lib)
	for _, p := range in.Universe {
		if _, ok := execs[p.ImportPath]; ok {
			res.Exec = append(res.Exec, p.ImportPath)
		}
		if t, ok := g.reach(p, affected, tests, execs); ok {
			res.Selected = append(res.Selected, Selected{Package: p.ImportPath, Trigger: t})
		}
	}
	return res
}

func keep(m map[string]Trigger, pkg string, t Trigger) {
	if _, ok := m[pkg]; !ok {
		m[pkg] = t
	}
}

func key(importPath string) string {
	k, _, _ := strings.Cut(importPath, " ")
	return k
}

func testRoot(p *load.Package) bool {
	return p.ForTest != "" && (key(p.ImportPath) == p.ForTest || strings.HasSuffix(p.Name, "_test")) || strings.HasSuffix(p.ImportPath, ".test")
}

func build(in Input) *graph {
	g := &graph{byPath: map[string]*load.Package{}, byDir: map[string]*load.Package{}, embeds: map[string][]embedOwner{}, edges: map[string][]string{}, reverse: map[string][]string{}}
	for _, p := range in.Packages {
		if p.Standard || testRoot(p) {
			continue
		}
		k := key(p.ImportPath)
		if p.ForTest == "" {
			g.byPath[k] = p
			if p.Dir != "" && within(in.Root, p.Dir) {
				g.byDir[p.Dir] = p
				g.embed(p)
			}
		}
		for _, q := range p.Imported {
			if !q.Standard && !slices.Contains(g.edges[k], key(q.ImportPath)) {
				g.edges[k] = append(g.edges[k], key(q.ImportPath))
				g.reverse[key(q.ImportPath)] = append(g.reverse[key(q.ImportPath)], k)
			}
		}
	}
	return g
}

func (g *graph) embed(p *load.Package) {
	add := func(files []string, test bool) {
		for _, f := range files {
			abs := filepath.Join(p.Dir, filepath.FromSlash(f))
			g.embeds[abs] = append(g.embeds[abs], embedOwner{pkg: p.ImportPath, test: test})
		}
	}
	add(p.EmbedFiles, false)
	add(p.TestEmbedFiles, true)
	add(p.XTestEmbeds, true)
}

func within(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func (g *graph) classify(in Input, c Change, embedded bool) Trigger {
	rel, err := filepath.Rel(in.Root, c.Path)
	if err != nil || !within(in.Root, c.Path) {
		return Trigger{Class: Outside, File: filepath.ToSlash(c.Path)}
	}
	rel = filepath.ToSlash(rel)
	t := Trigger{File: rel}
	base := path.Base(rel)
	dirs := strings.Split(path.Dir(rel), "/")
	switch {
	case !embedded && ignored(in.Ignore, rel):
		t.Class = Ignored
		return t
	case base == "go.mod" && in.Bumps[c.Path] != nil:
		t.Class = Require
		return t
	case base == "go.sum" && in.Bumps[c.Path] != nil:
		t.Class = Require
		return t
	case base == "go.sum" && in.Bumps[filepath.Join(filepath.Dir(c.Path), "go.mod")] != nil:
		t.Class = Ignored
		return t
	case moduleFiles[base] || slices.Contains(dirs, "vendor"):
		t.Class = Module
		return t
	}
	owner := g.owner(in.Root, filepath.Dir(c.Path))
	if owner == nil {
		t.Class = Outside
		if strings.HasSuffix(base, ".go") && !g.unreferencedModule(in.Root, filepath.Dir(c.Path)) {
			t.Class = Orphan
		}
		return t
	}
	t.Package = owner.ImportPath
	ext := path.Ext(base)
	data := slices.Contains(dirs, "testdata") || slices.ContainsFunc(dirs, func(d string) bool { return strings.HasPrefix(d, "_") })
	switch {
	case data:
		t.Class = Testdata
	case owner.Dir == in.Root && filepath.Dir(c.Path) != owner.Dir && ext != ".go" && !embedded:
		t.Class, t.Package = Outside, ""
	case ext == ".go" && filepath.Dir(c.Path) != owner.Dir && g.unreferencedModule(in.Root, filepath.Dir(c.Path)):
		t.Class, t.Package = Outside, ""
	case ext == ".go" && filepath.Dir(c.Path) != owner.Dir:
		t.Class, t.Package = Orphan, ""
	case strings.HasSuffix(base, "_test.go"):
		t.Class = Test
	case ext == ".go" && (c.Deleted || slices.Contains(owner.GoFiles, base) || slices.Contains(owner.CgoFiles, base)):
		t.Class = Go
	case ext == ".go":
		t.Class = Constraint
	case cFamily[ext]:
		t.Class = Cgo
	default:
		t.Class = Data
	}
	return t
}

func (g *graph) unreferencedModule(root, dir string) bool {
	for d := dir; within(root, d); d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, "go.mod")); err == nil {
			for p := range g.byDir {
				if within(d, p) {
					return false
				}
			}
			return true
		}
	}
	return false
}

func (g *graph) embedders(root, file string) []embedOwner {
	var out []embedOwner
	for dir := filepath.Dir(file); within(root, dir); dir = filepath.Dir(dir) {
		if p, ok := g.byDir[dir]; ok {
			if len(p.EmbedFiles) > 0 {
				out = append(out, embedOwner{pkg: p.ImportPath})
			} else if len(p.TestEmbedFiles)+len(p.XTestEmbeds) > 0 {
				out = append(out, embedOwner{pkg: p.ImportPath, test: true})
			}
		}
		if dir == root {
			break
		}
	}
	return out
}

func (g *graph) owner(root, dir string) *load.Package {
	for {
		if p, ok := g.byDir[dir]; ok {
			return p
		}
		if dir == root || !within(root, dir) {
			return nil
		}
		dir = filepath.Dir(dir)
	}
}

func readers(inputs map[string][]string, file string) []string {
	var out []string
	out = append(out, inputs[file]...)
	for p := filepath.Dir(file); p != "." && !strings.HasSuffix(p, string(filepath.Separator)); p = filepath.Dir(p) {
		out = append(out, inputs[p]...)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func ignored(globs []string, rel string) bool {
	for _, gl := range globs {
		if prefix, ok := strings.CutSuffix(gl, "/**"); ok && (rel == prefix || strings.HasPrefix(rel, prefix+"/")) {
			return true
		}
		if ok, _ := path.Match(gl, rel); ok {
			return true
		}
		if !strings.Contains(gl, "/") {
			if ok, _ := path.Match(gl, path.Base(rel)); ok {
				return true
			}
		}
	}
	return false
}

func (g *graph) dependents(changed map[string]Trigger) map[string]Trigger {
	out := map[string]Trigger{}
	queue := make([]string, 0, len(changed))
	for k, t := range changed {
		out[key(k)] = t
		queue = append(queue, key(k))
	}
	slices.Sort(queue)
	for len(queue) > 0 {
		k := queue[0]
		queue = queue[1:]
		for _, d := range g.reverse[k] {
			if _, ok := out[d]; !ok {
				out[d] = out[k]
				queue = append(queue, d)
			}
		}
	}
	return out
}

func (g *graph) reach(p *load.Package, affected, tests, execs map[string]Trigger) (Trigger, bool) {
	if t, ok := affected[p.ImportPath]; ok {
		return t, true
	}
	if t, ok := tests[p.ImportPath]; ok {
		return t, true
	}
	for _, imp := range concat(p.TestImports, p.XTestImports) {
		if t, ok := affected[key(imp)]; ok && key(imp) != p.ImportPath {
			return t, true
		}
	}
	t, ok := execs[p.ImportPath]
	return t, ok
}

func concat(a, b []string) []string {
	return append(slices.Clone(a), b...)
}

func (g *graph) execConsumers(in Input, lib map[string]Trigger) map[string]Trigger {
	var mains []string
	for _, p := range in.Universe {
		if p.Name == "main" {
			mains = append(mains, p.ImportPath)
		}
	}
	inMain := g.closure(mains)
	var hit *Trigger
	for k, t := range lib {
		if inMain[key(k)] {
			hit = &t
			break
		}
	}
	out := map[string]Trigger{}
	if hit == nil {
		return out
	}
	spawn := map[string]Trigger{}
	for k, p := range g.byPath {
		if p.Name != "main" && slices.Contains(p.Imports, "os/exec") {
			spawn[k] = Trigger{}
		}
	}
	users := g.dependents(spawn)
	t := Trigger{Class: Exec, File: hit.File, Package: hit.Package}
	for _, p := range in.Universe {
		if in.Inert[p.ImportPath] {
			continue
		}
		seeds := concat(p.TestImports, p.XTestImports)
		_, direct := users[p.ImportPath]
		if direct || slices.Contains(seeds, "os/exec") || slices.ContainsFunc(seeds, func(s string) bool { _, ok := users[key(s)]; return ok }) {
			out[p.ImportPath] = t
		}
	}
	return out
}

func (g *graph) closure(from []string) map[string]bool {
	seen := map[string]bool{}
	queue := slices.Clone(from)
	for len(queue) > 0 {
		k := queue[0]
		queue = queue[1:]
		if seen[k] {
			continue
		}
		seen[k] = true
		queue = append(queue, g.edges[k]...)
	}
	return seen
}
