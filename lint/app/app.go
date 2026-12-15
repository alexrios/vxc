// Package app wires the vxlint command line to the engine, the rules and the output formats.
package app

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/vxc/kit/cache"
	"github.com/versatile-sh/vxc/kit/config"
	"github.com/versatile-sh/vxc/kit/golangcisettings"
	"github.com/versatile-sh/vxc/kit/memory"
	"github.com/versatile-sh/vxc/kit/output"
	"github.com/versatile-sh/vxc/kit/port"
	"github.com/versatile-sh/vxc/kit/proc"
	"github.com/versatile-sh/vxc/lint/golang"
	"github.com/versatile-sh/vxc/lint/migrate"
	"github.com/versatile-sh/vxc/lint/rules"
	"github.com/versatile-sh/vxc/lint/service"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

// ErrFindings is returned when a lint run reports an error-severity finding, or more warnings than -max-warnings,
// so main exits with status 1.
var ErrFindings = errors.New("findings reported")

// Tool is vxlint with a typed Host, or a syntax-only build running typed analyzers in the sibling Engine; Self is the lint
// command arguments, and ReviveSettings, when set, reads revive configuration files.
type Tool struct {
	Host           typedapi.Host
	Self           []string
	Engine         string
	Install        string
	Clock          port.Clock
	Format         Formatter
	FormatMany     FormatterMany
	FormatFix      FormatFixer
	FormatFixFiles FormatFilesFixer
	Reproduced     Reproduced
	ReviveSettings func(path string) (typedapi.ReviveSettings, error)
}

// Lint runs a syntax-only vxlint, which runs the typed analyzers in a vxlint-typed subprocess or daemon.
func Lint(args []string, out, errOut io.Writer) error {
	return Tool{}.Lint(args, out, errOut)
}

// Lint runs vxlint, or its daemon, migrate, cache, cache-server or typed-worker command when the first argument names
// it; out receives findings, errOut receives diagnostics.
func (t Tool) Lint(args []string, out, errOut io.Writer) error {
	return t.lint(args, out, errOut, false)
}

var errRerunFull = errors.New("the typed run stopped early and the typecheck did not drop the rest")

func (t Tool) lint(args []string, out, errOut io.Writer, timed bool) error {
	if len(args) > 0 && args[0] == "daemon" {
		return t.daemonCmd(args[1:], errOut)
	}
	if len(args) > 0 && args[0] == workerCommand {
		return t.worker(args[1:], os.Stdin, out)
	}
	if len(args) > 0 && args[0] == "cache-server" {
		return cacheServer(args[1:], errOut)
	}
	if len(args) > 0 && args[0] == "migrate" {
		return migrate.Run(args[1:], out, errOut)
	}
	if len(args) > 0 && args[0] == "cache" {
		return cacheCommand(args[1:], out, errOut)
	}
	if len(args) > 0 && args[0] == "run" {
		args = args[1:]
	}
	return t.lintArgs(args, out, errOut, timed)
}

func (t Tool) lintArgs(args []string, out, errOut io.Writer, timed bool) error {
	var held syncBuffer
	err := t.lintOnce(args, out, &held, timed, true)
	if errors.Is(err, errRerunFull) {
		return t.lintOnce(args, out, errOut, timed, false)
	}
	_, _ = held.WriteTo(errOut)
	return err
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) WriteTo(w io.Writer) (int64, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.WriteTo(w)
}

func (t Tool) lintOnce(args []string, out, errOut io.Writer, timed, skipDropped bool) error {
	fs := flag.NewFlagSet("vxlint", flag.ContinueOnError)
	fs.SetOutput(errOut)
	workers := fs.Int("workers", runtime.GOMAXPROCS(0), "parallel workers")
	count := fs.Bool("count", false, "print only the totals")
	tags := fs.String("tags", "", "comma-separated build tags; replaces the -tags of GOFLAGS")
	names := fs.String("rules", "", "comma-separated rule names to run, or none; beats the config file (default: the enabled rules)")
	format := fs.String("format", "text", strings.Join(output.Formats, ", "))
	var cf configFlags
	fs.StringVar(&cf.path, "config", "", "path of the "+rules.FileName+", or of a vxc.yml whose lint: section to use (default: the lint: section of the nearest vxc.yml, else the nearest "+rules.FileName+", both searched up to the module root, else a .golangci.yml)")
	fs.BoolVar(&cf.explain, "explain-config", false, "print which configuration file the run uses, and any it ignores, to stderr")
	fullParse := fs.Bool("full-parse", false, "parse every function body into the tree, even when no rule reads it; syntax errors in bodies are reported either way")
	timeout := fs.Duration("timeout", 0, "fail the run with exit status 4 when it takes longer than this, as golangci-lint does; beats run.timeout of a read golangci-lint config; 0 is no limit")
	uniq := fs.Bool("uniq-by-line", true, "keep one finding per file and line, as golangci-lint does; -uniq-by-line=false reports every finding")
	fs.BoolVar(&cf.none, "no-config", false, "ignore every configuration file: vxc.yml, "+rules.FileName+" and .golangci.yml")
	delegate := fs.Bool("delegate", true, "when vxlint runs a .golangci.yml, run golangci-lint for the linters it enables that vxlint has nothing for, and merge their findings")
	maxSame := fs.Int("max-same-issues", -1, "keep at most this many findings with the same text, as golangci-lint does; 0 keeps every one; beats max-same-issues of a read golangci-lint config (default: the config, else every finding)")
	maxPer := fs.Int("max-issues-per-linter", -1, "keep at most this many findings per linter, as golangci-lint does; 0 keeps every one; beats max-issues-per-linter of a read golangci-lint config (default: the config, else every finding)")
	var nf newCodeFlags
	nf.register(fs)
	maxWarnings := fs.Int("max-warnings", -1, "fail the run, exit 1, when there are more warnings than this; -1 never does")
	physical := fs.Bool("physical-positions", false, "report the position in the file read, not the one a //line directive names (golangci-lint reports the directive position)")
	failUnreadable := fs.Bool("fail-unreadable", false, "exit 2 on a Go file without read permission (default: skip silently)")
	timings := fs.Bool("timings", false, "print the calls and time of each syntax rule and phase to stderr; files replayed from the cache run no rule (see -no-cache)")
	ignoreNolint := fs.Bool("ignore-nolint", false, "report what //nolint directives would silence, to compare with tools that do not read them")
	var tf struct{ names, cacheDir, loader, off string }
	noCache := fs.Bool("no-cache", false, "run without reading or writing the cache, for the syntax rules and the typed analyzers")
	remote := fs.String("remote-cache", "", "shared typed cache behind the local one: http(s)://host/prefix (vxlint cache-server) or s3://bucket/prefix (AWS_ACCESS_KEY_ID, AWS_SECRET_ACCESS_KEY, AWS_SESSION_TOKEN, AWS_REGION, AWS_ENDPOINT_URL); an http(s) server gets VXC_CACHE_TOKEN as a bearer token")
	remoteReadOnly := fs.Bool("remote-cache-readonly", false, "read the -remote-cache and never write it, for runs that must not be trusted to write (pull requests); the same as VXC_CACHE_READONLY=1")
	daemon := fs.Bool("daemon", false, "the same as -typed-engine daemon")
	typedEngine := fs.String("typed-engine", "", "configurable: where the typed analyzers run: "+strings.Join(config.Engines, ", ")+"; beats "+engineEnv+" and typed-engine of the config file (default auto: inprocess when this build links the typed engine, else subprocess)")
	executable := fs.String("typed-executable", "", "configurable: the typed engine executable for subprocess and daemon; beats "+executableEnv+" and typed-executable of the config file (default: this executable when it links the engine, else vxlint-typed next to it, else on PATH)")
	fs.StringVar(&tf.names, "typed", "", "comma-separated typed analyzers or groups to run (govet, staticcheck, versatile), all, or none; beats the typed list of the config file")
	fs.StringVar(&tf.cacheDir, "cache-dir", "", "directory of the vxc cache, results in lint/ and typed packages in typed/ (default: vxc under the user cache directory)")
	fs.StringVar(&tf.loader, "loader", "kit", "how the typed tier lists packages: kit (vxc's own loader, falling back to go list for what it does not support) or go-list")
	fs.StringVar(&tf.off, "typed-off", "", "comma-separated engine levers to switch off, for measurement: "+strings.Join(typedapi.Levers, ", "))
	fixFlag := fs.Bool("fix", false, "apply suggested fixes and configured formatters")
	diffFlag := fs.Bool("diff", false, "print unified diff of fixes to stdout without modifying files; requires -fix")
	maxPassesFlag := fs.Int("max-passes", 0, "maximum fix convergence passes (default 5 with -fix, 1 with -diff, max 10)")
	golangciAliases(fs)
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "usage: vxlint [run] [flags] [dir]")
		fs.PrintDefaults()
	}
	paths, err := parseLint(fs, args, errOut)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	fixOpts, err := parseFixOptions(fs, *fixFlag, *diffFlag, *maxPassesFlag)
	if err != nil {
		return err
	}
	if !slices.Contains(output.Formats, *format) {
		return fmt.Errorf("unknown format %q; known formats: %s", *format, strings.Join(output.Formats, ", "))
	}
	root, within, err := lintScope(paths)
	if err != nil {
		return err
	}
	if _, err := os.Stat(root); err != nil {
		return err
	}
	modRoot, mod, err := golang.Locate(root)
	if err != nil {
		return err
	}
	cf.native = t.reproduced()
	cf.explicit = *names != "" || tf.names != ""
	notes := errOut
	if timed {
		notes = io.Discard
	}
	cfg, deleg, err := t.loadConfig(cf, root, modRoot, notes, os.Getenv)
	if err != nil {
		return err
	}
	*workers = configuredWorkers(fs, *workers, deleg)
	if limit := runTimeout(fs, *timeout, deleg, timed); limit > 0 {
		return guarded(limit, out, errOut, func(o, e io.Writer) error { return t.lintArgs(args, o, e, true) })
	}
	t.pinYear(cfg)
	if err := applyMemory(cfg); err != nil {
		return err
	}
	generated := generatedMode(deleg, cfg)
	unseen := deleg == nil || len(deleg.linters) > 0
	var configured []string
	if deleg != nil {
		configured = deleg.linters
	}
	if !*delegate && deleg != nil {
		if len(deleg.linters) > 0 {
			fmt.Fprintf(errOut, "vxlint: -delegate=false: not run: %s\n", strings.Join(deleg.linters, ", "))
		}
		deleg.linters = nil
	}
	chosen, cfg, err := selectRules(*names, cfg)
	if err != nil {
		return err
	}
	analyzers, err := typedAnalyzers(tf.names, cfg)
	if err != nil {
		return err
	}
	*noCache = *noCache || cfg != nil && cfg.NoCache
	place, err := choosePlacement(*typedEngine, *executable, *daemon, cfg, os.Getenv)
	if err != nil {
		return err
	}
	if len(analyzers) > 0 && place.engine == "off" {
		fmt.Fprintf(errOut, "typed: off (typed-engine off); %d analyzers not run\n", len(analyzers))
		analyzers = nil
	}
	analyzers, setupErrors, err := deleg.configureLinters(analyzers, typedOptions(cfg), errOut)
	if err != nil {
		return asConfigError(err)
	}
	buildTags := selectedTags(*tags, cfg)
	scope, err := nf.scope(cfg, errOut)
	if err != nil {
		return err
	}
	rc := &lintRunCtx{
		fs:             fs,
		root:           root,
		modRoot:        modRoot,
		mod:            mod,
		within:         within,
		scope:          scope,
		cfg:            cfg,
		deleg:          deleg,
		generated:      generated,
		unseen:         unseen,
		configured:     configured,
		chosen:         chosen,
		analyzers:      analyzers,
		setupErrors:    setupErrors,
		place:          place,
		buildTags:      buildTags,
		workers:        *workers,
		count:          *count,
		format:         *format,
		fullParse:      *fullParse,
		uniq:           *uniq,
		maxSame:        *maxSame,
		maxPer:         *maxPer,
		maxWarnings:    *maxWarnings,
		physical:       *physical,
		failUnreadable: *failUnreadable,
		timings:        *timings,
		ignoreNolint:   *ignoreNolint,
		noCache:        *noCache,
		remote:         *remote,
		remoteReadOnly: *remoteReadOnly,
		cacheDir:       tf.cacheDir,
		loader:         tf.loader,
		typedOff:       tf.off,
		timed:          timed,
	}
	if fixOpts.enabled {
		return t.runFixMode(rc, fixOpts, out, errOut)
	}
	po, err := t.runPass(rc, false, true, true, skipDropped, passScope{}, errOut)
	if err != nil {
		return err
	}
	return t.finishLint(rc, po, out, errOut)
}

type lintRunCtx struct {
	fs             *flag.FlagSet
	root           string
	modRoot        string
	mod            string
	within         pathScope
	scope          newCode
	cfg            *rules.Config
	deleg          *delegation
	generated      string
	unseen         bool
	configured     []string
	chosen         []port.SyntaxRule
	analyzers      []typedapi.Entry
	setupErrors    int
	place          placement
	buildTags      []string
	workers        int
	count          bool
	format         string
	fullParse      bool
	uniq           bool
	maxSame        int
	maxPer         int
	maxWarnings    int
	physical       bool
	failUnreadable bool
	timings        bool
	ignoreNolint   bool
	noCache        bool
	remote         string
	remoteReadOnly bool
	cacheDir       string
	loader         string
	typedOff       string
	timed          bool
	typedSession   typedRunner
}

type passOutcome struct {
	res            service.Result
	typedErrs      []string
	typedOut       typedapi.Outcome
	analyzerErrors int
	logged         []string
	trackedFixes   []trackedFinding
	syntaxFindings []port.Finding
}

func (t Tool) runPass(rc *lintRunCtx, collectFixes, runDeleg, runFmt, skipDropped bool, ps passScope, errOut io.Writer) (passOutcome, error) {
	var po passOutcome
	var typedRun func() (typedapi.Outcome, error)
	if len(rc.analyzers) > 0 {
		abs, err := filepath.Abs(rc.root)
		if err != nil {
			return po, err
		}
		var warn bytes.Buffer
		run := rc.typedSession
		if run == nil {
			var err error
			run, err = t.runner(rc.place, &warn)
			if err != nil {
				return po, err
			}
		}
		warnTokenInClear(rc.remote, os.Environ(), errOut)
		typedRun = startTyped(run, &warn, errOut, typedapi.Request{
			Root:           abs,
			Patterns:       ps.typedPatterns,
			Cwd:            workdir(),
			Environ:        goEnviron(os.Environ(), modFlag(rc.deleg)),
			Names:          analyzerNames(rc.analyzers),
			Golangci:       rc.deleg != nil,
			Settings:       typedSettings(typedOptions(rc.cfg), rc.analyzers, rc.chosen, rc.configured),
			Off:            splitList(rc.typedOff),
			Loader:         rc.loader,
			CacheDir:       rc.cacheDir,
			NoCache:        rc.noCache,
			Tags:           rc.buildTags,
			Workers:        rc.workers,
			Remote:         rc.remote,
			RemoteReadOnly: rc.remoteReadOnly,
			NoTests:        rc.cfg.ExcludesTests(),
			SkipOnIllTyped: skipDropped,
			Timed:          rc.timed,
			CollectFixes:   collectFixes,
		})
		defer func() { _, _ = typedRun() }()
	}
	var walk *walking
	var feed func(emit func(string))
	found := 0
	excluded, kept := excludedBy(rc.cfg), rc.within.keeper(rc.scope.keeper())
	if len(ps.syntaxFiles) > 0 {
		feed = scopedFeed(rc.root, workdir(), ps.syntaxFiles, excluded, kept, &found)
	} else {
		walk = startWalk(rc.root, protoWanted(rc.chosen))
		defer walk.stop()
		feed = walk.feed(excluded, kept, &found)
	}
	build := golang.NewBuild(rc.buildTags, os.Environ())
	shallow := !rc.fullParse && (rc.cfg == nil || !rc.cfg.FullParse)
	led := newLedger(nolintNames(rc.deleg))
	filter, filterBodies := newFilter(rc.cfg, rc.chosen, rc.ignoreNolint, led)
	delegated := func() ([]port.Finding, error) { return nil, nil }
	if runDeleg {
		delegated = startDelegate(context.Background(), rc.deleg, rc.root, errOut)
	}
	formatted := func() ([]port.Finding, error) { return nil, nil }
	if runFmt {
		formatted = startFormat(t.Format, t.FormatMany, rc.deleg, rc.root)
	}
	var res service.Result
	var fed []string
	judged := judging(rc.cfg) && !rc.ignoreNolint
	if len(rc.chosen) > 0 || len(rc.analyzers) == 0 || judging(rc.cfg) {
		var results *cache.Run
		if resultCache(rc.noCache, rc.cfg) {
			results = openCache(cacheRun{dir: rc.cacheDir, root: rc.root, modRoot: rc.modRoot, modPath: rc.mod, build: build, shallow: shallow, ignoreNolint: rc.ignoreNolint, judged: judged, golangciNolint: rc.deleg != nil, physical: rc.physical, reportGenerated: rc.generated == "disable", cfg: rc.cfg, chosen: rc.chosen}, errOut)
			if results != nil && (len(ps.syntaxFiles) > 0 || rc.within.on() || rc.scope.on()) {
				results.Retain = true
			}
		}
		var clock port.Clock
		if rc.timings {
			clock = time.Now
		}
		res = service.LintFeed(feed, service.Options{Clock: clock, Rules: rc.chosen, Load: build.Load, LoadInto: build.LoadInto, Workers: rc.workers, Module: golang.Module{Root: rc.modRoot, Path: rc.mod}, Filter: filter, FilterBodies: filterBodies, Shallow: true, ParseAllBodies: !shallow, Physical: rc.physical, FailUnreadable: rc.failUnreadable, ReportGenerated: rc.generated == "disable", Cache: results, Judged: judged})
		closeCache(results, errOut)
	} else {
		feed(func(path string) {
			res.Files++
			fed = append(fed, path)
		})
	}
	if walk != nil {
		if err := walk.err(); err != nil {
			return po, err
		}
	}
	var syntaxFindings []port.Finding
	if collectFixes {
		syntaxFindings = slices.Clone(res.Findings)
	}
	if found == 0 && !rc.scope.on() {
		_, _ = delegated()
		_, _ = formatted()
		return po, noGoFiles(rc.deleg, fmt.Errorf("no Go files found under %s", rc.root))
	}
	var checks []port.Finding
	if typedRun != nil {
		tr, err := typedRun()
		if se, ok := errors.AsType[*typedapi.ExitError](err); ok {
			return po, configError{err: se, code: se.Code}
		}
		if err != nil {
			if allExcluded(res, rc.scope) || !rc.scope.on() && everyFileExcluded(build, fed) {
				return po, noGoFiles(rc.deleg, err)
			}
			return po, err
		}
		po.typedErrs = tr.Errors
		po.typedOut = tr
		po.analyzerErrors = len(tr.AnalyzerErrors)
		if tr.RemoteErr != "" {
			fmt.Fprintf(errOut, "warning: the remote cache is off for this run: %v\n", tr.RemoteErr)
		}
		if tr.CacheErr != "" {
			fmt.Fprintf(errOut, "warning: the typed cache is not written: %v\n", tr.CacheErr)
		}
		asGolangci(tr.Findings, rc.analyzers)
		checks = slices.DeleteFunc(slices.Clone(tr.Findings), func(f port.Finding) bool { return f.Rule != typecheckRule })
		if collectFixes {
			tracked := filterTypedTracked(rc.cfg, rc.root, tr.Findings, tr.Fixes, typedRunning(rc.analyzers), rc.ignoreNolint, led, errOut)
			po.trackedFixes = tracked
			for _, item := range tracked {
				res.Findings = append(res.Findings, item.finding)
			}
		} else {
			res.Findings = append(res.Findings, filterTyped(rc.cfg, rc.root, tr.Findings, typedRunning(rc.analyzers), rc.ignoreNolint, led, errOut)...)
		}
		port.SortFindings(res.Findings)
		s := tr.Stats
		if rc.deleg == nil {
			fmt.Fprintf(errOut, "typed: packages=%d roots=%d checked=%d cached=%d prefiltered=%d facts=%d skipped=%d\n", s.Packages, s.Roots, s.Checked, s.Hits, s.Prefilter, s.Facts, s.Skipped)
		}
	}
	formatFound, formatErr := filterFormatted(formatted, rc.cfg, rc.root, formatterNames(rc.deleg), rc.ignoreNolint, led, errOut)
	if !rc.ignoreNolint && judging(rc.cfg) {
		if mine := judgeNolint(led, rc.cfg, rc.analyzers, rc.chosen, formatterNames(rc.deleg), !rc.unseen, po.typedOut.BrokenDirs); len(mine) > 0 {
			res.Findings = append(res.Findings, mine...)
			port.SortFindings(res.Findings)
		}
	}
	res.Findings = dropGenerated(rc.generated, res.Findings, errOut)
	if collectFixes {
		po.trackedFixes = dropGeneratedTracked(rc.generated, po.trackedFixes, errOut)
		syntaxFindings = dropGenerated(rc.generated, syntaxFindings, errOut)
	}
	more, err := delegated()
	if err = errors.Join(formatErr, err); err != nil {
		return po, err
	}
	if rc.deleg != nil && po.typedOut.Panic != nil {
		return po, golangciAnalyzerPanic(po.typedOut.Panic, errOut)
	}
	more = append(formatFound, more...)
	if len(more) > 0 {
		res.Findings = append(res.Findings, more...)
		port.SortFindings(res.Findings)
	}
	res.Findings = takeUnknown(res.Findings, errOut)
	if collectFixes {
		syntaxFindings = slices.DeleteFunc(syntaxFindings, func(f port.Finding) bool { return f.Rule == unknownRule })
	}
	var dropped bool
	res.Findings, res.Errors, po.typedErrs, po.logged, dropped = settleTypecheck(typecheckInput{root: rc.root, modRoot: rc.modRoot, build: buildFlags{tags: rc.buildTags, mod: modFlag(rc.deleg)}, parseErrs: res.Errors, loadErrs: po.typedErrs, analyzerErrs: po.typedOut.AnalyzerErrors, found: res.Findings, checks: checks, degraded: po.typedOut.Degraded(), typed: func() bool { return peerTypedRun(rc.deleg, rc.analyzers) }, untyped: typedRun == nil || len(rc.analyzers) == 0, noTests: rc.cfg.ExcludesTests(), broken: po.typedOut.Broken, cacheDir: rc.cacheDir, noCache: rc.noCache, scopeDirs: ps.typedDirs}, errOut)
	if po.typedOut.Cut && !dropped {
		return po, errRerunFull
	}
	if walk != nil {
		if protos := protoFindings(rc.cfg, walk.protos, errOut); len(protos) > 0 {
			res.Findings = append(res.Findings, protos...)
			port.SortFindings(res.Findings)
			if collectFixes {
				syntaxFindings = append(syntaxFindings, protos...)
			}
		}
	}
	res.Findings = rc.within.findings(rc.scope.findings(res.Findings))
	if collectFixes {
		po.trackedFixes = scopeTracked(rc.within, rc.scope, po.trackedFixes)
		po.syntaxFindings = rc.within.findings(rc.scope.findings(syntaxFindings))
	}
	po.res = res
	return po, nil
}

func (t Tool) finishLint(rc *lintRunCtx, po passOutcome, out, errOut io.Writer) error {
	res := po.res
	if rc.uniq && (rc.cfg == nil || !rc.cfg.NoUniq) {
		res.Findings = port.UniqByLineAs(res.Findings, ruleLinter(rc.deleg))
	}
	res.Findings = port.FirstPerFile(res.Findings, formatterNames(rc.deleg))
	res.Findings = capPerLinter(capSameText(res.Findings, rc.cfg, rc.maxSame), rc.cfg, rc.maxPer)
	res.Findings = golangciOrder(res.Findings, rc.deleg, rc.fs)
	if allExcluded(res, rc.scope) {
		return noGoFiles(rc.deleg, fmt.Errorf("no Go files to lint under %s: all %d are excluded by build constraints (see -tags)", rc.root, res.Files))
	}
	if !rc.count {
		if err := writeFindings(out, errOut, rc.format, res.Findings, rc.deleg, rc.fs); err != nil {
			return err
		}
	}
	failing := countErrors(res.Findings, rc.deleg)
	if rc.deleg == nil {
		fmt.Fprintf(errOut, "files=%d excluded=%d bytes=%d findings=%d errors=%d warnings=%d cached=%d\n", res.Files, res.Excluded, res.Bytes, len(res.Findings), len(res.Errors), len(res.Findings)-failing, res.Cached)
	}
	warnUnused(errOut, rc.cfg)
	reportTimings(errOut, res, rc.timings)
	return lintVerdict(res, verdictInput{logged: len(po.logged) + rc.setupErrors, failing: failing, analyzerErrors: po.analyzerErrors, typedErrors: len(po.typedErrs), maxWarnings: rc.maxWarnings, deleg: rc.deleg}, errOut)
}

type verdictInput struct {
	logged, failing, analyzerErrors, typedErrors, maxWarnings int
	deleg                                                     *delegation
}

func reportTimings(w io.Writer, res service.Result, timings bool) {
	if timings {
		fmt.Fprintf(w, "generated: skipped=%d bytes=%d\n", res.Generated, res.GeneratedBytes)
	}
	for _, t := range res.Timings {
		fmt.Fprintf(w, "timing: %s=%s calls=%d time=%s\n", t.Kind, t.Name, t.Calls, t.Time)
	}
}

func lintVerdict(res service.Result, in verdictInput, errOut io.Writer) error {
	if in.logged > 0 && in.failing == 0 {
		return findingsError{code: loggedErrorStatus}
	}
	if len(res.Errors) > 0 {
		return fmt.Errorf("%d files failed to load or parse", len(res.Errors))
	}
	if in.analyzerErrors > 0 {
		return configError{err: fmt.Errorf("%d analyzers failed", in.analyzerErrors), code: configErrorStatus}
	}
	if in.typedErrors > 0 {
		return fmt.Errorf("%d packages failed to load or type-check", in.typedErrors)
	}
	if warnings := len(res.Findings) - in.failing; in.maxWarnings >= 0 && warnings > in.maxWarnings {
		fmt.Fprintf(errOut, "%d warnings, more than -max-warnings %d\n", warnings, in.maxWarnings)
		return findingsFor(in.deleg)
	}
	if in.failing > 0 {
		return findingsFor(in.deleg)
	}
	return nil
}

func ruleNames(all []port.SyntaxRule) string {
	names := make([]string, len(all))
	for i, r := range all {
		names[i] = r.Name()
	}
	return strings.Join(names, ", ")
}

func splitList(s string) []string {
	var out []string
	for part := range strings.SplitSeq(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

func selectedTags(flagValue string, cfg *rules.Config) []string {
	if tags := splitList(flagValue); len(tags) > 0 || cfg == nil {
		return tags
	}
	return cfg.BuildTags
}

func capLimit(configured int, override int) int {
	if override >= 0 {
		return override
	}
	return configured
}

func capSameText(findings []port.Finding, cfg *rules.Config, override int) []port.Finding {
	limit := 0
	if cfg != nil {
		limit = cfg.MaxSame
	}
	if limit = capLimit(limit, override); limit <= 0 {
		return findings
	}
	return port.CapSameText(findings, limit, packageVariants())
}

func capPerLinter(findings []port.Finding, cfg *rules.Config, override int) []port.Finding {
	limit := 0
	if cfg != nil {
		limit = cfg.MaxPerLinter
	}
	if limit = capLimit(limit, override); limit <= 0 {
		return findings
	}
	return port.CapPerLinter(findings, limit, packageVariants())
}

func analyzerNames(as []typedapi.Entry) []string {
	out := make([]string, len(as))
	for i, a := range as {
		out[i] = a.Name
	}
	return out
}

func startTyped(run typedRunner, warn *bytes.Buffer, errOut io.Writer, r typedapi.Request) func() (typedapi.Outcome, error) {
	done := make(chan struct{})
	var out typedapi.Outcome
	var err error
	go func() {
		defer close(done)
		out, err = run(r)
	}()
	return func() (typedapi.Outcome, error) {
		<-done
		_, _ = io.Copy(errOut, warn)
		return out, err
	}
}

// Main runs the command line of the vxlint binary called name and returns its exit status: 0 clean, 1 findings or nothing
// to migrate, 3 an error in a golangci-lint config it reads, as golangci-lint exits, 2 any other failure.
func (t Tool) Main(name string, args []string, out, errOut io.Writer) int {
	if len(args) == 1 && (args[0] == "-version" || args[0] == "--version") {
		fmt.Fprintln(out, name, Version())
		return 0
	}
	if len(args) == 1 && args[0] == "-vet-protocol" {
		sum, exe, err := executableSum()
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 2
		}
		fmt.Fprintf(out, "%d %x %s\n", VetProtocol, sum, exe)
		return 0
	}
	if _, err := memory.Apply(os.Getenv, memory.Config{}, DefaultMemory); err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	proc.Reap()
	err := t.Lint(args, out, errOut)
	switch {
	case err == nil:
		return 0
	case errors.Is(err, ErrFindings):
		return exitCode(err)
	case errors.Is(err, migrate.ErrNothing):
		return 1
	}
	if ge, ok := errors.AsType[*golangcisettings.Error](err); ok {
		fmt.Fprint(errOut, ge.Terminated())
		return configErrorStatus
	}
	if ce, ok := errors.AsType[configError](err); ok {
		fmt.Fprintln(errOut, ce)
		return ce.status()
	}
	fmt.Fprintln(errOut, err)
	return 2
}

func workdir() string {
	wd, _ := os.Getwd()
	return wd
}
