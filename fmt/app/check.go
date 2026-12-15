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
	res, err := migrate.Migrate(golangci)
	if err != nil {
		return nil, err
	}
	if res.Config == "" {
		return nil, nil
	}
	cfg, err := config.Parse([]byte(res.Config))
	if err != nil {
		return nil, err
	}
	if !cfg.Enabled(name) {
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
	idx := &gomod.Index{Dir: cacheDir}
	src := &gomod.Source{Project: proj, Index: idx}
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
		clean = cache.Open(cacheDir, strings.Join([]string{"check", Version, Pins, runtime.Version(), name, generated, cfg.Hash(), proj.Hash, proj.Env.GOOS, proj.Env.GOARCH}, "\x00"), time.Now)
	}
	walked := map[string]bool{}
	var mu sync.Mutex
	var found []port.Finding
	failures := map[string]error{}
	broken := map[string]bool{}
	var walkErr error
	var anyFile atomic.Bool
	baseCtxt := buildContext(res.BuildTags)
	packages := &packageFiles{root: absRoot, modules: map[string]bool{}, cgo: proj.Env.CgoEnabled, ctxt: baseCtxt}
	type checkWorker struct {
		checker format.Checker
		ctxt    build.Context
	}
	engine.RunFeed(func(emit func(string)) {
		walkErr = walk.EachLinked([]string{absRoot}, func(p string) bool {
			if res.NoTests && strings.HasSuffix(p, "_test.go") || !packages.inRootModule(p) {
				return true
			}
			return ruleErr != nil && anyFile.Load()
		}, func(f walk.File) {
			emit(f.Path)
		})
	}, runtime.GOMAXPROCS(0), func() *checkWorker { return &checkWorker{ctxt: baseCtxt} }, func(w *checkWorker, path string) {
		if !packages.matchesFile(&w.ctxt, path) {
			return
		}
		anyFile.Store(true)
		if ruleErr != nil {
			return
		}
		rel, err := filepath.Rel(base, path)
		excluded := err == nil && cfg.Excluded(filepath.ToSlash(rel))
		fs, err := checkFile(pipe, fumpt, clean, &w.checker, generated, path, name, excluded)
		mu.Lock()
		defer mu.Unlock()
		walked[path] = true
		switch {
		case isSyntaxError(path, err):
			broken[filepath.Dir(path)] = true
		case err != nil:
			failures[path] = err
		default:
			found = append(found, fs...)
		}
	})
	if walkErr != nil {
		return nil, walkErr
	}
	if ruleErr != nil && anyFile.Load() {
		return nil, runnerError(name, ruleErr)
	}
	var first string
	for path := range failures {
		if !broken[filepath.Dir(path)] && (first == "" || path < first) {
			first = path
		}
	}
	if first != "" {
		return nil, runnerError(name, failures[first])
	}
	if clean != nil {
		_ = clean.Save(func(p string) bool { return walked[p] || !strings.HasPrefix(p, absRoot+string(filepath.Separator)) })
	}
	found = slices.DeleteFunc(found, func(f port.Finding) bool { return broken[filepath.Dir(f.Pos.Filename)] })
	slices.SortStableFunc(found, func(a, b port.Finding) int {
		if c := strings.Compare(a.Pos.Filename, b.Pos.Filename); c != 0 {
			return c
		}
		return a.Pos.Line - b.Pos.Line
	})
	return found, nil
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

func checkFile(pipe *format.Pipeline, fumpt *gofumpt.Options, clean *cache.Cache, c *format.Checker, generated, path, name string, excluded bool) ([]port.Finding, error) {
	probe := name == config.Gci || name == config.Golines
	if excluded && !probe {
		return nil, nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if clean != nil {
		switch v, lines := clean.StatLines(path, info, false); v {
		case cache.Clean:
			return nil, nil
		case cache.Unformatted:
			if !excluded && len(lines) > 0 {
				return findingsFor(path, name, lines), nil
			}
		}
	}
	if name == config.Swaggo {
		c = nil
	}
	src, err := c.ReadFile(path, info.Size())
	if err != nil {
		return nil, err
	}
	var key cache.Key
	if clean != nil {
		key = clean.ContentKey(modHash(pipe, path), src)
		switch v, lines := clean.ContentLines(path, info, key, false); v {
		case cache.Clean:
			return nil, nil
		case cache.Unformatted:
			if !excluded && len(lines) > 0 {
				return findingsFor(path, name, lines), nil
			}
		}
	}
	if excluded || walk.Generated(generated, path, src) {
		if probe {
			if _, _, err := formatFile(pipe, fumpt, c, path, src); err != nil {
				return nil, err
			}
		}
		if clean != nil && !excluded {
			clean.Put(path, info, key, true, cache.Any)
		}
		return nil, nil
	}
	var originalLines int
	if name == config.Swaggo {
		originalLines = bytes.Count(bytes.TrimSuffix(src, []byte("\n")), []byte("\n")) + 1
	}
	after, local, err := formatFile(pipe, fumpt, c, path, src)
	if err != nil {
		return nil, err
	}
	if bytes.Equal(src, after) {
		if clean != nil {
			clean.Put(path, info, key, local, cache.Any)
		}
		return nil, nil
	}
	lines := startLines(diff.Diff("a", src, "b", after))
	if originalLines != 0 {
		for i, line := range lines {
			lines[i] = min(line, originalLines)
		}
	}
	if clean != nil {
		if len(lines) > 0 {
			clean.PutUnformattedLines(path, info, key, local, cache.Any, lines)
		} else {
			clean.Forget(path)
		}
	}
	return findingsFor(path, name, lines), nil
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

func modHash(pipe *format.Pipeline, path string) string {
	if gm := pipe.Project.ModFor(filepath.Dir(path)); gm != nil {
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
