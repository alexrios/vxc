package mutate

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"go/token"
	"go/types"
	"io"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/internal/srcload"
	"github.com/versatile-sh/vxc/audit/report"
	"github.com/versatile-sh/vxc/kit/load"
)

func (m *modRun) typeImporter() (*token.FileSet, types.Importer) {
	m.importOnce.Do(func() {
		if m.opts.sourceLoader() {
			fset := token.NewFileSet()
			if imp := m.sourceImporter(fset); imp != nil {
				m.fset, m.imp = fset, imp
				return
			}
		}
		exports := m.exportData()
		if exports == nil {
			return
		}
		m.fset = token.NewFileSet()
		m.imp = engine.NewExportImporter(m.fset, exports)
	})
	return m.fset, m.imp
}

func (m *modRun) exportData() map[string]string {
	if len(m.pkgs) == 0 {
		return nil
	}
	paths := make([]string, 0, len(m.pkgs))
	for _, p := range m.pkgs {
		paths = append(paths, p.pkg.ImportPath)
	}
	return listExports(m.ctx, m.opts, m.pkgs[0].pkg.Dir, paths)
}

func listExports(ctx context.Context, opts Options, dir string, paths []string) map[string]string {
	if ctx == nil {
		return nil
	}
	args := append([]string{"-e", "-export", "-deps", "-f", "{{.ImportPath}}\t{{.Export}}"}, paths...)
	res := runCommand(ctx, dir, childEnv(opts.Env), 0, "go", opts.goArgs("list", args...)...)
	if res.Err != nil {
		return nil
	}
	exports := map[string]string{}
	for _, line := range strings.Split(string(res.Out), "\n") {
		if path, file, ok := strings.Cut(strings.TrimSpace(line), "\t"); ok && file != "" {
			exports[path] = file
		}
	}
	if len(exports) == 0 {
		return nil
	}
	return exports
}

func (m *modRun) sourceImporter(fset *token.FileSet) types.Importer {
	paths := make([]string, 0, len(m.pkgs))
	for _, p := range m.pkgs {
		paths = append(paths, p.pkg.ImportPath)
	}
	return listSource(m.ctx, m.opts, fset, m.pkgs[0].pkg.Dir, paths)
}

func listSource(ctx context.Context, opts Options, fset *token.FileSet, dir string, paths []string) types.Importer {
	if ctx == nil {
		return nil
	}
	if pkgs := kitList(ctx, opts, dir, paths); pkgs != nil {
		if srcload.UserCgo(pkgs) {
			return nil
		}
		im := srcload.New(fset, pkgs)
		go im.Warm(paths, max(runtime.GOMAXPROCS(0), 1))
		return im
	}
	args := append([]string{"-e", "-deps", "-json=" + srcload.ListFields}, paths...)
	res := runCommand(ctx, dir, childEnv(opts.Env), 0, "go", opts.goArgs("list", args...)...)
	if res.Err != nil {
		return nil
	}
	pkgs, err := srcload.Decode(res.Out)
	if err != nil || len(pkgs) == 0 || srcload.UserCgo(pkgs) {
		return nil
	}
	im := srcload.New(fset, pkgs)
	go im.Warm(paths, max(runtime.GOMAXPROCS(0), 1))
	return im
}

func kitList(ctx context.Context, opts Options, dir string, paths []string) []srcload.Package {
	var out []srcload.Package
	for _, p := range kitLoad(ctx, opts, dir, paths, false) {
		out = append(out, srcload.Package{ImportPath: p.ImportPath, Dir: p.Dir, GoFiles: p.GoFiles, CgoFiles: p.CgoFiles, Standard: p.Standard, Imports: p.Imports})
	}
	return out
}

func kitLoad(ctx context.Context, opts Options, dir string, paths []string, tests bool) []*load.Package {
	res := runCommand(ctx, dir, childEnv(opts.Env), 0, "go", "env", "-json", "GOROOT", "GOMODCACHE", "GOOS", "GOARCH", "GOVERSION", "CGO_ENABLED", "GOWORK", "GOFLAGS", "GOMOD")
	if res.Err != nil {
		return nil
	}
	env := map[string]string{}
	if json.Unmarshal(res.Out, &env) != nil || env["GOMOD"] == "" || env["GOMOD"] == "/dev/null" {
		return nil
	}
	cfg := load.FromGoEnv(env, dir)
	if len(opts.Tags) > 0 {
		cfg.Tags = strings.FieldsFunc(opts.Tags, func(r rune) bool { return r == ',' || r == ' ' })
	}
	if cfg.Mod == "mod" && cfg.GOWORK != "off" {
		return nil
	}
	if opts.CacheDir != "" {
		cfg.CacheDir = filepath.Join(opts.CacheDir, "load")
	}
	cfg.Tests = tests
	got, err := load.Load(cfg, paths...)
	if err != nil {
		return nil
	}
	for _, p := range got.Packages {
		if p.Err != nil {
			return nil
		}
	}
	return got.Packages
}

func oracleImporter(ctx context.Context, opts Options, pkgs []golist.Package) (*token.FileSet, types.Importer) {
	if len(pkgs) == 0 || !opts.ops.Typed() {
		return nil, nil
	}
	if opts.sourceLoader() {
		paths := make([]string, len(pkgs))
		for i, p := range pkgs {
			paths[i] = p.ImportPath
		}
		fset := token.NewFileSet()
		if imp := listSource(ctx, opts, fset, pkgs[0].Dir, paths); imp != nil {
			return fset, imp
		}
	}
	paths := make([]string, len(pkgs))
	for i, p := range pkgs {
		paths[i] = p.ImportPath
	}
	exports := listExports(ctx, opts, pkgs[0].Dir, paths)
	if exports == nil {
		return nil, nil
	}
	fset := token.NewFileSet()
	return fset, engine.NewExportImporter(fset, exports)
}

func (p *pkgRun) typeCheck(srcs map[string][]byte) (*engine.Typed, error) {
	if p.mod != nil {
		if fset, imp := p.mod.typeImporter(); imp != nil {
			return engine.TypeCheckWith(fset, imp, p.pkg.Name, srcs)
		}
	}
	return engine.TypeCheck(p.pkg.Name, srcs)
}

func (p *pkgRun) typeCheckWith(srcs map[string][]byte) *engine.Typed {
	typed, err := p.typeCheck(srcs)
	if err != nil {
		return nil
	}
	return typed
}

func countMessages(msgs []string) map[string]int {
	counts := map[string]int{}
	for _, m := range msgs {
		counts[m]++
	}
	return counts
}

func newIssues(issues []engine.Issue, base map[string]int) []engine.Issue {
	seen := map[string]int{}
	var fresh []engine.Issue
	for _, is := range issues {
		seen[is.Msg]++
		if seen[is.Msg] > base[is.Msg] {
			fresh = append(fresh, is)
		}
	}
	return fresh
}

const (
	validateRounds = 6
	maxDropLines   = 10
)

func (p *pkgRun) validate(typed *engine.Typed, srcs map[string][]byte, rws map[string]*rewritten) int {
	base := countMessages(typed.Errs)
	dropped := 0
	for range validateRounds {
		in := map[string][]byte{engine.MutantFileName: engine.MutantFileSource(p.pkg.Name)}
		for name, src := range srcs {
			in[name] = src
			if rw := rws[name]; rw != nil && rw.Src != nil {
				in[name] = rw.Src
			}
		}
		check := p.typeCheckWith(in)
		if check == nil {
			return dropped
		}
		fresh := newIssues(check.Issues, base)
		if len(fresh) == 0 {
			return dropped
		}
		n, sites := dropAttributed(fresh, rws, p.opts.Log)
		for _, d := range sites {
			d.File = p.rel(filepath.Join(p.pkg.Dir, d.File))
			p.droppedAt = append(p.droppedAt, d)
		}
		if n == 0 {
			return dropped
		}
		dropped += n
	}
	return dropped
}

func dropAttributed(issues []engine.Issue, rws map[string]*rewritten, log io.Writer) (int, []report.DroppedSite) {
	drops := map[string]map[int]bool{}
	reason := map[string]string{}
	mark := func(file string, id int, msg string) {
		if drops[file] == nil {
			drops[file] = map[int]bool{}
		}
		drops[file][id] = true
		reason[fmt.Sprint(file, id)] = msg
	}
	for _, is := range issues {
		rw := rws[is.File]
		if rw == nil {
			continue
		}
		if id, ok := rw.innermost(is.Offset); ok {
			mark(is.File, id, is.Msg)
			continue
		}
		line := rw.originalLine(is.Offset)
		for _, s := range rw.Sites {
			if s.Operator != engine.Extreme && s.Line <= line && line <= s.EndLine {
				mark(is.File, s.ID, is.Msg)
			}
		}
	}
	total := 0
	var lines []string
	var sites []report.DroppedSite
	for file, ids := range drops {
		for _, s := range rws[file].Sites {
			if ids[s.ID] && s.Operator != engine.Extreme {
				sites = append(sites, report.DroppedSite{File: file, Line: s.At, Column: s.Col, Operator: s.Operator, Original: s.Original, Replacement: s.Replacement})
				lines = append(lines, fmt.Sprintf("dropped %s mutant %s:%d %q: %s", s.Operator, file, s.At, s.Original, reason[fmt.Sprint(file, s.ID)]))
			}
		}
		total += rws[file].drop(ids)
	}
	sort.Strings(lines)
	for i, line := range lines {
		if i == maxDropLines {
			fmt.Fprintf(log, "dropped %d more mutants that do not compile\n", len(lines)-i)
			break
		}
		fmt.Fprintln(log, line)
	}
	return total, sites
}

func (rw *rewritten) innermost(offset int) (int, bool) {
	droppable := map[int]bool{}
	for _, s := range rw.Sites {
		droppable[s.ID] = s.Operator != engine.Extreme
	}
	type hull struct{ lo, hi int }
	hulls := map[int]hull{}
	for _, sp := range rw.spans {
		if !droppable[sp.ID] {
			continue
		}
		h, ok := hulls[sp.ID]
		if !ok {
			h = hull{sp.Start, sp.End}
		}
		hulls[sp.ID] = hull{min(h.lo, sp.Start), max(h.hi, sp.End)}
	}
	best, bestSize, found := 0, 0, false
	for id, h := range hulls {
		if offset < h.lo || offset >= h.hi {
			continue
		}
		if size := h.hi - h.lo; !found || size < bestSize || size == bestSize && id < best {
			best, bestSize, found = id, size, true
		}
	}
	return best, found
}

func (rw *rewritten) drop(ids map[int]bool) int {
	sites := rw.Sites[:0:0]
	for _, s := range rw.Sites {
		if !ids[s.ID] || s.Operator == engine.Extreme {
			sites = append(sites, s)
		}
	}
	removed := len(rw.Sites) - len(sites)
	if removed == 0 {
		return 0
	}
	kept := map[int]bool{}
	for _, s := range sites {
		kept[s.ID] = true
	}
	edits := rw.edits[:0:0]
	for _, e := range rw.edits {
		if kept[e.ID] {
			edits = append(edits, e)
		}
	}
	rw.Sites, rw.edits = sites, edits
	rw.Src, rw.spans = applyEdits(rw.orig, edits)
	return removed
}

func (rw *rewritten) originalLine(offset int) int {
	var tops []engine.Span
	for _, sp := range rw.spans {
		if sp.Depth == 0 {
			tops = append(tops, sp)
		}
	}
	sort.Slice(tops, func(i, j int) bool { return tops[i].Start < tops[j].Start })
	shift := 0
	for _, sp := range tops {
		switch {
		case sp.End <= offset:
			shift = sp.End - sp.To
		case sp.Start <= offset:
			shift = offset - sp.From
		default:
			return 1 + bytes.Count(rw.orig[:min(max(offset-shift, 0), len(rw.orig))], []byte("\n"))
		}
		if sp.Start <= offset && offset < sp.End {
			break
		}
	}
	return 1 + bytes.Count(rw.orig[:min(max(offset-shift, 0), len(rw.orig))], []byte("\n"))
}
