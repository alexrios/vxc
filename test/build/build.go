// Package build compiles and links a go test binary without go test: it generates the test main,
// compiles the test variants with go tool compile and links them with go tool link.
package build

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	gobuild "go/build"
	"go/parser"
	"go/scanner"
	"go/token"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/versatile-sh/vxc/test/envx"
)

// ErrUnsupported marks a package the native build does not handle yet; the caller builds it another way.
var ErrUnsupported = errors.New("native build: unsupported")

// Package is the package under test: its import path, directory, module, Go files by role, and its
// assembly (SFiles), object (SysoFiles) and cgo files.
type Package struct {
	ImportPath, Dir, ModulePath, GoVersion string
	ModuleVersion                          string
	GoFiles, TestGoFiles, XTestGoFiles     []string
	SFiles, SysoFiles, CgoFiles            []string
}

// Request builds the test binary of Package at Binary with Work, Env and Instrument; Batch, when set, shares the go
// env and go list answers, and Objects, when set, reuses compiled test variants.
type Request struct {
	Package    Package
	Binary     string
	Work       string
	Env        []string
	Instrument Instrument
	Batch      *Batch
	Objects    *Objects
}

type listed struct {
	ImportPath     string
	Export         string
	Deps           []string
	DefaultGODEBUG string
	Error          *struct{ Err string }
	listedVet
}

func (in Instrument) unsupported(p Package, touched bool) error {
	switch {
	case len(p.CgoFiles) > 0 && in.Cover != nil:
		return fmt.Errorf("%w: cgo with coverage", ErrUnsupported)
	case len(p.CgoFiles) > 0 && in.Trimpath:
		return fmt.Errorf("%w: cgo with -trimpath", ErrUnsupported)
	case in.Fuzz && len(in.Gcflags) > 0:
		return fmt.Errorf("%w: fuzzing with -gcflags", ErrUnsupported)
	case touched && in.Vet != nil:
		return fmt.Errorf("%w: -overlay with vet", ErrUnsupported)
	}
	return nil
}

func (b *Batch) takesOverlay(touched bool) bool {
	return !touched || (b != nil && b.sched != nil)
}

// Build writes the test binary of r.Package to r.Binary; ErrUnsupported names what it cannot build yet.
func Build(ctx context.Context, r Request) error {
	err := buildOne(ctx, r)
	if err != nil && !errors.Is(err, ErrUnsupported) && r.Batch.lostArchive() {
		return fmt.Errorf("%w: a remembered standard library archive vanished: %s", ErrUnsupported, err.Error())
	}
	return err
}

func buildOne(ctx context.Context, r Request) error {
	p, origin, touched, err := r.Instrument.overlaid(r.Package)
	if err != nil {
		return err
	}
	if err := r.Instrument.unsupported(p, touched); err != nil {
		return err
	}
	user, err := r.Instrument.userFlags(p)
	if err != nil {
		return err
	}
	b := r.Batch
	if b == nil {
		b, _ = Resolve(ctx, p.Dir, r.Env, r.Instrument, []Package{p})
	}
	if b.overlayReachesDependency(r.Instrument, p.Dir) {
		return fmt.Errorf("%w: -overlay of a dependency without the scheduled build", ErrUnsupported)
	}
	if b != nil && b.takesOverlay(touched) {
		if source, cfg, ok := b.goTestMain(p.ImportPath, r.Instrument); ok {
			return linkGoTestMain(ctx, r, b, user, source, cfg)
		}
	}
	fset := token.NewFileSet()
	funcs := &testFuncs{}
	tests, err := loadTests(fset, p.Dir, p.TestGoFiles, func(f *ast.File) error {
		return funcs.load(fset, f, "_test", &funcs.importTest, &funcs.needTest)
	})
	var xtest []*ast.File
	if err == nil {
		xtest, err = loadTests(fset, p.Dir, p.XTestGoFiles, func(f *ast.File) error {
			return funcs.load(fset, f, "_xtest", &funcs.importXtest, &funcs.needXtest)
		})
	}
	setup, held := errors.AsType[*TestFileError](err)
	switch {
	case held:
		if tests, err = importsOnly(fset, p.Dir, p.TestGoFiles); err != nil {
			return err
		}
		if xtest, err = importsOnly(fset, p.Dir, p.XTestGoFiles); err != nil {
			return err
		}
	case err != nil:
		return err
	}
	goFiles, syntax := parseAll(fset, p.ImportPath, p.Dir, p.GoFiles)
	if syntax != nil && goFiles == nil {
		return syntax
	}
	variant := slices.Concat(goFiles, tests)
	cgoFiles, err := parseAll(fset, p.ImportPath, p.Dir, p.CgoFiles)
	if err != nil {
		return err
	}
	compiled := len(variant)+len(cgoFiles) > 0
	funcs.importTest = compiled
	funcs.importXtest = len(xtest) > 0
	vImports, err := imports(variant)
	if err != nil {
		return err
	}
	cImports, err := cgoImports(cgoFiles)
	if err != nil {
		return err
	}
	vImports = append(vImports, cImports...)
	xImports, err := imports(xtest)
	if err != nil {
		return err
	}
	in := r.Instrument
	name := ""
	switch {
	case len(p.GoFiles) > 0:
		name = variant[0].Name.Name
	case len(cgoFiles) > 0:
		name = cgoFiles[0].Name.Name
	}
	own := ownArchive(p, in, name)
	roots := testRoots(p.ImportPath, slices.Concat(vImports, xImports), in, own)
	if b == nil {
		if b, err = Resolve(ctx, p.Dir, r.Env, in, []Package{p}); err != nil {
			return err
		}
	}
	env := b.env
	if in.Race && env["CGO_ENABLED"] != "1" {
		return fmt.Errorf("%w: -race without cgo", ErrUnsupported)
	}
	cfg, recompiled, rebuilt, err := b.importcfg(p.ImportPath, roots)
	if err != nil {
		return err
	}
	if held {
		return setup
	}
	if err := os.MkdirAll(r.Work, 0o750); err != nil {
		return err
	}
	var scan *gobuild.Package
	if len(p.CgoFiles) > 0 || slices.Contains(vImports, "embed") || slices.Contains(xImports, "embed") {
		if scan, err = scanDir(p, env, in.FileTags()); err != nil {
			return err
		}
	}
	c := compiler{tools: env["GOTOOLDIR"], work: r.Work, env: r.Env, goroot: env["GOROOT"], lang: lang(p.GoVersion), keepDebug: in.KeepDebug, flags: in.compileFlags(), tags: in.FileTags(), test: p.ImportPath, user: user, origin: origin}
	if in.Trimpath {
		c.trim = func(importPath string) string { return in.trimRewrite(p, importPath) }
	}
	if in.objectsUsable(p.Dir) {
		c.objs = r.Objects
	}
	if _, ok := cfg["runtime/cgo"]; ok {
		c.extld = env["CC"]
	}
	if pre, ok := b.prebuilt(p.ImportPath, compiled && !own, len(xtest) > 0, in); ok && syntax == nil && b.takesOverlay(touched) {
		maps.Copy(cfg, pre)
		return b.vetWhile(ctx, p, in, cfg, r.Env, func() error {
			return c.testMain(ctx, b, p, funcs, in, cfg, r.Binary)
		})
	}
	if recompiled {
		return fmt.Errorf("%w: a dependency imports the package under test and go's test archives are not usable", ErrUnsupported)
	}
	if in.Cover != nil {
		c.coverTool = filepath.Join(env["GOTOOLDIR"], "cover")
	}
	if compiled && !own {
		files, extra := abs(p.Dir, p.GoFiles), in.gcflags(env["GOOS"], env["GOARCH"])
		if in.covers(p.ImportPath) && len(p.GoFiles) > 0 {
			var coveragecfg string
			if files, coveragecfg, err = c.cover(ctx, "variant", p.ImportPath, variant[0].Name.Name, p.ModulePath, in.Cover.Mode, files); err != nil {
				return err
			}
			extra = append(extra, "-coveragecfg="+coveragecfg)
		}
		u := asmUnit{pkg: p.ImportPath, dir: p.Dir, obj: filepath.Join(r.Work, "variant.obj"), sfiles: p.SFiles, syso: p.SysoFiles, tags: in.FileTags()}
		var cgoGo, cgoObj []string
		if len(p.CgoFiles) > 0 {
			cenv, err := goEnv(ctx, p.Dir, r.Env, cgoEnvKeys...)
			if err != nil {
				return err
			}
			maps.Copy(cenv, env)
			cu, err := planCgo(p, scan, cenv, r.Env, filepath.Join(r.Work, "cgo.obj"))
			if err != nil {
				return err
			}
			if cgoGo, cgoObj, err = c.runCgo(ctx, cu, cenv); err != nil {
				return err
			}
			u.objects = cgoObj
			extra = append(extra, "-trimpath", strings.TrimSuffix(cu.obj, string(filepath.Separator))+"=>")
		}
		asmExtra, err := c.prepareAsm(ctx, u, env)
		if err != nil {
			return err
		}
		var embedExtra []string
		if scan != nil {
			ec, err := resolveEmbed(p.Dir, slices.Concat(scan.EmbedPatterns, scan.TestEmbedPatterns))
			if err != nil {
				return err
			}
			if embedExtra, err = c.embedcfg("variant", ec); err != nil {
				return err
			}
		}
		out, err := c.compile(ctx, p.ImportPath, in.read(cfg, vImports), slices.Concat(files, abs(p.Dir, p.TestGoFiles), cgoGo), u.complete() && len(p.CgoFiles) == 0, slices.Concat(extra, asmExtra, embedExtra)...)
		if err != nil {
			if len(p.CgoFiles) > 0 {
				if ce, ok := errors.AsType[*CompileError](err); ok {
					ce.Output = cgoTypeSig().ReplaceAllString(ce.Output, "C.")
				}
			}
			return described(err, variantDesc(p, name, in))
		}
		if err := c.finishAsm(ctx, u, env, out); err != nil {
			return err
		}
		cfg[p.ImportPath] = out
		if err := b.buildVariants(ctx, c, in, env, rebuilt, cfg, r.Work); err != nil {
			return err
		}
	}
	if len(xtest) > 0 {
		var embedExtra []string
		if scan != nil {
			ec, err := resolveEmbed(p.Dir, scan.XTestEmbedPatterns)
			if err != nil {
				return err
			}
			if embedExtra, err = c.embedcfg("xtest", ec); err != nil {
				return err
			}
		}
		out, err := c.compile(ctx, p.ImportPath+"_test", in.read(cfg, xImports), abs(p.Dir, p.XTestGoFiles), true, embedExtra...)
		if err != nil {
			return described(err, p.ImportPath+"_test ["+p.ImportPath+".test]")
		}
		cfg[p.ImportPath+"_test"] = out
	}
	if syntax != nil {
		return syntax
	}
	return b.vetWhile(ctx, p, in, cfg, r.Env, func() error {
		return c.testMain(ctx, b, p, funcs, in, cfg, r.Binary)
	})
}

func (c compiler) testMain(ctx context.Context, b *Batch, p Package, funcs *testFuncs, in Instrument, cfg importcfg, binary string) error {
	src := filepath.Join(c.work, "_testmain.go")
	if err := os.WriteFile(src, testmain(funcs, p.ImportPath, p.ModulePath, in.Cover), 0o600); err != nil {
		return err
	}
	mainFiles, mainExtra := []string{src}, []string(nil)
	if in.Cover != nil {
		var coveragecfg string
		var err error
		if mainFiles, coveragecfg, err = c.cover(ctx, "main", p.ImportPath+".test", "main", p.ModulePath, "testmain", mainFiles); err != nil {
			return err
		}
		mainExtra = []string{"-coveragecfg=" + coveragecfg}
	}
	read, err := in.readBy(cfg, src)
	if err != nil {
		return err
	}
	mainA, err := c.compile(ctx, "main", read, mainFiles, true, mainExtra...)
	if err != nil {
		return err
	}
	return c.linkTest(ctx, b, p, in, cfg, mainA, binary)
}

func linkGoTestMain(ctx context.Context, r Request, b *Batch, user userFlags, source string, cfg importcfg) error {
	p, in := r.Package, r.Instrument
	env := b.env
	if in.Race && env["CGO_ENABLED"] != "1" {
		return fmt.Errorf("%w: -race without cgo", ErrUnsupported)
	}
	if err := os.MkdirAll(r.Work, 0o750); err != nil {
		return err
	}
	c := compiler{tools: env["GOTOOLDIR"], work: r.Work, env: r.Env, goroot: env["GOROOT"], lang: lang(p.GoVersion), keepDebug: in.KeepDebug, flags: in.compileFlags(), tags: in.FileTags(), test: p.ImportPath, user: user}
	if in.Trimpath {
		c.trim = func(importPath string) string { return in.trimRewrite(p, importPath) }
	}
	if in.objectsUsable(p.Dir) {
		c.objs = r.Objects
	}
	if _, ok := cfg["runtime/cgo"]; ok {
		c.extld = env["CC"]
	}
	return b.vetWhile(ctx, p, in, cfg, r.Env, func() error {
		src, err := readFile(source)
		if err != nil {
			return err
		}
		file := filepath.Join(r.Work, "_testmain.go")
		if err := os.WriteFile(file, src, 0o600); err != nil {
			return err
		}
		read, err := in.readBy(cfg, file)
		if err != nil {
			return err
		}
		mainA, err := c.compile(ctx, "main", read, []string{file}, true)
		if err != nil {
			return err
		}
		return c.linkTest(ctx, b, p, in, cfg, mainA, r.Binary)
	})
}

func (c compiler) linkTest(ctx context.Context, b *Batch, p Package, in Instrument, cfg importcfg, mainA, binary string) error {
	godebug, err := b.godebug(p.ImportPath)
	if err != nil {
		return err
	}
	modinfo, err := b.modinfo(p, in, cfg, godebug, c.env)
	if err != nil {
		return err
	}
	return c.link(ctx, cfg, mainA, binary, godebug, modinfo)
}

var cgoTypeSig = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`\b_C2?(type|func|var|macro)_\B`) })

// TestFileError is a test file that does not parse; go test reports it as a setup failure of the test binary.
type TestFileError struct {
	Pos token.Position
	Msg string
}

// Error prints the position and the parser message as go reports them.
func (e *TestFileError) Error() string { return e.Pos.String() + ": " + e.Msg }

func importsOnly(fset *token.FileSet, dir string, names []string) ([]*ast.File, error) {
	out := make([]*ast.File, 0, len(names))
	for _, n := range names {
		f, err := parser.ParseFile(fset, join(dir, n), nil, parser.ImportsOnly|parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, nil
}

func loadTests(fset *token.FileSet, dir string, names []string, load func(*ast.File) error) ([]*ast.File, error) {
	out := make([]*ast.File, 0, len(names))
	for _, n := range names {
		f, err := parser.ParseFile(fset, join(dir, n), nil, parser.ParseComments|parser.SkipObjectResolution)
		if list, ok := errors.AsType[scanner.ErrorList](err); ok && len(list) > 0 {
			return nil, &TestFileError{Pos: list[0].Pos, Msg: list[0].Msg}
		}
		if err != nil {
			return nil, err
		}
		if err := load(f); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, nil
}

func variantDesc(p Package, name string, in Instrument) string {
	if len(p.TestGoFiles) > 0 || name == "main" || in.Cover != nil && len(in.Cover.Patterns) == 0 {
		return p.ImportPath + " [" + p.ImportPath + ".test]"
	}
	return p.ImportPath
}

func parseAll(fset *token.FileSet, pkg, dir string, names []string) ([]*ast.File, error) {
	out := make([]*ast.File, 0, len(names))
	var first error
	for _, n := range names {
		f, err := parser.ParseFile(fset, join(dir, n), nil, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			if f == nil {
				return nil, &CompileError{Package: pkg, Tool: "parse", Output: err.Error() + "\n"}
			}
			first = cmp.Or(first, error(&CompileError{Package: pkg, Tool: "parse", Output: err.Error() + "\n"}))
		}
		out = append(out, f)
	}
	return out, first
}

func cgoImports(files []*ast.File) ([]string, error) {
	var out []string
	for _, f := range files {
		for _, s := range f.Imports {
			path, err := strconv.Unquote(s.Path.Value)
			if err != nil {
				return nil, err
			}
			if path != "C" {
				out = append(out, path)
			}
		}
	}
	if len(files) > 0 {
		out = append(out, "runtime/cgo", "syscall")
	}
	return out, nil
}

func imports(files []*ast.File) ([]string, error) {
	var out []string
	for _, f := range files {
		for _, s := range f.Imports {
			path, err := strconv.Unquote(s.Path.Value)
			if err != nil {
				return nil, err
			}
			if path == "C" {
				return nil, fmt.Errorf("%w: import %q", ErrUnsupported, path)
			}
			out = append(out, path)
		}
	}
	return out, nil
}

func sorted(s []string) []string {
	slices.Sort(s)
	return s
}

func abs(dir string, names []string) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = join(dir, n)
	}
	return out
}

func lang(goVersion string) string {
	parts := strings.SplitN(goVersion, ".", 3)
	if len(parts) < 2 {
		return ""
	}
	return "go" + parts[0] + "." + parts[1]
}

var toolEnv = []string{"GOVERSION", "GOTOOLDIR", "CC", "GOOS", "GOARCH", "GOROOT", "CGO_ENABLED", "GO386", "GOAMD64", "GOARM", "GOARM64", "GOMIPS", "GOMIPS64", "GOPPC64", "GORISCV64", "GOWASM", "GOEXPERIMENT", "GOFIPS140", "GOENV"}

func goEnv(ctx context.Context, dir string, env []string, keys ...string) (map[string]string, error) {
	cmd := scopedCommand(ctx, env, "go", append([]string{"env"}, keys...)...)
	cmd.Dir, cmd.Env = dir, env
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go env: %w", err)
	}
	vals := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	if len(vals) != len(keys) {
		return nil, fmt.Errorf("go env: %d values for %d keys", len(vals), len(keys))
	}
	vars := make(map[string]string, len(keys))
	for i, k := range keys {
		vars[k] = vals[i]
	}
	return vars, nil
}

func list(ctx context.Context, dir string, env []string, fields string, args []string) ([]listed, error) {
	return listAs[listed](ctx, dir, env, fields, args)
}

func listAs[T any](ctx context.Context, dir string, env []string, fields string, args []string) ([]T, error) {
	head := []string{"list", "-e", "-buildvcs=false", "-json=" + fields}
	if strings.Contains(fields, "CompiledGoFiles") {
		head = append(head, "-compiled")
	}
	cmd := scopedCommand(ctx, env, "go", slices.Concat(head, args)...)
	cmd.Dir, cmd.Env = dir, env
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("%w: go list: %w: %s", ErrUnsupported, err, strings.TrimSpace(stderr.String()))
	}
	var all []T
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var l T
		if err := dec.Decode(&l); errors.Is(err, io.EOF) {
			return all, nil
		} else if err != nil {
			return nil, err
		}
		all = append(all, l)
	}
}

type importcfg map[string]string

func (c importcfg) write(path string, extra ...string) error {
	keys := make([]string, 0, len(c))
	for k := range c {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	var b strings.Builder
	for _, k := range keys {
		fmt.Fprintf(&b, "packagefile %s=%s\n", k, c[k])
	}
	for _, e := range extra {
		b.WriteString(e)
	}
	return os.WriteFile(path, []byte(b.String()), 0o600)
}

func (in Instrument) read(cfg importcfg, imports []string) importcfg {
	if in.Cover != nil {
		return cfg
	}
	out := make(importcfg, len(imports))
	for _, imp := range imports {
		if archive, ok := cfg[plain(imp)]; ok {
			out[plain(imp)] = archive
		}
	}
	return out
}

func (in Instrument) readBy(cfg importcfg, file string) (importcfg, error) {
	parsed, err := importsOnly(token.NewFileSet(), filepath.Dir(file), []string{filepath.Base(file)})
	if err != nil {
		return nil, err
	}
	paths, err := imports(parsed)
	return in.read(cfg, paths), err
}

type compiler struct {
	tools, work, lang, extld, coverTool, test, goroot string
	env, flags, tags                                  []string
	keepDebug                                         bool
	objs                                              *Objects
	user                                              userFlags
	trim                                              func(importPath string) string
	origin                                            map[string]string
}

type userFlags struct {
	gc, asm, ld []string
	pgo         string
}

func (in Instrument) userFlags(p Package) (userFlags, error) {
	var u userFlags
	var err error
	if u.gc, err = in.Gcflags.For(p, in.Cwd); err != nil {
		return u, err
	}
	if u.asm, err = in.Asmflags.For(p, in.Cwd); err != nil {
		return u, err
	}
	if u.ld, err = in.Ldflags.For(p, in.Cwd); err != nil {
		return u, err
	}
	if in.PGO != "" && in.PGO != "off" {
		u.pgo = "-pgoprofile=" + in.PGO
	}
	return u, nil
}

func (c compiler) trimpath(pkg, dir string) string {
	if c.trim == nil {
		return dir + "=>"
	}
	switch pkg {
	case "main":
		pkg = c.test + ".test"
	case c.test + "_test":
		pkg = c.test
	}
	return c.trim(pkg) + dir + "=>"
}

// CompileError is a failed tool run with its output; Desc is the header go prints for a failed compile and Dir the
// directory of the sources, whose prefix go shortens in the output.
type CompileError struct {
	Package, Tool, Desc, Dir, Work, Output string
}

// Header is the text after "# " that go test prints above a compile failure.
func (e *CompileError) Header() string { return cmp.Or(e.Desc, e.Package) }

// Shown is the tool output with the source directory shortened against cwd, as go prints it.
func (e *CompileError) Shown(cwd string) string { return ShortenDir(e.Output, e.Dir, cwd) }

// ShortenDir rewrites the occurrences of dir that start a word or a line of out to dir relative to cwd, as go does.
func ShortenDir(out, dir, cwd string) string {
	if dir == "" {
		return out
	}
	rel := dir
	if r, err := filepath.Rel(cwd, dir); err == nil && len(r) < len(dir) {
		rel = r
	}
	s := "\n" + out
	s = strings.ReplaceAll(s, " "+dir, " "+rel)
	s = strings.ReplaceAll(s, "\n"+dir, "\n"+rel)
	s = strings.ReplaceAll(s, "\n\t"+dir, "\n\t"+rel)
	return strings.TrimPrefix(s, "\n")
}

// Error prints the package header go prints and the tool's output.
func (e *CompileError) Error() string { return "# " + e.Package + "\n" + e.Output }

func (c compiler) run(ctx context.Context, pkg, tool string, args []string) error {
	return c.runIn(ctx, c.work, pkg, tool, args)
}

func (c compiler) runIn(ctx context.Context, dir, pkg, tool string, args []string) error {
	return c.tool(ctx, dir, pkg, filepath.Join(c.tools, tool), args, c.env)
}

func combinedOutput(ctx context.Context, path, dir string, env, args []string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Dir, cmd.Env = dir, env
	return cmd.CombinedOutput()
}

func toolOutput(ctx context.Context, path string, env []string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Env = env
	return cmd.Output()
}

func (c compiler) tool(ctx context.Context, dir, pkg, path string, args, env []string) error {
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Dir, cmd.Env = dir, env
	out, err := cmd.CombinedOutput()
	if err != nil {
		return &CompileError{Package: pkg, Tool: filepath.Base(path), Work: c.work, Output: string(out)}
	}
	return nil
}

func sourceDir(files []string, work string) string {
	for _, f := range files {
		if !strings.HasPrefix(f, work+string(filepath.Separator)) {
			return filepath.Dir(f)
		}
	}
	return ""
}

func described(err error, desc string) error {
	if ce, ok := errors.AsType[*CompileError](err); ok && ce.Tool == "compile" {
		ce.Desc = desc
	}
	return err
}

func (c compiler) compile(ctx context.Context, pkg string, cfg importcfg, files []string, complete bool, extra ...string) (string, error) {
	name := strings.NewReplacer("/", "_", ".", "_").Replace(pkg)
	out := filepath.Join(c.work, name+".a")
	cf := filepath.Join(c.work, name+".importcfg")
	if err := cfg.write(cf); err != nil {
		return "", err
	}
	args := []string{"-p", pkg}
	if complete {
		args = append(args, "-complete")
	}
	args = append(args, "-nolocalimports", "-pack")
	if pkg == "main" && !c.keepDebug {
		args = append(args, "-dwarf=false")
	}
	if c.lang != "" && pkg != "main" {
		args = append(args, "-lang="+c.lang)
	}
	if c.user.pgo != "" {
		args = append(args, c.user.pgo)
	}
	args = slices.Concat(args, c.flags, c.user.gc, extra)
	cacheable := complete && len(extra) == 0
	hit, keep := false, func() {}
	if cacheable {
		hit, keep = c.cached(ctx, pkg, cfg, slices.Concat(args, []string{"-trimpath", c.trimpath(pkg, "$WORK")}), files, out)
	}
	if hit {
		return out, nil
	}
	if err := c.run(ctx, pkg, "compile", slices.Concat([]string{"-o", out, "-importcfg", cf, "-trimpath", c.trimpath(pkg, c.work)}, args, files)); err != nil {
		if ce, ok := errors.AsType[*CompileError](err); ok {
			ce.Dir = sourceDir(files, c.work)
		}
		return "", err
	}
	keep()
	return out, nil
}

func (c compiler) link(ctx context.Context, cfg importcfg, mainA, binary, godebug, modinfo string) error {
	cf := filepath.Join(c.work, "link.importcfg")
	if err := cfg.write(cf, fmt.Sprintf("modinfo %q\n", modinfo)); err != nil {
		return err
	}
	args := slices.Concat([]string{"-o", binary, "-importcfg", cf, "-buildmode=exe"}, c.flags)
	if !c.keepDebug {
		args = append(args, "-s", "-w")
	}
	if godebug != "" {
		args = append(args, "-X=runtime.godebugDefault="+godebug)
	}
	args = append(slices.Concat(args, c.user.ld), "-X", "testing.testBinary=1")
	if c.extld != "" && !slices.ContainsFunc(c.user.ld, func(a string) bool { return a == "-extld" || strings.HasPrefix(a, "-extld=") }) {
		args = append(args, "-extld="+c.extld)
	}
	env := c.env
	switch {
	case c.trim != nil:
		env = append(slices.Clone(env), "GOROOT=")
	case c.goroot != "":
		env = append(slices.Clone(env), "GOROOT="+c.goroot)
	}
	return c.tool(ctx, c.work, "link", filepath.Join(c.tools, "link"), append(args, mainA), env)
}

func scopedCommand(ctx context.Context, env []string, name string, args ...string) *exec.Cmd {
	path, err := envx.LookPath(env, true, name)
	if err != nil {
		return &exec.Cmd{Path: name, Args: append([]string{name}, args...), Err: err}
	}
	return exec.CommandContext(ctx, path, args...)
}
