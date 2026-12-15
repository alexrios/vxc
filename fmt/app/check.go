package app

import (
	"bytes"
	"context"
	"errors"
	"go/build"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	gofumpt "mvdan.cc/gofumpt/format"

	"github.com/versatile-sh/vxc/fmt/cache"
	"github.com/versatile-sh/vxc/fmt/config"
	"github.com/versatile-sh/vxc/fmt/format"
	"github.com/versatile-sh/vxc/fmt/gomod"
	"github.com/versatile-sh/vxc/fmt/internal/diff"
	"github.com/versatile-sh/vxc/fmt/migrate"
	"github.com/versatile-sh/vxc/fmt/walk"
	"github.com/versatile-sh/vxc/kit/engine"
	"github.com/versatile-sh/vxc/kit/port"
)

const unformattedMessage = "File is not properly formatted"

// AnalyzerError is a formatter golangci-lint run cannot create from its settings: Text is the line it logs before it
// exits with ExitStatus.
type AnalyzerError struct{ Text string }

// Error returns Text.
func (e *AnalyzerError) Error() string { return e.Text }

// ExitStatus is golangci-lint's exit status for a formatter it cannot create.
func (e *AnalyzerError) ExitStatus() int { return 3 }

// Check returns one finding per change the golangci-lint formatter name alone would make to each Go file under root,
// placed as golangci-lint does, skipping generated files by the linters.exclusions.generated mode generated.
func Check(root, golangci, name, generated string) ([]port.Finding, error) {
	return CheckMany(root, golangci, []string{name}, generated)
}

type checkEntry struct {
	name     string
	pipe     *format.Pipeline
	fumpt    *gofumpt.Options
	ruleErr  error
	clean    *cache.Cache
	probe    bool
	found    []port.Finding
	failures map[string]error
	broken   map[string]bool
}

type fileCheckOutcome struct {
	findings []port.Finding
	err      error
}

// CheckMany returns the findings of each enabled golangci-lint formatter in names under root, in names order, sharing
// one config migration, module load, directory walk, build-tag match, stat, and file read across all formatters.
func CheckMany(root, golangci string, names []string, generated string) ([]port.Finding, error) {
	if len(names) == 0 {
		return nil, nil
	}
	res, err := migrate.Migrate(golangci)
	if err != nil {
		return nil, err
	}
	if res.Config == "" {
		return nil, nil
	}
	baseCfg, err := config.Parse([]byte(res.Config))
	if err != nil {
		return nil, err
	}
	enabled := make([]string, 0, len(names))
	for _, name := range names {
		if baseCfg.Enabled(name) && !slices.Contains(enabled, name) {
			enabled = append(enabled, name)
		}
	}
	if len(enabled) == 0 {
		return nil, nil
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	base, err := filepath.Abs(filepath.Dir(golangci))
	if err != nil {
		return nil, err
	}
	proj, err := gomod.Load(goEnv(os.Getenv), absRoot)
	if err != nil {
		return nil, err
	}
	cacheDir := checkCacheDir(os.Getenv)
	base = formatterBase(res.RelativePathMode, base, absRoot, proj)
	entries, err := buildCheckEntries(res, absRoot, proj, cacheDir, enabled, generated)
	if err != nil {
		return nil, err
	}
	walked := map[string]bool{}
	var mu sync.Mutex
	var walkErr error
	var anyFile atomic.Bool
	stopEarly := entries[0].ruleErr != nil
	baseCtxt := buildContext(res.BuildTags)
	packages := &packageFiles{root: absRoot, modules: map[string]bool{}, cgo: proj.Env.CgoEnabled, ctxt: baseCtxt}
	type checkWorker struct {
		checker  format.Checker
		ctxt     build.Context
		pending  []int
		outcomes []fileCheckOutcome
	}
	engine.RunFeed(func(emit func(string)) {
		walkErr = walkCheck([]string{absRoot}, func(p string) bool {
			if res.NoTests && strings.HasSuffix(p, "_test.go") || !packages.inRootModule(p) {
				return true
			}
			return stopEarly && anyFile.Load()
		}, func(f walk.File) {
			emit(f.Path)
		})
	}, runtime.GOMAXPROCS(0), func() *checkWorker {
		return &checkWorker{
			ctxt:     baseCtxt,
			pending:  make([]int, 0, len(entries)),
			outcomes: make([]fileCheckOutcome, len(entries)),
		}
	}, func(w *checkWorker, path string) {
		if !packages.matchesFile(&w.ctxt, path) {
			return
		}
		anyFile.Store(true)
		if stopEarly {
			return
		}
		rel, err := filepath.Rel(base, path)
		excluded := err == nil && baseCfg.Excluded(filepath.ToSlash(rel))
		src, hasErr := checkFileMany(entries, proj, &w.checker, generated, path, excluded, &w.pending, w.outcomes)
		var syntaxErr bool
		if hasErr {
			if src != nil {
				_, perr := parser.ParseFile(token.NewFileSet(), path, src, parser.SkipObjectResolution)
				syntaxErr = perr != nil
			} else {
				syntaxErr = isSyntaxError(path, errors.New("check failed"))
			}
		}
		mu.Lock()
		defer mu.Unlock()
		walked[path] = true
		for i, o := range w.outcomes {
			switch {
			case o.err != nil && syntaxErr:
				entries[i].broken[filepath.Dir(path)] = true
			case o.err != nil:
				entries[i].failures[path] = o.err
			case len(o.findings) > 0:
				entries[i].found = append(entries[i].found, o.findings...)
			}
		}
	})
	if walkErr != nil {
		return nil, walkErr
	}
	for i := range entries {
		e := &entries[i]
		if e.ruleErr != nil && anyFile.Load() {
			return nil, runnerError(e.name, e.ruleErr)
		}
		var first string
		for path := range e.failures {
			if !e.broken[filepath.Dir(path)] && (first == "" || path < first) {
				first = path
			}
		}
		if first != "" {
			return nil, runnerError(e.name, e.failures[first])
		}
	}
	keep := func(p string) bool { return walked[p] || !strings.HasPrefix(p, absRoot+string(filepath.Separator)) }
	var out []port.Finding
	for i := range entries {
		e := &entries[i]
		if e.clean != nil {
			_ = e.clean.Save(keep)
		}
		e.found = slices.DeleteFunc(e.found, func(f port.Finding) bool { return e.broken[filepath.Dir(f.Pos.Filename)] })
		slices.SortStableFunc(e.found, func(a, b port.Finding) int {
			if c := strings.Compare(a.Pos.Filename, b.Pos.Filename); c != 0 {
				return c
			}
			return a.Pos.Line - b.Pos.Line
		})
		out = append(out, e.found...)
	}
	return out, nil
}

func buildCheckEntries(res *migrate.Result, absRoot string, proj *gomod.Project, cacheDir string, enabled []string, generated string) ([]checkEntry, error) {
	idx := &gomod.Index{Dir: cacheDir}
	src := &gomod.Source{Project: proj, Index: idx}
	entries := make([]checkEntry, 0, len(enabled))
	for _, name := range enabled {
		cfg, err := config.Parse([]byte(res.Config))
		if err != nil {
			return nil, err
		}
		cfg.Enable = []string{name}
		if err := golangciLocalModule(cfg, absRoot); err != nil {
			return nil, err
		}
		if name == config.GoFumpt {
			if cfg.Settings.GoFumpt.LangVersion, _ = langVersion(absRoot, res.RunGo); cfg.Settings.GoFumpt.LangVersion != "" {
				cfg.Settings.GoFumpt.LangVersion = "go" + strings.TrimPrefix(cfg.Settings.GoFumpt.LangVersion, "go")
			}
		}
		pipe, err := pipeline(cfg, proj, src, false)
		if gse := (*gciSectionsError)(nil); errors.As(err, &gse) {
			return nil, &AnalyzerError{Text: `level=error msg="[linter] ` + name + `: create analyzer: ` + gse.err.Error() + `"`}
		}
		if err != nil {
			return nil, err
		}
		ruleErr := rewriteError(pipe)
		if pipe.Swaggo != nil {
			pipe.Swaggo.InPlace = true
		}
		var fumpt *gofumpt.Options
		if name == config.GoFumpt {
			g := cfg.Settings.GoFumpt
			fumpt = &gofumpt.Options{LangVersion: g.LangVersion, ModulePath: g.ModulePath,
				Extra: gofumpt.Extra{GroupParams: g.Extra.GroupParams, ClotheReturns: g.Extra.ClotheReturns, BalanceCalls: g.Extra.BalanceCalls}}
		}
		var clean *cache.Cache
		if cacheDir != "" {
			clean = cache.Open(cacheDir, strings.Join([]string{"check", Version, Pins, runtime.Version(), name, generated, cfg.Hash(), proj.Hash, proj.Env.GOOS, proj.Env.GOARCH}, "\x00"), checkNow)
		}
		entries = append(entries, checkEntry{
			name:     name,
			pipe:     pipe,
			fumpt:    fumpt,
			ruleErr:  ruleErr,
			clean:    clean,
			probe:    name == config.Gci || name == config.Golines,
			failures: map[string]error{},
			broken:   map[string]bool{},
		})
	}
	return entries, nil
}

func checkCacheDir(getenv func(string) string) string {
	if dir := getenv("VXFMT_CACHE"); dir != "" {
		return dir
	}
	if dir := getenv("VXC_CACHE_DIR"); dir != "" {
		return filepath.Join(dir, "fmt")
	}
	if dir, err := os.UserCacheDir(); err == nil {
		return filepath.Join(dir, "vxc", "fmt")
	}
	return ""
}

func rewriteError(pipe *format.Pipeline) error {
	if pipe.GoFmt == nil {
		return nil
	}
	for _, r := range pipe.GoFmt.Rules {
		if err := r.Err(); err != nil {
			return err
		}
	}
	return nil
}

func runnerError(name string, err error) *AnalyzerError {
	cause := name + ": error while running " + name + ": " + err.Error()
	return &AnalyzerError{Text: "level=warning msg=" + strconv.Quote("[runner] Can't run linter goanalysis_metalinter: "+cause) + "\n" +
		"level=error msg=" + strconv.Quote("Running error: can't run linter goanalysis_metalinter\n"+cause)}
}

func formatterBase(mode, base, root string, proj *gomod.Project) string {
	switch mode {
	case "wd":
		if wd, err := os.Getwd(); err == nil {
			return wd
		}
	case "gomod":
		if mod := proj.ModFor(root); mod != nil {
			return mod.Dir
		}
	case "gitroot":
		for d := base; ; d = filepath.Dir(d) {
			if _, err := os.Stat(filepath.Join(d, ".git")); err == nil {
				return d
			}
			if d == filepath.Dir(d) {
				break
			}
		}
	}
	return base
}

type packageFiles struct {
	root    string
	modules map[string]bool
	cgo     bool
	ctxt    build.Context
}

func (p *packageFiles) contains(path string) bool {
	return p.inRootModule(path) && p.matchesFile(&p.ctxt, path)
}

func (p *packageFiles) inRootModule(path string) bool {
	for dir := filepath.Dir(path); dir != p.root && len(dir) > len(p.root); dir = filepath.Dir(dir) {
		if strings.HasPrefix(filepath.Base(dir), "_") || p.module(dir) {
			return false
		}
	}
	return true
}

func (p *packageFiles) matchesFile(ctxt *build.Context, path string) bool {
	if ok, err := ctxt.MatchFile(filepath.Dir(path), filepath.Base(path)); err != nil || !ok {
		return false
	}
	if !p.cgo && importsC(path) {
		return false
	}
	return true
}

func buildContext(tags []string) build.Context {
	ctxt := build.Default
	ctxt.BuildTags = slices.Concat(ctxt.BuildTags, tags)
	return ctxt
}

func importsC(path string) bool {
	f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly|parser.SkipObjectResolution)
	if err != nil {
		return false
	}
	for _, im := range f.Imports {
		if im.Path.Value == `"C"` {
			return true
		}
	}
	return false
}

func (p *packageFiles) module(dir string) bool {
	has, ok := p.modules[dir]
	if !ok {
		_, err := os.Stat(filepath.Join(dir, "go.mod"))
		has = err == nil
		p.modules[dir] = has
	}
	return has
}

func outputOf(r format.Result, src []byte) []byte {
	if r.Changed {
		return r.Out
	}
	return src
}

func isSyntaxError(path string, err error) bool {
	if err == nil {
		return false
	}
	src, rerr := os.ReadFile(filepath.Clean(path))
	if rerr != nil {
		return false
	}
	_, perr := parser.ParseFile(token.NewFileSet(), path, src, parser.SkipObjectResolution)
	return perr != nil
}

var (
	walkCheck     = walk.EachLinked
	readCheckFile = (*format.Checker).ReadFile
	checkNow      = time.Now
)

func checkFileMany(entries []checkEntry, proj *gomod.Project, c *format.Checker, generated, path string, excluded bool, pending *[]int, outcomes []fileCheckOutcome) ([]byte, bool) {
	clear(outcomes)
	needStat := false
	for i := range entries {
		e := &entries[i]
		if e.ruleErr == nil && (!excluded || e.probe) {
			needStat = true
			break
		}
	}
	if !needStat {
		return nil, false
	}
	info, err := os.Stat(path)
	if err != nil {
		for i := range entries {
			e := &entries[i]
			if e.ruleErr == nil && (!excluded || e.probe) {
				outcomes[i].err = err
			}
		}
		return nil, true
	}
	p := (*pending)[:0]
	for i := range entries {
		e := &entries[i]
		if e.ruleErr != nil || (excluded && !e.probe) {
			continue
		}
		if e.clean != nil {
			switch v, lines := e.clean.StatLines(path, info, false); v {
			case cache.Clean:
				continue
			case cache.Unformatted:
				if !excluded && len(lines) > 0 {
					outcomes[i].findings = findingsFor(path, e.name, lines)
					continue
				}
			}
		}
		p = append(p, i)
	}
	*pending = p
	if len(p) == 0 {
		return nil, false
	}
	readChecker := c
	if len(p) == 1 && entries[p[0]].name == config.Swaggo {
		readChecker = nil
	}
	src, err := readCheckFile(readChecker, path, info.Size())
	if err != nil {
		for _, idx := range p {
			outcomes[idx].err = err
		}
		return nil, true
	}
	mHash := modHash(proj, path)
	var genChecked, isGen bool
	var hasErr bool
	for _, idx := range p {
		e := &entries[idx]
		var key cache.Key
		if e.clean != nil {
			key = e.clean.ContentKey(mHash, src)
			switch v, lines := e.clean.ContentLines(path, info, key, false); v {
			case cache.Clean:
				continue
			case cache.Unformatted:
				if !excluded && len(lines) > 0 {
					outcomes[idx].findings = findingsFor(path, e.name, lines)
					continue
				}
			}
		}
		checker := c
		if e.name == config.Swaggo {
			checker = nil
		}
		gen := excluded
		if !gen {
			if !genChecked {
				isGen = walk.Generated(generated, path, src)
				genChecked = true
			}
			gen = isGen
		}
		if gen {
			if e.probe {
				if _, _, err := formatFile(e.pipe, e.fumpt, checker, path, src); err != nil {
					outcomes[idx].err = err
					hasErr = true
					continue
				}
			}
			if e.clean != nil && !excluded {
				e.clean.Put(path, info, key, true, cache.Any)
			}
			continue
		}
		var originalLines int
		if e.name == config.Swaggo {
			originalLines = bytes.Count(bytes.TrimSuffix(src, []byte("\n")), []byte("\n")) + 1
		}
		after, local, err := formatFile(e.pipe, e.fumpt, checker, path, src)
		if err != nil {
			outcomes[idx].err = err
			hasErr = true
			continue
		}
		if bytes.Equal(src, after) {
			if e.clean != nil {
				e.clean.Put(path, info, key, local, cache.Any)
			}
			continue
		}
		lines := startLines(diff.Diff("a", src, "b", after))
		if originalLines != 0 {
			for i, line := range lines {
				lines[i] = min(line, originalLines)
			}
		}
		if e.clean != nil {
			if len(lines) > 0 {
				e.clean.PutUnformattedLines(path, info, key, local, cache.Any, lines)
			} else {
				e.clean.Forget(path)
			}
		}
		outcomes[idx].findings = findingsFor(path, e.name, lines)
	}
	return src, hasErr
}

func findingsFor(path, name string, lines []int) []port.Finding {
	out := make([]port.Finding, len(lines))
	for i, line := range lines {
		out[i] = port.Finding{Pos: token.Position{Filename: path, Line: line, Column: 1}, Rule: name, Message: unformattedMessage}
	}
	return out
}

var formatFile = formatted

func formatted(pipe *format.Pipeline, fumpt *gofumpt.Options, c *format.Checker, path string, src []byte) ([]byte, bool, error) {
	if fumpt != nil {
		out, err := gofumpt.Source(src, *fumpt)
		return out, true, err
	}
	res, err := pipe.FileWith(context.Background(), c, path, src, false, false)
	if err != nil {
		return nil, false, err
	}
	return outputOf(res, src), res.Local, nil
}

func modHash(proj *gomod.Project, path string) string {
	if gm := proj.ModFor(filepath.Dir(path)); gm != nil {
		return gm.Hash
	}
	return ""
}

type chunk struct{ old, deleted, new, added int }

func chunksOf(unified []byte) []chunk {
	var out []chunk
	_, body, ok := strings.Cut(string(unified), "\n@@ -")
	for ok {
		var hunk, rest string
		hunk, body, _ = strings.Cut(body, "\n")
		start, after, _ := strings.Cut(hunk, ",")
		_, after, _ = strings.Cut(after, " +")
		newStart, _, _ := strings.Cut(after, ",")
		o, _ := strconv.Atoi(start)
		n, _ := strconv.Atoi(newStart)
		rest, body, ok = strings.Cut(body, "\n@@ -")
		var open *chunk
		for _, l := range strings.Split(rest, "\n") {
			switch {
			case strings.HasPrefix(l, "-"), strings.HasPrefix(l, "+"):
				if open == nil {
					out = append(out, chunk{old: o, new: n})
					open = &out[len(out)-1]
				}
				if l[0] == '-' {
					open.deleted++
					o++
				} else {
					open.added++
					n++
				}
			case strings.HasPrefix(l, " "):
				open = nil
				o++
				n++
			}
		}
	}
	return out
}

func startLines(unified []byte) []int {
	var out []int
	for _, c := range chunksOf(unified) {
		if c.deleted == 0 {
			out = append(out, max(c.old-1, 1))
		} else {
			out = append(out, c.old)
		}
	}
	return out
}
