// Package app wires the vxfmt command line: the go environment, the configuration, file selection, the worker pool,
// the cache and the output modes.
package app

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"go/build"
	"go/scanner"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	gciconfig "github.com/daixiang0/gci/pkg/config"
	"golang.org/x/sync/semaphore"
	gofumpt "mvdan.cc/gofumpt/format"

	"github.com/versatile-sh/vxc/fmt/cache"
	"github.com/versatile-sh/vxc/fmt/config"
	"github.com/versatile-sh/vxc/fmt/edit"
	"github.com/versatile-sh/vxc/fmt/format"
	"github.com/versatile-sh/vxc/fmt/gomod"
	"github.com/versatile-sh/vxc/fmt/internal/diff"
	"github.com/versatile-sh/vxc/fmt/internal/gofmt"
	"github.com/versatile-sh/vxc/fmt/internal/lines"
	"github.com/versatile-sh/vxc/fmt/lsp"
	"github.com/versatile-sh/vxc/fmt/migrate"
	"github.com/versatile-sh/vxc/fmt/walk"
	kitconfig "github.com/versatile-sh/vxc/kit/config"
	"github.com/versatile-sh/vxc/kit/debug"
	"github.com/versatile-sh/vxc/kit/memory"

	"github.com/versatile-sh/vxc/kit/engine"
)

// Version is the vxfmt release; it is part of the cache key with the pinned versions of the reference formatters.
const Version = "0.2.0-dev"

// Pins are the reference tool versions whose output vxfmt reproduces.
const Pins = "go1.27.3 gofmt, gofumpt v0.12.0, goimports (golang.org/x/tools v0.53.0), swaggo (github.com/golangci/swaggoswag 77f2aca3143e), gci v0.14.0 with the toolchain's standard packages, golines (github.com/golangci/golines v0.16.0, its shortener vendored)"

const gofumptWarning = "level=warning msg=\"[formatter] gofumpt: `extra-rules` is deprecated, please use `extra.group-params` and `extra.clothe-returns` instead.\""

// ErrChanged is returned by -check and -d when a file is not formatted, so main exits with status 1.
var ErrChanged = errors.New("files are not formatted")

// ErrFailed is returned when a file could not be read, parsed or written, so main exits with status 2.
var ErrFailed = errors.New("some files failed")

// ErrFatal is returned when a file has no package clause under a golangci-lint configuration, so main exits with status 3.
var ErrFatal = errors.New("failed to process files")

type mode int

const (
	modePrint mode = iota
	modeAct
	modeCheck
)

type options struct {
	mode           mode
	configPath     string
	noConfig       bool
	explain        bool
	noCache        bool
	tokenCheck     *bool
	splitLongLines bool
	fixedPoint     *bool
	cacheDir       string
	workers        int
	stdinName      string
	enable         string
	golangci       bool
	stats          bool
	list           bool
	write          bool
	diff           bool
	simplify       *bool
	local          *string
	lines          *[2]int
}

// Main runs vxfmt, or vxfmt migrate, with args; in is standard input, out and errOut the outputs, getenv the
// process environment.
func Main(args []string, in io.Reader, out, errOut io.Writer, getenv func(string) string) error {
	err := run(args, in, out, errOut, getenv)
	if le := (*migrate.LoadError)(nil); errors.As(err, &le) {
		terminated(errOut, le.Text, !le.Migrate)
		return ErrFatal
	}
	return err
}

func terminated(errOut io.Writer, msg string, withError bool) {
	if withError {
		fmt.Fprintf(errOut, "Error: %s\n", msg)
	}
	fmt.Fprintf(errOut, "The command is terminated due to an error: %s\n", msg)
}

type gciSectionsError struct{ err error }

func (e *gciSectionsError) Error() string { return "settings.gci: " + e.err.Error() }

func run(args []string, in io.Reader, out, errOut io.Writer, getenv func(string) string) error {
	if len(args) > 0 && args[0] == "migrate" {
		return migrate.Run(args[1:], out, errOut)
	}
	if len(args) > 0 && args[0] == "version" {
		fmt.Fprintf(out, "vxfmt %s (%s; built with %s)\n", Version, Pins, runtime.Version())
		return nil
	}
	serve := len(args) > 0 && args[0] == "lsp"
	if serve {
		args = args[1:]
	}
	o, paths, err := parseFlags(args, errOut)
	if err != nil || o == nil {
		return err
	}
	paths = walk.Patterns(paths)
	env := goEnv(getenv)
	cfg, err := loadConfig(o, errOut)
	if err != nil {
		return err
	}
	if err := applyOverrides(cfg, o, getenv); err != nil {
		return err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	proj, err := gomod.Load(env, cwd)
	if err != nil {
		return err
	}
	if gofumpt := &cfg.Settings.GoFumpt; cfg.Enabled(config.GoFumpt) && gofumpt.IgnoreGoMod && gofumpt.LangVersion == "" {
		lang, ok := langVersion(cwd, "")
		if !ok {
			lang = "1.17"
		}
		gofumpt.LangVersion = "go" + strings.TrimPrefix(lang, "go")
	}
	cacheDir := o.cacheDir
	if cacheDir == "" {
		cacheDir = getenv("VXFMT_CACHE")
	}
	if cacheDir == "" {
		if base, err := os.UserCacheDir(); err == nil {
			cacheDir = filepath.Join(base, "vxc", "fmt")
		}
	}
	idx := &gomod.Index{Dir: cacheDir}
	src := &gomod.Source{Project: proj, Index: idx}
	pipe, err := pipeline(cfg, proj, src, cfg.Path != "" || o.golangci || cfg.Enabled(config.Gci))
	if gse := (*gciSectionsError)(nil); o.golangci && errors.As(err, &gse) {
		terminated(errOut, "failed to create meta-formatter: gci: creating formatter: "+gse.err.Error(), true)
		return ErrFatal
	}
	if err != nil {
		return err
	}
	def := DefaultMemory
	if !serve {
		n := heapLimit(pipe)
		if a, ok := memory.Auto(os.ReadFile); ok {
			n = min(n, a)
		}
		def.Limit = strconv.FormatInt(n, 10)
	}
	if _, err := memory.Apply(getenv, cfg.Memory, def); err != nil {
		return err
	}
	r := &runner{o: o, cfg: cfg, pipe: pipe, src: src, out: out, errOut: errOut, inflight: semaphore.NewWeighted(inflightBytes)}
	if serve {
		return lsp.Serve(context.Background(), in, out, func(ctx context.Context, name string, src []byte) ([]byte, error) {
			request := *pipe
			request.Source = &gomod.Source{Project: proj, Index: idx}
			res, err := request.File(ctx, name, src, true, false)
			return res.Out, err
		})
	}
	if o.lines != nil && (len(paths) > 1 || len(paths) == 1 && isDir(paths[0])) {
		return errors.New("-lines formats one file or standard input")
	}
	if len(paths) == 0 {
		err = r.stdin(in)
	} else {
		if !o.noCache && cacheDir != "" {
			ns := strings.Join([]string{Version, Pins, runtime.Version(), cfg.Hash(), proj.Hash, env.GOOS, env.GOARCH, strconv.FormatBool(o.splitLongLines)}, "\x00")
			r.cache = cache.Open(cacheDir, ns, time.Now)
		}
		pipe.ListOnly = r.listsOnly() && o.lines == nil
		err = r.files(paths)
	}
	cached := func(root string) bool {
		return env.GOMODCACHE != "" && strings.HasPrefix(root, env.GOMODCACHE) || env.GOROOT != "" && strings.HasPrefix(root, env.GOROOT)
	}
	if ferr := idx.Flush(cached); ferr != nil && err == nil {
		fmt.Fprintln(errOut, "vxfmt: index:", ferr)
	}
	return err
}

func parseFlags(args []string, errOut io.Writer) (*options, []string, error) {
	flagSet := flag.NewFlagSet("vxfmt", flag.ContinueOnError)
	flagSet.SetOutput(errOut)
	o := &options{}
	list := flagSet.Bool("l", false, "list files whose formatting differs")
	write := flagSet.Bool("w", false, "write the result to the source file instead of standard output")
	doDiff := flagSet.Bool("d", false, "print diffs instead of rewriting files; exit 1 when a file differs")
	check := flagSet.Bool("check", false, "list files whose formatting differs and exit 1 when one does (for CI)")
	flagSet.StringVar(&o.configPath, "config", "", "path of the "+config.FileName+", or of a vxc.yml whose fmt: section to use (default: the fmt: section of the nearest vxc.yml, else the nearest "+config.FileName+" up from the current directory)")
	flagSet.BoolVar(&o.noConfig, "no-config", false, "ignore vxc.yml and "+config.FileName+" and run gofmt")
	flagSet.BoolVar(&o.explain, "explain-config", false, "print which configuration file the run uses, and any it ignores, to stderr")
	flagSet.BoolVar(&o.noCache, "no-cache", false, "do not read or write the cache of files known to be formatted")
	flagSet.StringVar(&o.cacheDir, "cache-dir", "", "cache directory (default: $VXFMT_CACHE, else the user cache directory)")
	flagSet.IntVar(&o.workers, "workers", runtime.GOMAXPROCS(0), "parallel workers")
	flagSet.StringVar(&o.stdinName, "stdin-filename", "", "file name standard input stands for, for its module and siblings")
	flagSet.StringVar(&o.enable, "enable", "", "comma-separated formatters to run, replacing the config's list: "+strings.Join(config.Order, ", "))
	lineRange := flagSet.String("lines", "", "start:end, 1-based and inclusive: keep only the changes that touch these lines (one file or standard input)")
	tokenCheck := flagSet.Bool("token-check", true, "prove an already formatted file with vxc_parser and vxc_printer before the go/printer pipeline (gofmt profile); overrides settings.gofmt.token-check")
	fixedPoint := flagSet.Bool("gofumpt-fixed-point", false, "run gofumpt until its output is stable instead of printing its first pass; overrides settings.gofumpt.fixed-point and VXFMT_GOFUMPT_FIXED_POINT")
	simplify := flagSet.Bool("s", true, "simplify code, as gofmt -s; overrides settings.gofmt.simplify")
	local := flagSet.String("local", "", "comma-separated import path prefixes goimports puts after the other third-party imports; overrides settings.goimports.local-prefixes")
	flagSet.BoolVar(&o.stats, "stats", false, "print counts of cached, fast-path, reformatted and changed files to standard error")
	flagSet.Usage = func() {
		fmt.Fprintln(errOut, "usage: vxfmt [flags] [path ...]\n       vxfmt lsp [flags]\n       vxfmt migrate [flags] [dir]\n       vxfmt version")
		flagSet.PrintDefaults()
	}
	if err := flagSet.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	flagSet.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "token-check":
			o.tokenCheck = tokenCheck
		case "gofumpt-fixed-point":
			o.fixedPoint = fixedPoint
		case "s":
			o.simplify = simplify
		case "local":
			o.local = local
		}
	})
	if *check && (*list || *write || *doDiff) {
		return nil, nil, errors.New("-check is exclusive with -l, -w and -d")
	}
	o.list, o.write, o.diff = *list, *write, *doDiff
	switch {
	case *check:
		o.mode = modeCheck
	case *list || *write || *doDiff:
		o.mode = modeAct
	}
	if *lineRange != "" {
		a, b, ok := strings.Cut(*lineRange, ":")
		start, err1 := strconv.Atoi(a)
		end, err2 := strconv.Atoi(b)
		if !ok || err1 != nil || err2 != nil || start < 1 || end < start {
			return nil, nil, fmt.Errorf("-lines %q: want start:end with 1 <= start <= end", *lineRange)
		}
		o.lines = &[2]int{start - 1, end - 1}
	}
	if flagSet.NArg() == 0 && o.write {
		return nil, nil, errors.New("cannot use -w with standard input")
	}
	if flagSet.NArg() == 0 && *check && o.stdinName == "" && o.lines == nil {
		return o, []string{"."}, nil
	}
	return o, flagSet.Args(), nil
}

func applyOverrides(cfg *config.Config, o *options, getenv func(string) string) error {
	o.splitLongLines = getenv("GOFUMPT_SPLIT_LONG_LINES") == "on"
	if o.fixedPoint == nil {
		if v := getenv("VXFMT_GOFUMPT_FIXED_POINT"); v != "" {
			b, err := strconv.ParseBool(v)
			if err != nil {
				return fmt.Errorf("VXFMT_GOFUMPT_FIXED_POINT: %w", err)
			}
			o.fixedPoint = &b
		}
	}
	if o.fixedPoint != nil {
		cfg.Settings.GoFumpt.FixedPoint = *o.fixedPoint
	}
	if o.simplify != nil {
		cfg.Settings.GoFmt.Simplify = o.simplify
	}
	if o.local != nil {
		cfg.Settings.GoImports.LocalPrefixes = []string{*o.local}
	}
	if o.tokenCheck != nil {
		cfg.Settings.GoFmt.TokenCheck = o.tokenCheck
	}
	return nil
}

func loadConfig(o *options, errOut io.Writer) (*config.Config, error) {
	cfg, used, err := chooseConfig(o, errOut)
	if err != nil {
		return nil, err
	}
	if o.explain {
		fmt.Fprintln(errOut, "vxfmt: config "+used)
	}
	if o.enable != "" {
		c := *cfg
		c.Enable = strings.Split(o.enable, ",")
		data := fmt.Sprintf("enable: [%s]\n", o.enable)
		if _, err := config.Parse([]byte(data)); err != nil {
			return nil, err
		}
		cfg = &c
	}
	if o.golangci {
		if cfg.Enabled(config.GoFumpt) && cfg.Settings.GoFumpt.ExtraRules {
			fmt.Fprintln(errOut, gofumptWarning)
		}
		cwd, err := os.Getwd()
		if err != nil {
			return nil, err
		}
		return cfg, golangciLocalModule(cfg, cwd)
	}
	return cfg, nil
}

func chooseConfig(o *options, errOut io.Writer) (*config.Config, string, error) {
	if o.noConfig {
		return config.Default(), "none (-no-config): gofmt", nil
	}
	if o.configPath != "" {
		sec, err := kitconfig.Open(o.configPath, "fmt", errOut)
		if err != nil {
			return nil, "", err
		}
		c, err := config.ParseSection(sec)
		return c, sec.String(), err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return nil, "", err
	}
	top := string(filepath.Separator)
	src, err := kitconfig.Resolve(cwd, top, "fmt", func() (string, error) { return kitconfig.Nearest(cwd, top, config.FileNames) }, errOut)
	if err != nil {
		return config.Default(), "none: gofmt", err
	}
	if !src.Found {
		return golangciFormatters(o, cwd, top)
	}
	c, err := config.ParseSection(src.Section)
	return c, src.Section.String(), err
}

func golangciFormatters(o *options, cwd, top string) (*config.Config, string, error) {
	path, err := kitconfig.Nearest(cwd, top, migrate.Names)
	if err != nil || path == "" {
		return config.Default(), "none: gofmt", err
	}
	o.golangci = true
	res, err := migrate.MigrateFmt(path)
	if err != nil {
		return nil, "", err
	}
	c, err := config.Parse([]byte(res.Config))
	if err != nil {
		return nil, "", err
	}
	c.Origin = path
	return c, "golangci-lint config, formatters read natively: " + path, nil
}

func pipeline(cfg *config.Config, proj *gomod.Project, src *gomod.Source, warn bool) (*format.Pipeline, error) {
	s := cfg.Settings
	p := &format.Pipeline{Warn: warn, Project: proj, Source: src, TokenCheck: s.GoFmt.TokenCheck == nil || *s.GoFmt.TokenCheck}
	if cfg.Enabled(config.GoFmt) {
		g := &format.GoFmt{Simplify: s.GoFmt.Simplify == nil || *s.GoFmt.Simplify}
		for _, r := range s.GoFmt.RewriteRules {
			rule := gofmt.RewriteRule(r.Pattern, r.Replacement)
			if cfg.Path != "" && rule.Err() != nil {
				return nil, fmt.Errorf("settings.gofmt.rewrite-rules: %w", rule.Err())
			}
			g.Rules = append(g.Rules, rule)
		}
		p.GoFmt = g
	}
	if cfg.Enabled(config.GoFumpt) {
		e := s.GoFumpt.Extra
		p.GoFumpt = &format.GoFumpt{LangVersion: s.GoFumpt.LangVersion, ModulePath: s.GoFumpt.ModulePath, IgnoreGoMod: s.GoFumpt.IgnoreGoMod, FixedPoint: s.GoFumpt.FixedPoint,
			Extra: gofumpt.Extra{GroupParams: e.GroupParams, ClotheReturns: e.ClotheReturns, BalanceCalls: e.BalanceCalls}}
	}
	if cfg.Enabled(config.GoImports) {
		p.GoImports = &format.GoImports{LocalPrefix: strings.Join(s.GoImports.LocalPrefixes, ",")}
	}
	if cfg.Enabled(config.Swaggo) {
		p.Swaggo = &format.Swaggo{LocalPrefix: strings.Join(s.GoImports.LocalPrefixes, ",")}
	}
	if cfg.Enabled(config.Gci) {
		sections := s.Gci.Sections
		yc := gciconfig.YamlConfig{
			Cfg: gciconfig.BoolConfig{NoInlineComments: s.Gci.NoInlineComments, NoPrefixComments: s.Gci.NoPrefixComments,
				CustomOrder: s.Gci.CustomOrder, NoLexOrder: s.Gci.NoLexOrder},
			SectionStrings: sections,
			ModPath:        s.Gci.LocalModule,
		}
		parsed, err := yc.Parse()
		if err != nil {
			return nil, &gciSectionsError{err}
		}
		if s.Gci.GolangciStandard {
			format.StandardSection(parsed, gomod.GolangciStdPackages())
		} else {
			format.StandardSection(parsed, gomod.CachedStdPackages(proj.Env.GOROOT, src.Index.Dir))
		}
		p.Gci = parsed
	}
	if cfg.Enabled(config.Golines) {
		p.Golines = golinesConfig(s.Golines)
	}
	return p, nil
}

func golinesConfig(g config.GolinesSettings) *lines.Config {
	c := lines.Default()
	if g.MaxLen != nil {
		c.MaxLen = *g.MaxLen
	}
	if g.TabLen != nil {
		c.TabLen = *g.TabLen
	}
	c.ShortenComment = g.ShortenComments
	if g.ReformatTags != nil {
		c.ReformatTags = *g.ReformatTags
	}
	if g.ChainSplitDots != nil {
		c.ChainSplitDots = *g.ChainSplitDots
	}
	return &c
}

func goEnv(getenv func(string) string) gomod.Env {
	file := goEnvFile(getenv)
	get := func(k string) string {
		if v := getenv(k); v != "" {
			return v
		}
		return file[k]
	}
	gopath := get("GOPATH")
	if gopath == "" {
		if home, err := os.UserHomeDir(); err == nil {
			gopath = filepath.Join(home, "go")
		}
	}
	modcache := get("GOMODCACHE")
	if modcache == "" && gopath != "" {
		modcache = filepath.Join(filepath.SplitList(gopath)[0], "pkg", "mod")
	}
	env := gomod.Env{
		GOROOT:     get("GOROOT"),
		GOMODCACHE: modcache,
		GOFLAGS:    get("GOFLAGS"),
		GOWORK:     get("GOWORK"),
		GOOS:       get("GOOS"),
		GOARCH:     get("GOARCH"),
		CgoEnabled: build.Default.CgoEnabled,
	}
	if env.GOROOT == "" {
		env.GOROOT = build.Default.GOROOT
	}
	if env.GOOS == "" {
		env.GOOS = runtime.GOOS
	}
	if env.GOARCH == "" {
		env.GOARCH = runtime.GOARCH
	}
	switch get("CGO_ENABLED") {
	case "0":
		env.CgoEnabled = false
	case "1":
		env.CgoEnabled = true
	}
	return env
}

func goEnvFile(getenv func(string) string) map[string]string {
	path := getenv("GOENV")
	if path == "" {
		dir, err := os.UserConfigDir()
		if err != nil {
			return nil
		}
		path = filepath.Join(dir, "go", "env")
	}
	if path == "off" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	m := map[string]string{}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		k, v, ok := strings.Cut(strings.TrimSpace(sc.Text()), "=")
		if ok && k != "" && !strings.HasPrefix(k, "#") {
			m[k] = v
		}
	}
	return m
}

type runner struct {
	o      *options
	cfg    *config.Config
	pipe   *format.Pipeline
	src    *gomod.Source
	cache  *cache.Cache
	out    io.Writer
	errOut io.Writer

	inflight *semaphore.Weighted

	cached, fast, slow, changed, failed atomic.Int64
}

const inflightBytes = 4 << 20

// DefaultMemory is vxfmt's collector target when neither GOGC nor a memory: section sets one; outside vxfmt lsp the default
// limit is a soft 64 MiB (128 MiB with goimports), or auto when that is smaller.
var DefaultMemory = memory.Config{GCPercent: 400}

const (
	softHeapBytes    = 64 << 20
	importIndexBytes = 64 << 20
)

func heapLimit(p *format.Pipeline) int64 {
	if p.GoImports != nil || p.Swaggo != nil {
		return softHeapBytes + importIndexBytes
	}
	return softHeapBytes
}

func (r *runner) hold(size int64) func() {
	n := min(max(size, 1), inflightBytes)
	_ = r.inflight.Acquire(context.Background(), n)
	return func() { r.inflight.Release(n) }
}

type result struct {
	text     []byte
	err      error
	changed  bool
	warnings []string
}

func warn(w io.Writer, msgs []string) {
	for _, m := range msgs {
		fmt.Fprintf(w, "level=warning msg=%s\n", strconv.Quote(m))
	}
}

func (r *runner) stdin(in io.Reader) error {
	src, err := io.ReadAll(in)
	if err != nil {
		return err
	}
	name := r.o.stdinName
	if name == "" {
		name = "<standard input>"
	}
	res, err := r.pipe.File(context.Background(), name, src, true, true)
	if err != nil {
		return err
	}
	warn(r.errOut, res.Warnings)
	res.Out = r.limit(src, res.Out)
	var buf bytes.Buffer
	changed := !bytes.Equal(src, res.Out)
	if r.o.mode == modePrint {
		buf.Write(res.Out)
	} else if changed {
		buf.WriteString(r.report(name, src, res.Out))
	}
	if _, err := r.out.Write(buf.Bytes()); err != nil {
		return err
	}
	if changed && r.failsOnChange() {
		return ErrChanged
	}
	return nil
}

func (r *runner) files(paths []string) error {
	if err := walk.Check(paths); err != nil {
		return err
	}
	excluded := r.excluder()
	explicit, skipped := map[string]bool{}, map[string]bool{}
	for _, p := range paths {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			explicit[p] = true
			skipped[p] = excluded != nil && excluded(filepath.ToSlash(filepath.Clean(p)))
		}
	}
	index, walked := map[string]int{}, 0
	type slot struct {
		path string
		res  result
	}
	var mu sync.Mutex
	var done []slot
	var walkErr error
	engine.RunFeed(func(emit func(string)) {
		walkErr = walk.Each(paths, excluded, func(f walk.File) {
			index[f.Path] = walked
			walked++
			emit(f.Path)
		})
	}, workerCount(r.o.workers, paths, explicit), func() *format.Checker { return &format.Checker{SplitLongLines: r.o.splitLongLines} }, func(c *format.Checker, path string) {
		var res result
		if skipped[path] {
			res = r.skip(path)
		} else {
			res = r.one(c, walk.File{Path: path, Explicit: explicit[path]})
		}
		mu.Lock()
		done = append(done, slot{path, res})
		mu.Unlock()
	})
	if walkErr != nil && walked == 0 {
		return walkErr
	}
	results := make([]result, walked)
	for _, d := range done {
		results[index[d.path]] = d.res
	}
	failed := walkErr != nil
	changed, fatal := false, false
	for _, res := range results {
		var pe *format.ParseError
		if errors.As(res.err, &pe) {
			if !fatal {
				terminated(r.errOut, "failed to process files: failed to parse file: "+pe.Error(), true)
			}
			fatal = true
			continue
		}
		if res.err != nil {
			printError(r.errOut, res.err)
			failed = true
			continue
		}
		warn(r.errOut, res.warnings)
		changed = changed || res.changed
		if len(res.text) > 0 {
			if _, err := r.out.Write(res.text); err != nil {
				return err
			}
		}
	}
	if walkErr != nil {
		fmt.Fprintln(r.errOut, walkErr)
	} else {
		for _, p := range r.cfg.UnusedPaths() {
			fmt.Fprintf(r.errOut, "vxfmt: warning: exclusions.paths: the pattern %q matches no file\n", p)
		}
	}
	if r.cache != nil && walkErr == nil {
		keep := func(p string) bool { _, ok := index[p]; return ok || !underAny(p, paths) }
		if err := r.cache.Save(keep); err != nil {
			fmt.Fprintln(r.errOut, "vxfmt: cache:", err)
		}
	}
	if r.o.stats {
		fmt.Fprintf(r.errOut, "files=%d cached=%d fast=%d reformatted=%d changed=%d failed=%d\n", len(results),
			r.cached.Load(), r.fast.Load(), r.slow.Load(), r.changed.Load(), r.failed.Load())
	}
	switch {
	case fatal:
		return ErrFatal
	case failed:
		return ErrFailed
	case changed && r.failsOnChange():
		return ErrChanged
	}
	return nil
}

func workerCount(workers int, paths []string, explicit map[string]bool) int {
	if len(paths) == 1 && explicit[paths[0]] {
		return 1
	}
	return workers
}

func (r *runner) excluder() func(string) bool {
	if !r.cfg.HasPaths() {
		return nil
	}
	cwd, err := os.Getwd()
	if err != nil {
		return r.cfg.Excluded
	}
	base := cwd
	if file := cmp.Or(r.cfg.Path, r.cfg.Origin); file != "" {
		if abs, err := filepath.Abs(file); err == nil {
			base = filepath.Dir(abs)
		}
	}
	return func(p string) bool {
		if base == cwd && p != ".." && !strings.HasPrefix(p, "../") && !filepath.IsAbs(p) {
			return r.cfg.Excluded(p)
		}
		abs := filepath.FromSlash(p)
		if !filepath.IsAbs(abs) {
			abs = filepath.Join(cwd, abs)
		}
		rel, err := filepath.Rel(base, abs)
		if err != nil {
			return r.cfg.Excluded(p)
		}
		return r.cfg.Excluded(filepath.ToSlash(rel))
	}
}

func underAny(p string, roots []string) bool {
	for _, root := range roots {
		if p == root || strings.HasPrefix(p, strings.TrimSuffix(root, string(filepath.Separator))+string(filepath.Separator)) || root == "." && !filepath.IsAbs(p) {
			return true
		}
	}
	return false
}

var fileSpan = debug.NewSpan("fmt.file")

func (r *runner) configured() bool {
	return r.cfg.Path != "" || r.cfg.Origin != ""
}

func (r *runner) skip(path string) result {
	debug.Event("fmt.skip", path, "excluded path")
	if r.o.mode != modePrint {
		return result{}
	}
	src, err := os.ReadFile(path)
	if err != nil {
		r.failed.Add(1)
		return result{err: err}
	}
	return result{text: src}
}

func (r *runner) one(c *format.Checker, f walk.File) result {
	defer fileSpan.Start()()
	named := f.Explicit && !r.configured()
	info, err := os.Stat(f.Path)
	if err != nil {
		r.failed.Add(1)
		return result{err: err}
	}
	if r.cache != nil && r.o.mode != modePrint {
		if res, ok := r.known(f.Path, r.cache.Stat(f.Path, info, f.Explicit)); ok {
			debug.Event("fmt.cache", f.Path, "stat hit")
			return res
		}
	}
	defer r.hold(info.Size())()
	src, err := c.ReadFile(f.Path, info.Size())
	if err != nil {
		r.failed.Add(1)
		return result{err: err}
	}
	head := &header{path: f.Path, src: src}
	if !named && r.cfg.Exclusions.Generated != "disable" && head.read().Generated(r.cfg.Exclusions.Generated) {
		debug.Event("fmt.skip", f.Path, "generated")
		if f.Explicit && r.o.mode == modePrint {
			return result{text: src}
		}
		return result{}
	}
	var key cache.Key
	if r.cache != nil {
		key = r.cache.ContentKey(r.modHash(f.Path), src)
		if r.o.mode != modePrint {
			if res, ok := r.known(f.Path, r.cache.Content(f.Path, info, key, f.Explicit)); ok {
				debug.Event("fmt.cache", f.Path, "content hit")
				return res
			}
		}
	}
	res, err := r.pipe.FileWith(context.Background(), c, f.Path, src, f.Explicit, false)
	if err != nil {
		r.failed.Add(1)
		return result{err: err}
	}
	if r.o.lines != nil {
		res.Out = r.limit(src, res.Out)
		res.Changed = !bytes.Equal(src, res.Out)
	}
	if res.Fast {
		r.fast.Add(1)
	} else {
		r.slow.Add(1)
	}
	if !res.Changed {
		if r.cache != nil && r.o.lines == nil && len(res.Warnings) == 0 {
			r.cache.Put(f.Path, info, key, res.Local, scope(f, head))
		}
		if r.o.mode == modePrint {
			return result{text: bytes.Clone(src), warnings: res.Warnings}
		}
		return result{warnings: res.Warnings}
	}
	r.changed.Add(1)
	if r.cache != nil {
		if r.listsOnly() && r.o.lines == nil {
			r.cache.PutUnformatted(f.Path, info, key, res.Local, scope(f, head))
		} else {
			r.cache.Forget(f.Path)
		}
	}
	if r.o.mode == modePrint {
		return result{text: res.Out, changed: true, warnings: res.Warnings}
	}
	text := []byte(r.report(f.Path, src, res.Out))
	if r.o.write {
		if err := writeFile(f.Path, src, res.Out, info.Mode().Perm(), r.errOut); err != nil {
			r.failed.Add(1)
			return result{err: err}
		}
		if abs, err := filepath.Abs(f.Path); err == nil {
			r.src.Siblings().Forget(filepath.Dir(abs))
		}
		if r.cache != nil {
			r.cache.ForgetDir(f.Path)
		}
	}
	return result{text: text, changed: true, warnings: res.Warnings}
}

func (r *runner) report(path string, src, out []byte) string {
	var b strings.Builder
	if r.o.list || r.o.mode == modeCheck {
		b.WriteString(path + "\n")
	}
	if r.o.diff {
		name := filepath.ToSlash(path)
		b.Write(diff.Diff(name+".orig", src, name, out))
	}
	return b.String()
}

func (r *runner) failsOnChange() bool {
	return r.o.diff || r.o.mode == modeCheck
}

type header struct {
	path string
	src  []byte
	h    walk.Header
	done bool
}

func (h *header) read() walk.Header {
	if !h.done {
		h.h, h.done = walk.Inspect(h.path, h.src), true
	}
	return h.h
}

func scope(f walk.File, head *header) cache.Scope {
	switch {
	case !head.read().Generated("lax"):
		return cache.Any
	case f.Explicit:
		return cache.Named
	}
	return cache.Walked
}

func (r *runner) listsOnly() bool {
	return !r.o.write && !r.o.diff && (r.o.list || r.o.mode == modeCheck)
}

func (r *runner) known(path string, v cache.Verdict) (result, bool) {
	switch {
	case v == cache.Clean:
		r.cached.Add(1)
		return result{}, true
	case v == cache.Unformatted && r.listsOnly() && r.o.lines == nil:
		r.cached.Add(1)
		r.changed.Add(1)
		return result{text: []byte(path + "\n"), changed: true}, true
	}
	return result{}, false
}

func (r *runner) limit(src, out []byte) []byte {
	if r.o.lines == nil {
		return out
	}
	return edit.Apply(src, edit.Within(edit.Lines(src, out), r.o.lines[0], r.o.lines[1]))
}

func (r *runner) modHash(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return ""
	}
	if gm := r.pipe.Project.ModFor(filepath.Dir(abs)); gm != nil {
		return gm.Hash
	}
	return ""
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func printError(w io.Writer, err error) {
	var list scanner.ErrorList
	if errors.As(err, &list) {
		scanner.PrintError(w, list)
		return
	}
	fmt.Fprintln(w, err)
}
