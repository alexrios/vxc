package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/versatile-sh/vxc/kit/load"
	"github.com/versatile-sh/vxc/test/covmap"
	"github.com/versatile-sh/vxc/test/gitdiff"
	"github.com/versatile-sh/vxc/test/reach"
	"github.com/versatile-sh/vxc/test/selection"
)

const learnTestTimeout = "2m"

var volatileTestFlags = []string{"-test.timeout=", "-test.paniconexit0", "-test.v=", "-test.count=", "-test.parallel=", "-test.testlogfile=", "-test.gocoverdir="}

func learnTestFlags(g goFlags) []string {
	return slices.DeleteFunc(slices.Clone(g.test), func(f string) bool {
		return slices.ContainsFunc(volatileTestFlags, func(v string) bool { return strings.HasPrefix(f, v) })
	})
}

func (o options) coverageKey() string {
	g := parseGoFlags(o.goFlags)
	return "tags=" + strings.Join(g.tags, ",") + ";test=" + strings.Join(learnTestFlags(g), " ")
}

func covmapPath(cacheDir, root, tree, key string) string {
	sum := sha256.Sum256([]byte(root + "\x00" + tree + "\x00" + key))
	return filepath.Join(cacheDir, "covmap", hex.EncodeToString(sum[:12])+".gz")
}

func gitOut(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return "", err
	}
	return strings.TrimSpace(out.String()), nil
}

func loadCoverageMap(ctx context.Context, o options, ld loaded, root, rev string) *covmap.Map {
	tree, err := gitOut(ctx, root, "rev-parse", rev+"^{tree}")
	if err != nil {
		return nil
	}
	m, err := covmap.Load(covmapPath(ld.cacheDir, ld.dir, tree, o.coverageKey()))
	if err != nil || m.Tree != tree || m.Args != o.coverageKey() {
		return nil
	}
	return m
}

type learnResult struct {
	pkg   string
	tests map[string][]covmap.Block
	known []covmap.Block
	total int
}

func learnMap(ctx context.Context, dir string, o options, stdout, stderr io.Writer) int {
	start := time.Now()
	ld, err := loadPackages(ctx, dir, o)
	if err != nil {
		fmt.Fprintln(stderr, "vxtest: learn:", err)
		return 2
	}
	root := ld.dir
	exports := startExports(ctx, o, ld, selection.Input{Root: root})
	warm := make(chan struct{})
	go func() {
		defer close(warm)
		if input, ok := reachInput(ctx, gitdiff.Diff{}, ld, selection.Input{Root: root}, selection.Result{}, exports); ok {
			reach.Analyze(input)
		}
	}()
	defer func() { <-warm }()
	if st, err := gitOut(ctx, root, "status", "--porcelain", "--untracked-files=no"); err != nil || st != "" {
		fmt.Fprintln(stderr, "vxtest: learn: the work tree must be clean, so the map names the tree it was learned at")
		return 2
	}
	tree, err := gitOut(ctx, root, "rev-parse", "HEAD^{tree}")
	if err != nil {
		fmt.Fprintln(stderr, "vxtest: learn:", err)
		return 2
	}
	work, err := os.MkdirTemp(envFrom(ctx).tempDir(), "vxtest-learn-")
	if err != nil {
		fmt.Fprintln(stderr, "vxtest: learn:", err)
		return 2
	}
	defer os.RemoveAll(work)
	g := parseGoFlags(o.goFlags)
	var cover []string
	for _, p := range ld.universe {
		cover = append(cover, p.ImportPath)
	}
	var pkgs []*load.Package
	for _, p := range ld.universe {
		if len(p.TestGoFiles)+len(p.XTestGoFiles) > 0 {
			pkgs = append(pkgs, p)
		}
	}
	workers := max(1, runtime.NumCPU()/2)
	var next, learned, skipped atomic.Int64
	results := make([]learnResult, len(pkgs))
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				i := int(next.Add(1)) - 1
				if i >= len(pkgs) {
					return
				}
				r := learnPackage(ctx, ld, g, pkgs[i], cover, filepath.Join(work, strconv.Itoa(i)))
				results[i] = r
				learned.Add(int64(len(r.tests)))
				skipped.Add(int64(r.total - len(r.tests)))
			}
		}()
	}
	wg.Wait()
	m := covmap.New(tree, o.coverageKey())
	for _, r := range results {
		m.AddKnown(r.known)
		for t, b := range r.tests {
			m.Add(r.pkg, t, b)
		}
	}
	m.Seal()
	path := covmapPath(ld.cacheDir, ld.dir, tree, o.coverageKey())
	if err := m.Save(path); err != nil {
		fmt.Fprintln(stderr, "vxtest: learn:", err)
		return 2
	}
	fmt.Fprintf(stdout, "vxtest: learned %d tests of %d packages at tree %s in %.1fs; %d without an entry (failed, skipped or timed out alone)\n",
		learned.Load(), len(pkgs), tree[:12], time.Since(start).Seconds(), skipped.Load())
	return 0
}

func learnPackage(ctx context.Context, ld loaded, g goFlags, p *load.Package, cover []string, work string) learnResult {
	r := learnResult{pkg: p.ImportPath, tests: map[string][]covmap.Block{}}
	if err := os.MkdirAll(work, 0o750); err != nil {
		return r
	}
	bin := filepath.Join(work, "t.test")
	args := []string{"test", "-c", "-o", bin, "-cover", "-covermode=set", "-coverpkg=" + strings.Join(cover, ",")}
	if g.hasTags {
		args = append(args, "-tags="+strings.Join(g.tags, ","))
	}
	build := exec.CommandContext(ctx, "go", append(args, p.ImportPath)...)
	build.Dir, build.Env = ld.dir, ld.environ
	if build.Run() != nil {
		return r
	}
	list := exec.CommandContext(ctx, bin, "-test.list", "^Test")
	list.Dir, list.Env = p.Dir, ld.environ
	raw, err := list.Output()
	if err != nil {
		return r
	}
	var names []string
	for _, l := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(l, "Test") && !strings.ContainsAny(l, " \t") {
			names = append(names, l)
		}
	}
	r.total = len(names)
	for i, name := range names {
		prof := filepath.Join(work, "p"+strconv.Itoa(i)+".out")
		blocks, ok := learnTest(ctx, ld, g, p, bin, name, prof)
		if !ok {
			continue
		}
		if r.known == nil {
			r.known = blocks
		}
		r.tests[name] = blocks
	}
	return r
}

func learnTest(ctx context.Context, ld loaded, g goFlags, p *load.Package, bin, name, prof string) ([]covmap.Block, bool) {
	args := append([]string{"-test.run=^" + name + "$", "-test.count=1", "-test.v", "-test.timeout=" + learnTestTimeout, "-test.coverprofile=" + prof}, learnTestFlags(g)...)
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir, cmd.Env = p.Dir, ld.environ
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	defer os.Remove(prof)
	if cmd.Run() != nil {
		return nil, false
	}
	text := out.String()
	if strings.Contains(text, "--- SKIP") || strings.Contains(text, "--- FAIL") || !strings.Contains(text, "--- PASS: "+name+" ") {
		return nil, false
	}
	f, err := os.Open(prof)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	blocks, err := covmap.ParseProfile(f)
	if err != nil {
		return nil, false
	}
	return blocks, true
}

func spansOf(body []reach.Span) []covmap.Span {
	out := make([]covmap.Span, len(body))
	for i, s := range body {
		out[i] = covmap.Span{File: s.File, Start: s.Start, End: s.End}
	}
	return out
}

func splitChanges(changes []reach.Change) (lib, tests []reach.Change) {
	for _, c := range changes {
		if c.Kind == reach.Lib {
			lib = append(lib, c)
		} else {
			tests = append(tests, c)
		}
	}
	return lib, tests
}

func (g *Granular) coverage(m *covmap.Map, plans []reach.Plan) {
	if m == nil || len(plans) == 0 {
		return
	}
	lib, tst := plans[0], reach.Plan{}
	if len(plans) == 3 {
		lib, tst = plans[1], plans[2]
	}
	if len(lib.Untyped) > 0 || len(tst.Untyped) > 0 {
		return
	}
	body := spansOf(lib.Body)
	if len(body) == 0 || !m.Measured(body) {
		return
	}
	g.Learned = map[string]string{}
	for p, tests := range g.Tests {
		if tst.Whole[p] != "" {
			continue
		}
		viaLib, viaTest, opaque := setOf(lib.Tests[p]), setOf(tst.Tests[p]), setOf(lib.Opaque[p])
		var onlyLib []string
		for _, t := range tests {
			if viaLib[t] && !viaTest[t] && !opaque[t] {
				onlyLib = append(onlyLib, t)
			}
		}
		ran := setOf(m.Narrow(p, onlyLib, body))
		keep := slices.DeleteFunc(slices.Clone(tests), func(t string) bool { return viaLib[t] && !viaTest[t] && !opaque[t] && !ran[t] })
		if len(keep) == len(tests) {
			continue
		}
		g.Learned[p] = fmt.Sprintf("coverage keeps %d of %d tests", len(keep), len(tests))
		if len(keep) == 0 {
			delete(g.Tests, p)
			g.Build = append(g.Build, p)
			continue
		}
		g.Tests[p] = keep
	}
	slices.Sort(g.Build)
}

func setOf(names []string) map[string]bool {
	out := make(map[string]bool, len(names))
	for _, n := range names {
		out[n] = true
	}
	return out
}

func tiered(ctx context.Context, diff gitdiff.Diff, ld loaded, in selection.Input, res selection.Result, m *covmap.Map) (selection.Result, *Granular, bool) {
	input, ok := reachInput(ctx, diff, ld, in, res, nil)
	if !ok {
		return res, nil, false
	}
	spans, ok := reach.Fast(input)
	body := spansOf(spans)
	if !ok || !m.Measured(body) {
		return res, nil, false
	}
	files := map[string][]reach.File{}
	for _, p := range input.Pkgs {
		for _, f := range p.Files {
			if f.Kind != reach.Lib {
				files[p.Path] = append(files[p.Path], f)
			}
		}
	}
	g := &Granular{Tests: map[string][]string{}, Learned: map[string]string{}, Why: map[string][]string{}}
	out := res
	out.Selected = nil
	for _, s := range res.Selected {
		names := reach.TestNames(files[s.Package])
		if len(files[s.Package]) > 0 && names == nil {
			return res, nil, false
		}
		keep := m.Narrow(s.Package, names, body)
		g.Learned[s.Package] = fmt.Sprintf("coverage keeps %d of %d tests", len(keep), len(names))
		if len(keep) > 0 {
			g.Tests[s.Package] = keep
		} else {
			g.Build = append(g.Build, s.Package)
		}
		out.Selected = append(out.Selected, s)
	}
	slices.Sort(g.Build)
	if out.Selected == nil {
		out.Selected = []selection.Selected{}
	}
	g.Changed = len(spans)
	return out, g, true
}
