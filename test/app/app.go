// Package app wires the vxtest command line: the change set from git, the package graph from kit/load,
// the selection, and go test on the selected packages.
package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/vxc/kit/cache"
	"github.com/versatile-sh/vxc/kit/debug"
	"github.com/versatile-sh/vxc/kit/load"
	"github.com/versatile-sh/vxc/kit/proc"
	"github.com/versatile-sh/vxc/test/cost"
	"github.com/versatile-sh/vxc/test/gitdiff"
	"github.com/versatile-sh/vxc/test/recovery"
	"github.com/versatile-sh/vxc/test/resultcache"
	"github.com/versatile-sh/vxc/test/selection"
	"github.com/versatile-sh/vxc/test/telemetry"
	"github.com/versatile-sh/vxc/test/trace"
)

type globs []string

func (g *globs) String() string { return strings.Join(*g, ",") }

func (g *globs) Set(v string) error {
	*g = append(*g, v)
	return nil
}

type options struct {
	env                                                                                                                       environment
	base, since, format, outside, cache, vet, cpuset, shard, remote, traceFile, granularity, root, otlp, junit, report, build string
	vxlintExe                                                                                                                 string
	vxlintID                                                                                                                  string
	vetEngine                                                                                                                 string
	tr                                                                                                                        *trace.Trace
	goCache                                                                                                                   string
	natShare                                                                                                                  *nativeShare
	startAt                                                                                                                   time.Time
	cpuAt                                                                                                                     float64
	res                                                                                                                       resources
	noCache, noTUI                                                                                                            bool
	rep                                                                                                                       *telemetry.Collector
	rec                                                                                                                       *recorder
	ui                                                                                                                        *tui
	split                                                                                                                     int
	all, dry, explain                                                                                                         bool
	ignore                                                                                                                    globs
	patterns, goFlags                                                                                                         []string
	gran                                                                                                                      *Granular
	runs                                                                                                                      map[string]string
	std                                                                                                                       *stdBundle
	book                                                                                                                      func() *cost.Book
	spec                                                                                                                      *specBuild
}

func (o options) withBookRead(ctx context.Context) options {
	if o.cache != "" && !o.dry {
		read := o
		o.book = cost.Later(func() *cost.Book { return read.openBook(headRevision(ctx, read.root)) })
	}
	return o
}

func (o options) openBook(gen string) *cost.Book {
	if o.res.shards > 0 {
		return cost.OpenShard(o.cache, o.root, gen, o.res.shard, o.res.shards).Clock(time.Now)
	}
	return cost.Open(o.cache, o.root).Clock(time.Now)
}

func (o options) costBook() *cost.Book {
	if o.book != nil {
		return o.book()
	}
	return o.openBook("")
}

// Plan is what a dry run prints with -format json: the revision compared with, the fallback warning and the selection.
type Plan struct {
	Schema   string           `json:"schema"`
	Base     string           `json:"base,omitempty"`
	Rev      string           `json:"rev,omitempty"`
	Warning  string           `json:"warning,omitempty"`
	Result   selection.Result `json:"result"`
	Cost     *Cost            `json:"cost,omitempty"`
	Granular *Granular        `json:"granular,omitempty"`

	loaded loaded
}

// PlanSchema is the version tag of the -format json dry-run plan.
const PlanSchema = "vxtest.plan/v1"

// Cost is the recorded run time of the selected packages and of every package, and how many have a record.
type Cost struct {
	SelectedSeconds float64 `json:"selected_seconds"`
	TotalSeconds    float64 `json:"total_seconds"`
	Recorded        int     `json:"recorded"`
}

var testRun = debug.NewSpan("test.run")

// PanicExit is the exit code of a Test call in which a panic was recovered, in the calling or in any goroutine it started.
const PanicExit = 3

// Test runs vxtest in dir with args and returns the exit code: go test's, 2 for a usage or setup error, or PanicExit
// with the panic on stderr when any goroutine of the call panicked.
func Test(ctx context.Context, dir string, args []string, stdout, stderr io.Writer) (exit int) {
	ctx, sink := recovery.With(ctx)
	defer func() {
		if r := recover(); r != nil {
			sink.Add(r)
		}
		if report := sink.Report(); report != "" {
			fmt.Fprintln(stderr, "vxtest:", report)
			exit = PanicExit
		}
	}()
	return runTest(ctx, dir, args, stdout, stderr)
}

var testSeam func(ctx context.Context, args []string)

func runTest(ctx context.Context, dir string, args []string, stdout, stderr io.Writer) (exit int) {
	if testSeam != nil {
		testSeam(ctx, args)
	}
	defer testRun.Start()()
	start := time.Now()
	o, err := parse(ctx, dir, args, stderr)
	if err == nil {
		o.tr, o.startAt, o.cpuAt, o.root = trace.New(), start, selfCPU(), repoRoot(ctx, dir)
		o = o.withBookRead(ctx)
		o.rep = o.collector(start)
		defer func() {
			o.finishTrace(start, stderr)
			o.exportRun(context.WithoutCancel(ctx), dir, exit, stderr)
		}()
	}
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err == nil {
		err = applyProcess(o.res)
	}
	if err != nil {
		fmt.Fprintln(stderr, "vxtest:", err)
		return 2
	}
	o.std = startStdBundle(ctx, dir, o)
	if o.all && o.build == "go" {
		o.spec = new(specBuild)
		defer o.spec.release()
	}
	defer o.std.stop(stderr)
	o.goFlags = vetFlag(ctx, o.vet, o.root, o.goFlags)
	if o.format == "agent" && !o.dry {
		o.goFlags = append([]string{"-json"}, o.goFlags...)
	}
	if !o.dry {
		o.rec = newRecorder(o, dir, start)
		realOut := stdout
		if o.rec.agent {
			stdout = o.rec
		}
		code := selectAndRun(ctx, dir, o, stdout, o.rec.stderr(stderr))
		return o.rec.finish(code, realOut)
	}
	return selectAndRun(ctx, dir, o, stdout, stderr)
}

func selectAndRun(ctx context.Context, dir string, o options, stdout, stderr io.Writer) int {
	if o.all {
		if o.dry {
			return dryRun(stdout, Plan{Result: selection.Result{All: true, Why: []selection.Trigger{}, Selected: []selection.Selected{}, Files: []selection.Trigger{}}}, o)
		}
		ld, err := loadPackages(ctx, dir, o)
		if err != nil {
			return execute(ctx, dir, o, loaded{}, nil, stdout, stderr)
		}
		o.rep.SetSelection(allSelected(len(ld.universe)))
		return execute(ctx, dir, o, ld, ld.universe, stdout, stderr)
	}
	plan, err := choose(ctx, dir, o)
	if err != nil {
		fmt.Fprintln(stderr, "vxtest:", err)
		return 2
	}
	if plan.Warning != "" {
		fmt.Fprintln(stderr, "vxtest: warning:", plan.Warning)
	}
	recordPlan(plan)
	o.rep.SetSelection(planSelection(plan))
	o.rec.setPlan(plan)
	if o.cache != "" && plan.loaded.res != nil {
		plan.Cost = weigh(cost.Open(o.cache, o.root), plan)
	}
	if !o.machineOutput() || o.explain {
		summary(stderr, plan, o.explain)
	}
	switch {
	case o.dry:
		return dryRun(stdout, plan, o)
	case compileOnly(o.goFlags):
		return goTest(ctx, dir, o, o.patterns, stdout, stderr)
	case plan.Result.All:
		return execute(ctx, dir, o, plan.loaded, plan.loaded.universe, stdout, stderr)
	}
	var chosen []*load.Package
	for _, s := range plan.Result.Selected {
		if i := slices.IndexFunc(plan.loaded.universe, func(p *load.Package) bool { return p.ImportPath == s.Package }); i >= 0 {
			chosen = append(chosen, plan.loaded.universe[i])
		}
	}
	code := 0
	if len(chosen) > 0 {
		o.gran = plan.Granular
		code = execute(ctx, dir, o, plan.loaded, chosen, stdout, stderr)
	}
	if code == 0 && o.failingOutside(plan.loaded, chosen, stderr) {
		return 1
	}
	return code
}

func (o options) machineOutput() bool {
	return flagsFrom(map[string]string{"GOFLAGS": o.env.get("GOFLAGS")}, o.goFlags).json
}

func (o options) failingOutside(ld loaded, selected []*load.Package, stderr io.Writer) bool {
	if o.cache == "" || ld.res == nil {
		return false
	}
	failing := cost.Open(o.cache, o.root).Failing()
	var out []*load.Package
	for _, p := range ld.universe {
		if _, ok := failing[p.ImportPath]; ok && !slices.Contains(selected, p) {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return false
	}
	keys := recordKeys(flagsFrom(ld.env, o.goFlags), ld, out)
	found := false
	for _, p := range out {
		if k, ok := keys[p.ImportPath]; ok && k.String() == failing[p.ImportPath] {
			fmt.Fprintf(stderr, "vxtest: FAIL %s: failed in its last run and is outside the selection\n", p.ImportPath)
			found = true
		}
	}
	return found
}

func execute(ctx context.Context, dir string, o options, ld loaded, pkgs []*load.Package, stdout, stderr io.Writer) int {
	o.markSelected()
	o.rep.SetMeta(func(m *telemetry.Meta) { m.GoVersion = ld.env["GOVERSION"] })
	o.rec.setLoaded(ld)
	if o.res.shards > 0 {
		if ld.res == nil {
			if o.res.shard != 1 {
				fmt.Fprintln(stderr, "vxtest: warning: no package list to shard; shard 1 runs everything")
				return 0
			}
		} else {
			keep := o.costBook().Shard(importPaths(pkgs), o.res.shard, o.res.shards)
			pkgs = slices.DeleteFunc(slices.Clone(pkgs), func(p *load.Package) bool { return !slices.Contains(keep, p.ImportPath) })
			fmt.Fprintf(stderr, "vxtest: shard %d/%d: %d packages\n", o.res.shard, o.res.shards, len(pkgs))
			if len(pkgs) == 0 {
				return 0
			}
		}
	}
	if ld.res == nil {
		return goTest(ctx, dir, o, o.patterns, stdout, stderr)
	}
	if o.gran == nil {
		return runAll(ctx, dir, o, pkgs, ld, stdout, stderr)
	}
	var whole, narrowed []*load.Package
	for _, p := range pkgs {
		switch {
		case len(o.gran.Tests[p.ImportPath]) > 0 || slices.Contains(o.gran.Build, p.ImportPath):
			narrowed = append(narrowed, p)
		default:
			whole = append(whole, p)
		}
	}
	code := 0
	if len(whole) > 0 {
		code = runAll(ctx, dir, o, whole, ld, stdout, stderr)
	}
	if len(narrowed) > 0 {
		n := o
		n.runs = map[string]string{}
		var all []string
		for _, p := range narrowed {
			n.runs[p.ImportPath] = runRegex(o.gran.Tests[p.ImportPath])
			all = append(all, o.gran.Tests[p.ImportPath]...)
		}
		if o.cache == "" {
			slices.Sort(all)
			n.goFlags = append(slices.Clone(o.goFlags), "-run", runRegex(slices.Compact(all)))
		}
		if c := runAll(ctx, dir, n, narrowed, ld, stdout, stderr); c != 0 {
			code = c
		}
	}
	return code
}

func runAll(ctx context.Context, dir string, o options, pkgs []*load.Package, ld loaded, stdout, stderr io.Writer) int {
	if o.cache != "" {
		return cachedTest(ctx, dir, o, pkgs, ld, stdout, stderr)
	}
	return goTest(ctx, dir, o, importPaths(pkgs), stdout, stderr)
}

func runRegex(tests []string) string {
	return "^(" + strings.Join(tests, "|") + ")$"
}

func parse(ctx context.Context, dir string, args []string, stderr io.Writer) (options, error) {
	o := options{env: envFrom(ctx)}
	var cf configFlags
	fs := flagSet(&o, &cf, stderr)
	own, goFlags, patterns := splitArgs(fs, args)
	o.goFlags = goFlags
	if err := fs.Parse(own); err != nil {
		return o, err
	}
	if isSet(fs, "trace") {
		fmt.Fprintln(stderr, "vxtest: -trace writes vxtest's phase trace; for go test's execution trace write: -- -trace file")
	}
	if err := applyConfig(fs, o.env, dir, cf, stderr); err != nil {
		return o, err
	}
	if debug.Enabled() {
		resolved := map[string]string{}
		fs.VisitAll(func(f *flag.Flag) { resolved[f.Name] = f.Value.String() })
		debug.RecordConfig("vxtest flags", resolved)
	}
	o.patterns = patterns
	if len(o.patterns) == 0 {
		o.patterns = []string{"./..."}
	}
	if o.noCache {
		o.cache = ""
	}
	if c := o.cacheRoot(); c != "" && !filepath.IsAbs(c) {
		return o, fmt.Errorf("cache directory %q (-cache, VXTEST_CACHE or the config file) is not an absolute path", c)
	}
	if err := o.resolveVetEngine(ctx, stderr); err != nil {
		return o, err
	}
	if o.cpuset != "" {
		set, err := parseCPUSet(o.cpuset)
		if err != nil {
			return o, err
		}
		o.res.cpuset = set
	}
	if err := flagsFrom(map[string]string{"GOFLAGS": o.env.get("GOFLAGS")}, o.goFlags).invalid; err != nil {
		return o, err
	}
	i, n, err := parseShard(o.shard)
	if err != nil {
		return o, err
	}
	o.res.shard, o.res.shards = i, n
	switch {
	case o.res.memory != "auto" && !validSize(o.res.memory):
		return o, fmt.Errorf("unknown -memory %q: auto, 0 or a size such as 8G", o.res.memory)
	case o.res.cpus < 0 || o.res.procs < 0 || o.res.threads < 0:
		return o, errors.New("-cpus, -procs and -threads take a positive count")
	case o.vet != "on" && o.vet != "off" && o.vet != "auto":
		return o, fmt.Errorf("unknown -vet %q: on, off or auto", o.vet)
	case o.format != "text" && o.format != "json" && o.format != "agent":
		return o, fmt.Errorf("unknown format %q: text, json or agent", o.format)
	case o.granularity != "package" && o.granularity != "test" && o.granularity != "auto":
		return o, fmt.Errorf("unknown -granularity %q: package, test or auto", o.granularity)
	case o.outside != "all" && o.outside != "none":
		return o, fmt.Errorf("unknown -outside %q: all or none", o.outside)
	case o.build != "go" && o.build != "native" && o.build != "scheduled":
		return o, fmt.Errorf("unknown -build %q: go, native or scheduled", o.build)
	case o.vetEngine != "go" && o.vetEngine != "vxlint":
		return o, fmt.Errorf("unknown -vet-engine %q: auto, go or vxlint", o.vetEngine)
	}
	return o, nil
}

func flagSet(o *options, cf *configFlags, stderr io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet("vxtest", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&o.base, "base", "origin/main", "compare with the merge base of this ref and HEAD")
	fs.StringVar(&o.since, "since", "", "compare with this revision directly instead of a merge base")
	fs.StringVar(&o.granularity, "granularity", "package", "what selection keeps: auto (only the tests that reach a changed declaration, for the packages whose recorded run time is worth the analysis), test (always those tests) or package (every test of a selected package, as go test)")
	fs.BoolVar(&o.all, "all", false, "run every package, no selection")
	fs.BoolVar(&o.dry, "dry-run", false, "print the selection and do not run go test")
	fs.StringVar(&o.format, "format", "text", "dry-run output: text or json; agent runs the tests and prints only what a coding agent needs per failure, then one JSON summary line")
	fs.BoolVar(&o.noTUI, "no-tui", false, "never draw the live terminal view")
	fs.BoolVar(&o.explain, "explain", false, "print why each package was selected")
	fs.StringVar(&o.outside, "outside", "none", "a changed file outside every package selects: none (only the tests that read it, by a literal path or a recorded run, and the tested packages with no recorded run), or all")
	fs.StringVar(&o.cache, "cache", defaultCache(o.env), "directory of the content-addressed result cache, shareable across machines")
	fs.StringVar(&o.remote, "remote", o.env.get("VXTEST_REMOTE"), "remote cache shared by machines, for go's build outputs (GOCACHEPROG) and the test results: http(s)://host/path or s3://bucket/prefix")
	fs.StringVar(&o.traceFile, "trace", "", "write the run's phases (select, compile, link, vet, test) per package as JSON to this file")
	fs.StringVar(&o.otlp, "otlp", "", "export the run as OTLP/HTTP JSON traces and metrics to this endpoint (default: OTEL_EXPORTER_OTLP_ENDPOINT)")
	fs.StringVar(&o.junit, "junit", "", "write the run as JUnit XML to this file")
	fs.StringVar(&o.report, "report", "", "write the run as one JSON document (vxtest.report/v1) to this file")
	fs.BoolVar(&o.noCache, "no-cache", false, "run plain go test, with only go test's own cache")
	fs.StringVar(&o.res.memory, "memory", "auto", "memory budget of the test binaries running at once, from their recorded peaks, also their GOMEMLIMIT share: auto (half the available memory), 0 (none), or a size such as 512M or 8G")
	fs.IntVar(&o.res.cpus, "cpus", 0, "cores for the whole run: caps -procs times -threads (default: GOMAXPROCS, which follows a CPU limit of the container, or the -cpuset count)")
	fs.StringVar(&o.cpuset, "cpuset", "", "CPUs vxtest, go and the test binaries may run on, such as 0-3,8 (Linux)")
	fs.IntVar(&o.res.procs, "procs", 0, "test binaries running at once, go test's -p (default: -p, else -cpus)")
	fs.IntVar(&o.res.threads, "threads", 0, "GOMAXPROCS inside each test binary (default: unchanged, or -cpus divided by -procs)")
	fs.IntVar(&o.res.nice, "nice", 0, "scheduling niceness of the run (Linux)")
	fs.Var((*splitFlag)(&o.split), "split", "run the tests of a package slower than a second, by its recorded costs, in up to this many processes of its one binary; a package with a TestMain, or whose split run fails, runs whole; auto picks the packages whose last run waited more than it computed (default 0: off)")
	fs.StringVar(&o.shard, "shard", "", "run only shard i of n, such as 2/4, balanced by recorded run time")
	fs.StringVar(&o.build, "build", "go", "how test binaries are built: go (go test -c), native (vxtest compiles and links them itself; packages it cannot build yet use go) or scheduled (native, with vxtest compiling the dependencies itself as soon as their imports exist; a run it cannot schedule uses native)")
	fs.StringVar(&o.vet, "vet", "on", "go test's vet: on (unchanged), off, or auto (drop the analyzers the typed: list of .vxlint.yml runs)")
	fs.StringVar(&o.vetEngine, "vet-engine", cmp.Or(o.env.get("VXTEST_VET_ENGINE"), "auto"), "configurable: which engine runs vet: auto (vxlint when its binary is found, else go), go (the go toolchain vet, as go test) or vxlint (one vxlint worker per run); beats VXTEST_VET_ENGINE and vet-engine of the config file")
	fs.Var(&o.ignore, "ignore", "glob of changed files that select nothing, relative to the repository root; repeatable, dir/** for a tree")
	cf.register(fs)
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: vxtest [flags and go test flags] [packages]")
		fs.PrintDefaults()
	}
	return fs
}

func choose(ctx context.Context, dir string, o options) (Plan, error) {
	merge := o.since == ""
	plan := Plan{Base: o.base}
	if !merge {
		plan.Base = o.since
	}
	loadOnce := sync.OnceValues(func() (loaded, error) { return loadPackages(ctx, dir, o) })
	recovery.Go(ctx, func() { _, _ = loadOnce() })
	diff, err := gitdiff.Since(ctx, dir, plan.Base, merge)
	if err != nil {
		ld, loadErr := loadOnce()
		if errors.Is(loadErr, errGoEnv) {
			return Plan{}, loadErr
		}
		plan, _ = fallback(plan, err)
		if loadErr == nil {
			plan.loaded = ld
		}
		return plan, nil
	}
	plan.Rev = diff.Rev
	ld, err := loadOnce()
	if errors.Is(err, errGoEnv) {
		return Plan{}, err
	}
	if err != nil {
		return fallback(plan, err)
	}
	plan.loaded = ld
	in := selection.Input{Root: resolveLinks(diff.Root), Packages: ld.res.Packages, Universe: ld.universe, Changes: diff.Changes, Ignore: o.ignore, OutsideAll: o.outside == "all", Bumps: bumps(ctx, diff)}
	in.TestInputs = testInputs(in.Universe)
	var store *resultcache.Results
	if o.cache != "" && len(diff.Changes) > 0 {
		s := o.results()
		store = &s
	}
	var recs map[string]cache.Key
	spawns := resultcache.Spawners(ld.res.Packages)
	if store != nil {
		rf := flagsFrom(ld.env, o.goFlags)
		recs = recordKeys(rf, ld, ld.universe)
		_, links := resultKeys(rf, ld, slices.DeleteFunc(slices.Clone(ld.universe), func(p *load.Package) bool { return !spawns[p.ImportPath] }))
		in.Inert = inertPackages(o, ld.env["GOCACHE"], spawns, links)
		spawns = without(spawns, in.Inert)
	}
	reads, unrecorded := records(store, plan.loaded, recs, spawns)
	for f, pkgs := range reads {
		in.TestInputs[f] = append(in.TestInputs[f], pkgs...)
	}
	in.Unrecorded = unrecorded
	moved := map[string][]string{}
	for k, v := range in.Bumps {
		moved[filepath.Join(in.Root, strings.TrimPrefix(k, diff.Root))] = v
	}
	in.Bumps = moved
	for i, c := range in.Changes {
		in.Changes[i].Path = filepath.Join(in.Root, strings.TrimPrefix(c.Path, diff.Root))
	}
	plan.Result = selection.Select(in)
	if o.granularity != "package" && !plan.Result.All {
		plan.Result, plan.Granular = narrow(ctx, o, diff, ld, in, plan.Result)
	}
	return plan, nil
}

var errGoEnv = errors.New("go env")

type loaded struct {
	res      *load.Result
	universe []*load.Package
	env      map[string]string
	hashes   *resultcache.FileHashes
	cacheDir string
	dir      string
	environ  []string
	cfg      load.Config
	vet      string
	sound    bool
}

func loadPackages(ctx context.Context, dir string, o options) (loaded, error) {
	cfg, env, err := goEnv(ctx, dir)
	if err != nil {
		return loaded{}, fmt.Errorf("%w: %w", errGoEnv, err)
	}
	o.spec.start(ctx, dir, o, env)
	cfg.Tests = true
	cfg.CacheDir = loadCacheDir(env, o.cacheRoot())
	if g := parseGoFlags(append(strings.Fields(env["GOFLAGS"]), o.goFlags...)); g.hasTags || g.race {
		if g.hasTags {
			cfg.Tags = g.tags
		}
		if g.race {
			cfg.Tags = append(cfg.Tags, "race")
		}
	}
	res, err := load.Load(cfg, o.patterns...)
	if err != nil {
		return loaded{}, fmt.Errorf("load: %w", err)
	}
	var universe []*load.Package
	for _, p := range res.Roots {
		if p.ForTest == "" && !strings.HasSuffix(p.ImportPath, ".test") {
			universe = append(universe, p)
		}
	}
	return loaded{res: res, universe: universe, env: env, hashes: resultcache.NewFileHashes(), cacheDir: cfg.CacheDir, dir: dir, environ: environ(ctx), cfg: cfg, vet: o.vetIdentity(),
		sound: !slices.ContainsFunc(res.Packages, func(p *load.Package) bool { return p.Err != nil })}, nil
}

func loadCacheDir(env map[string]string, resultRoot string) string {
	if gc := env["GOCACHE"]; gc != "" && gc != "off" {
		return filepath.Join(gc, "vxtest-load")
	}
	if resultRoot != "" {
		return filepath.Join(resultRoot, "load")
	}
	return ""
}

func memAvailableKiB() int64 {
	raw, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0
	}
	for line := range strings.SplitSeq(string(raw), "\n") {
		if v, ok := strings.CutPrefix(line, "MemAvailable:"); ok {
			n, _ := strconv.ParseInt(strings.TrimSuffix(strings.TrimSpace(v), " kB"), 10, 64)
			return n
		}
	}
	return 0
}

func defaultCache(env environment) string {
	if v := env.get("VXTEST_CACHE"); v != "" {
		return v
	}
	dir, err := env.userCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "vxc", "test")
}

func fallback(plan Plan, cause error) (Plan, error) {
	plan.Warning = cause.Error() + "; running every package"
	plan.Result = selection.Result{All: true, Why: []selection.Trigger{{Class: "fallback", File: plan.Warning}}, Selected: []selection.Selected{}, Files: []selection.Trigger{}}
	return plan, nil
}

func resolveLinks(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}

func envKeys() []string {
	return append([]string{"GOROOT", "GOMODCACHE", "GOWORK", "GOCACHE", "GOTOOLDIR", "GOENV"}, saltEnv...)
}

func goEnv(ctx context.Context, dir string) (load.Config, map[string]string, error) {
	key, cacheable := goEnvKey(envFrom(ctx), dir)
	raw, hit := []byte(nil), false
	if cacheable {
		raw, hit = readGoEnv(envFrom(ctx), key)
	}
	env := map[string]string{}
	if hit {
		hit = json.Unmarshal(raw, &env) == nil && goRootPresent(env["GOROOT"])
	}
	if !hit {
		cmd := command(ctx, dir, "go", append([]string{"env", "-json"}, envKeys()...)...)
		out, err := cmd.Output()
		if err != nil {
			return load.Config{}, nil, fmt.Errorf("go env: %w", err)
		}
		env = map[string]string{}
		if err := json.Unmarshal(out, &env); err != nil {
			return load.Config{}, nil, fmt.Errorf("go env: %w", err)
		}
		if cacheable {
			writeGoEnv(envFrom(ctx), key, out)
		}
	}
	if w := env["GOWORK"]; w != "" && w != "off" {
		env["GOWORK"] = resolveLinks(w)
	}
	return load.FromGoEnv(env, resolveLinks(dir)), env, nil
}

func weigh(book *cost.Book, plan Plan) *Cost {
	all := importPaths(plan.loaded.universe)
	selected := all
	if !plan.Result.All {
		selected = make([]string, len(plan.Result.Selected))
		for i, s := range plan.Result.Selected {
			selected[i] = s.Package
		}
	}
	sel, total, known := book.Share(selected, all)
	if known == 0 {
		return nil
	}
	return &Cost{SelectedSeconds: sel, TotalSeconds: total, Recorded: known}
}

func recordPlan(plan Plan) {
	if !debug.Enabled() {
		return
	}
	r := plan.Result
	for _, t := range r.Why {
		debug.Event("test.all", t.File, string(t.Class))
	}
	for _, s := range r.Selected {
		why := string(s.Trigger.Class) + " " + s.Trigger.File
		if s.Trigger.Package != "" && s.Trigger.Package != s.Package {
			why += " via " + s.Trigger.Package
		}
		debug.Event("test.select", s.Package, why)
	}
	if g := plan.Granular; g != nil && g.Skipped != "" {
		debug.Event("test.granular", "", g.Skipped)
	}
}

func summary(w io.Writer, plan Plan, explain bool) {
	r := plan.Result
	against := plan.Base
	if plan.Rev != "" {
		against += " (" + short(plan.Rev) + ")"
	}
	if r.All {
		why := make([]string, 0, len(r.Why))
		for _, t := range r.Why {
			why = append(why, string(t.Class)+" "+t.File)
		}
		fmt.Fprintf(w, "vxtest: every package against %s, %d changed files: %s\n", against, len(r.Files), strings.Join(firstN(why, 5), ", "))
		return
	}
	counts := map[selection.Class]int{}
	for _, s := range r.Selected {
		counts[s.Trigger.Class]++
	}
	classes := make([]string, 0, len(counts))
	for c, n := range counts {
		classes = append(classes, fmt.Sprintf("%s %d", c, n))
	}
	slices.Sort(classes)
	fmt.Fprintf(w, "vxtest: %d of %d packages selected against %s, %d changed files", len(r.Selected), r.Total, against, len(r.Files))
	if len(classes) > 0 {
		fmt.Fprintf(w, "; by trigger: %s", strings.Join(classes, ", "))
	}
	fmt.Fprintln(w)
	if c := plan.Cost; c != nil && c.TotalSeconds > 0 {
		fmt.Fprintf(w, "vxtest: %.1fs of %.1fs of recorded test time selected (%.0f%%; %d of %d packages recorded)\n", c.SelectedSeconds, c.TotalSeconds, 100*c.SelectedSeconds/c.TotalSeconds, c.Recorded, r.Total)
	}
	if g := plan.Granular; g != nil {
		if g.Skipped != "" {
			fmt.Fprintf(w, "vxtest: test granularity not applied: %s\n", g.Skipped)
		} else {
			n := 0
			for _, t := range g.Tests {
				n += len(t)
			}
			fmt.Fprintf(w, "vxtest: test granularity: %d declarations changed; %d tests in %d packages, %d packages whole, %d compile only\n", g.Changed, n, len(g.Tests), len(g.Whole), len(g.Build))
		}
		if explain {
			for _, p := range slices.Sorted(maps.Keys(g.Auto)) {
				fmt.Fprintf(w, "  %s  auto: %s\n", p, g.Auto[p])
			}
		}
	}
	if explain {
		imports := importGraph(plan.loaded)
		for _, s := range r.Selected {
			fmt.Fprintf(w, "  %s  %s %s", s.Package, s.Trigger.Class, s.Trigger.File)
			if s.Trigger.Package != "" && s.Trigger.Package != s.Package {
				fmt.Fprintf(w, " via %s", s.Trigger.Package)
				if chain := ImportChain(imports, s.Package, s.Trigger.Package); len(chain) >= 2 {
					fmt.Fprintf(w, " [%s]", strings.Join(chain, " imports "))
				}
			}
			fmt.Fprintln(w)
		}
	}
}

func firstN(s []string, n int) []string {
	if len(s) <= n {
		return s
	}
	return append(s[:n:n], fmt.Sprintf("and %d more", len(s)-n))
}

func short(rev string) string {
	if len(rev) > 12 {
		return rev[:12]
	}
	return rev
}

func dryRun(w io.Writer, plan Plan, o options) int {
	if o.format == "json" || o.format == "agent" {
		enc := json.NewEncoder(w)
		enc.SetIndent("", " ")
		plan.Schema = PlanSchema
		if err := enc.Encode(plan); err != nil {
			return 2
		}
		return 0
	}
	if plan.Result.All {
		for _, p := range o.patterns {
			fmt.Fprintln(w, p)
		}
		return 0
	}
	for _, s := range plan.Result.Selected {
		fmt.Fprintln(w, s.Package)
	}
	return 0
}

func goTest(ctx context.Context, dir string, o options, pkgs []string, stdout, stderr io.Writer) int {
	g := parseGoFlags(o.goFlags)
	workers := o.res.workers(g.workers, g.pSet)
	var pre []string
	if o.res.procs > 0 && !g.pSet {
		pre = []string{"-p", strconv.Itoa(workers)}
	}
	graph := o.actionGraph()
	args := slices.Concat([]string{"test"}, graph.flag, pre, pkgs, o.goFlags)
	cmd := command(ctx, dir, "go", args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, stdout, stderr
	cmd.Env = append(append(environ(ctx), o.res.env(workers)...), o.cacheProgEnv()...)
	err := proc.Run(cmd)
	graph.record(o.tr, cmd.ProcessState, trace.Test)
	var exit *exec.ExitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &exit):
		return exit.ExitCode()
	default:
		fmt.Fprintln(stderr, "vxtest:", err)
		return 2
	}
}
