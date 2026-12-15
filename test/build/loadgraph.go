package build

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	gobuild "go/build"
	"io/fs"
	"math/bits"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"

	"github.com/versatile-sh/vxc/kit/load"
)

// Source is a package graph and go env answers that were already computed, so that a scheduled build runs neither go list nor go env.
type Source struct {
	Graph *Graph
	Env   map[string]string
}

// ToolEnv lists the go env keys a scheduled build reads from its Source.
func ToolEnv() []string { return slices.Clone(toolEnv) }

// SourceFromLoad turns a finished kit/load result into the graph go list -deps -test would report; ErrUnsupported names what it cannot answer exactly.
// env holds go env values for ToolEnv plus GOROOT, GOWORK, GOMODCACHE and GOFIPS140; tags are those of the load; mainDir is the module directory of the tested packages.
func SourceFromLoad(res *load.Result, env map[string]string, tags []string, mainDir string) (*Source, error) {
	for _, k := range toolEnv {
		if _, ok := env[k]; !ok {
			return nil, fmt.Errorf("%w: go env %s was not provided", ErrUnsupported, k)
		}
	}
	switch {
	case env["GOEXPERIMENT"] != "":
		return nil, fmt.Errorf("%w: GOEXPERIMENT", ErrUnsupported)
	case env["GOFIPS140"] != "" && env["GOFIPS140"] != "off":
		return nil, fmt.Errorf("%w: GOFIPS140", ErrUnsupported)
	case env["GOWORK"] != "" && env["GOWORK"] != "off":
		return nil, fmt.Errorf("%w: go.work", ErrUnsupported)
	}
	if _, err := fs.Stat(os.DirFS(mainDir), "vendor"); err == nil {
		return nil, fmt.Errorf("%w: vendor directory", ErrUnsupported)
	}
	if _, ok := env["GOMODCACHE"]; !ok {
		return nil, fmt.Errorf("%w: go env GOMODCACHE was not provided", ErrUnsupported)
	}
	gomod, err := mainGoMod(mainDir)
	if err != nil {
		return nil, err
	}
	if len(gomod.Godebug) > 0 {
		return nil, fmt.Errorf("%w: go.mod godebug", ErrUnsupported)
	}
	mods := &loadedModules{cache: env["GOMODCACHE"], replace: gomod.Replace, raw: map[*load.Module]json.RawMessage{}}
	g := &Graph{nodes: make(map[string]*Node, len(res.Packages))}
	closure := newClosures(res.Packages)
	gd := newGodebugs(env["GOROOT"])
	sources := &otherSources{ctxt: buildContext(env, tags), dirs: map[string][]otherSource{}}
	for _, p := range res.Packages {
		n, err := nodeFromLoad(p, mods)
		if err != nil {
			return nil, err
		}
		if err := n.addUnloadedFiles(sources); err != nil {
			return nil, err
		}
		n.Deps = closure.add(n.ImportPath, n.Imports, p.Imported)
		if p.Name == "main" && p.ForTest == "" && strings.HasSuffix(p.ImportPath, ".test") {
			if n.DefaultGODEBUG, err = gd.forTestMain(p, res); err != nil {
				return nil, err
			}
		}
		g.nodes[n.ImportPath] = n
		g.order = append(g.order, n.ImportPath)
	}
	return &Source{Graph: g, Env: env}, nil
}

type closures struct {
	names []string
	at    map[string]int
	sets  map[string][]uint64
}

func newClosures(pkgs []*load.Package) *closures {
	c := &closures{at: make(map[string]int, len(pkgs)), sets: make(map[string][]uint64, len(pkgs))}
	note := func(name string) {
		if _, ok := c.at[name]; !ok {
			c.at[name] = 0
			c.names = append(c.names, name)
		}
	}
	for _, p := range pkgs {
		note(p.ImportPath)
		for _, imp := range p.Imports {
			note(imp)
		}
		for _, q := range p.Imported {
			note(q.ImportPath)
		}
	}
	slices.Sort(c.names)
	for i, name := range c.names {
		c.at[name] = i
	}
	return c
}

func (c *closures) add(path string, imports []string, imported []*load.Package) []string {
	set := make([]uint64, (len(c.names)+63)/64)
	join := func(imp string) {
		if imp == "C" {
			return
		}
		i := c.at[imp]
		set[i/64] |= 1 << (i % 64)
		for w, b := range c.sets[imp] {
			set[w] |= b
		}
	}
	for _, imp := range imports {
		join(imp)
	}
	for _, q := range imported {
		join(q.ImportPath)
	}
	c.sets[path] = set
	n := 0
	for _, b := range set {
		n += bits.OnesCount64(b)
	}
	out := make([]string, 0, n)
	for w, b := range set {
		for ; b != 0; b &= b - 1 {
			out = append(out, c.names[w*64+bits.TrailingZeros64(b)])
		}
	}
	return out
}

func mainGoMod(dir string) (*modfile.File, error) {
	raw, err := fs.ReadFile(os.DirFS(dir), "go.mod")
	if err != nil {
		return nil, fmt.Errorf("%w: go.mod: %w", ErrUnsupported, err)
	}
	f, err := modfile.Parse(filepath.Join(dir, "go.mod"), raw, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: go.mod: %w", ErrUnsupported, err)
	}
	return f, nil
}

type loadedModules struct {
	cache   string
	replace []*modfile.Replace
	raw     map[*load.Module]json.RawMessage
}

type loadedModule struct {
	listedModule
	Dir, GoVersion string
}

func (l *loadedModules) json(m *load.Module) (json.RawMessage, error) {
	if raw, ok := l.raw[m]; ok {
		return raw, nil
	}
	out := loadedModule{listedModule: listedModule{Path: m.Path, Version: m.Version}, Dir: m.Dir, GoVersion: m.GoVersion}
	switch {
	case m.Replace == nil:
		out.Sum = l.sum(m.Path, m.Version)
	case m.Replace.Version != "":
		out.Replace = &listedModule{Path: m.Replace.Path, Version: m.Replace.Version, Sum: l.sum(m.Replace.Path, m.Replace.Version)}
	default:
		written, ok := l.written(m)
		if !ok {
			return nil, fmt.Errorf("%w: no replace directive for %s", ErrUnsupported, m.Path)
		}
		out.Replace = &listedModule{Path: written}
	}
	raw, err := json.Marshal(out)
	l.raw[m] = raw
	return raw, err
}

func (l *loadedModules) written(m *load.Module) (string, bool) {
	path, found := "", false
	for _, r := range l.replace {
		if r.Old.Path != m.Path {
			continue
		}
		if r.Old.Version == m.Version {
			return r.New.Path, r.New.Version == ""
		}
		if r.Old.Version == "" {
			path, found = r.New.Path, r.New.Version == ""
		}
	}
	return path, found
}

func (l *loadedModules) sum(path, version string) string {
	if l.cache == "" || version == "" {
		return ""
	}
	ep, err := module.EscapePath(path)
	if err != nil {
		return ""
	}
	ev, err := module.EscapeVersion(version)
	if err != nil {
		return ""
	}
	raw, err := os.ReadFile(filepath.Clean(filepath.Join(l.cache, "cache", "download", filepath.FromSlash(ep), "@v", ev+".ziphash")))
	sum := string(bytes.TrimSpace(raw))
	if err != nil || strings.ContainsRune(sum, 0) || len(sum) != len("h1:")+base64.StdEncoding.EncodedLen(sha256.Size) {
		return ""
	}
	return sum
}

func nodeFromLoad(p *load.Package, mods *loadedModules) (*Node, error) {
	n := &Node{
		Name: p.Name, DepOnly: p.DepOnly, ForTest: p.ForTest,
		TestGoFiles: p.TestGoFiles, XTestGoFiles: p.XTestGoFiles, EmbedFiles: p.EmbedFiles,
	}
	n.ImportPath, n.Dir = p.ImportPath, p.Dir
	if p.Err != nil {
		n.Error = &struct{ Err string }{p.Err.Error()}
	}
	n.GoFiles, n.CompiledGoFiles, n.CgoFiles, n.SFiles, n.SysoFiles = p.GoFiles, p.GoFiles, p.CgoFiles, p.SFiles, p.SysoFiles
	n.Imports, n.Standard, n.Goroot = slices.Clone(p.Imports), p.Standard, p.Standard
	if len(p.SFiles) > 0 {
		n.HFiles = headers(p.Dir)
	}
	if len(p.ImportMap) > 0 || slices.ContainsFunc(n.Imports, func(i string) bool { return strings.Contains(i, " [") }) {
		n.ImportMap = map[string]string{}
		raw := map[string]string{}
		for r, final := range p.ImportMap {
			raw[final] = r
		}
		for _, imp := range n.Imports {
			r := raw[plain(imp)]
			if r == "" {
				r = plain(imp)
			}
			if r != imp {
				n.ImportMap[r] = imp
			}
		}
	}
	if p.Module != nil {
		mod, err := mods.json(p.Module)
		if err != nil {
			return nil, err
		}
		n.Module = mod
	}
	return n, nil
}

func headers(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".h") && !e.IsDir() {
			out = append(out, e.Name())
		}
	}
	return out
}

type otherSources struct {
	ctxt gobuild.Context
	dirs map[string][]otherSource
}

type otherSource struct {
	name, ext string
	built     bool
}

func (o *otherSources) in(dir string, loaded []string) ([]otherSource, error) {
	if got, ok := o.dirs[dir]; ok {
		return got, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnsupported, err)
	}
	var out []otherSource
	for _, e := range entries {
		f := otherSource{name: e.Name(), ext: filepath.Ext(e.Name())}
		if e.IsDir() || strings.HasPrefix(f.name, "_") || strings.HasPrefix(f.name, ".") || !slices.Contains(sourceExts, f.ext) || slices.Contains(loaded, f.name) {
			continue
		}
		if e.Type()&os.ModeSymlink != 0 {
			if info, err := os.Stat(filepath.Join(dir, f.name)); err == nil && info.IsDir() {
				continue
			}
		}
		if !slices.Contains(loadedExts, f.ext) {
			if f.built, err = o.ctxt.MatchFile(dir, f.name); err != nil {
				return nil, fmt.Errorf("%w: %s: %w", ErrUnsupported, filepath.Join(dir, f.name), err)
			}
		}
		out = append(out, f)
	}
	o.dirs[dir] = out
	return out, nil
}

func (n *Node) addUnloadedFiles(sources *otherSources) error {
	if n.DepOnly || n.Standard || n.Error != nil || isTestMain(n.ImportPath) || plain(n.ImportPath) == n.ForTest+"_test" {
		return nil
	}
	files, err := sources.in(n.Dir, slices.Concat(n.GoFiles, n.CgoFiles, n.TestGoFiles, n.XTestGoFiles, n.SFiles, n.SysoFiles))
	if err != nil {
		return err
	}
	n.HFiles = nil
	for _, f := range files {
		switch {
		case f.ext == ".go":
			n.IgnoredGoFiles = append(n.IgnoredGoFiles, f.name)
		case !f.built:
			n.IgnoredOtherFiles = append(n.IgnoredOtherFiles, f.name)
		case f.ext == ".c":
			n.CFiles = append(n.CFiles, f.name)
		case strings.HasPrefix(f.ext, ".c"):
			n.CXXFiles = append(n.CXXFiles, f.name)
		case strings.HasPrefix(f.ext, ".h"):
			n.HFiles = append(n.HFiles, f.name)
		}
	}
	return nil
}

var (
	loadedExts = []string{".go", ".s", ".S", ".sx", ".syso"}
	sourceExts = []string{".go", ".s", ".S", ".sx", ".syso", ".c", ".cc", ".cpp", ".cxx", ".m", ".h", ".hh", ".hpp", ".hxx", ".f", ".F", ".for", ".f90", ".swig", ".swigcxx"}
)

type godebugs struct {
	root string
	once sync.Once
	rows []godebugRow
	err  error
}

type godebugRow struct {
	name, old string
	changed   int
}

func newGodebugs(goroot string) *godebugs { return &godebugs{root: goroot} }

var (
	godebugRowOnce sync.Once
	godebugRowExpr *regexp.Regexp
)

func godebugRowRE() *regexp.Regexp {
	godebugRowOnce.Do(func() {
		godebugRowExpr = regexp.MustCompile(`Name:\s*"([^"]+)"[^}]*?Changed:\s*(\d+),\s*Old:\s*"([^"]*)"`)
	})
	return godebugRowExpr
}

func (d *godebugs) table() ([]godebugRow, error) {
	d.once.Do(func() {
		raw, err := os.ReadFile(filepath.Join(d.root, "src", "internal", "godebugs", "table.go"))
		if err != nil {
			d.err = fmt.Errorf("%w: godebug table: %w", ErrUnsupported, err)
			return
		}
		for _, m := range godebugRowRE().FindAllSubmatch(raw, -1) {
			n, _ := strconv.Atoi(string(m[2]))
			d.rows = append(d.rows, godebugRow{name: string(m[1]), old: string(m[3]), changed: n})
		}
	})
	return d.rows, d.err
}

func (d *godebugs) forTestMain(p *load.Package, res *load.Result) (string, error) {
	rows, err := d.table()
	if err != nil {
		return "", err
	}
	tested := strings.TrimSuffix(p.ImportPath, ".test")
	for _, q := range res.Packages {
		if q.ImportPath != tested || q.Module == nil {
			continue
		}
		for _, files := range [][]string{q.GoFiles, q.TestGoFiles, q.XTestGoFiles} {
			for _, f := range files {
				raw, err := os.ReadFile(filepath.Clean(filepath.Join(q.Dir, f)))
				if err != nil || bytes.Contains(raw, []byte("//go:debug")) {
					return "", fmt.Errorf("%w: //go:debug directive", ErrUnsupported)
				}
			}
		}
		return defaultGODEBUG(rows, moduleGoVersionOr16(q.Module.GoVersion)), nil
	}
	return "", fmt.Errorf("%w: no package for %s", ErrUnsupported, p.ImportPath)
}

func moduleGoVersionOr16(v string) string {
	if v == "" {
		return "1.16"
	}
	return v
}

func defaultGODEBUG(rows []godebugRow, goVersion string) string {
	if strings.Count(goVersion, ".") >= 2 {
		i := strings.Index(goVersion, ".")
		goVersion = goVersion[:i+1+strings.Index(goVersion[i+1:], ".")]
	}
	rest, ok := strings.CutPrefix(goVersion, "1.")
	if !ok {
		return ""
	}
	minor, err := strconv.Atoi(rest)
	if err != nil {
		return ""
	}
	m := map[string]string{}
	for _, r := range rows {
		if minor < r.changed {
			m[r.name] = r.old
		}
	}
	keys := slices.Sorted(func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	})
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = k + "=" + m[k]
	}
	return strings.Join(parts, ",")
}
