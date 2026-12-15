package app

import (
	"bytes"
	"cmp"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	gofumpt "mvdan.cc/gofumpt/format"

	"github.com/versatile-sh/vxc/fmt/config"
	"github.com/versatile-sh/vxc/fmt/format"
	"github.com/versatile-sh/vxc/fmt/gomod"
	"github.com/versatile-sh/vxc/fmt/migrate"
	"github.com/versatile-sh/vxc/fmt/walk"
	"github.com/versatile-sh/vxc/kit/atomicfile"
	kitdiff "github.com/versatile-sh/vxc/kit/diff"
	"github.com/versatile-sh/vxc/kit/engine"
)

// FormatFixResult reports the files modified by FormatFix and the unified diff when diffOnly is set.
type FormatFixResult struct {
	Changed []string
	Diff    []byte
}

type formatFixStep struct {
	name    string
	pipe    *format.Pipeline
	fumpt   *gofumpt.Options
	ruleErr error
}

type formatFixChange struct {
	path string
	orig []byte
	out  []byte
	perm os.FileMode
}

type formatFixFailure struct {
	name string
	err  error
}

// FormatFix applies enabled golangci-lint formatters in order under root, writing files atomically or returning a diff.
func FormatFix(root, golangci string, names []string, generated string, diffOnly bool) (FormatFixResult, error) {
	if golangci == "" || len(names) == 0 {
		return FormatFixResult{}, nil
	}
	res, err := migrate.Migrate(golangci)
	if err != nil {
		return FormatFixResult{}, err
	}
	if res.Config == "" {
		return FormatFixResult{}, nil
	}
	baseCfg, err := config.Parse([]byte(res.Config))
	if err != nil {
		return FormatFixResult{}, err
	}
	var enabled []string
	for _, name := range names {
		if baseCfg.Enabled(name) && !slices.Contains(enabled, name) {
			enabled = append(enabled, name)
		}
	}
	if len(enabled) == 0 {
		return FormatFixResult{}, nil
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return FormatFixResult{}, err
	}
	base, err := filepath.Abs(filepath.Dir(golangci))
	if err != nil {
		return FormatFixResult{}, err
	}
	proj, err := gomod.Load(goEnv(os.Getenv), absRoot)
	if err != nil {
		return FormatFixResult{}, err
	}
	cacheDir := os.Getenv("VXFMT_CACHE")
	if dir, err := os.UserCacheDir(); cacheDir == "" && err == nil {
		cacheDir = filepath.Join(dir, "vxc", "fmt")
	}
	base = formatterBase(res.RelativePathMode, base, absRoot, proj)
	idx := &gomod.Index{Dir: cacheDir}
	src := &gomod.Source{Project: proj, Index: idx}

	steps := make([]formatFixStep, 0, len(enabled))
	var firstRuleErr *formatFixFailure
	for _, name := range enabled {
		cfg, err := config.Parse([]byte(res.Config))
		if err != nil {
			return FormatFixResult{}, err
		}
		cfg.Enable = []string{name}
		if err := golangciLocalModule(cfg, absRoot); err != nil {
			return FormatFixResult{}, err
		}
		if name == config.GoFumpt {
			if cfg.Settings.GoFumpt.LangVersion, _ = langVersion(absRoot, res.RunGo); cfg.Settings.GoFumpt.LangVersion != "" {
				cfg.Settings.GoFumpt.LangVersion = "go" + strings.TrimPrefix(cfg.Settings.GoFumpt.LangVersion, "go")
			}
		}
		pipe, err := pipeline(cfg, proj, src, false)
		if gse := (*gciSectionsError)(nil); errors.As(err, &gse) {
			return FormatFixResult{}, &AnalyzerError{Text: `level=error msg="[linter] ` + name + `: create analyzer: ` + gse.err.Error() + `"`}
		}
		if err != nil {
			return FormatFixResult{}, err
		}
		ruleErr := rewriteError(pipe)
		if ruleErr != nil && firstRuleErr == nil {
			firstRuleErr = &formatFixFailure{name: name, err: ruleErr}
		}
		if pipe.Swaggo != nil {
			pipe.Swaggo.InPlace = true
		}
		var fumpt *gofumpt.Options
		if name == config.GoFumpt {
			g := cfg.Settings.GoFumpt
			fumpt = &gofumpt.Options{
				LangVersion: g.LangVersion,
				ModulePath:  g.ModulePath,
				Extra: gofumpt.Extra{
					GroupParams:   g.Extra.GroupParams,
					ClotheReturns: g.Extra.ClotheReturns,
					BalanceCalls:  g.Extra.BalanceCalls,
				},
			}
		}
		steps = append(steps, formatFixStep{name: name, pipe: pipe, fumpt: fumpt, ruleErr: ruleErr})
	}

	var mu sync.Mutex
	var changes []formatFixChange
	failures := map[string]formatFixFailure{}
	broken := map[string]bool{}
	var walkErr error
	var anyFile bool
	engine.RunFeed(func(emit func(string)) {
		packages := &packageFiles{root: absRoot, modules: map[string]bool{}, cgo: proj.Env.CgoEnabled, ctxt: buildContext(res.BuildTags)}
		walkErr = walk.EachLinked([]string{absRoot}, func(p string) bool {
			if res.NoTests && strings.HasSuffix(p, "_test.go") || !packages.contains(p) {
				return true
			}
			anyFile = true
			return firstRuleErr != nil
		}, func(f walk.File) {
			emit(f.Path)
		})
	}, runtime.GOMAXPROCS(0), func() *format.Checker { return &format.Checker{} }, func(c *format.Checker, path string) {
		rel, err := filepath.Rel(base, path)
		if err == nil && baseCfg.Excluded(filepath.ToSlash(rel)) {
			return
		}
		info, err := os.Stat(path)
		if err != nil {
			mu.Lock()
			failures[path] = formatFixFailure{name: steps[0].name, err: err}
			mu.Unlock()
			return
		}
		orig, err := c.ReadFile(path, info.Size())
		if err != nil {
			mu.Lock()
			failures[path] = formatFixFailure{name: steps[0].name, err: err}
			mu.Unlock()
			return
		}
		if walk.Generated(generated, path, orig) {
			return
		}
		cur := orig
		for _, step := range steps {
			checker := c
			if step.name == config.Swaggo {
				checker = nil
			}
			next, _, err := formatFile(step.pipe, step.fumpt, checker, path, cur)
			if err != nil {
				mu.Lock()
				if isSyntaxError(path, err) {
					broken[filepath.Dir(path)] = true
				} else {
					failures[path] = formatFixFailure{name: step.name, err: err}
				}
				mu.Unlock()
				return
			}
			cur = next
		}
		if bytes.Equal(orig, cur) {
			return
		}
		mu.Lock()
		changes = append(changes, formatFixChange{
			path: path,
			orig: bytes.Clone(orig),
			out:  bytes.Clone(cur),
			perm: info.Mode().Perm(),
		})
		mu.Unlock()
	})
	if walkErr != nil {
		return FormatFixResult{}, walkErr
	}
	if firstRuleErr != nil && anyFile {
		return FormatFixResult{}, runnerError(firstRuleErr.name, firstRuleErr.err)
	}
	var firstFail string
	for path := range failures {
		if !broken[filepath.Dir(path)] && (firstFail == "" || path < firstFail) {
			firstFail = path
		}
	}
	if firstFail != "" {
		f := failures[firstFail]
		return FormatFixResult{}, runnerError(f.name, f.err)
	}
	changes = slices.DeleteFunc(changes, func(c formatFixChange) bool {
		return broken[filepath.Dir(c.path)]
	})
	slices.SortFunc(changes, func(a, b formatFixChange) int {
		return cmp.Compare(a.path, b.path)
	})

	var out FormatFixResult
	var diffBuf bytes.Buffer
	for _, ch := range changes {
		if diffOnly {
			diffBuf.Write(kitdiff.Unified(ch.path+" (old)", ch.orig, ch.path+" (new)", ch.out))
		} else {
			if err := atomicfile.Write(ch.path, ch.orig, ch.out, ch.perm, nil); err != nil {
				return FormatFixResult{}, err
			}
		}
		out.Changed = append(out.Changed, ch.path)
	}
	if diffBuf.Len() > 0 {
		out.Diff = diffBuf.Bytes()
	}
	return out, nil
}
