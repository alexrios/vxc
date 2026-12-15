package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/versatile-sh/vxc/kit/load"
	"github.com/versatile-sh/vxc/test/build"
)

type goVet struct {
	cwd  string
	runs map[string]*build.VxlintVet
	pkgs map[*load.Package]build.Package
}

func startGoVet(ctx context.Context, dir string, o options, rf goFlags, ldflags []string, missed []*load.Package) *goVet {
	if o.build != "go" || o.vetEngine != "vxlint" || o.vxlintExe == "" {
		return nil
	}
	cmdline := rf.cmdPkgs
	if cmdline == nil {
		cmdline = importPaths(missed)
	}
	in, ok := nativeInstrument(rf.envFlags, o.goFlags, dir, cmdline, ldflags != nil)
	if !ok || in.Vet == nil || resolveVet(ctx, dir, in.Vet) != nil {
		return nil
	}
	g := &goVet{cwd: dir, runs: map[string]*build.VxlintVet{}, pkgs: map[*load.Package]build.Package{}}
	byModule := map[string][]build.Package{}
	for _, p := range missed {
		bp, ok := nativePackage(p)
		if !ok || !build.VxlintVets(bp) || len(bp.TestGoFiles)+len(bp.XTestGoFiles) == 0 {
			continue
		}
		g.pkgs[p] = bp
		byModule[p.Module.Dir] = append(byModule[p.Module.Dir], bp)
	}
	env := environ(ctx)
	for module, members := range byModule {
		patterns := make([]string, len(members))
		for i, m := range members {
			patterns[i] = m.ImportPath
		}
		g.runs[module] = build.StartVxlintVet(ctx, o.vxlintExe, members[0].Dir, env, patterns, in.Vet.Flags, build.VxlintFacts{Dir: o.vetFactCache(), Remote: o.remote, Tags: in.FileTags()})
	}
	return g
}

func (g *goVet) covers(batch []*load.Package) bool {
	if g == nil {
		return false
	}
	for _, p := range batch {
		if _, ok := g.pkgs[p]; !ok {
			return false
		}
	}
	return true
}

func (g *goVet) failures(p *load.Package) ([]build.VetFailure, error) {
	return g.runs[p.Module.Dir].Failures(g.pkgs[p], g.cwd)
}

func (g *goVet) clean(p *load.Package) bool {
	f, err := g.failures(p)
	return err == nil && len(f) == 0
}

func (g *goVet) broken(batch []*load.Package) bool {
	for _, p := range batch {
		if _, err := g.failures(p); err != nil {
			return true
		}
	}
	return false
}

type goEvent struct {
	Time        string   `json:",omitempty"`
	ImportPath  string   `json:",omitempty"`
	Action      string   `json:",omitempty"`
	Package     string   `json:",omitempty"`
	Output      string   `json:",omitempty"`
	OutputType  string   `json:",omitempty"`
	Elapsed     *float64 `json:",omitempty"`
	FailedBuild string   `json:",omitempty"`
}

func (g *goVet) outcome(p *load.Package, fails []build.VetFailure, asJSON bool, stderr io.Writer) outcome {
	summary := "FAIL\t" + p.ImportPath + " [build failed]"
	if !asJSON {
		var sb strings.Builder
		for _, f := range fails {
			fmt.Fprintf(&sb, "# %s\n# [%s]\n%s\n", f.Target, f.Target, strings.Join(f.Diagnostics, "\n"))
		}
		_, _ = io.WriteString(stderr, sb.String())
		return outcome{summary: summary, failed: true}
	}
	var sb strings.Builder
	enc := json.NewEncoder(&sb)
	failed := ""
	for _, f := range fails {
		failed = f.Target + " [" + p.ImportPath + ".test]"
		for _, l := range append([]string{"# " + f.Target, "# [" + f.Target + "]"}, f.Diagnostics...) {
			_ = enc.Encode(goEvent{ImportPath: failed, Action: "build-output", Output: l + "\n"})
		}
		_ = enc.Encode(goEvent{ImportPath: failed, Action: "build-fail"})
	}
	zero := 0.0
	now := func() string { return time.Now().Format(time.RFC3339Nano) }
	_ = enc.Encode(goEvent{Time: now(), Action: "start", Package: p.ImportPath})
	_ = enc.Encode(goEvent{Time: now(), Action: "output", Package: p.ImportPath, Output: summary + "\n", OutputType: "frame"})
	_ = enc.Encode(goEvent{Time: now(), Action: "fail", Package: p.ImportPath, Elapsed: &zero, FailedBuild: failed})
	return outcome{output: []byte(sb.String()), summary: summary, failed: true}
}

func (g *goVet) report(batch []*load.Package, names map[string]*load.Package, asJSON bool, stderr io.Writer, done func(*load.Package, outcome)) {
	for _, p := range batch {
		if fails, _ := g.failures(p); len(fails) > 0 {
			delete(names, execName(p.ImportPath)+".test")
			done(p, g.outcome(p, fails, asJSON, stderr))
		}
	}
}
