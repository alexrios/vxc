package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/parser"
	"go/scanner"
	"go/token"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/versatile-sh/vxc/kit/nolint"
	"github.com/versatile-sh/vxc/kit/port"
	"github.com/versatile-sh/vxc/kit/proc"
	"github.com/versatile-sh/vxc/lint/coverage"
	"github.com/versatile-sh/vxc/lint/rules"
	"github.com/versatile-sh/vxc/lint/service"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

func typedAnalyzers(spec string, cfg *rules.Config) ([]typedapi.Entry, error) {
	names := splitList(spec)
	if spec == "" && cfg != nil {
		names = cfg.Typed
	}
	if len(names) == 0 || slices.Equal(names, []string{"none"}) {
		return nil, nil
	}
	return typedapi.Select(names)
}

func typedRunning(as []typedapi.Entry) []string {
	var out []string
	for _, a := range as {
		out = append(out, a.Name)
		if a.Linter != "" && !slices.Contains(out, a.Linter) {
			out = append(out, a.Linter)
		}
	}
	return out
}

func asGolangci(found []port.Finding, as []typedapi.Entry) {
	linter := map[string]string{}
	for _, a := range as {
		if a.Linter != "" && a.Linter != "versatile" && a.Linter != a.Name {
			linter[a.Name] = a.Linter
		}
	}
	for i, f := range found {
		if l, ok := linter[f.Rule]; ok {
			if f.IsRelated() {
				found[i].Rule = l
				continue
			}
			found[i].Rule, found[i].Message = l, f.Rule+": "+f.Message
		}
	}
}

type trackedFinding struct {
	finding port.Finding
	fixes   []port.SuggestedFix
}

func filterTypedTracked(cfg *rules.Config, root string, found []port.Finding, fixes []port.FindingFix, running []string, ignoreNolint bool, led *ledger, errOut io.Writer) []trackedFinding {
	fixByIdx := make(map[int][]port.SuggestedFix, len(fixes))
	for _, ff := range fixes {
		if ff.Finding >= 0 && ff.Finding < len(found) && len(ff.Fixes) > 0 {
			fixByIdx[ff.Finding] = append(fixByIdx[ff.Finding], ff.Fixes...)
		}
	}
	byFile := map[string][]trackedFinding{}
	var order []string
	for i, f := range found {
		if _, ok := byFile[f.Pos.Filename]; !ok {
			order = append(order, f.Pos.Filename)
		}
		byFile[f.Pos.Filename] = append(byFile[f.Pos.Filename], trackedFinding{finding: f, fixes: fixByIdx[i]})
	}
	cwd, _ := os.Getwd()
	lists := make([][]trackedFinding, len(order))
	errs := make([]error, len(order))
	var next atomic.Int64
	var wg sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), len(order)) {
		wg.Go(func() {
			for {
				i := int(next.Add(1)) - 1
				if i >= len(order) {
					return
				}
				lists[i], errs[i] = filterFileTracked(cfg, root, cwd, order[i], byFile[order[i]], running, ignoreNolint, led)
			}
		})
	}
	wg.Wait()
	var out []trackedFinding
	for i, list := range lists {
		if errs[i] != nil {
			fmt.Fprintln(errOut, errs[i])
		}
		out = append(out, list...)
	}
	return out
}

func filterFileTracked(cfg *rules.Config, root, cwd, file string, list []trackedFinding, running []string, ignoreNolint bool, led *ledger) ([]trackedFinding, error) {
	if cfg != nil && cfg.Excluded(cfg.Rel(file)) {
		return nil, nil
	}
	rel := ""
	if cfg != nil {
		rel = cfg.Rel(file)
	}
	var perr error
	list = severitiesTracked(cfg, rel, file, levelledTracked(cfg, rel, dropExcludedTracked(cfg, rel, file, list)))
	if src, err := os.ReadFile(file); !ignoreNolint && err == nil && filepath.Base(file) != "go.mod" && ((judging(cfg) || led.known != nil) && bytes.Contains(src, []byte("nolint")) || nolint.Relevant(src, func(rule string) bool { return slices.Contains(running, rule) })) {
		idx := led.index(file)
		if idx == nil {
			fset := token.NewFileSet()
			af, err := parser.ParseFile(fset, file, src, parser.ParseComments|parser.SkipObjectResolution)
			if err == nil {
				idx = nolint.ParseSource(fset, af, src)
				led.restrict(idx)
				led.put(file, display(root, cwd, file), src, idx)
			} else {
				perr = err
			}
		}
		if idx != nil {
			issued := len(list) > 0
			fs := make([]port.Finding, len(list))
			for i := range list {
				fs[i] = list[i].finding
			}
			mask := idx.SuppressMask(fs)
			kept := list[:0:0]
			for i, item := range list {
				if !mask[i] {
					kept = append(kept, item)
				}
			}
			for _, f := range withUnknown(nil, idx, file, issued) {
				kept = append(kept, trackedFinding{finding: f})
			}
			list = kept
		}
	}
	for i := range list {
		list[i].finding.Pos.Filename = display(root, cwd, list[i].finding.Pos.Filename)
		if list[i].finding.Main.Filename != "" {
			list[i].finding.Main.Filename = display(root, cwd, list[i].finding.Main.Filename)
		}
	}
	return list, perr
}

func filterTyped(cfg *rules.Config, root string, found []port.Finding, running []string, ignoreNolint bool, led *ledger, errOut io.Writer) []port.Finding {
	byFile := map[string][]port.Finding{}
	var order []string
	for _, f := range found {
		if _, ok := byFile[f.Pos.Filename]; !ok {
			order = append(order, f.Pos.Filename)
		}
		byFile[f.Pos.Filename] = append(byFile[f.Pos.Filename], f)
	}
	cwd, _ := os.Getwd()
	lists := make([][]port.Finding, len(order))
	errs := make([]error, len(order))
	var next atomic.Int64
	var wg sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), len(order)) {
		wg.Go(func() {
			for {
				i := int(next.Add(1)) - 1
				if i >= len(order) {
					return
				}
				lists[i], errs[i] = filterFile(cfg, root, cwd, order[i], byFile[order[i]], running, ignoreNolint, led)
			}
		})
	}
	wg.Wait()
	var out []port.Finding
	for i, list := range lists {
		if errs[i] != nil {
			fmt.Fprintln(errOut, errs[i])
		}
		out = append(out, list...)
	}
	return out
}

func filterFile(cfg *rules.Config, root, cwd, file string, list []port.Finding, running []string, ignoreNolint bool, led *ledger) ([]port.Finding, error) {
	if cfg != nil && cfg.Excluded(cfg.Rel(file)) {
		return nil, nil
	}
	rel := ""
	if cfg != nil {
		rel = cfg.Rel(file)
	}
	var perr error
	list = severities(cfg, rel, file, nil, levelled(cfg, rel, dropExcluded(cfg, rel, file, nil, list)))
	if src, err := os.ReadFile(file); !ignoreNolint && err == nil && filepath.Base(file) != "go.mod" && ((judging(cfg) || led.known != nil) && bytes.Contains(src, []byte("nolint")) || nolint.Relevant(src, func(rule string) bool { return slices.Contains(running, rule) })) {
		idx := led.index(file)
		if idx == nil {
			fset := token.NewFileSet()
			af, err := parser.ParseFile(fset, file, src, parser.ParseComments|parser.SkipObjectResolution)
			if err == nil {
				idx = nolint.ParseSource(fset, af, src)
				led.restrict(idx)
				led.put(file, display(root, cwd, file), src, idx)
			} else {
				perr = err
			}
		}
		if idx != nil {
			list = withUnknown(idx.Suppress(list), idx, file, len(list) > 0)
		}
	}
	for i := range list {
		list[i].Pos.Filename = display(root, cwd, list[i].Pos.Filename)
		if list[i].Main.Filename != "" {
			list[i].Main.Filename = display(root, cwd, list[i].Main.Filename)
		}
	}
	return list, perr
}

func display(root, cwd, file string) string {
	if filepath.IsAbs(root) || cwd == "" {
		return file
	}
	if rel, err := filepath.Rel(cwd, file); err == nil && !strings.HasPrefix(rel, "..") {
		return rel
	}
	return file
}

type listError struct {
	Pos, Err    string
	ImportStack []string
}

type listedPackage struct {
	Dir, ImportPath, ForTest                              string
	GoFiles, CgoFiles, TestGoFiles, XTestGoFiles, Imports []string
	CompiledGoFiles                                       []string
	ImportMap                                             map[string]string
	Export                                                string
	Error                                                 *listError
	DepsErrors                                            []listError
	SFiles, SysoFiles                                     []string
	DepOnly, Standard                                     bool
	Module                                                *listedModule
}

type listedModule struct {
	Main      bool
	GoVersion string
	Replace   *struct{ Version string }
}

type typecheckInput struct {
	root         string
	modRoot      string
	build        buildFlags
	parseErrs    []*service.FileError
	loadErrs     []string
	analyzerErrs []string
	found        []port.Finding
	checks       []port.Finding
	degraded     bool
	typed        func() bool
	untyped      bool
	noTests      bool
	broken       []string
	cacheDir     string
	noCache      bool
	scopeDirs    []string
}

func (in typecheckInput) needsExport(typed bool, checked int) bool {
	return typed && (in.untyped || in.degraded || checked > 0 || len(in.loadErrs) > 0 || len(in.parseErrs) > 0)
}

func golangciAnalyzerPanic(p *typedapi.AnalyzerPanicError, errOut io.Writer) error {
	detail := fmt.Sprintf("%s: package %q (isInitialPkg: %t, needAnalyzeSource: true): %s", p.Analyzer, p.Package, p.Initial, p.Message)
	fmt.Fprintf(errOut, "level=error msg=%q\n", "[runner] Panic: "+detail+": "+p.Stack)
	fmt.Fprintf(errOut, "level=warning msg=%q\n", "[runner] Can't run linter goanalysis_metalinter: goanalysis_metalinter: "+detail)
	return asConfigError(fmt.Errorf("level=error msg=%q", "Running error: can't run linter goanalysis_metalinter\ngoanalysis_metalinter: "+detail))
}

func settleTypecheck(in typecheckInput, errOut io.Writer) (found []port.Finding, parseErrs []*service.FileError, loadErrs []string, logged []string, dropped bool) {
	found, failed, logged := runWideTypecheck(in)
	for _, l := range logged {
		fmt.Fprintln(errOut, "typechecking error: "+l)
	}
	if failed {
		for _, e := range in.analyzerErrs {
			fmt.Fprintln(errOut, e)
		}
		return found, nil, nil, logged, true
	}
	for _, e := range in.parseErrs {
		fmt.Fprintln(errOut, e)
	}
	for _, e := range in.loadErrs {
		fmt.Fprintln(errOut, e)
	}
	return found, in.parseErrs, in.loadErrs, nil, false
}

func runWideTypecheck(in typecheckInput) (found []port.Finding, failed bool, logged []string) {
	dirs := map[string]bool{}
	for _, e := range in.parseErrs {
		if _, ok := errors.AsType[scanner.ErrorList](e.Err); ok {
			dirs[absDir(e.Path)] = true
		}
	}
	checks := slices.Concat(in.checks, slices.DeleteFunc(slices.Clone(in.found), func(f port.Finding) bool { return f.Rule != typecheckRule }))
	for _, f := range checks {
		dirs[absDir(f.Pos.Filename)] = true
	}
	checked := len(checks)
	typed := in.typed()
	if len(dirs) == 0 && len(in.loadErrs) == 0 && !typed {
		return in.found, false, nil
	}
	var memo *parseMemo
	if typed && len(dirs) == 0 && len(in.loadErrs) == 0 && len(in.parseErrs) == 0 && len(in.broken) == 0 && len(in.analyzerErrs) == 0 && !in.untyped && !in.degraded {
		memo = openParseMemo(in.cacheDir, in.root, in.noCache)
		defer memo.close()
		if !hasLocalGCRisk(memo, in.root, in.modRoot, in.noTests, in.scopeDirs) {
			return in.found, false, nil
		}
	}
	patterns := slices.Sorted(func(yield func(string) bool) {
		for d := range dirs {
			if !yield(d) {
				return
			}
		}
	})
	if len(in.loadErrs) > 0 || len(dirs) == 0 {
		patterns = []string{filepath.Join(absDir(filepath.Join(in.root, "x")), "...")}
	}
	hinted := checked > 0 || len(in.broken) > 0 || len(in.loadErrs) > 0 || len(in.parseErrs) > 0
	if memo == nil {
		memo = openParseMemo(in.cacheDir, in.root, in.noCache)
		defer memo.close()
	}
	issues, logged, err := peer{root: in.root, modRoot: in.modRoot, build: in.build, typed: typed, noTests: in.noTests, found: checks, hinted: hinted, memo: memo}.typecheck(patterns, in.needsExport(typed, checked), in.broken)
	if err != nil || len(issues) == 0 && len(logged) == 0 {
		if typed || checked == 0 {
			return in.found, false, nil
		}
		return slices.DeleteFunc(slices.Clone(in.found), func(f port.Finding) bool { return f.Rule == typecheckRule }), false, nil
	}
	port.SortFindings(issues)
	return issues, true, logged
}

func hasLocalGCRisk(memo *parseMemo, root, modRoot string, noTests bool, scopeDirs []string) bool {
	if len(scopeDirs) > 0 {
		return dirsHaveGCRisk(memo, scopeDirs, noTests)
	}
	base := modRoot
	if base == "" {
		base = root
	}
	roots := localRiskRoots(base, modRoot)
	var goFiles []string
	var hasAsm bool
	for _, dir := range roots {
		absRoot, err := logicalAbs(dir)
		if err != nil {
			return true
		}
		err = filepath.WalkDir(absRoot, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			name := d.Name()
			if d.IsDir() {
				if path != absRoot {
					if name == "vendor" || name == "testdata" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
						return filepath.SkipDir
					}
					if _, err := os.Stat(filepath.Join(path, "go.mod")); err == nil {
						return filepath.SkipDir
					}
				}
				return nil
			}
			if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
				return nil
			}
			if strings.HasSuffix(name, ".s") || strings.HasSuffix(name, ".syso") {
				hasAsm = true
				return filepath.SkipAll
			}
			if strings.HasSuffix(name, ".go") {
				if noTests && strings.HasSuffix(name, "_test.go") {
					return nil
				}
				goFiles = append(goFiles, path)
			}
			return nil
		})
		if err != nil || hasAsm {
			return true
		}
	}
	if len(goFiles) == 0 {
		return false
	}
	var next atomic.Int64
	var risky atomic.Bool
	var wg sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), len(goFiles)) {
		wg.Go(func() {
			for {
				if risky.Load() {
					return
				}
				i := int(next.Add(1)) - 1
				if i >= len(goFiles) {
					return
				}
				facts, _ := memo.facts(goFiles[i])
				if facts.risk {
					risky.Store(true)
					return
				}
			}
		})
	}
	wg.Wait()
	return risky.Load()
}

func dirsHaveGCRisk(memo *parseMemo, dirs []string, noTests bool) bool {
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return true
		}
		for _, d := range entries {
			if d.IsDir() {
				continue
			}
			name := d.Name()
			if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
				continue
			}
			if strings.HasSuffix(name, ".s") || strings.HasSuffix(name, ".syso") {
				return true
			}
			if !strings.HasSuffix(name, ".go") || (noTests && strings.HasSuffix(name, "_test.go")) {
				continue
			}
			facts, _ := memo.facts(filepath.Join(dir, name))
			if facts.risk {
				return true
			}
		}
	}
	return false
}

func localRiskRoots(base, modRoot string) []string {
	roots := []string{base}
	if modRoot == "" {
		return roots
	}
	data, err := os.ReadFile(filepath.Join(modRoot, "go.mod"))
	if err != nil {
		return roots
	}
	seen := map[string]bool{}
	if abs, err := filepath.Abs(base); err == nil {
		seen[abs] = true
	}
	for line := range strings.Lines(string(data)) {
		line, _, _ = strings.Cut(line, "//")
		_, rhs, ok := strings.Cut(line, "=>")
		if !ok {
			continue
		}
		fields := strings.Fields(rhs)
		if len(fields) != 1 {
			continue
		}
		target := strings.Trim(fields[0], `"`)
		if !filepath.IsAbs(target) {
			target = filepath.Join(modRoot, target)
		}
		abs, err := filepath.Abs(target)
		if err != nil || seen[abs] {
			continue
		}
		seen[abs] = true
		roots = append(roots, abs)
	}
	return roots
}

func logicalAbs(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	return resolveLogicalPath(abs), nil
}

func resolveLogicalPath(abs string) string {
	pwd := os.Getenv("PWD")
	if pwd == "" || !filepath.IsAbs(pwd) {
		return abs
	}
	evalPwd, err := filepath.EvalSymlinks(pwd)
	if err != nil {
		return abs
	}
	evalAbs, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return abs
	}
	if evalAbs == evalPwd {
		return filepath.Clean(pwd)
	}
	if rel, err := filepath.Rel(evalPwd, evalAbs); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return filepath.Join(pwd, rel)
	}
	return abs
}

func insideModule(modRoot string) bool {
	cwd, err := os.Getwd()
	if err != nil {
		return false
	}
	abs, err := filepath.Abs(modRoot)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(abs, cwd)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func absDir(name string) string {
	abs, err := filepath.Abs(name)
	if err != nil {
		return filepath.Dir(name)
	}
	return filepath.Dir(abs)
}

const typecheckRule = "typecheck"

const listFields = "-json=Dir,ImportPath,ForTest,GoFiles,CgoFiles,CompiledGoFiles,TestGoFiles,XTestGoFiles,Imports,ImportMap,EmbedFiles,Export,Error,DepsErrors,DepOnly,SFiles,SysoFiles,Standard,Module"

func goList(root, modRoot string, patterns []string, build buildFlags, export, deps, noTests bool) (out []byte, dir string, err error) {
	args := []string{"list", "-e", listFields}
	if !noTests {
		args = append(args, "-test")
	}
	if export {
		args = append(args, "-compiled", "-export")
	}
	if export || deps {
		args = append(args, "-deps")
	}
	return goOutput(root, modRoot, args, patterns, build)
}

type buildFlags struct {
	tags []string
	mod  string
}

func (f buildFlags) args() []string {
	var out []string
	if len(f.tags) > 0 {
		out = append(out, "-tags="+strings.Join(f.tags, ","))
	}
	if f.mod != "" {
		out = append(out, "-mod="+f.mod)
	}
	return out
}

func modFlag(d *delegation) string {
	if d == nil {
		return ""
	}
	return d.mod
}

func goEnviron(environ []string, mod string) []string {
	if mod == "" {
		return environ
	}
	flags := "-mod=" + mod
	var kept []string
	for _, kv := range environ {
		if v, ok := strings.CutPrefix(kv, "GOFLAGS="); ok {
			flags = strings.TrimSpace(v + " -mod=" + mod)
			continue
		}
		kept = append(kept, kv)
	}
	return append(kept, "GOFLAGS="+flags)
}

func goOutput(root, modRoot string, args, patterns []string, build buildFlags) ([]byte, string, error) {
	args = append(args, build.args()...)
	cmd := exec.CommandContext(context.Background(), "go", append(args, patterns...)...)
	if !insideModule(modRoot) {
		cmd.Dir = root
	}
	dir, err := filepath.Abs(cmd.Dir)
	if err != nil {
		return nil, "", err
	}
	out, err := proc.Output(cmd)
	return out, dir, err
}

type peer struct {
	root, modRoot  string
	build          buildFlags
	typed, noTests bool
	hinted         bool
	found          []port.Finding
	memo           *parseMemo
}

func (p peer) list(patterns []string, export bool) ([]byte, string, error) {
	return goList(p.root, p.modRoot, patterns, p.build, export, p.typed, p.noTests)
}

func (p peer) typecheck(patterns []string, export bool, broken []string) ([]port.Finding, []string, error) {
	if p.typed && export && p.hinted {
		if issues, logged, ok := p.narrow(patterns, broken); ok {
			return issues, logged, nil
		}
	}
	out, dir, err := p.list(patterns, export)
	if err != nil {
		return nil, nil, err
	}
	listed := decodeListed(out)
	if p.typed && !export && compileFails(p.root, p.modRoot, gcOnlyRisk(p.memo, listed.all, p.noTests), p.build, p.noTests) {
		if out, dir, err = p.list(patterns, true); err != nil {
			return nil, nil, err
		}
		export = true
		listed = decodeListed(out)
	}
	issues, logged, _, err := p.judge(listed, dir, export)
	return issues, logged, err
}

func (p peer) namer(dir string) (func(string) string, error) {
	absRoot, err := filepath.Abs(p.root)
	if err != nil {
		return nil, err
	}
	return func(file string) string {
		if !filepath.IsAbs(file) {
			file = filepath.Join(dir, file)
		}
		if rel, err := filepath.Rel(absRoot, file); err == nil {
			return filepath.Join(p.root, rel)
		}
		return file
	}, nil
}

func (p peer) judge(listed listing, dir string, export bool) (issues []port.Finding, logged []string, low int, err error) {
	name, err := p.namer(dir)
	if err != nil {
		return nil, nil, -1, err
	}
	units, all := listed.units(), listed.all
	var fails *loadFailures
	if p.typed {
		fails = newLoadFailures(all)
	}
	cands := map[string]*typecheckCandidate{}
	candidate := func(u typecheckUnit, found []port.Finding, lines []string) {
		if len(found)+len(lines) == 0 {
			return
		}
		c := cands[u.pkg.ImportPath]
		if c == nil {
			c = &typecheckCandidate{unit: u}
			cands[u.pkg.ImportPath] = c
		}
		prior := len(c.issues)
		for _, f := range found {
			if !slices.ContainsFunc(c.issues[:prior], func(i port.Finding) bool { return i.Pos == f.Pos && i.Message == f.Message }) {
				c.issues = append(c.issues, f)
			}
		}
		c.logged = append(c.logged, lines...)
	}
	owns := unitIssues(p.memo, units, name, p.typed, p.found)
	checked := map[string]bool{}
	for i, u := range units {
		direct := fails != nil && fails.direct(u)
		own := owns[i]
		switch {
		case direct && export && u.pkg.Error == nil:
			own = u.issues(p.memo, name, p.typed, nil)
			checked[u.pkg.ImportPath] = true
		case direct:
			own = slices.DeleteFunc(own, func(f port.Finding) bool { return strings.Contains(f.Message, "invalid type") })
		}
		candidate(u, own, nil)
		if direct {
			more, lines := fails.report(u, name)
			candidate(u, more, lines)
		}
	}
	issues, logged, low = pickCandidate(all, cands, func(c *typecheckCandidate) []port.Finding {
		if !checked[c.unit.pkg.ImportPath] {
			return nil
		}
		return fails.check(c.unit, name)
	})
	return issues, logged, low, nil
}

func (p peer) narrow(patterns, broken []string) ([]port.Finding, []string, bool) {
	out, dir, err := p.list(patterns, false)
	if err != nil {
		return nil, nil, false
	}
	listed := decodeListed(out)
	plain := listed.all
	name, err := p.namer(dir)
	if err != nil || slices.ContainsFunc(plain, unplaced) {
		return nil, nil, false
	}
	units, heights := listed.units(), importHeights(plain)
	limit := failingHeight(plain, units, heights, name, p.found, broken)
	for range 2 {
		dirs, roots := map[string]bool{}, map[string]bool{}
		for _, u := range units {
			roots[u.pkg.Dir] = true
			if heights[u.pkg.ImportPath] <= limit {
				dirs[u.pkg.Dir] = true
			}
		}
		if len(dirs) == 0 || len(dirs) == len(roots) {
			return nil, nil, false
		}
		narrowed, dir, err := p.list(slices.Sorted(maps.Keys(dirs)), true)
		if err != nil {
			return nil, nil, false
		}
		again := decodeListed(narrowed)
		if !sameLoad(plain, again.all) {
			return nil, nil, false
		}
		issues, logged, low, err := p.judge(again, dir, true)
		switch {
		case err != nil || low < 0:
			return nil, nil, false
		case low <= limit:
			return issues, logged, true
		}
		limit = low
	}
	return nil, nil, false
}

func unplaced(l listedPackage) bool {
	loose := func(e listError) bool { return e.Pos == "" || strings.Contains(e.Err, "import cycle") }
	return l.Error != nil && loose(*l.Error) || slices.ContainsFunc(l.DepsErrors, loose)
}

func failingHeight(all []listedPackage, units []typecheckUnit, heights map[string]int, name func(string) string, found []port.Finding, broken []string) int {
	files := map[string]bool{}
	for _, f := range found {
		if f.Rule == typecheckRule {
			files[filepath.Clean(f.Pos.Filename)] = true
		}
	}
	byID := make(map[string]*listedPackage, len(all))
	for i := range all {
		byID[all[i].ImportPath] = &all[i]
	}
	bad := map[string]bool{}
	for _, id := range broken {
		path, _, _ := strings.Cut(id, " ")
		bad[path] = true
	}
	for _, l := range all {
		if l.Error != nil {
			path, _, _ := strings.Cut(l.ImportPath, " ")
			bad[path] = true
		}
	}
	reach := map[string]bool{}
	var reaches func(id string) bool
	reaches = func(id string) bool {
		if v, ok := reach[id]; ok {
			return v
		}
		reach[id] = false
		path, _, _ := strings.Cut(id, " ")
		v := bad[path]
		if l := byID[id]; l != nil && !v {
			v = slices.ContainsFunc(l.Imports, reaches)
		}
		reach[id] = v
		return v
	}
	limit := -1
	for _, u := range units {
		h := heights[u.pkg.ImportPath]
		if limit >= 0 && h >= limit {
			continue
		}
		if (len(bad) > 0 && reaches(u.pkg.ImportPath)) || slices.ContainsFunc(u.files, func(f string) bool { return files[name(filepath.Join(u.pkg.Dir, f))] }) {
			limit = h
		}
	}
	return limit
}

func sameLoad(plain, exported []listedPackage) bool {
	byID := make(map[string]*listedPackage, len(plain))
	for i := range plain {
		byID[plain[i].ImportPath] = &plain[i]
	}
	loadError := func(e listError) bool { return !strings.HasPrefix(e.Err, "# ") }
	same := func(a, b listError) bool { return a.Pos == b.Pos && a.Err == b.Err }
	return !slices.ContainsFunc(exported, func(l listedPackage) bool {
		was := byID[l.ImportPath]
		if was == nil || slices.ContainsFunc(was.Imports, func(imp string) bool { return !slices.Contains(l.Imports, imp) }) {
			return true
		}
		if l.Error != nil && loadError(*l.Error) && (was.Error == nil || !same(*was.Error, *l.Error)) || l.Error == nil && was.Error != nil {
			return true
		}
		deps := slices.DeleteFunc(slices.Clone(l.DepsErrors), func(e listError) bool { return !loadError(e) })
		return !slices.EqualFunc(deps, was.DepsErrors, same)
	})
}

type typecheckUnit struct {
	pkg   listedPackage
	files []string
}

type listing struct {
	all   []listedPackage
	whole bool
}

func decodeListed(out []byte) listing {
	var l listing
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var p listedPackage
		if err := dec.Decode(&p); err != nil {
			l.whole = errors.Is(err, io.EOF)
			return l
		}
		l.all = append(l.all, p)
	}
}

func (l listing) units() []typecheckUnit {
	if !l.whole {
		return nil
	}
	units := map[string]typecheckUnit{}
	var order []string
	set := func(key string, u typecheckUnit) {
		if _, ok := units[key]; !ok {
			order = append(order, key)
		}
		units[key] = u
	}
	for _, p := range l.all {
		path, _, _ := strings.Cut(p.ImportPath, " ")
		switch {
		case p.DepOnly:
		case p.ForTest == "" && strings.HasSuffix(path, ".test"):
		case p.ForTest == "":
			if _, ok := units[p.Dir]; !ok {
				set(p.Dir, typecheckUnit{pkg: p, files: slices.Concat(p.GoFiles, p.CgoFiles)})
			}
		case path == p.ForTest:
			set(p.Dir, typecheckUnit{pkg: p, files: slices.Concat(p.GoFiles, p.CgoFiles, p.TestGoFiles)})
		default:
			set(p.Dir+" xtest", typecheckUnit{pkg: p, files: slices.Concat(p.GoFiles, p.XTestGoFiles)})
		}
	}
	slices.Sort(order)
	list := make([]typecheckUnit, 0, len(order))
	for _, k := range order {
		list = append(list, units[k])
	}
	return list
}

func unitIssues(memo *parseMemo, units []typecheckUnit, name func(string) string, typed bool, found []port.Finding) [][]port.Finding {
	out := make([][]port.Finding, len(units))
	var wg sync.WaitGroup
	var next atomic.Int64
	for range min(runtime.GOMAXPROCS(0), len(units)) {
		wg.Go(func() {
			for i := int(next.Add(1)) - 1; i < len(units); i = int(next.Add(1)) - 1 {
				out[i] = units[i].issues(memo, name, typed, found)
			}
		})
	}
	wg.Wait()
	return out
}

func (u typecheckUnit) issues(memo *parseMemo, name func(string) string, typed bool, found []port.Finding) []port.Finding {
	var out []port.Finding
	add := func(file string, line, col int, msg string) {
		out = append(out, port.Finding{Pos: token.Position{Filename: name(file), Line: line, Column: col}, Rule: typecheckRule, Message: msg})
	}
	if e := u.pkg.Error; e != nil {
		msg := strings.TrimRight(e.Err, "\n")
		if file, line, col, ok := splitPos(e.Pos); ok {
			add(file, line, col, msg)
		} else if len(u.files) > 0 && (!typed || strings.HasPrefix(msg, "# ")) {
			add(filepath.Join(u.pkg.Dir, u.files[0]), 1, 0, e.Pos+": "+msg)
		}
	}
	for _, f := range u.files {
		path := filepath.Join(u.pkg.Dir, f)
		facts, _ := memo.facts(path)
		for _, e := range facts.syntax {
			add(path, e.line, e.col, e.msg)
		}
	}
	if !typed || len(out) > 0 {
		return out
	}
	for _, e := range u.pkg.DepsErrors {
		if file, line, col, ok := splitPos(e.Pos); ok && importAt(filepath.Join(u.pkg.Dir, filepath.Base(file)), line, col) != "" {
			add(file, line, col, "could not import "+importAt(filepath.Join(u.pkg.Dir, filepath.Base(file)), line, col)+" ("+e.Pos+": "+strings.TrimRight(e.Err, "\n")+")")
		}
	}
	files := map[string]bool{}
	for _, f := range u.files {
		files[name(filepath.Join(u.pkg.Dir, f))] = true
	}
	for _, f := range found {
		if f.Rule == typecheckRule && files[filepath.Clean(f.Pos.Filename)] {
			out = append(out, f)
		}
	}
	return out
}

func splitPos(pos string) (file string, line, col int, ok bool) {
	rest, c, found := cutLastColon(pos)
	if !found {
		return "", 0, 0, false
	}
	file, l, found := cutLastColon(rest)
	if !found {
		return "", 0, 0, false
	}
	line, err1 := strconv.Atoi(l)
	col, err2 := strconv.Atoi(c)
	return file, line, col, err1 == nil && err2 == nil && file != ""
}

func cutLastColon(s string) (before, after string, found bool) {
	i := strings.LastIndexByte(s, ':')
	if i < 0 {
		return s, "", false
	}
	return s[:i], s[i+1:], true
}

func importAt(file string, line, col int) string {
	src, err := os.ReadFile(file)
	if err != nil {
		return ""
	}
	fset := token.NewFileSet()
	f, _ := parser.ParseFile(fset, file, src, parser.ImportsOnly)
	if f == nil {
		return ""
	}
	for _, s := range f.Imports {
		if p := fset.Position(s.Path.Pos()); p.Line == line && p.Column == col {
			path, _ := strconv.Unquote(s.Path.Value)
			return path
		}
	}
	return ""
}

func peerTypedRun(d *delegation, analyzers []typedapi.Entry) bool {
	if d != nil && peerTypedLinters(d.peerLinters) {
		return true
	}
	if len(analyzers) == 0 {
		return false
	}
	inv, err := coverage.Load()
	if err != nil {
		return true
	}
	load := map[string]string{}
	for _, l := range inv.Linters {
		load[l.Name] = l.Load
	}
	for _, a := range analyzers {
		if l, ok := load[a.Name]; ok && l == "Syntax" {
			continue
		}
		if l, ok := load[a.Linter]; ok && l == "Syntax" {
			continue
		}
		return true
	}
	return false
}

func peerTypedLinters(linters []string) bool {
	inv, err := coverage.Load()
	if err != nil {
		return false
	}
	for _, l := range inv.Linters {
		if l.Load != "Syntax" && slices.Contains(linters, l.Name) {
			return true
		}
	}
	return false
}

type typecheckCandidate struct {
	unit   typecheckUnit
	issues []port.Finding
	logged []string
}

func pickCandidate(all []listedPackage, cands map[string]*typecheckCandidate, more func(*typecheckCandidate) []port.Finding) ([]port.Finding, []string, int) {
	heights := importHeights(all)
	low := -1
	for id := range cands {
		if h := heights[id]; low < 0 || h < low {
			low = h
		}
	}
	var issues []port.Finding
	var logged []string
	for _, id := range slices.Sorted(maps.Keys(cands)) {
		if heights[id] != low {
			continue
		}
		prior := len(issues)
		for _, f := range slices.Concat(cands[id].issues, more(cands[id])) {
			if !slices.ContainsFunc(issues[:prior], func(i port.Finding) bool { return i.Pos == f.Pos && i.Message == f.Message }) {
				issues = append(issues, f)
			}
		}
		for _, l := range cands[id].logged {
			if !slices.Contains(logged, l) {
				logged = append(logged, l)
			}
		}
	}
	return issues, logged, low
}

func importHeights(all []listedPackage) map[string]int {
	byID := make(map[string]*listedPackage, len(all))
	for i := range all {
		byID[all[i].ImportPath] = &all[i]
	}
	heights := make(map[string]int, len(all))
	open := map[string]bool{}
	var visit func(p *listedPackage)
	visit = func(p *listedPackage) {
		open[p.ImportPath] = true
		h := 0
		for _, id := range p.Imports {
			imp := byID[id]
			if imp == nil || open[id] {
				continue
			}
			if _, done := heights[id]; !done {
				visit(imp)
			}
			h = max(h, heights[id]+1)
		}
		heights[p.ImportPath] = h
		delete(open, p.ImportPath)
	}
	for i := range all {
		if _, done := heights[all[i].ImportPath]; !done && !all[i].DepOnly {
			visit(&all[i])
		}
	}
	return heights
}
