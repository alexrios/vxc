package app

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"errors"
	"io"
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
	kitconfig "github.com/versatile-sh/vxc/kit/config"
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
	path   string
	orig   []byte
	out    []byte
	sha256 [32]byte
	perm   os.FileMode
}

var beforeFormatFixWrite func(path string)

type formatFixFailure struct {
	name string
	err  error
}

type formatFixPlan struct {
	absRoot      string
	base         string
	baseCfg      *config.Config
	proj         *gomod.Project
	steps        []formatFixStep
	firstRuleErr *formatFixFailure
	buildTags    []string
	noTests      bool
}

func buildGolangciFixPlan(root, golangci string, names []string) (formatFixPlan, bool, error) {
	if golangci == "" || len(names) == 0 {
		return formatFixPlan{}, false, nil
	}
	res, err := migrate.Migrate(golangci)
	if err != nil {
		return formatFixPlan{}, false, err
	}
	if res.Config == "" {
		return formatFixPlan{}, false, nil
	}
	baseCfg, err := config.Parse([]byte(res.Config))
	if err != nil {
		return formatFixPlan{}, false, err
	}
	var enabled []string
	for _, name := range names {
		if baseCfg.Enabled(name) && !slices.Contains(enabled, name) {
			enabled = append(enabled, name)
		}
	}
	if len(enabled) == 0 {
		return formatFixPlan{}, false, nil
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return formatFixPlan{}, false, err
	}
	base, err := filepath.Abs(filepath.Dir(golangci))
	if err != nil {
		return formatFixPlan{}, false, err
	}
	proj, err := gomod.Load(goEnv(os.Getenv), absRoot)
	if err != nil {
		return formatFixPlan{}, false, err
	}
	cacheDir := checkCacheDir(os.Getenv)
	base = formatterBase(res.RelativePathMode, base, absRoot, proj)
	idx := &gomod.Index{Dir: cacheDir}
	src := &gomod.Source{Project: proj, Index: idx}

	steps := make([]formatFixStep, 0, len(enabled))
	var firstRuleErr *formatFixFailure
	for _, name := range enabled {
		cfg, err := config.Parse([]byte(res.Config))
		if err != nil {
			return formatFixPlan{}, false, err
		}
		cfg.Enable = []string{name}
		if err := golangciLocalModule(cfg, absRoot); err != nil {
			return formatFixPlan{}, false, err
		}
		if name == config.GoFumpt {
			if cfg.Settings.GoFumpt.LangVersion, _ = langVersion(absRoot, res.RunGo); cfg.Settings.GoFumpt.LangVersion != "" {
				cfg.Settings.GoFumpt.LangVersion = "go" + strings.TrimPrefix(cfg.Settings.GoFumpt.LangVersion, "go")
			}
		}
		pipe, err := pipeline(cfg, proj, src, false)
		if gse := (*gciSectionsError)(nil); errors.As(err, &gse) {
			return formatFixPlan{}, false, &AnalyzerError{Text: `level=error msg="[linter] ` + name + `: create analyzer: ` + gse.err.Error() + `"`}
		}
		if err != nil {
			return formatFixPlan{}, false, err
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
	return formatFixPlan{
		absRoot:      absRoot,
		base:         base,
		baseCfg:      baseCfg,
		proj:         proj,
		steps:        steps,
		firstRuleErr: firstRuleErr,
		buildTags:    res.BuildTags,
		noTests:      res.NoTests,
	}, true, nil
}

func buildNativeFixPlan(root string) (*formatFixPlan, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	top := string(filepath.Separator)
	resolved, err := kitconfig.Resolve(absRoot, top, "fmt", func() (string, error) {
		return kitconfig.Nearest(absRoot, top, config.FileNames)
	}, io.Discard)
	if err != nil {
		return nil, err
	}
	var cfg *config.Config
	base := absRoot
	if resolved.Found {
		cfg, err = config.ParseSection(resolved.Section)
		if err != nil {
			return nil, err
		}
		if resolved.Section.Path != "" {
			if absCfgDir, aerr := filepath.Abs(filepath.Dir(resolved.Section.Path)); aerr == nil {
				base = absCfgDir
			}
		}
	} else {
		cfg = config.Default()
	}
	proj, err := gomod.Load(goEnv(os.Getenv), absRoot)
	if err != nil {
		return nil, err
	}
	if gf := &cfg.Settings.GoFumpt; cfg.Enabled(config.GoFumpt) && gf.IgnoreGoMod && gf.LangVersion == "" {
		lang, ok := langVersion(absRoot, "")
		if !ok {
			lang = "1.17"
		}
		gf.LangVersion = "go" + strings.TrimPrefix(lang, "go")
	}
	cacheDir := checkCacheDir(os.Getenv)
	idx := &gomod.Index{Dir: cacheDir}
	src := &gomod.Source{Project: proj, Index: idx}
	pipe, err := pipeline(cfg, proj, src, false)
	if gse := (*gciSectionsError)(nil); errors.As(err, &gse) {
		return nil, &AnalyzerError{Text: `level=error msg="[linter] gci: create analyzer: ` + gse.err.Error() + `"`}
	}
	if err != nil {
		return nil, err
	}
	if pipe.Swaggo != nil {
		pipe.Swaggo.InPlace = true
	}
	ruleErr := rewriteError(pipe)
	var firstRuleErr *formatFixFailure
	if ruleErr != nil {
		firstRuleErr = &formatFixFailure{name: config.GoFmt, err: ruleErr}
	}
	return &formatFixPlan{
		absRoot:      absRoot,
		base:         base,
		baseCfg:      cfg,
		proj:         proj,
		steps:        []formatFixStep{{name: "fmt", pipe: pipe, ruleErr: ruleErr}},
		firstRuleErr: firstRuleErr,
	}, nil
}

func runFormatFixPlan(plan *formatFixPlan, generated string, diffOnly bool, workers int, feed func(emit func(string)) (anyFile bool, err error)) (FormatFixResult, error) {
	var mu sync.Mutex
	var changes []formatFixChange
	failures := map[string]formatFixFailure{}
	broken := map[string]bool{}
	var feedErr error
	var anyFile bool
	if workers < 1 {
		workers = 1
	}
	engine.RunFeed(func(emit func(string)) {
		anyFile, feedErr = feed(emit)
	}, workers, func() *format.Checker { return &format.Checker{} }, func(c *format.Checker, path string) {
		rel, err := filepath.Rel(plan.base, path)
		if err == nil && plan.baseCfg.Excluded(filepath.ToSlash(rel)) {
			return
		}
		info, err := os.Stat(path)
		if err != nil {
			mu.Lock()
			failures[path] = formatFixFailure{name: plan.steps[0].name, err: err}
			mu.Unlock()
			return
		}
		orig, err := c.ReadFile(path, info.Size())
		if err != nil {
			mu.Lock()
			failures[path] = formatFixFailure{name: plan.steps[0].name, err: err}
			mu.Unlock()
			return
		}
		if walk.Generated(generated, path, orig) {
			return
		}
		cur := orig
		for _, step := range plan.steps {
			checker := c
			if step.name == config.Swaggo || step.pipe.Swaggo != nil {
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
			path:   path,
			orig:   bytes.Clone(orig),
			out:    bytes.Clone(cur),
			sha256: sha256.Sum256(orig),
			perm:   info.Mode().Perm(),
		})
		mu.Unlock()
	})
	if feedErr != nil {
		return FormatFixResult{}, feedErr
	}
	if plan.firstRuleErr != nil && anyFile {
		return FormatFixResult{}, runnerError(plan.firstRuleErr.name, plan.firstRuleErr.err)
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
			if beforeFormatFixWrite != nil {
				beforeFormatFixWrite(ch.path)
			}
			if err := atomicfile.WriteChecked(ch.path, ch.orig, ch.out, ch.sha256, ch.perm, nil); err != nil {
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

// FormatFix applies enabled golangci-lint formatters in order under root, writing files in place with backup and restore or returning a diff.
func FormatFix(root, golangci string, names []string, generated string, diffOnly bool) (FormatFixResult, error) {
	plan, ok, err := buildGolangciFixPlan(root, golangci, names)
	if err != nil || !ok {
		return FormatFixResult{}, err
	}
	return runFormatFixPlan(&plan, generated, diffOnly, runtime.GOMAXPROCS(0), func(emit func(string)) (bool, error) {
		var anyFile bool
		packages := &packageFiles{root: plan.absRoot, modules: map[string]bool{}, cgo: plan.proj.Env.CgoEnabled, ctxt: buildContext(plan.buildTags)}
		walkErr := walk.EachLinked([]string{plan.absRoot}, func(p string) bool {
			if plan.noTests && strings.HasSuffix(p, "_test.go") || !packages.contains(p) {
				return true
			}
			anyFile = true
			return plan.firstRuleErr != nil
		}, func(f walk.File) {
			emit(f.Path)
		})
		return anyFile, walkErr
	})
}

// FormatFixFiles applies configured formatters only to files under root, writing files in place with backup and restore or returning a diff.
// It uses golangci-lint formatters when golangci and names are set, else vxc.yml fmt:, .vxfmt.yml, or gofmt.
func FormatFixFiles(root, golangci string, names, files []string, generated string, diffOnly bool) (FormatFixResult, error) {
	targets, err := normalizeTargetFiles(files)
	if err != nil || len(targets) == 0 {
		return FormatFixResult{}, err
	}
	var plan *formatFixPlan
	if golangci != "" && len(names) > 0 {
		gp, ok, gerr := buildGolangciFixPlan(root, golangci, names)
		if gerr != nil || !ok {
			return FormatFixResult{}, gerr
		}
		plan = &gp
	} else {
		plan, err = buildNativeFixPlan(root)
		if err != nil || plan == nil {
			return FormatFixResult{}, err
		}
	}
	workers := min(len(targets), runtime.GOMAXPROCS(0))
	return runFormatFixPlan(plan, generated, diffOnly, workers, func(emit func(string)) (bool, error) {
		var anyFile bool
		for _, p := range targets {
			if plan.noTests && strings.HasSuffix(p, "_test.go") {
				continue
			}
			anyFile = true
			if plan.firstRuleErr != nil {
				break
			}
			emit(p)
		}
		return anyFile, nil
	})
}

func normalizeTargetFiles(files []string) ([]string, error) {
	if len(files) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(files))
	for _, raw := range files {
		if raw == "" {
			continue
		}
		abs, err := filepath.Abs(raw)
		if err != nil {
			return nil, err
		}
		out = append(out, abs)
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}
