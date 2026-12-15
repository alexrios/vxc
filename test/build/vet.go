package build

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/vxc/test/recovery"
)

// Vet is go test's vet setup: the analyzer flags of -vet ("-printf", none for -vet=all), whether -vet named them, the
// directory the facts and clean results of vetted packages are cached in, and the clock that renews and trims them.
type Vet struct {
	Flags    []string
	Explicit bool

	GorootFlags []string
	Analyzers   []string
	Dir         string
	Now         func() time.Time
	Engine      string
	Vxlint      string
	Facts       string
	Remote      string
}

const vetListFields = ",Dir,GoFiles,CompiledGoFiles,CgoFiles,SFiles,SysoFiles,CFiles,IgnoredGoFiles,IgnoredOtherFiles,Imports,ImportMap,Standard,Goroot,Module"

type listedVet struct {
	Dir                                                                                                       string
	GoFiles, CompiledGoFiles, CgoFiles, SFiles, SysoFiles, CFiles, IgnoredGoFiles, IgnoredOtherFiles, Imports []string
	ImportMap                                                                                                 map[string]string
	Standard, Goroot                                                                                          bool
	Module                                                                                                    json.RawMessage
}

func listFields(in Instrument) string {
	fields := "ImportPath,Export,Deps,DefaultGODEBUG,Error,Module"
	if in.Vet != nil || in.Cover != nil || in.Fuzz {
		fields += strings.Replace(vetListFields, ",Module", "", 1)
	} else {
		fields += ",GoFiles"
		if len(in.Overlay) > 0 {
			fields += ",Dir"
		}
	}
	return fields
}

// VetError is a vet run that reported problems or could not run; go test prints it as the package's build failure.
type VetError struct {
	Package, Dir, Output string
}

// Shown is the vet output with the source directory shortened against cwd, as go prints it.
func (e *VetError) Shown(cwd string) string { return ShortenDir(e.Output, e.Dir, cwd) }

// Error prints the package header go prints and the vet tool's output.
func (e *VetError) Error() string { return "# " + e.Package + "\n" + e.Output }

type vetConfig struct {
	ID                        string
	Compiler                  string
	Dir                       string
	ImportPath                string
	GoFiles                   []string
	NonGoFiles                []string
	IgnoredFiles              []string
	Module                    json.RawMessage
	ImportMap                 map[string]string
	PackageFile               map[string]string
	Standard                  map[string]bool
	PackageVetx               map[string]string
	VetxOnly                  bool
	VetxOutput                string
	Stdout                    string
	GoVersion                 string
	FixArchive                string
	SucceedOnTypecheckFailure bool
}

type vetx struct{ file, sum string }

type vetter struct {
	cfg       Vet
	tool, id  string
	env       []string
	goVersion string
	deps      map[string]listed
	export    func(name string, l listed) string
	variants  sync.Map
	sem       chan struct{}
	mu        sync.Mutex
	facts     map[string]func() factResult
	runs      map[string]*vetRun
	computed  map[string]vetx
}

func newVetter(ctx context.Context, cfg Vet, goEnv map[string]string, env []string, deps map[string]listed) (*vetter, error) {
	tool := filepath.Join(goEnv["GOTOOLDIR"], "vet")
	out, err := cachedToolID(ctx, filepath.Join(filepath.Dir(cfg.Dir), "toolid"), tool, env)
	if err != nil {
		return nil, fmt.Errorf("%w: vet tool: %w", ErrUnsupported, err)
	}
	if cfg.Dir == "" {
		return nil, fmt.Errorf("%w: no vet cache directory", ErrUnsupported)
	}
	if err := os.MkdirAll(cfg.Dir, 0o750); err != nil {
		return nil, err
	}
	if cfg.Now != nil {
		trimVet(cfg.Dir, cfg.Now())
	}
	return &vetter{
		cfg: cfg, tool: tool, id: strings.TrimSpace(string(out)) + " " + goEnv["GOOS"] + "/" + goEnv["GOARCH"], env: env, goVersion: goEnv["GOVERSION"], deps: deps,
		sem: make(chan struct{}, max(1, runtime.GOMAXPROCS(0))), facts: map[string]func() factResult{},
	}, nil
}

func trimVet(dir string, now time.Time) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			continue
		}
		age := now.Sub(info.ModTime())
		if e.IsDir() && age > tmpFor || !e.IsDir() && age > unusedFor {
			_ = os.RemoveAll(filepath.Join(dir, e.Name()))
		}
	}
}

var factFlags = []string{"-printf"}

func (v *vetter) flagsFor(l listed, vetxOnly bool) []string {
	switch {
	case vetxOnly:
		return factFlags
	case l.Goroot && !v.cfg.Explicit:
		return v.cfg.GorootFlags
	}
	return v.cfg.Flags
}

func (v *vetter) wantsFacts() bool {
	return len(v.cfg.Flags) == 0 || slices.Contains(v.cfg.Flags, "-printf")
}

func (v *vetter) skipped(l listed) bool {
	return len(l.GoFiles) == 0 && len(l.CgoFiles) == 0
}

func (v *vetter) vetImports(l listed) []string {
	if len(l.CgoFiles) == 0 {
		return l.Imports
	}
	out := make([]string, 0, len(l.Imports)+3)
	for _, imp := range l.Imports {
		if imp != "C" {
			out = append(out, imp)
		}
	}
	for _, imp := range []string{"runtime/cgo", "syscall", "unsafe"} {
		if _, ok := v.deps[imp]; ok && imp != plain(l.ImportPath) && !slices.Contains(out, imp) {
			out = append(out, imp)
		}
	}
	return out
}

func vetGoFiles(l listed) []string {
	if len(l.CgoFiles) == 0 {
		return abs(l.Dir, l.GoFiles)
	}
	out := make([]string, len(l.CompiledGoFiles))
	for i, f := range l.CompiledGoFiles {
		out[i] = f
		if !filepath.IsAbs(f) {
			out[i] = filepath.Join(l.Dir, f)
		}
	}
	return out
}

type factResult struct {
	vetx vetx
	err  error
}

type factChain struct{}

func (v *vetter) factsOf(ctx context.Context, path string) (vetx, error) {
	chain, _ := ctx.Value(factChain{}).([]string)
	if slices.Contains(chain, path) {
		return vetx{}, fmt.Errorf("%w: vet facts of %s: import cycle %s", ErrUnsupported, path, strings.Join(append(slices.Clone(chain), path), " -> "))
	}
	ctx = context.WithValue(ctx, factChain{}, append(slices.Clone(chain), path))
	v.mu.Lock()
	f, ok := v.facts[path]
	if !ok {
		f = sync.OnceValue(func() factResult { return v.computeFacts(ctx, path) })
		v.facts[path] = f
	}
	v.mu.Unlock()
	r := f()
	return r.vetx, r.err
}

func (v *vetter) computeFacts(ctx context.Context, path string) factResult {
	l, ok := v.listed(path)
	if !ok {
		return factResult{err: fmt.Errorf("%w: vet facts of %s: package not listed", ErrUnsupported, path)}
	}
	if v.skipped(l) || !v.wantsFacts() {
		return factResult{}
	}
	got, _, err := v.vet(ctx, path, nil, true)
	if err != nil {
		return factResult{err: fmt.Errorf("%w: vet facts of %s: %w", ErrUnsupported, path, err)}
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.computed == nil {
		v.computed = map[string]vetx{}
	}
	v.computed[path] = got
	return factResult{vetx: got}
}

func (v *vetter) importFacts(ctx context.Context, l listed) (map[string]vetx, error) {
	imports := v.vetImports(l)
	out := make([]factResult, len(imports))
	var wg sync.WaitGroup
	for i, imp := range imports {
		wg.Go(func() {
			defer recovery.Catch(ctx)
			out[i].err = errors.New("vet facts panicked")
			out[i].vetx, out[i].err = v.factsOf(ctx, imp)
		})
	}
	wg.Wait()
	res := map[string]vetx{}
	var errs []error
	for i, imp := range imports {
		if out[i].err != nil {
			errs = append(errs, out[i].err)
		} else if out[i].vetx.file != "" {
			res[plain(imp)] = out[i].vetx
		}
	}
	return res, errors.Join(errs...)
}

func (v *vetter) exportOf(name string, l listed) string {
	if a, ok := v.variants.Load(name); ok {
		return a.(string)
	}
	if v.export == nil {
		return l.Export
	}
	return v.export(name, l)
}

func (v *vetter) exportSum(archive string) (string, error) { return sharedExportSum(archive) }

func plain(path string) string {
	p, _, _ := strings.Cut(path, " [")
	return p
}

func (v *vetter) config(l listed, path string, over map[string]string) (vetConfig, error) {
	nonGo := slices.Concat(l.SFiles, l.CFiles)
	cfg := vetConfig{
		ID: plain(path), Compiler: "gc", Dir: l.Dir, ImportPath: plain(path),
		GoFiles: vetGoFiles(l), NonGoFiles: abs(l.Dir, nonGo), IgnoredFiles: abs(l.Dir, slices.Concat(l.IgnoredGoFiles, l.IgnoredOtherFiles)),
		ImportMap: map[string]string{}, PackageFile: map[string]string{}, Standard: map[string]bool{}, Module: l.Module,
	}
	cfg.GoVersion = "go" + strings.TrimPrefix(v.goVersion, "go")
	if len(l.Module) > 0 && string(l.Module) != "null" {
		var m struct{ GoVersion string }
		if err := json.Unmarshal(l.Module, &m); err != nil {
			return cfg, err
		}
		cfg.GoVersion = "go" + cmp.Or(m.GoVersion, "1.16")
	}
	imports := v.vetImports(l)
	for _, imp := range imports {
		cfg.ImportMap[plain(imp)] = plain(imp)
	}
	for raw, final := range l.ImportMap {
		cfg.ImportMap[raw] = plain(final)
	}
	for _, imp := range imports {
		d := v.deps[imp]
		file := cmp.Or(over[imp], over[variantKey(plain(imp))], v.exportOf(imp, d))
		switch {
		case imp == "unsafe":
		case file == "":
			return cfg, fmt.Errorf("%w: no export data for %s", ErrUnsupported, imp)
		default:
			cfg.PackageFile[plain(imp)] = file
		}
		if d.Standard {
			cfg.Standard[plain(imp)] = true
		}
	}
	return cfg, nil
}

func (v *vetter) key(l listed, cfg vetConfig, flags []string, vetxOnly bool, facts map[string]vetx) (string, error) {
	h := sha256.New()
	fmt.Fprintf(h, "vxtest vet 1\x00%s\x00%s\x00%q\x00%v\x00%s\x00", v.id, cfg.ID, flags, vetxOnly, cfg.GoVersion)
	files := slices.Concat(cfg.GoFiles, cfg.NonGoFiles, cfg.IgnoredFiles)
	sums, err := fileSums(files)
	if err != nil {
		return "", err
	}
	for i, f := range files {
		fmt.Fprintf(h, "file %s %s\x00", f, sums[i])
	}
	paths := make([]string, 0, len(cfg.ImportMap))
	for k := range cfg.ImportMap {
		paths = append(paths, k)
	}
	slices.Sort(paths)
	for _, k := range paths {
		fmt.Fprintf(h, "map %s %s\x00", k, cfg.ImportMap[k])
	}
	paths = paths[:0]
	for k := range cfg.PackageFile {
		paths = append(paths, k)
	}
	slices.Sort(paths)
	for _, k := range paths {
		sum, err := v.exportSum(cfg.PackageFile[k])
		if err != nil {
			return "", err
		}
		fmt.Fprintf(h, "import %s %s %s\x00", k, sum, facts[k].sum)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (v *vetter) vet(ctx context.Context, path string, over map[string]string, vetxOnly bool) (vetx, []byte, error) {
	for attempt := 0; ; attempt++ {
		got, out, err := v.vetOnce(ctx, path, over, vetxOnly)
		var gone *vanishedFactsError
		if !errors.As(err, &gone) {
			return got, out, err
		}
		if attempt == vanishedRetries {
			return got, out, gone.err
		}
	}
}

type vanishedFactsError struct{ err error }

func (e *vanishedFactsError) Error() string { return e.err.Error() }
func (e *vanishedFactsError) Unwrap() error { return e.err }

const vanishedRetries = 2

func (v *vetter) forgetVanished(l listed, facts map[string]vetx) bool {
	gone := false
	for _, imp := range v.vetImports(l) {
		f, ok := facts[plain(imp)]
		if !ok || f.file == "" {
			continue
		}
		if _, err := os.Stat(f.file); err != nil {
			v.mu.Lock()
			delete(v.facts, imp)
			v.mu.Unlock()
			gone = true
		}
	}
	return gone
}

func (v *vetter) vetOnce(ctx context.Context, path string, over map[string]string, vetxOnly bool) (vetx, []byte, error) {
	l, _ := v.listed(path)
	cfg, err := v.config(l, path, over)
	if err != nil {
		return vetx{}, nil, err
	}
	facts, err := v.importFacts(ctx, l)
	if err != nil {
		return vetx{}, nil, err
	}
	if v.forgetVanished(l, facts) {
		return vetx{}, nil, &vanishedFactsError{errors.New("vet facts vanished before the read")}
	}
	cfg.PackageVetx = make(map[string]string, len(facts))
	for imp, f := range facts {
		cfg.PackageVetx[imp] = f.file
	}
	cfg.VetxOnly = vetxOnly
	flags := v.flagsFor(l, vetxOnly)
	key, err := v.key(l, cfg, flags, vetxOnly, facts)
	if err != nil {
		return vetx{}, nil, err
	}
	return v.shared(ctx, path+"\x00"+key, func() (vetx, []byte, error) {
		return v.run(ctx, path, l, cfg, key, flags, facts)
	})
}

func (v *vetter) run(ctx context.Context, path string, l listed, cfg vetConfig, key string, flags []string, facts map[string]vetx) (vetx, []byte, error) {
	cached := filepath.Join(v.cfg.Dir, key+".vetx")
	if data, err := readFile(cached); err == nil {
		if v.cfg.Now != nil {
			now := v.cfg.Now()
			_ = os.Chtimes(cached, now, now)
		}
		return vetx{file: cached, sum: sumOf(data)}, nil, nil
	}
	work, err := os.MkdirTemp(v.cfg.Dir, "tmp-")
	if err != nil {
		return vetx{}, nil, err
	}
	defer os.RemoveAll(work)
	cfg.VetxOutput, cfg.Stdout = filepath.Join(work, "vet.out"), filepath.Join(work, "vet.stdout")
	js, err := json.MarshalIndent(cfg, "", "\t")
	if err != nil {
		return vetx{}, nil, err
	}
	cfgFile := filepath.Join(work, "vet.cfg")
	if err := writeFile(cfgFile, append(js, '\n')); err != nil {
		return vetx{}, nil, err
	}
	v.sem <- struct{}{}
	out, err := combinedOutput(ctx, v.tool, l.Dir, v.env, slices.Concat(flags, []string{cfgFile}))
	<-v.sem
	if err != nil {
		failed := &VetError{Package: path, Dir: l.Dir, Output: string(out)}
		if v.forgetVanished(l, facts) {
			return vetx{}, out, &vanishedFactsError{failed}
		}
		return vetx{}, out, failed
	}
	data, err := readFile(cfg.VetxOutput)
	if err != nil {
		return vetx{}, nil, fmt.Errorf("%w: vet of %s wrote no facts: %w", ErrUnsupported, path, err)
	}
	if err := publish(work, cached, data); err != nil {
		return vetx{}, nil, err
	}
	if !cfg.VetxOnly {
		if again, err := v.key(l, cfg, factFlags, true, facts); err == nil {
			_ = publish(work, filepath.Join(v.cfg.Dir, again+".vetx"), data)
		}
	}
	return vetx{file: cached, sum: sumOf(data)}, nil, nil
}

func publish(work, dst string, data []byte) error {
	tmp, err := os.CreateTemp(work, "put-")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, werr := tmp.Write(data)
	if err := errors.Join(werr, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(name, dst)
}

func sumOf(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func (b *Batch) vetTests(ctx context.Context, p Package, in Instrument, cfg importcfg, env []string) error {
	if in.Vet == nil {
		return nil
	}
	if len(p.CgoFiles) > 0 {
		return fmt.Errorf("%w: vet of a cgo package", ErrUnsupported)
	}
	v, err := b.vetterFor(ctx, *in.Vet, env)
	if err != nil {
		return err
	}
	targets, variant, err := v.targets(p)
	if err != nil {
		return err
	}
	over := map[string]string{}
	if variant != "" {
		over[variant] = cfg[p.ImportPath]
	}
	for path, archive := range cfg {
		over[variantKey(path)] = archive
		if name := path + " [" + p.ImportPath + ".test]"; b.sched != nil && v.deps[name].ImportPath != "" {
			v.variants.Store(name, archive)
		}
	}
	errs := make([]error, len(targets))
	var wg sync.WaitGroup
	for i, t := range targets {
		wg.Go(func() {
			defer recovery.Catch(ctx)
			_, _, errs[i] = v.vet(ctx, t, over, false)
		})
	}
	wg.Wait()
	return errors.Join(errs...)
}

func (b *Batch) vetWhile(ctx context.Context, p Package, in Instrument, cfg importcfg, env []string, build func() error) error {
	if in.Vet == nil {
		return build()
	}
	if b.vx != nil {
		return b.vxlintWhile(ctx, p, build)
	}
	snapshot := maps.Clone(cfg)
	vetErr := make(chan error, 1)
	recovery.Go(ctx, func() {
		err := errors.New("vet panicked")
		defer func() { vetErr <- err }()
		err = b.vetTests(ctx, p, in, snapshot, env)
	})
	buildErr := build()
	if err := <-vetErr; err != nil {
		return err
	}
	return buildErr
}

func (v *vetter) targets(p Package) (targets []string, variant string, err error) {
	name := p.ImportPath + " [" + p.ImportPath + ".test]"
	if _, ok := v.deps[name]; ok {
		targets, variant = append(targets, name), name
	} else if l, ok := v.deps[p.ImportPath]; ok && len(l.GoFiles) > 0 {
		targets = append(targets, p.ImportPath)
	}
	if x := p.ImportPath + "_test [" + p.ImportPath + ".test]"; len(p.XTestGoFiles) > 0 {
		if _, ok := v.deps[x]; !ok {
			return nil, "", fmt.Errorf("%w: external test package %s was not listed", ErrUnsupported, x)
		}
		targets = append(targets, x)
	}
	return targets, variant, nil
}

func (b *Batch) prefetchVet(ctx context.Context, in Instrument, env []string, pkgs []Package) {
	if in.Vet == nil || in.Cover != nil || in.Fuzz || b.vx != nil {
		return
	}
	go func() {
		defer recovery.Catch(ctx)
		v, err := b.vetterFor(ctx, *in.Vet, env)
		if err != nil {
			return
		}
		var wg sync.WaitGroup
		for _, p := range pkgs {
			if len(p.CgoFiles) > 0 {
				continue
			}
			targets, _, err := v.targets(p)
			if err != nil || len(targets) == 0 {
				continue
			}
			if t := targets[0]; t != p.ImportPath+"_test ["+p.ImportPath+".test]" {
				wg.Go(func() {
					defer recovery.Catch(ctx)
					_, _, _ = v.vet(ctx, t, nil, false)
				})
			}
		}
		wg.Wait()
	}()
}

func (b *Batch) vetterFor(ctx context.Context, cfg Vet, env []string) (*vetter, error) {
	b.vetOnce.Do(func() {
		deps := b.deps
		if tests, err := b.tests(); err == nil {
			deps = maps.Clone(b.deps)
			for name, l := range tests {
				if _, ok := deps[name]; !ok {
					deps[name] = l
				}
			}
		}
		b.vetter, b.vetErr = newVetter(ctx, cfg, b.env, env, deps)
		if b.vetter != nil {
			b.vetter.export = b.export
			b.sched.recallStdVet(b.vetter)
		}
	})
	return b.vetter, b.vetErr
}

func variantKey(path string) string { return "variant " + path }

func (v *vetter) listed(path string) (listed, bool) {
	if l, ok := v.deps[path]; ok {
		return l, true
	}
	l, ok := v.deps[plain(path)]
	return l, ok && plain(path) != path
}
