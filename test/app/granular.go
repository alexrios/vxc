package app

import (
	"context"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/vxc/kit/load"
	"github.com/versatile-sh/vxc/test/gitdiff"
	"github.com/versatile-sh/vxc/test/reach"
	"github.com/versatile-sh/vxc/test/selection"
)

// Granular is the test-level narrowing of a selection: the packages that run every test with the reason, the tests
// to run in the others, the packages only compiled, how many declarations changed, or why narrowing was not applied.
type Granular struct {
	Whole   map[string]string   `json:"whole,omitempty"`
	Tests   map[string][]string `json:"tests,omitempty"`
	Build   []string            `json:"build,omitempty"`
	Changed int                 `json:"changed_decls"`
	Skipped string              `json:"skipped,omitempty"`
	Why     map[string][]string `json:"why,omitempty"`
	Auto    map[string]string   `json:"auto,omitempty"`
	Learned map[string]string   `json:"learned,omitempty"`
}

var narrowBlockers = map[string]bool{"run": true, "skip": true, "bench": true, "fuzz": true, "list": true, "args": true, "fuzztime": true, "benchtime": true}

func blocker(flags []string) string {
	for _, f := range flags {
		name, _, _ := strings.Cut(strings.TrimLeft(f, "-"), "=")
		if strings.HasPrefix(f, "-") && narrowBlockers[name] {
			return "go test flag -" + name
		}
	}
	return ""
}

func narrow(ctx context.Context, o options, diff gitdiff.Diff, ld loaded, in selection.Input, res selection.Result) (selection.Result, *Granular) {
	skip := func(why string) (selection.Result, *Granular) { return res, &Granular{Skipped: why} }
	if why := blocker(o.goFlags); why != "" {
		return skip(why)
	}
	start := time.Now()
	names := make([]string, 0, len(res.Selected))
	for _, s := range res.Selected {
		names = append(names, s.Package)
	}
	if o.granularity == "auto" {
		if why := o.autoGate(ld, names); why != "" {
			return skip(why)
		}
	} else if getenv(ctx, "VXTEST_GUARD") != "off" {
		if why := o.guardWhy(ld, names); why != "" {
			return skip(why)
		}
	}
	pending := startExports(ctx, o, ld, in)
	wild := map[string]string{}
	for _, f := range res.Files {
		switch f.Class {
		case selection.Go, selection.Test, selection.Ignored, selection.Outside:
		case selection.Embed, selection.Testdata, selection.Data, selection.TestInput:
			if f.Package == "" {
				return skip("a changed file of class " + string(f.Class) + " without a package: " + f.File)
			}
			wild[f.Package] = "a changed file of class " + string(f.Class) + ": " + f.File
		default:
			return skip("a changed file of class " + string(f.Class) + ": " + f.File)
		}
	}
	for _, f := range res.Files {
		if f.Class != selection.Ignored && !strings.HasSuffix(f.File, ".go") {
			for _, p := range in.Unrecorded {
				wild[p] = "no record of the files it reads, and a non-Go file changed: " + f.File
			}
		}
	}
	input, ok := reachInput(ctx, diff, ld, in, res, pending)
	if !ok {
		return skip("a changed Go file has no readable package")
	}
	input.Wild = wild
	input.Explain = getenv(ctx, "VXTEST_EXPLAIN_REACH") != ""
	cov := loadCoverageMap(ctx, o, ld, diff.Root, diff.Rev)
	plans := []reach.Plan{}
	if libC, testC := splitChanges(input.Changes); cov != nil && len(libC) > 0 && len(testC) > 0 {
		plans = reach.AnalyzeMany(input, libC, testC)
	} else {
		plans = append(plans, reach.Analyze(input))
	}
	plan := plans[0]
	if len(plan.Untyped) > 0 {
		return skip(fmt.Sprintf("%d packages do not type-check, such as %s", len(plan.Untyped), plan.Untyped[0]))
	}
	g := &Granular{Why: plan.Why, Whole: plan.Whole, Tests: map[string][]string{}, Changed: plan.Changed}
	build := map[string]bool{}
	for _, p := range plan.Build {
		build[p] = true
	}
	out := res
	out.Selected = nil
	for _, s := range res.Selected {
		switch tests := plan.Tests[s.Package]; {
		case g.Whole[s.Package] != "":
			out.Selected = append(out.Selected, s)
		case len(tests) > 0:
			g.Tests[s.Package] = tests
			out.Selected = append(out.Selected, s)
		case build[s.Package]:
			g.Build = append(g.Build, s.Package)
			out.Selected = append(out.Selected, s)
		}
	}
	if out.Selected == nil {
		out.Selected = []selection.Selected{}
	}
	g.coverage(cov, plans)
	writeAnalysisCost(ld.cacheDir, ld.dir, time.Since(start))
	if getenv(ctx, "VXTEST_GUARD") != "off" || o.granularity == "auto" {
		sel := make([]string, 0, len(out.Selected))
		for _, s := range out.Selected {
			sel = append(sel, s.Package)
		}
		if saved, recorded := o.autoApply(g, sel, o.granularity == "auto"); recorded > 0 {
			noteSaving(ld.cacheDir, ld.dir, saved/recorded)
		}
	}
	return out, g
}

func reachInput(ctx context.Context, diff gitdiff.Diff, ld loaded, in selection.Input, res selection.Result, pending *pendingExports) (reach.Input, bool) {
	var ri reach.Input
	owner := map[string]*load.Package{}
	for _, p := range ld.res.Packages {
		if p.ForTest != "" || strings.HasSuffix(p.ImportPath, ".test") {
			continue
		}
		if p.Standard || p.Dir == "" || !strings.HasPrefix(p.Dir+string(filepath.Separator), in.Root+string(filepath.Separator)) {
			continue
		}
		owner[p.ImportPath] = p
		rp := reach.Pkg{Path: p.ImportPath}
		for _, f := range []struct {
			names []string
			kind  reach.Kind
		}{{p.GoFiles, reach.Lib}, {p.CgoFiles, reach.Lib}, {p.TestGoFiles, reach.Test}, {p.XTestGoFiles, reach.XTest}} {
			for _, n := range f.names {
				src, err := os.ReadFile(filepath.Clean(filepath.Join(p.Dir, n)))
				if err != nil {
					return ri, false
				}
				rp.Files = append(rp.Files, reach.File{Name: n, Kind: f.kind, Src: src})
			}
		}
		ri.Pkgs = append(ri.Pkgs, rp)
	}
	ri.Exec = len(res.Exec) > 0
	for _, p := range ld.universe {
		ri.Universe = append(ri.Universe, p.ImportPath)
	}
	seen := map[string]bool{}
	for _, f := range res.Files {
		if f.Class == selection.Ignored || f.Class == selection.Outside || !strings.HasSuffix(f.File, ".go") || seen[f.File] {
			continue
		}
		seen[f.File] = true
		p := owner[f.Package]
		if p == nil {
			return ri, false
		}
		name := filepath.Base(f.File)
		c := reach.Change{Pkg: p.ImportPath, Name: name}
		if raw, err := os.ReadFile(filepath.Join(in.Root, filepath.FromSlash(f.File))); err == nil {
			c.Head = raw
		}
		if base, err := gitdiff.Show(ctx, diff.Root, diff.Rev, f.File); err == nil {
			c.Base = []byte(base)
		}
		c.Kind = kindOf(name, p, c)
		ri.Changes = append(ri.Changes, c)
	}
	byPath := map[string]*load.Package{}
	for _, p := range ld.res.Packages {
		if p.ForTest == "" && !strings.HasSuffix(p.ImportPath, ".test") {
			byPath[p.ImportPath] = p
		}
	}
	ri.Ext = func(path string) *reach.Source {
		p := byPath[path]
		if p == nil || p.Dir == "" {
			return nil
		}
		return &reach.Source{Dir: p.Dir, Files: append(slices.Clone(p.GoFiles), p.CgoFiles...)}
	}
	if exports := pending.wait(); len(exports) > 0 {
		ri.Export = func(path string) string { return exports[path] }
		ri.Facts = factStore{dir: filepath.Join(ld.cacheDir, "reach-facts")}
	}
	return ri, true
}

func kindOf(name string, p *load.Package, c reach.Change) reach.Kind {
	switch {
	case !strings.HasSuffix(name, "_test.go"):
		return reach.Lib
	case slices.Contains(p.XTestGoFiles, name):
		return reach.XTest
	case slices.Contains(p.TestGoFiles, name):
		return reach.Test
	}
	src := c.Head
	if src == nil {
		src = c.Base
	}
	if f, err := parser.ParseFile(token.NewFileSet(), name, src, parser.PackageClauseOnly); err == nil && strings.HasSuffix(f.Name.Name, "_test") {
		return reach.XTest
	}
	return reach.Test
}
