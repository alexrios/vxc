package app

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/versatile-sh/vxc/kit/cache"
	"github.com/versatile-sh/vxc/kit/debug"
	"github.com/versatile-sh/vxc/kit/load"
	"github.com/versatile-sh/vxc/kit/proc"
	"github.com/versatile-sh/vxc/test/build"
	"github.com/versatile-sh/vxc/test/cost"
	"github.com/versatile-sh/vxc/test/cover"
	"github.com/versatile-sh/vxc/test/gitdiff"
	"github.com/versatile-sh/vxc/test/recovery"
	"github.com/versatile-sh/vxc/test/resultcache"
	"github.com/versatile-sh/vxc/test/spawntrace"
	"github.com/versatile-sh/vxc/test/telemetry"
	"github.com/versatile-sh/vxc/test/trace"
)

const maxLinkBatches = 3

var goBuild sync.Mutex

func runGoBuild(cmd *exec.Cmd) error {
	goBuild.Lock()
	defer goBuild.Unlock()
	return proc.Run(cmd)
}

type outcome struct {
	output  []byte
	summary string
	failed  bool
	stored  bool
	quiet   bool
	cached  bool
	events  []byte
	exit    string
}

var buildFormat = build.Format

var saltEnv = []string{"GOVERSION", "GOROOT", "GOOS", "GOARCH", "GOAMD64", "GOARM", "GOARM64", "GO386", "GOPPC64", "GOMIPS", "GOMIPS64", "GORISCV64", "GOWASM",
	"GOEXPERIMENT", "GOFLAGS", "GOFIPS140", "GOTOOLCHAIN", "GODEBUG", "GO_EXTLINK_ENABLED", "CGO_ENABLED", "CC", "CXX", "AR", "CGO_CFLAGS", "CGO_CPPFLAGS", "CGO_CXXFLAGS", "CGO_FFLAGS", "CGO_LDFLAGS"}

func cachedTest(ctx context.Context, dir string, o options, pkgs []*load.Package, ld loaded, stdout, stderr io.Writer) (code int) {
	rf := flagsFrom(ld.env, o.goFlags)
	rf.workers = o.res.workers(rf.workers, rf.pSet)
	rf.env = o.testEnv(rf.workers)
	rf.split = o.split
	rf.cmdPkgs = importPaths(ld.universe)
	rf.runs = o.runs
	rf.keepEvents = o.rep != nil
	if !rf.cacheable {
		fmt.Fprintln(stderr, "vxtest: warning: a go test flag the result cache does not support; running go test without it")
		return goTest(ctx, dir, o, importPaths(pkgs), stdout, stderr)
	}
	if rf.cover.on {
		if hasBare(pkgs) {
			fmt.Fprintln(stderr, "vxtest: warning: coverage of a package without test files is not native yet; running go test")
			return goTest(ctx, dir, o, importPaths(pkgs), stdout, stderr)
		}
		cov, err := startCover(ctx, dir, &rf, ld, pkgs)
		if err != nil {
			fmt.Fprintln(stderr, "vxtest: warning:", err, "; running go test")
			return goTest(ctx, dir, o, importPaths(pkgs), stdout, stderr)
		}
		defer func() {
			cov.close()
			if cov.failed.Load() && code == 0 {
				code = 1
			}
		}()
		rf.cover.run = cov
	}
	if rf.extra.fuzz != "" && len(pkgs) > 1 {
		fmt.Fprintln(stderr, "cannot use -fuzz flag with multiple packages")
		return 1
	}
	if len(rf.extra.profiles) > 0 {
		if len(pkgs) > 1 {
			fmt.Fprintf(stderr, "cannot use %s flag with multiple packages\n", profileFlag(rf.extra.profiles))
			return 1
		}
		rf.extra.cwd, rf.extra.outdir = dir, outputDir(dir, rf)
		rf.test = append(rf.test, "-test.outputdir="+rf.extra.outdir)
	}
	if rf.extra.fuzz != "" {
		if len(pkgs) == 0 || o.build == "go" {
			fmt.Fprintln(stderr, "vxtest: warning: -fuzz runs natively only for one package with -build native; running go test")
			return goTest(ctx, dir, o, importPaths(pkgs), stdout, stderr)
		}
		rf.test = append(rf.test, "-test.fuzzcachedir="+filepath.Join(ld.env["GOCACHE"], "fuzz", pkgs[0].ImportPath))
	}
	store := o.results()
	store.Ignored = sync.OnceValues(func() (string, bool) {
		sum, ok, err := gitdiff.Ignored(ctx, o.root, ignoredLimit, o.cacheRoot(), o.cache, ld.env["GOCACHE"], ld.env["GOMODCACHE"])
		return sum, ok && err == nil
	})
	keys, links := resultKeys(rf, ld, pkgs)
	spawners := resultcache.Spawners(ld.res.Packages)
	spawns, sp := map[string]bool{}, tracing{keys: map[string]cache.Key{}, roots: traceRoots(o.root)}
	if !rf.fresh {
		spawns, sp = treeKeyed(ctx, dir, o, keys, ld, without(spawners, inertPackages(o, ld.env["GOCACHE"], spawners, links)))
	}
	var ui *tui
	if useTUI(o, rf, stdout, stderr, o.env.get, fileIsTTY) {
		ui = startTUI(stderr.(*os.File), o, len(pkgs), len(ld.universe), cost.Open(o.cache, o.root), importPaths(pkgs))
		defer ui.stop()
		stdout, stderr = ui.wrap(stdout), ui.wrap(stderr)
		o.ui = ui
	}
	pr := &printer{w: stdout, rf: rf, pkgs: pkgs, outs: make([]outcome, len(pkgs)), ready: make([]bool, len(pkgs)), order: printOrder(ld, pkgs), rec: o.rec, ui: ui, tel: o.rep}
	hits := make([]outcome, len(pkgs))
	found := make([]bool, len(pkgs))
	var wg sync.WaitGroup
	slots := make(chan struct{}, runtime.GOMAXPROCS(0))
	for i, p := range pkgs {
		if k, ok := keys[p.ImportPath]; ok && !rf.fresh && !spawns[p.ImportPath] && o.runs[p.ImportPath] == "" {
			slots <- struct{}{}
			wg.Go(func() {
				defer recovery.Done(ctx, func() { <-slots })
				tk, traced := sp.keys[p.ImportPath]
				found[i] = traced && hit(store, tk, p, rf, &hits[i]) || hit(store, k, p, rf, &hits[i])
			})
		}
	}
	wg.Wait()
	at := map[*load.Package]int{}
	var missed []*load.Package
	var bare []int
	for i, p := range pkgs {
		if len(p.TestGoFiles)+len(p.XTestGoFiles) == 0 && ld.failure(p) == nil {
			bare = append(bare, i)
		}
	}
	bareFailed := make(chan bool, 1)
	bareFlags := rf
	bareStart := make(chan struct{})
	buildsDone := sync.OnceFunc(func() { close(bareStart) })
	defer buildsDone()
	bareResult := true
	go func() {
		defer recovery.Done(ctx, func() { bareFailed <- bareResult })
		<-bareStart
		bareResult = runBare(ctx, dir, o, bareFlags, pkgs, bare, pr, stderr)
	}()
	for i, p := range pkgs {
		r := hits[i]
		switch {
		case len(p.TestGoFiles)+len(p.XTestGoFiles) == 0 && ld.failure(p) != nil:
			r = setupFailed(dir, p)
		case len(p.TestGoFiles)+len(p.XTestGoFiles) == 0:
			continue
		case found[i]:
			o.tr.Add(trace.Test, p.ImportPath, 0, 0, true)
		default:
			at[p] = i
			missed = append(missed, p)
			continue
		}
		pr.done(i, r)
	}
	failed := false
	if len(missed) == 0 {
		buildsDone()
	}
	if len(missed) > 0 {
		o.goCache = ld.env["GOCACHE"]
		rf.conv = pickConverter(ctx, o.cacheRoot(), ld.env)
		done := func(p *load.Package, r outcome) { pr.done(at[p], r) }
		buildFailed, err := runMissed(ctx, dir, o, ld, store, o.costBook(), keys, recordKeys(rf, ld, missed), links, spawners, spawns, sp, missed, rf, stripped(ld.env["GOFLAGS"]), done, buildsDone, pr, stderr)
		if err != nil {
			fmt.Fprintln(stderr, "vxtest:", err)
			<-bareFailed
			return 2
		}
		failed = buildFailed
	}
	failed = <-bareFailed || failed
	if pr.failed && !failed && !rf.json && rf.extra.fuzz == "" {
		fmt.Fprintln(stdout, "FAIL")
	}
	if failed || pr.failed {
		return 1
	}
	return 0
}

type printer struct {
	mu     sync.Mutex
	w      io.Writer
	rf     goFlags
	pkgs   []*load.Package
	outs   []outcome
	ready  []bool
	order  []int
	next   int
	failed bool
	rec    *recorder
	ui     *tui
	tel    *telemetry.Collector
}

func printOrder(ld loaded, pkgs []*load.Package) []int {
	var loaded, rest []int
	for i, p := range pkgs {
		if ld.failure(p) != nil {
			loaded = append(loaded, i)
		} else {
			rest = append(rest, i)
		}
	}
	return append(loaded, rest...)
}

func (p *printer) done(i int, r outcome) {
	p.rec.outcome(r)
	p.ui.finish(p.pkgs[i].ImportPath, r)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.outs[i], p.ready[i] = r, true
	p.record(i, r)
	for ; p.next < len(p.order) && p.ready[p.order[p.next]]; p.next++ {
		if r := p.outs[p.order[p.next]]; r.summary != "" {
			p.failed = p.failed || r.failed
			report(p.w, r, p.rf)
		}
	}
}

func (p *printer) record(i int, r outcome) {
	stream := r.output
	if len(stream) == 0 {
		stream = r.events
	}
	p.tel.AddResult(p.pkgs[i].ImportPath, stream, r.failed, strings.HasPrefix(r.summary, "?   "), r.cached)
}

func (p *printer) Write(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.w.Write(b)
}

func treeKeyed(ctx context.Context, dir string, o options, keys map[string]cache.Key, ld loaded, spawns map[string]bool) (map[string]bool, tracing) {
	traceOff := getenv(ctx, "VXTEST_SPAWNTRACE") == "off"
	sp := tracing{keys: map[string]cache.Key{}, roots: traceRoots(o.root)}
	if len(spawns) == 0 {
		return spawns, sp
	}
	tree, err := gitdiff.Snapshot(ctx, dir)
	if err != nil {
		return tracedOnly(keys, o, spawns, sp, traceOff)
	}
	ix := cover.New(tree, ld.res.Packages)
	sp.tree = map[string]bool{}
	left := map[string]bool{}
	for p := range spawns {
		k, ok := keys[p]
		if !ok || o.runs[p] != "" {
			left[p] = true
			continue
		}
		if !traceOff {
			sp.keys[p] = resultcache.TracedKey(k)
		}
		keys[p], sp.tree[p] = resultcache.TreeKey(k, ix.Key(p)), true
	}
	return left, sp
}

func tracedOnly(keys map[string]cache.Key, o options, spawns map[string]bool, sp tracing, traceOff bool) (map[string]bool, tracing) {
	if traceOff {
		return spawns, sp
	}
	left := map[string]bool{}
	nonce := rand.Text()
	for p := range spawns {
		k, ok := keys[p]
		if !ok || o.runs[p] != "" {
			left[p] = true
			continue
		}
		sp.keys[p] = resultcache.TracedKey(k)
		keys[p] = resultcache.TreeKey(k, "untracked-tree:"+nonce)
	}
	return left, sp
}

func resultKeys(rf goFlags, ld loaded, pkgs []*load.Package) (map[string]cache.Key, map[string]cache.Key) {
	return sourceKeys(rf, ld, pkgs, true)
}

func recordKeys(rf goFlags, ld loaded, pkgs []*load.Package) map[string]cache.Key {
	keys, _ := sourceKeys(rf, ld, pkgs, false)
	return keys
}

func compilerIdentity(cc, dir string, environ []string) string {
	e := environment{vars: environ, scoped: true}
	words := strings.Fields(cc)
	if len(words) == 0 {
		return "none"
	}
	var out []string
	for _, w := range words {
		target := w
		if strings.ContainsRune(w, filepath.Separator) && !filepath.IsAbs(w) {
			target = filepath.Join(dir, w)
		}
		path, err := e.lookPath(target)
		if err != nil {
			out = append(out, w)
			continue
		}
		info, err := os.Stat(path)
		if err != nil {
			out = append(out, w+" unreadable "+path)
			continue
		}
		out = append(out, fmt.Sprintf("%s %s %d %d", w, path, info.Size(), info.ModTime().UnixNano()))
	}
	return strings.Join(out, "; ")
}

var compilerDebugEnv = []string{"GOCLOBBERDEADHASH", "GOSSAFUNC", "GOSSADIR", "GOCOMPILEDEBUG"}

var cgoToolchainEnv = []string{"CPATH", "C_INCLUDE_PATH", "CPLUS_INCLUDE_PATH", "LIBRARY_PATH", "SDKROOT", "PKG_CONFIG", "PKG_CONFIG_PATH", "PKG_CONFIG_LIBDIR"}

func cgoToolchainSalt(env map[string]string, dir string, environ []string) []string {
	salt := []string{"cc=" + compilerIdentity(env["CC"], dir, environ), "cxx=" + compilerIdentity(env["CXX"], dir, environ)}
	for _, kv := range environ {
		if name, _, _ := strings.Cut(kv, "="); slices.Contains(cgoToolchainEnv, name) {
			salt = append(salt, "env:"+kv)
		}
	}
	slices.Sort(salt[2:])
	return salt
}

func sourceKeys(rf goFlags, ld loaded, pkgs []*load.Package, verdicts bool) (map[string]cache.Key, map[string]cache.Key) {
	salt := append(rf.build(), rf.coverSalt()...)
	salt = append(salt, "build-format="+buildFormat)
	if verdicts {
		salt = append(salt, "vet="+ld.vet)
	}
	for _, k := range saltEnv {
		v := ld.env[k]
		if k == "GOFLAGS" {
			v = linkGoFlags(v)
		}
		salt = append(salt, k+"="+v)
	}
	for _, kv := range ld.environ {
		if name, _, _ := strings.Cut(kv, "="); slices.Contains(compilerDebugEnv, name) {
			salt = append(salt, "env:"+kv)
		}
	}
	if w := ld.env["GOWORK"]; w != "" && w != "off" {
		b, _ := os.ReadFile(w)
		salt = append(salt, "go.work="+string(b))
	}
	if slices.ContainsFunc(ld.res.Packages, func(p *load.Package) bool { return p.Cgo && !p.Standard }) {
		salt = append(salt, cgoToolchainSalt(ld.env, ld.dir, ld.environ)...)
	}
	src := resultcache.Sources{ModCache: ld.env["GOMODCACHE"], Salt: salt, LDFlags: ld.env["CGO_LDFLAGS"], GoMod: verdicts, Files: ld.hashes}
	links := src.Keys(testMains(ld.res.Packages, pkgs))
	keys := map[string]cache.Key{}
	for p, k := range links {
		keys[p] = resultcache.ArgsKey(k, rf.test)
	}
	return keys, links
}

func testMains(all, selected []*load.Package) []*load.Package {
	want := map[string]bool{}
	for _, p := range selected {
		want[p.ImportPath+".test"] = true
	}
	var out []*load.Package
	for _, p := range all {
		if want[p.ImportPath] {
			out = append(out, p)
		}
	}
	return out
}

func hit(store resultcache.Results, k cache.Key, p *load.Package, rf goFlags, out *outcome) bool {
	full := rf.json || rf.verbose
	r, err := store.Get(k, full || rf.keepEvents)
	if err != nil {
		return false
	}
	*out = outcome{summary: "ok  \t" + p.ImportPath + "\t(cached)", stored: true, cached: true}
	if rf.keepEvents {
		out.events = r.Output
	}
	if r.NoTests {
		out.summary += noTestsNote
	}
	if full {
		out.output = cachedEvents(r.Output, p.ImportPath)
	}
	return true
}

var noRunEvent = []byte(`testing: warning: no tests to run\n"`)

const noTestsNote = " [no tests to run]"

func noRun(output []byte) string {
	if bytes.Contains(output, noRunEvent) {
		return noTestsNote
	}
	return ""
}

func cachedEvents(output []byte, pkg string) []byte {
	head := []byte(`"Output":"ok  \t` + pkg + `\t`)
	i := bytes.Index(output, head)
	if i < 0 {
		return output
	}
	from := i + len(head)
	n := bytes.IndexAny(output[from:], " \\")
	if n < 0 {
		return output
	}
	return slices.Concat(output[:from], []byte("(cached)"), output[from+n:])
}

func runMissed(ctx context.Context, dir string, o options, ld loaded, store resultcache.Results, book *cost.Book, keys, recs, links map[string]cache.Key, spawners, spawns map[string]bool, sp tracing, missed []*load.Package, rf goFlags, ldflags []string, done func(*load.Package, outcome), buildsDone func(), out io.Writer, stderr io.Writer) (bool, error) {
	defer buildsDone()
	if rf.extra.fuzz != "" {
		links = nil
	}
	kept := o.binaries(ld.env["GOCACHE"])
	anchored := sync.OnceValue(func() anchors {
		return newAnchors(reachable(testMains(ld.res.Packages, missed)), openAnchorStore(ld.cacheDir, buildID()))
	})
	bins, err := kept.scratch(o.env)
	if err != nil {
		return false, err
	}
	defer os.RemoveAll(bins)
	bin := make([]string, len(missed))
	for _, p := range missed {
		phase(p.ImportPath, "planned")
	}
	ready := make(chan int, len(missed))
	at := map[*load.Package]int{}
	var link []*load.Package
	for i, p := range missed {
		b := filepath.Join(bins, "kept", strconv.Itoa(i), execName(p.ImportPath)+".test")
		if k, ok := links[p.ImportPath]; ok && kept.take(p.ImportPath, k, b) {
			bin[i] = b
			o.tr.Add(trace.Link, p.ImportPath, 0, 0, true)
			ready <- i
			continue
		}
		at[p] = i
		link = append(link, p)
	}
	vg := startGoVet(ctx, dir, o, rf, ldflags, link)
	if o.build != "go" {
		o.natShare = newNativeShare(link, ld)
		defer o.natShare.close()
	}
	spec := o.spec.claim(ld.universe, missed, link, rf, ldflags, vg.covers(link))
	reach := closureSizes(link)
	slices.SortStableFunc(link, func(a, b *load.Package) int {
		return cmp.Or(book.Compare(a.ImportPath, b.ImportPath), reach[b]-reach[a])
	})
	var failed atomic.Bool
	var failedBuilds, shownOwners sync.Map
	go func() {
		defer recovery.Done(ctx, func() { close(ready) })
		var wg sync.WaitGroup
		gate := make(chan struct{}, maxLinkBatches)
		for n, batch := range batches(link) {
			gate <- struct{}{}
			wg.Go(func() {
				defer recovery.Done(ctx, func() { <-gate })
				dst := spec.target(filepath.Join(bins, strconv.Itoa(n)))
				var mu sync.Mutex
				sent := map[int]bool{}
				var vetOn atomic.Bool
				vetOn.Store(vg.covers(batch))
				send := func(p *load.Package, dst string) {
					if vetOn.Load() && !vg.clean(p) {
						return
					}
					mu.Lock()
					defer mu.Unlock()
					if i := at[p]; !sent[i] {
						sent[i], bin[i] = true, filepath.Join(dst, execName(p.ImportPath)+".test")
						phase(p.ImportPath, "ready")
						ready <- i
					}
				}
				names := map[string]*load.Package{}
				for _, p := range batch {
					names[execName(p.ImportPath)+".test"] = p
				}
				stop := func() {}
				if os.MkdirAll(dst, 0o750) == nil {
					stop = watchDir(dst, func(name string) {
						if p, ok := names[name]; ok {
							send(p, dst)
						}
					})
				}
				batchErr, runErr := spec.build(func() (string, error) {
					return compileTests(ctx, dir, o, rf, ldflags, dst, batch, &failedBuilds, vetOn.Load())
				})
				stop()
				if vetOn.Load() {
					if vg.broken(batch) {
						vetOn.Store(false)
						_ = os.RemoveAll(dst)
						_ = os.MkdirAll(dst, 0o750)
						batchErr, runErr = compileTests(ctx, dir, o, rf, ldflags, dst, batch, &failedBuilds, false)
					} else {
						vg.report(batch, names, rf.json, stderr, done)
					}
				}
				var rest []*load.Package
				for _, p := range slices.SortedFunc(maps.Values(names), func(a, b *load.Package) int { return at[a] - at[b] }) {
					name := execName(p.ImportPath) + ".test"
					if v, bad := failedBuilds.Load(p.ImportPath); bad {
						done(p, buildFailure(dir, p, v.(error), &shownOwners, rf.json, stderr))
						continue
					}
					if _, err := os.Stat(filepath.Join(dst, name)); runErr == nil || err == nil {
						send(p, dst)
						continue
					}
					rest = append(rest, p)
				}
				slices.SortFunc(rest, func(a, b *load.Package) int { return at[a] - at[b] })
				var unbuilt []*load.Package
				recovered := false
				known := parseBrokenBuild(batchErr)
				for _, p := range rest {
					if known.breaks(p) {
						if r, ok := known.outcome(p, rf.json, stderr); ok {
							done(p, r)
							continue
						}
						unbuilt = append(unbuilt, p)
						continue
					}
					one := filepath.Join(dst, "r"+strconv.Itoa(at[p]))
					if os.MkdirAll(one, 0o750) == nil {
						_, _ = compileTests(ctx, dir, o, rf, ldflags, one, []*load.Package{p}, nil, false)
						if fileExists(filepath.Join(one, execName(p.ImportPath)+".test")) {
							send(p, one)
							recovered = true
							continue
						}
					}
					unbuilt = append(unbuilt, p)
				}
				if recovered && batchErr != "" {
					fmt.Fprintln(stderr, "vxtest: warning: go test -c:", batchErr)
				}
				if len(unbuilt) > 0 {
					for i, r := range goTestOutcomes(ctx, dir, o, unbuilt, rf.json, stderr) {
						done(unbuilt[i], r)
					}
				}
			})
		}
		wg.Wait()
		buildsDone()
	}()
	co := &concurrent{}
	book.Stream(importPaths(missed), ready, rf.workers, o.res.memBudgetKiB(), func(i int) {
		p := missed[i]
		phase(p.ImportPath, "test_start")
		o.ui.start(p.ImportPath)
		prf, ks, psp := rf, keys, sp
		k, linked := links[p.ImportPath]
		candidate := spawners[p.ImportPath] && linked
		inert := candidate && (kept.inert(p.ImportPath, k) || anchored().inert(bin[i]))
		var alt cache.Key
		switch {
		case inert:
			ks, psp = map[string]cache.Key{p.ImportPath: resultcache.ArgsKey(k, rf.test)}, tracing{roots: sp.roots}
		case candidate:
			alt = resultcache.ArgsKey(k, rf.test)
			prf.fresh = rf.fresh || spawns[p.ImportPath]
		default:
			prf.fresh = rf.fresh || spawns[p.ImportPath]
		}
		var r outcome
		key, keyed := ks[p.ImportPath]
		_, traced := psp.keys[p.ImportPath]
		var bk cache.Key
		byBinary := keyed && !traced && !prf.fresh && alt == (cache.Key{}) && o.runs[p.ImportPath] == ""
		if byBinary {
			bk, byBinary = binaryKey(bin[i], prf)
		}
		switch {
		case byBinary && replayBinary(store, key, bk, p, prf, &r, stderr):
			o.tr.Add(trace.Test, p.ImportPath, 0, 0, true)
		default:
			r = runOne(ctx, store, book, o.tr, co, ks, recs, psp, alt, p, bin[i], prf, stderr)
			if byBinary && r.stored {
				aliasResult(store, key, bk, stderr)
			}
		}
		if linked {
			if err := kept.keep(p.ImportPath, k, bin[i], candidate && (inert || r.quiet)); err != nil {
				fmt.Fprintln(stderr, "vxtest: warning: test binary cache:", err)
			}
		}
		phase(p.ImportPath, "test_done")
		done(p, r)
	})
	co.flush()
	if len(link) > 0 {
		kept.trim(keptBytes)
	}
	if err := book.Save(); err != nil {
		fmt.Fprintln(stderr, "vxtest: warning: cost book:", err)
	}
	return failed.Load(), nil
}

func goTestOutcomes(ctx context.Context, dir string, o options, pkgs []*load.Package, asJSON bool, stderr io.Writer) []outcome {
	var buf bytes.Buffer
	code := goTest(ctx, dir, o, importPaths(pkgs), &buf, stderr)
	out := make([]outcome, len(pkgs))
	if asJSON {
		out[0] = outcome{output: buf.Bytes(), summary: "FAIL\t" + pkgs[0].ImportPath, failed: code != 0}
		return out
	}
	text := buf.String()
	if code != 0 {
		text = strings.TrimSuffix(text, "FAIL\n")
	}
	var chunk strings.Builder
	next := 0
	for line := range strings.Lines(text) {
		chunk.WriteString(line)
		if next >= len(pkgs) || !resultFor(line, pkgs[next].ImportPath) {
			continue
		}
		out[next] = outcome{summary: strings.TrimSuffix(chunk.String(), "\n"), failed: strings.HasPrefix(line, "FAIL")}
		chunk.Reset()
		next++
	}
	if rest := chunk.String(); rest != "" {
		last := max(next-1, 0)
		out[last].summary = strings.TrimSuffix(strings.TrimPrefix(out[last].summary+"\n"+rest, "\n"), "\n")
		out[last].failed = out[last].failed || code != 0
	}
	if code != 0 && !slices.ContainsFunc(out, func(r outcome) bool { return r.failed }) {
		out[len(out)-1].failed = true
	}
	return out
}

func resultFor(line, pkg string) bool {
	for _, lead := range []string{"ok  \t", "FAIL\t", "?   \t"} {
		if rest, ok := strings.CutPrefix(line, lead); ok {
			return rest == pkg || strings.HasPrefix(rest, pkg+"\t") || strings.HasPrefix(rest, pkg+" ")
		}
	}
	return false
}

func compileTests(ctx context.Context, dir string, o options, rf goFlags, ldflags []string, dst string, pkgs []*load.Package, failed *sync.Map, vetOff bool) (string, error) {
	if o.build != "go" {
		cmdline := rf.cmdPkgs
		if cmdline == nil {
			cmdline = importPaths(pkgs)
		}
		if in, ok := nativeInstrument(rf.envFlags, o.goFlags, dir, cmdline, ldflags != nil); ok && resolveVet(ctx, dir, in.Vet) == nil {
			if rf.cover.run != nil {
				in.Cover = rf.cover.run.instrument(rf.cover.patterns)
			}
			in.Fuzz = rf.extra.fuzz != ""
			if in.Vet != nil {
				in.Vet.Engine, in.Vet.Vxlint = o.vetEngine, o.vxlintExe
				in.Vet.Facts, in.Vet.Remote = o.vetFactCache(), o.remote
				in.Vet.Dir, in.Vet.Now = cmp.Or(o.vetCache(), filepath.Join(dst, ".vet")), time.Now
			}
			left, failures := nativeBuild(ctx, dst, pkgs, o, o.res.workers(rf.workers, rf.pSet), in)
			if rf.cover.run != nil || failed == nil {
				for _, p := range pkgs {
					if _, bad := failures[p.ImportPath]; bad {
						left = append(left, p)
					}
				}
			} else {
				for path, err := range failures {
					failed.Store(path, err)
				}
			}
			if len(left) == 0 {
				return "", nil
			} else if rf.cover.run == nil || len(rf.cover.patterns) == 0 {
				pkgs = left
			}
		}
	}
	graph := o.actionGraph()
	args := slices.Concat([]string{"test", "-c", "-o", dst + string(filepath.Separator)}, testBuildArgs(graph.flag, rf, ldflags, vetOff), importPaths(pkgs))
	var stderr bytes.Buffer
	cmd := command(ctx, dir, "go", args...)
	cmd.Stderr, cmd.Env = &stderr, append(cmd.Environ(), o.cacheProgEnv()...)
	err := runGoBuild(cmd)
	graph.record(o.tr, cmd.ProcessState, trace.Go)
	return strings.TrimSpace(stderr.String()), err
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func killNoteOf(quit *atomic.Bool, rf goFlags, err error) string {
	switch {
	case !quit.Load():
		return ""
	case errors.Is(err, exec.ErrWaitDelay) || isKilled(err):
		return fmt.Sprintf("*** Test killed: ran too long (%v).\n", rf.timeout()+quitGrace)
	}
	return fmt.Sprintf("*** Test killed with quit: ran too long (%v).\n", rf.timeout()+quitGrace)
}

func noteSplit(stderr io.Writer, rf goFlags, p *load.Package, parts [][]string, prior cost.Entry) {
	if parts != nil && rf.split < 0 {
		fmt.Fprintf(stderr, "vxtest: %s: split across %d processes, recorded %.1fs wall and %.1fs CPU (-split=0 turns it off)\n", p.ImportPath, len(parts), prior.Seconds, prior.CPUSeconds)
	}
}

func openCover(rf goFlags, p *load.Package, stderr io.Writer) (coverSession, bool) {
	if rf.cover.run == nil {
		return coverSession{}, false
	}
	sess, err := rf.cover.run.session(p)
	if err != nil {
		fmt.Fprintln(stderr, "vxtest: coverage:", err)
		rf.cover.run.failed.Store(true)
		return sess, false
	}
	return sess, true
}

func runOne(ctx context.Context, store resultcache.Results, book *cost.Book, tr *trace.Trace, co *concurrent, keys, recs map[string]cache.Key, sp tracing, alt cache.Key, p *load.Package, bin string, rf goFlags, stderr io.Writer) outcome {
	self, finish := co.begin()
	defer finish()
	key, keyed := keys[p.ImportPath]
	if run, narrowed := rf.runs[p.ImportPath]; narrowed {
		rf.test = append(slices.Clone(rf.test), "-test.run="+run)
		keyed = false
	}
	rec, sourced := recs[p.ImportPath]
	sourced = sourced && keyed
	if !keyed && !rf.fresh {
		k, err := resultcache.BinaryKey(bin, rf.test)
		key, keyed = k, err == nil
		var cached outcome
		if keyed && hit(store, key, p, rf, &cached) {
			return cached
		}
	}
	logf := bin + ".log"
	var quit atomic.Bool
	killNote := func(err error) string { return killNoteOf(&quit, rf, err) }
	var stops []context.CancelFunc
	var stopsMu sync.Mutex
	defer func() {
		for _, stop := range stops {
			stop()
		}
	}()
	parts := splitParts(ctx, book, p, bin, rf)
	prior, _ := book.Get(p.ImportPath)
	noteSplit(stderr, rf, p, parts, prior)
	splitFell := false
	sess, covering := openCover(rf, p, stderr)
	defer func() { sess.remove() }()
	newCmdWith := func(log, only string) *exec.Cmd {
		args := append(slices.Clone(rf.test), "-test.testlogfile="+log)
		extra := rf.env
		if covering {
			args = append(args, sess.args()...)
			extra = append(slices.Clone(rf.env), "GOCOVERDIR="+sess.dir)
		}
		if only != "" {
			args = append(args, "-test.run="+only)
		}
		cmd, stop := guarded(ctx, rf.timeout(), &quit, bin, args)
		grouped(ctx, cmd)
		stopsMu.Lock()
		stops = append(stops, stop)
		stopsMu.Unlock()
		cmd.Dir = p.Dir
		if len(extra) > 0 {
			cmd.Env = append(environ(ctx), extra...)
		}
		return cmd
	}
	newCmd := func() *exec.Cmd { return newCmdWith(logf, "") }
	tk, canTrace := sp.keys[p.ImportPath]
	skipTrace := prior.Privileged && prior.Untraced < privilegedUntraced
	canTrace = canTrace && keyed && !rf.fresh && parts == nil && !skipTrace
	var out bytes.Buffer
	var spawned spawntrace.Trace
	traced := false
	exactTrace := prior.Privileged
	var quiet bool
	untraced := func() {
		if sp.tree[p.ImportPath] && !rf.fresh {
			store.Ignored()
		}
	}
	plain := observe(&quiet)
	run := plain
	if canTrace {
		run = func(c *exec.Cmd) error {
			onStart, onExit := func(int) { started(c) }, func(pid int) {
				if n, ok := waitedChildren(pid); ok {
					quiet = n == 0
				}
			}
			var t spawntrace.Trace
			var err error
			if exactTrace {
				t, err = spawntrace.RunDescendants(c, sp.roots, onStart, onExit)
			} else {
				t, err = spawntrace.RunStarted(c, sp.roots, false, onStart, onExit)
			}
			forget(c)
			var tracerPanic *spawntrace.PanicError
			if errors.As(err, &tracerPanic) {
				recovery.Record(ctx, tracerPanic.Panic)
			}
			if errors.Is(err, spawntrace.ErrUnsupported) {
				untraced()
				return errUntraced
			}
			spawned, traced = t, true
			return err
		}
	}
	var start time.Time
	var began resultcache.Start
	begin := func() {
		if !canTrace {
			untraced()
		}
		if keyed && !rf.fresh {
			began = store.Begin(p.Dir, time.Now())
		}
		start = time.Now()
	}
	var cmd *exec.Cmd
	var runErr error
	for {
		out.Reset()
		begin()
		cmd, runErr = nil, errors.New("split")
		if parts != nil {
			cmd, runErr = splitConverted(rf.conv, p.ImportPath, logf, parts, newCmdWith, &quiet, killNote, &out)
			if runErr != nil {
				parts, splitFell = nil, true
				out.Reset()
				begin()
			}
		}
		if parts == nil {
			cmd, runErr = converted(rf.conv, newCmd, p.ImportPath, &out, run, plain, killNote)
		}
		if runErr == nil || !traced || spawned.Complete || exactTrace && spawned.Privileged {
			break
		}
		if spawned.Privileged {
			exactTrace, traced = true, false
			continue
		}
		traced, canTrace, run = false, false, plain
	}
	elapsed := time.Since(start).Seconds()
	if rf.extra.outdir != "" && rf.extra.keep {
		if err := keepTestBinary(bin, rf.extra.cwd, p.ImportPath); err != nil {
			fmt.Fprintln(stderr, "vxtest:", err)
		}
	}
	if covering {
		if err := rf.cover.run.merge(sess); err != nil {
			fmt.Fprintln(stderr, "vxtest:", err)
		}
	}
	if cmd != nil && cmd.ProcessState != nil {
		entry := cost.Entry{Seconds: elapsed, CPUSeconds: cpuSeconds(cmd.ProcessState), RSSKiB: peakKiB(cmd.ProcessState), SplitFailed: splitFell || prior.SplitFailed && runErr != nil, Privileged: prior.Privileged}
		switch {
		case traced || spawned.Privileged:
			entry.Privileged = spawned.Privileged
		case skipTrace:
			entry.Untraced = prior.Untraced + 1
		}
		if k, ok := recs[p.ImportPath]; ok && runErr != nil && ctx.Err() == nil {
			entry.FailedKey = k.String()
		}
		book.Record(p.ImportPath, entry)
		tr.Add(trace.Test, p.ImportPath, elapsed, cpuSeconds(cmd.ProcessState), false)
		tr.Span(trace.Test, p.ImportPath, start, start.Add(time.Duration(elapsed*float64(time.Second))))
	}
	logRead := make(chan logResult, 1)
	var readOut logResult
	go func() {
		defer recovery.Done(ctx, func() { logRead <- readOut })
		ins, logged := readLog(store, logf, p)
		readOut = logResult{ins, logged}
	}()
	recordTests(book, tr, p.ImportPath, testOutcomes(out.Bytes()))
	stream := out.Bytes()
	if runErr != nil {
		stream = dropPass(stream)
	}
	var exit *exec.ExitError
	output := append(stream, finishJSON(stream, p.ImportPath, runErr != nil, elapsed)...)
	read := <-logRead
	ins, logged := read.inputs, read.ok
	if sourced && logged {
		if err := store.Record(rec, ins); err != nil {
			fmt.Fprintln(stderr, "vxtest: warning: result cache:", err)
		}
	}
	if runErr != nil {
		if !errors.As(runErr, &exit) {
			output = append(output, outputEvent(p.ImportPath, runErr.Error()+"\n")...)
		}
		o := outcome{output: output, summary: fmt.Sprintf("FAIL\t%s\t%.3fs", p.ImportPath, elapsed), failed: true}
		if rf.streams() && exit != nil {
			o.exit = exit.Error()
		}
		return o
	}
	stored := false
	note := noRun(output)
	result := resultcache.Result{Package: p.ImportPath, Output: output, Elapsed: elapsed, NoTests: note != ""}
	if keyed && logged && !rf.fresh {
		k, in := key, ins
		if traced && spawned.Complete {
			all, wrote := tracedInputs(store, ins, spawned, sp.roots, environ(ctx))
			k, in, began = tk, all, began.Wrote(wrote, start.Add(time.Duration(elapsed*float64(time.Second))))
		} else if sp.tree[p.ImportPath] {
			in = append(slices.Clone(ins), resultcache.IgnoredFiles())
		}
		stored = put(store, co, self, stderr, k, in, result, began)
	}
	if quiet && logged && !rf.fresh && alt != (cache.Key{}) {
		put(store, co, self, stderr, alt, ins, result, began)
	}
	return outcome{output: output, summary: fmt.Sprintf("ok  \t%s\t%.3fs%s%s", p.ImportPath, elapsed, coverageNote(output), note), stored: stored, quiet: quiet}
}

const ignoredLimit = 5000

func put(store resultcache.Results, co *concurrent, self *running, stderr io.Writer, k cache.Key, ins []resultcache.Input, r resultcache.Result, began resultcache.Start) bool {
	write := func() bool {
		changed, err := store.PutUnchanged(k, ins, r, began)
		if err != nil && !errors.Is(err, resultcache.ErrUnkeyed) {
			fmt.Fprintln(stderr, "vxtest: warning: result cache:", err)
		}
		if changed == "" {
			return err == nil
		}
		if debug.Enabled() {
			debug.Event("test.result", "not stored", changed+" changed while "+r.Package+" ran")
		}
		return false
	}
	ok := write()
	if !ok || !co.overlapped(self) {
		return ok
	}
	if then, err := store.View(ins); err == nil {
		co.later(func() {
			if now, err := store.View(ins); err == nil && then.OnlyScratchGone(now, co.began()) {
				write()
			}
		})
	}
	return ok
}

const privilegedUntraced = 8

var errUntraced = errors.New("spawn tracing unavailable")

var plainRun = observe(nil)

func observe(quiet *bool) func(*exec.Cmd) error {
	return func(cmd *exec.Cmd) error {
		release, err := proc.Start(cmd)
		if err != nil {
			forget(cmd)
			return err
		}
		started(cmd)
		if n, ok := waitedChildren(cmd.Process.Pid); ok && quiet != nil {
			*quiet = n == 0
		}
		err = cmd.Wait()
		release()
		return err
	}
}

func converted(conv converter, newCmd func() *exec.Cmd, pkg string, out *bytes.Buffer, run, plain func(*exec.Cmd) error, killNote func(error) string) (*exec.Cmd, error) {
	in, finish, err := conv(pkg, out)
	if err != nil {
		return nil, err
	}
	t := &tail{w: in}
	start := time.Now()
	var cmd *exec.Cmd
	var runErr error
	for cmd == nil || errors.Is(runErr, syscall.ETXTBSY) || errors.Is(runErr, errUntraced) {
		if errors.Is(runErr, errUntraced) {
			run = plain
		}
		cmd = newCmd()
		cmd.Stdout, cmd.Stderr = t, t
		runErr = run(cmd)
	}
	if runErr != nil {
		var exit *exec.ExitError
		switch {
		case errors.As(runErr, &exit) && (!exit.Exited() || t.n == 0):
			fmt.Fprintf(in, "%s\n", runErr)
		case t.n > 0 && t.last != '\n':
			fmt.Fprintln(in)
		}
		fmt.Fprint(in, killNote(runErr))
		fmt.Fprintf(in, "\x16FAIL\t%s\t%.3fs\n", pkg, time.Since(start).Seconds())
	}
	if runErr == nil {
		if t.n > 0 && t.last != '\n' {
			fmt.Fprintln(in)
		}
		fmt.Fprintf(in, "ok  \t%s\t%.3fs%s%s\n", pkg, time.Since(start).Seconds(), t.coverage(), t.norun())
	}
	if err := finish(); err != nil && runErr == nil {
		return cmd, err
	}
	return cmd, runErr
}

type tail struct {
	w     io.Writer
	n     int64
	last  byte
	ended []byte
	none  bool
	line  []byte
	cover string
}

var (
	coverMark  = []byte("coverage: ")
	coverEvent = []byte(`"Output":"coverage: `)
)

func (t *tail) scan(b []byte) {
	for len(b) > 0 && t.cover == "" {
		i := bytes.IndexByte(b, '\n')
		if i < 0 {
			if len(t.line) < 1024 {
				t.line = append(t.line, b...)
			}
			return
		}
		t.line = append(t.line, b[:i]...)
		if rest, ok := bytes.CutPrefix(t.line, coverMark); ok {
			t.cover = string(rest)
		}
		t.line, b = t.line[:0], b[i+1:]
	}
}

func (t *tail) coverage() string {
	if t.cover == "" {
		return ""
	}
	return "\tcoverage: " + t.cover
}

func coverageNote(output []byte) string {
	i := bytes.Index(output, coverEvent)
	if i < 0 {
		return ""
	}
	rest := output[i+len(coverEvent):]
	end := bytes.Index(rest, []byte(`\n`))
	if end < 0 || bytes.ContainsAny(rest[:end], `"\`) {
		return ""
	}
	return "\tcoverage: " + string(rest[:end])
}

var noTestsWarning = []byte("\ntesting: warning: no tests to run\n")

func (t *tail) Write(b []byte) (int, error) {
	if len(b) > 0 {
		t.scan(b)
		t.n += int64(len(b))
		t.last = b[len(b)-1]
		if !t.none {
			if t.n == int64(len(b)) {
				t.ended = append(t.ended, '\n')
			}
			t.ended = append(t.ended, b...)
			t.none = bytes.Contains(t.ended, noTestsWarning)
			t.ended = t.ended[max(0, len(t.ended)-len(noTestsWarning)):]
		}
	}
	return t.w.Write(b)
}

func (t *tail) norun() string {
	if t.none {
		return " [no tests to run]"
	}
	return ""
}

type logResult struct {
	inputs []resultcache.Input
	ok     bool
}

func readLog(store resultcache.Results, logf string, p *load.Package) ([]resultcache.Input, bool) {
	log, err := os.ReadFile(logf)
	if err != nil {
		return nil, false
	}
	ins, err := store.ParseLog(log, p.Dir, literalFiles(p)...)
	return ins, err == nil
}

func report(w io.Writer, r outcome, rf goFlags) {
	if rf.json && len(r.output) > 0 {
		fmt.Fprintf(w, "%s", r.output)
		return
	}
	if r.failed || rf.verbose || rf.extra.bench {
		fmt.Fprintf(w, "%s", text(events(r.output), rf.verbose, rf.extra.bench))
	}
	if r.exit != "" {
		fmt.Fprintln(w, r.exit)
	}
	fmt.Fprintln(w, r.summary)
}

func importPaths(pkgs []*load.Package) []string {
	out := make([]string, len(pkgs))
	for i, p := range pkgs {
		out[i] = p.ImportPath
	}
	return out
}

func batches(pkgs []*load.Package) [][]*load.Package {
	var out [][]*load.Package
	var seen []map[string]bool
	for _, p := range pkgs {
		base := execName(p.ImportPath)
		i := 0
		for i < len(out) && seen[i][base] {
			i++
		}
		if i == len(out) {
			out = append(out, nil)
			seen = append(seen, map[string]bool{})
		}
		out[i] = append(out[i], p)
		seen[i][base] = true
	}
	return out
}

func execName(importPath string) string {
	elem := path.Base(importPath)
	if dir := path.Dir(importPath); dir != "." && versionElement(elem) {
		return path.Base(dir)
	}
	return elem
}

func versionElement(s string) bool {
	return len(s) > 1 && s[0] == 'v' && s[1] != '0' && s != "v1" && strings.Trim(s[1:], "0123456789") == ""
}

type event struct {
	Time    time.Time `json:"Time"`
	Action  string    `json:"Action"`
	Package string    `json:"Package"`
	Test    string    `json:"Test,omitempty"`
	Output  string    `json:"Output,omitempty"`
	Elapsed float64   `json:"Elapsed,omitempty"`

	ImportPath string `json:"ImportPath,omitempty"`
}

func hasPackageResult(stream []byte) bool {
	for rest := stream; ; {
		i := bytes.LastIndexByte(rest, '\n')
		line := rest[i+1:]
		var e event
		if json.Unmarshal(line, &e) == nil && e.Test == "" && (e.Action == "pass" || e.Action == "fail" || e.Action == "skip") {
			return true
		}
		if i < 0 {
			return false
		}
		rest = rest[:i]
	}
}

func finishJSON(stream []byte, pkg string, failed bool, elapsed float64) []byte {
	if hasPackageResult(stream) {
		return nil
	}
	action, frame := "pass", fmt.Sprintf("ok  \t%s\t%.3fs\n", pkg, elapsed)
	if failed {
		action, frame = "fail", fmt.Sprintf("FAIL\t%s\t%.3fs\n", pkg, elapsed)
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	now := time.Now()
	_ = enc.Encode(event{Time: now, Action: "output", Package: pkg, Output: frame})
	_ = enc.Encode(event{Time: now, Action: action, Package: pkg, Elapsed: elapsed})
	return b.Bytes()
}

func dropPass(stream []byte) []byte {
	var kept [][]byte
	for line := range bytes.SplitSeq(bytes.TrimSuffix(stream, []byte("\n")), []byte("\n")) {
		var e event
		if json.Unmarshal(line, &e) == nil && e.Test == "" && e.Action == "pass" {
			continue
		}
		kept = append(kept, line)
	}
	if len(kept) == 0 {
		return nil
	}
	return append(bytes.Join(kept, []byte("\n")), '\n')
}

func outputEvent(pkg, line string) []byte {
	b, _ := json.Marshal(event{Time: time.Now(), Action: "output", Package: pkg, Output: line})
	return append(b, '\n')
}

func runBare(ctx context.Context, dir string, o options, rf goFlags, pkgs []*load.Package, bare []int, pr *printer, stderr io.Writer) bool {
	if len(bare) == 0 {
		return false
	}
	paths := make([]string, len(bare))
	for n, i := range bare {
		paths[n] = pkgs[i].ImportPath
	}
	graph := o.actionGraph()
	args := slices.Concat([]string{"build", "-buildmode=archive", "-json", "-o", os.DevNull}, graph.flag, rf.build(), paths)
	var out bytes.Buffer
	cmd := command(ctx, dir, "go", args...)
	cmd.Stdout, cmd.Stderr, cmd.Env = &out, stderr, append(cmd.Environ(), o.cacheProgEnv()...)
	err := runGoBuild(cmd)
	graph.record(o.tr, cmd.ProcessState, trace.Compile)
	broken := map[string]string{}
	for _, e := range events(out.Bytes()) {
		if e.Action == "build-output" {
			broken[e.ImportPath] += strings.TrimPrefix(e.Output, "# "+e.ImportPath+"\n")
		}
	}
	shown := map[string]bool{}
	for _, i := range bare {
		p := pkgs[i]
		owner := brokenDependency(p, broken)
		if owner == nil {
			pr.done(i, noTestFiles(p.ImportPath, rf.json))
			continue
		}
		text := ""
		if !shown[owner.ImportPath] {
			shown[owner.ImportPath], text = true, broken[owner.ImportPath]
		}
		pr.done(i, failedOutcome(p.ImportPath, owner.ImportPath, text, "build failed"))
	}
	return err != nil && len(broken) == 0
}

func brokenDependency(p *load.Package, broken map[string]string) *load.Package {
	seen := map[*load.Package]bool{}
	var walk func(q *load.Package) *load.Package
	walk = func(q *load.Package) *load.Package {
		if seen[q] {
			return nil
		}
		seen[q] = true
		if _, ok := broken[q.ImportPath]; ok {
			return q
		}
		for _, d := range q.Imported {
			if f := walk(d); f != nil {
				return f
			}
		}
		return nil
	}
	return walk(p)
}

func failedOutcome(pkg, owner, text, label string) outcome {
	var chunks []string
	if text != "" {
		chunks = []string{"# " + owner + "\n", strings.TrimSuffix(text, "\n") + "\n"}
	}
	return failedChunks(pkg, owner, chunks, label)
}

type buildEvent struct {
	ImportPath string
	Action     string
	Output     string `json:",omitempty"`
}

type frameEvent struct {
	Time       time.Time
	Action     string
	Package    string
	Output     string
	OutputType string
}

type failEvent struct {
	Time        time.Time
	Action      string
	Package     string
	Elapsed     float64
	FailedBuild string
}

func failedChunks(pkg, owner string, chunks []string, label string) outcome {
	now := time.Now()
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	var evs []any
	for _, c := range chunks {
		evs = append(evs, buildEvent{ImportPath: owner, Action: "build-output", Output: c})
	}
	if len(chunks) > 0 {
		evs = append(evs, buildEvent{ImportPath: owner, Action: "build-fail"})
	}
	summary := "FAIL\t" + pkg + " [" + label + "]"
	evs = append(evs,
		event{Time: now, Action: "start", Package: pkg},
		frameEvent{now, "output", pkg, summary + "\n", "frame"},
		failEvent{now, "fail", pkg, 0, owner})
	for _, e := range evs {
		_ = enc.Encode(e)
	}
	return outcome{output: b.Bytes(), summary: summary, failed: true}
}

func noTestFiles(pkg string, asJSON bool) outcome {
	r := outcome{summary: "?   \t" + pkg + "\t[no test files]"}
	if asJSON {
		now := time.Now()
		var b bytes.Buffer
		enc := json.NewEncoder(&b)
		for _, e := range []any{
			event{Time: now, Action: "start", Package: pkg},
			event{Time: now, Action: "output", Package: pkg, Output: r.summary + "\n"},
			struct {
				Time    time.Time
				Action  string
				Package string
				Elapsed float64
			}{now, "skip", pkg, 0},
		} {
			_ = enc.Encode(e)
		}
		r.output = b.Bytes()
	}
	return r
}

func setupFailed(dir string, p *load.Package) outcome {
	cause := loadFailure(p)
	return failedOutcome(p.ImportPath, p.ImportPath, positioned(dir, cause.owner, cause.err), "setup failed")
}

type failure struct {
	owner *load.Package
	err   error
}

func (ld loaded) failure(p *load.Package) *failure {
	if ld.sound {
		return nil
	}
	return loadFailure(p)
}

func loadFailure(p *load.Package) *failure {
	seen := map[*load.Package]bool{}
	var walk func(q *load.Package) *failure
	walk = func(q *load.Package) *failure {
		if seen[q] {
			return nil
		}
		seen[q] = true
		if q.Err != nil {
			return &failure{q, q.Err}
		}
		for _, d := range q.Imported {
			if f := walk(d); f != nil {
				return f
			}
		}
		return nil
	}
	return walk(p)
}

func positioned(dir string, p *load.Package, err error) string {
	text := err.Error()
	rest, ok := strings.CutPrefix(text, "pattern ")
	if !ok {
		return text
	}
	pattern, _, ok := strings.Cut(rest, ": ")
	if !ok {
		return text
	}
	for _, name := range slices.Concat(p.GoFiles, p.CgoFiles) {
		file := filepath.Join(p.Dir, name)
		src, readErr := os.ReadFile(filepath.Clean(file))
		if readErr != nil {
			continue
		}
		for n, line := range strings.Split(string(src), "\n") {
			args, found := strings.CutPrefix(line, "//go:embed")
			if !found {
				continue
			}
			i := strings.Index(args, pattern)
			if i < 0 {
				continue
			}
			col := len("//go:embed") + i + 1
			if i > 0 && strings.ContainsAny(args[i-1:i], "\"`") {
				col--
			}
			rel, relErr := filepath.Rel(dir, file)
			if relErr != nil {
				rel = file
			}
			return fmt.Sprintf("%s:%d:%d: %s", filepath.ToSlash(rel), n+1, col, text)
		}
	}
	return text
}

func inertPackages(o options, goCache string, spawners map[string]bool, links map[string]cache.Key) map[string]bool {
	kept := o.binaries(goCache)
	out := map[string]bool{}
	for p := range spawners {
		if k, ok := links[p]; ok && kept.inert(p, k) {
			out[p] = true
		}
	}
	return out
}

func without(set, drop map[string]bool) map[string]bool {
	out := map[string]bool{}
	for p := range set {
		if !drop[p] {
			out[p] = true
		}
	}
	return out
}

func buildFailure(cwd string, p *load.Package, err error, shown *sync.Map, asJSON bool, stderr io.Writer) outcome {
	owner, text := p.ImportPath, err.Error()
	if ce, ok := errors.AsType[*build.CompileError](err); ok {
		owner, text = ce.Header(), ce.Shown(cwd)
	} else if ve, ok := errors.AsType[*build.VetError](err); ok {
		owner, text = ve.Package, ve.Shown(cwd)
	}
	if _, again := shown.LoadOrStore(owner, true); again {
		text = ""
	}
	r := failedOutcome(p.ImportPath, owner, text, "build failed")
	if !asJSON {
		r.output = nil
		if text != "" {
			fmt.Fprint(stderr, "# "+owner+"\n"+strings.TrimSuffix(text, "\n")+"\n")
		}
	}
	return r
}
