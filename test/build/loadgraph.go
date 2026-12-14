package build

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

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
// env holds go env values for ToolEnv plus GOROOT, GOWORK and GOFIPS140; mainDir is the module directory of the tested packages.
func SourceFromLoad(res *load.Result, env map[string]string, mainDir string) (*Source, error) {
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
	if _, err := os.Stat(filepath.Join(mainDir, "vendor")); err == nil {
		return nil, fmt.Errorf("%w: vendor directory", ErrUnsupported)
	}
	if raw, err := os.ReadFile(filepath.Join(mainDir, "go.mod")); err != nil || bytes.Contains(raw, []byte("godebug")) {
		return nil, fmt.Errorf("%w: go.mod godebug", ErrUnsupported)
	}
	g := &Graph{nodes: make(map[string]*Node, len(res.Packages))}
	deps := make(map[string]map[string]bool, len(res.Packages))
	gd := newGodebugs(env["GOROOT"])
	for _, p := range res.Packages {
		n, err := nodeFromLoad(p)
		if err != nil {
			return nil, err
		}
		set := map[string]bool{}
		for _, imp := range n.Imports {
			if imp == "C" {
				continue
			}
			set[imp] = true
			for d := range deps[imp] {
				set[d] = true
			}
		}
		deps[n.ImportPath] = set
		n.Deps = slices.Sorted(func(yield func(string) bool) {
			for d := range set {
				if !yield(d) {
					return
				}
			}
		})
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

func nodeFromLoad(p *load.Package) (*Node, error) {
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
	if !(p.Name == "main" && strings.HasSuffix(p.ImportPath, ".test")) {
		for _, q := range p.Imported {
			if q.ImportPath == "runtime" && p.Name == "main" {
				continue
			}
			if !slices.Contains(n.Imports, q.ImportPath) {
				n.Imports = append(n.Imports, q.ImportPath)
			}
		}
	}
	rawOf := map[string]string{}
	for r, final := range p.ImportMap {
		rawOf[final] = r
	}
	key := func(imp string) string {
		if r := rawOf[plain(imp)]; r != "" {
			return r
		}
		return plain(imp)
	}
	slices.SortStableFunc(n.Imports, func(a, b string) int { return strings.Compare(key(a), key(b)) })
	n.Imports = slices.Compact(n.Imports)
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
		mod, err := json.Marshal(struct{ Path, Version, Dir, GoVersion string }{p.Module.Path, p.Module.Version, p.Module.Dir, p.Module.GoVersion})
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

var godebugRowRE = regexp.MustCompile(`Name:\s*"([^"]+)"[^}]*?Changed:\s*(\d+),\s*Old:\s*"([^"]*)"`)

func (d *godebugs) table() ([]godebugRow, error) {
	d.once.Do(func() {
		raw, err := os.ReadFile(filepath.Join(d.root, "src", "internal", "godebugs", "table.go"))
		if err != nil {
			d.err = fmt.Errorf("%w: godebug table: %w", ErrUnsupported, err)
			return
		}
		for _, m := range godebugRowRE.FindAllSubmatch(raw, -1) {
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
				raw, err := os.ReadFile(filepath.Join(q.Dir, f))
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
