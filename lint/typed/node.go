package typed

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"go/types"
	"go/version"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"

	"github.com/versatile-sh/vxc/kit/cache"
	"github.com/versatile-sh/vxc/kit/debug"
	"github.com/versatile-sh/vxc/kit/load"
	"github.com/versatile-sh/vxc/kit/port"
	"github.com/versatile-sh/vxc/lint/coverage"
	"github.com/versatile-sh/vxc/lint/typed/internal/gcshallow"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

const schema = "vxlint-typed-16"

type node struct {
	g          *graph
	pkg        *Package
	root       bool
	mode       mode
	run        []*analysis.Analyzer
	reports    map[*analysis.Analyzer]bool
	runKey     string
	deps       []*node
	dependents []*node
	pending    atomic.Int64
	remUsers   atomic.Int64
	prio, seq  int

	key        cache.Key
	out        cache.Key
	export     []byte
	records    factSet
	loaded     factSet
	findings   []finding
	fixes      []port.FindingFix
	pkgNames   map[string]string
	fileHashes map[string][32]byte
	hit        bool
	checked    bool
	depErrors  bool
	failed     bool
	uncompiled bool
	cut        bool

	analyzerErrs []error

	factsOnce  sync.Once
	factsMap   map[factKey]analysis.Fact
	resolved   sync.Map
	indexed    sync.Map
	exportOnce sync.Once
	decodeOnce sync.Once
	rv         resultNameMemo
	decodeErr  error
	hasFacts   bool
	fixesSaved bool
	hasFixes   bool
	types      *types.Package
	deep       cache.Key
	exportFile string
	ignored    []string
	ignoredOK  bool
	other      []string
	otherErr   error
	otherOK    bool
	kept       cache.Key
}

const typecheckRule = "typecheck"

type finding struct {
	File               string
	Line, Col, Offset  int
	Rule, Message, Pkg string
	MainFile           string
	MainLine, MainCol  int
	Nth                int
	Seq                int
	From, To           int
}

func (f finding) finding() port.Finding {
	return port.Finding{Pos: token.Position{Filename: f.File, Line: f.Line, Column: f.Col, Offset: f.Offset}, Rule: f.Rule, Message: f.Message, Main: token.Position{Filename: f.MainFile, Line: f.MainLine, Column: f.MainCol}, Nth: f.Nth, Seq: f.Seq, Lines: port.LineRange{From: f.From, To: f.To}}
}

func write(b *bytes.Buffer, parts ...string) {
	for _, p := range parts {
		var n [binary.MaxVarintLen64]byte
		b.Write(n[:binary.PutUvarint(n[:], uint64(len(p)))])
		b.WriteString(p)
	}
}

func (n *node) fileCount() int {
	if len(n.pkg.Compiled) > 0 {
		return len(n.pkg.Compiled)
	}
	return len(n.pkg.GoFiles) + len(n.pkg.CgoFiles)
}

func (n *node) files() []string {
	if len(n.pkg.Compiled) > 0 {
		return n.pkg.Compiled
	}
	out := make([]string, 0, len(n.pkg.GoFiles)+len(n.pkg.CgoFiles))
	for _, f := range n.pkg.GoFiles {
		out = append(out, filepath.Join(n.pkg.Dir, f))
	}
	for _, f := range n.pkg.CgoFiles {
		out = append(out, filepath.Join(n.pkg.Dir, f))
	}
	return out
}

func goPosition(fset *token.FileSet, pos token.Pos) token.Position {
	if p := fset.Position(pos); strings.HasSuffix(p.Filename, ".go") {
		return p
	}
	return fset.PositionFor(pos, false)
}

func (n *node) sourcePath(name string) string {
	if len(n.pkg.CgoFiles) == 0 || filepath.Dir(name) == n.pkg.Dir {
		return name
	}
	if base := filepath.Base(name); slices.Contains(n.pkg.CgoFiles, base) {
		return filepath.Join(n.pkg.Dir, base)
	}
	return name
}

func (n *node) ignoredFiles() []string {
	if !n.ignoredOK {
		n.ignoredOK = true
		if !n.immutable() {
			n.ignored = n.g.dirIgnoredFiles(n.pkg.Dir)
		}
	}
	return n.ignored
}

func (n *node) otherFiles() []string {
	if !n.otherOK {
		n.otherOK = true
		if p := n.pkg; !n.immutable() && (p.ForTest == "" || p.Path() == p.ForTest) {
			n.other, n.otherErr = n.g.dirOtherFiles(p.Dir)
		}
	}
	return n.other
}

type dirExtraEntry struct {
	scanOnce    sync.Once
	readDirErr  error
	needIgnored bool
	needOther   bool

	ignoredOnce sync.Once
	ignored     []string

	otherOnce sync.Once
	other     []string
	otherErr  error
}

type fileSumEntry struct {
	once sync.Once
	sum  cache.Key
	err  error
}

func isOtherExt(ext string) bool {
	switch ext {
	case ".c", ".cc", ".cpp", ".cxx", ".m", ".h", ".hh", ".hpp", ".hxx", ".f", ".F", ".for", ".f90", ".s", ".S", ".sx", ".swig", ".swigcxx", ".syso":
		return true
	default:
		return false
	}
}

func (g *graph) buildLoadConfig(dir string) load.Config {
	g.loadCfgOnce.Do(func() {
		e := g.env
		cfg := load.FromGoEnv(map[string]string{
			"GOROOT":      e.GOROOT,
			"GOOS":        e.GOOS,
			"GOARCH":      e.GOARCH,
			"GOVERSION":   e.GoVersion,
			"CGO_ENABLED": e.CgoEnabled,
			"GOFLAGS":     e.GoFlags,
		}, "")
		if len(e.Tags) > 0 {
			cfg.Tags = e.Tags
		}
		g.loadCfg = cfg
	})
	cfg := g.loadCfg
	cfg.Dir = dir
	return cfg
}

func (g *graph) dirExtra(dir string) *dirExtraEntry {
	if v, ok := g.dirExtras.Load(dir); ok {
		return v.(*dirExtraEntry)
	}
	v, _ := g.dirExtras.LoadOrStore(dir, &dirExtraEntry{})
	return v.(*dirExtraEntry)
}

func (g *graph) scanDirExtra(dir string, de *dirExtraEntry) {
	de.scanOnce.Do(func() {
		ents, err := os.ReadDir(dir)
		if err != nil {
			de.readDirErr = err
			de.needIgnored = true
			de.needOther = true
			return
		}
		known := g.dirKnownGo[dir]
		for _, e := range ents {
			if e.IsDir() {
				continue
			}
			name := e.Name()
			ext := filepath.Ext(name)
			if !de.needOther && isOtherExt(ext) {
				de.needOther = true
			}
			if !de.needIgnored && len(name) > 0 && name[0] != '_' && name[0] != '.' && ext == ".go" {
				if e.Type() != 0 || !known[name] {
					de.needIgnored = true
				}
			}
		}
	})
}

func (g *graph) dirIgnoredFiles(dir string) []string {
	de := g.dirExtra(dir)
	g.scanDirExtra(dir, de)
	if !de.needIgnored {
		return nil
	}
	de.ignoredOnce.Do(func() {
		de.ignored = load.IgnoredFiles(g.buildLoadConfig(dir), dir)
	})
	return de.ignored
}

func (g *graph) dirOtherFiles(dir string) ([]string, error) {
	de := g.dirExtra(dir)
	g.scanDirExtra(dir, de)
	if !de.needOther {
		return nil, nil
	}
	de.otherOnce.Do(func() {
		de.other, de.otherErr = load.OtherFiles(g.buildLoadConfig(dir), dir)
	})
	return de.other, de.otherErr
}

func (g *graph) extraFileSum(path string) (cache.Key, error) {
	var fe *fileSumEntry
	if v, ok := g.extraFileSums.Load(path); ok {
		fe = v.(*fileSumEntry)
	} else {
		v, _ := g.extraFileSums.LoadOrStore(path, &fileSumEntry{})
		fe = v.(*fileSumEntry)
	}
	fe.once.Do(func() {
		src, err := os.ReadFile(path)
		if err != nil {
			fe.err = err
			return
		}
		fe.sum = sha256.Sum256(src)
	})
	return fe.sum, fe.err
}

func (n *node) immutable() bool {
	if n.pkg.Standard {
		return true
	}
	mc := n.g.env.ModCache
	return mc != "" && strings.HasPrefix(n.pkg.Dir, mc+string(filepath.Separator)) && n.pkg.Module != nil && n.pkg.Module.Version != ""
}

func (n *node) vendored() bool {
	if !n.g.opts.Levers.VendorDeps || n.root || n.pkg.Module == nil || n.pkg.Module.Main {
		return false
	}
	for _, root := range n.g.vendorDirs {
		if strings.HasPrefix(n.pkg.Dir, root) {
			return true
		}
	}
	return false
}

func (n *node) bodies() bool {
	return n.mode != modeSig || !n.g.opts.Levers.SignatureOnlyDeps
}

func (n *node) computeKey(srcs [][]byte) cache.Key {
	g := n.g
	var b bytes.Buffer
	e := g.env
	write(&b, schema, g.opts.Version, g.opts.Settings, e.GoVersion, e.GOOS, e.GOARCH, e.CgoEnabled, e.GoFlags, e.Experiment, e.GOROOT, strings.Join(e.Tags, ","))
	write(&b, n.mode.String(), fmt.Sprint(n.bodies()), n.pkg.ID, n.pkg.Name, n.pkg.Dir, n.goVersion())
	b.WriteString(n.runKey)
	if n.mode == modeFull {
		b.WriteString(g.opts.rootSalt)
	}
	b.Write(n.kept[:])
	conf := g.confs.of(n.pkg.Dir)
	b.Write(conf[:])
	files := n.files()
	if n.immutable() {
		if m := n.pkg.Module; m != nil {
			write(&b, m.Path, m.Version)
		}
		write(&b, files...)
	} else {
		for i, f := range files {
			var sum cache.Key
			if len(n.pkg.Sums) == len(files) {
				sum = n.pkg.Sums[i]
			} else {
				sum = sha256.Sum256(srcs[i])
			}
			write(&b, f, string(sum[:]))
		}
	}
	if n.mode != modeSig {
		n.writeUnbuilt(&b)
	}
	for _, d := range n.deps {
		k := d.key
		if g.opts.Levers.Cutoff {
			k = d.out
		}
		write(&b, d.pkg.ID, string(k[:]))
	}
	return sha256.Sum256(b.Bytes())
}

func (n *node) writeUnbuilt(b *bytes.Buffer) {
	for _, f := range slices.Concat(n.ignoredFiles(), n.otherFiles()) {
		sum, err := n.g.extraFileSum(f)
		if err != nil {
			write(b, f, "unreadable: "+err.Error())
			continue
		}
		write(b, f, string(sum[:]))
	}
	if n.otherErr != nil {
		write(b, "other files: "+n.otherErr.Error())
	}
}

func (n *node) goVersion() string {
	m := n.pkg.Module
	switch {
	case n.pkg.Standard || m == nil:
		var toolchain string
		if n.g != nil {
			toolchain = n.g.env.GoVersion
		}
		return toolchainVersion(toolchain, runtime.Version())
	case m.GoVersion == "":
		return missingDirectiveVersion
	}
	return "go" + m.GoVersion
}

func toolchainVersion(toolchain, built string) string {
	v, b := release(toolchain), release(built)
	if !version.IsValid(v) || (version.IsValid(b) && version.Compare(version.Lang(v), version.Lang(b)) > 0) {
		return b
	}
	return v
}

func release(goVersion string) string {
	for part := range strings.FieldsSeq(goVersion) {
		if strings.HasPrefix(part, "go1.") {
			return part
		}
	}
	return ""
}

var syntaxOnly = sync.OnceValue(func() map[string]bool {
	set := map[string]bool{inspect.Analyzer.Name: true}
	inv, _ := coverage.Load()
	for _, l := range inv.Linters {
		if l.Load == "Syntax" {
			set[l.Name] = true
		}
	}
	return set
})

const missingDirectiveVersion = "go1.16"

var (
	nodeHit    = debug.NewCounter("typed.node.hit")
	nodeCheck  = debug.NewSpan("typed.node.check")
	nodeDecode = debug.NewSpan("typed.decode")
	budgetWait = debug.NewSpan("typed.budget.wait")
	irRoot     = debug.NewSpan("typed.ir.root")
	irDep      = debug.NewSpan("typed.ir.dependency")
)

const irAnalyzer = "buildir"

func (n *node) process(ctx context.Context) {
	for _, d := range n.deps {
		if d.failed {
			n.failed = true
			return
		}
	}
	if !n.keyed() && n.fromExport() {
		return
	}
	var srcs [][]byte
	var err error
	n.phase(ctx, "read", func() { srcs, err = n.read() })
	if err != nil {
		n.failed = true
		n.g.fail(n.pkg.ID, err)
		return
	}
	if n.keyed() {
		n.phase(ctx, "key", func() { n.key = n.computeKey(srcs) })
	}
	n.reuse()
	hit := false
	n.phase(ctx, "cacheload", func() { hit = n.load() })
	if hit {
		nodeHit.Add(1)
		n.noteIllTyped(slices.ContainsFunc(n.findings, func(f finding) bool { return f.Rule == typecheckRule }))
		return
	}
	if n.fromExport() {
		return
	}
	if n.mode == modeFacts && n.pkg.Standard && len(n.pkg.CgoFiles) > 0 && len(n.pkg.Compiled) == 0 {
		if n.uncompiled = !n.g.compileStd(ctx, n); !n.uncompiled {
			if srcs, err = n.read(); err != nil {
				n.failed = true
				n.g.fail(n.pkg.ID, err)
				return
			}
		}
	}
	end := nodeCheck.Start()
	err = n.check(ctx, srcs)
	end()
	if err != nil {
		n.failed = true
		n.g.fail(n.pkg.ID, err)
		return
	}
	n.checked = true
	if len(n.analyzerErrs) > 0 {
		for _, e := range n.analyzerErrs {
			n.g.fail(n.pkg.ID, e)
		}
		return
	}
	n.save()
}

func (n *node) releaseRef() {
	if n.remUsers.Add(-1) != 0 {
		return
	}
	stack := []*node{n}
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		cur.release()
		for _, dep := range cur.deps {
			if dep.remUsers.Add(-1) == 0 {
				stack = append(stack, dep)
			}
		}
	}
}

func (n *node) release() {
	n.export = nil
	n.records = factSet{}
	n.loaded = factSet{}
	n.resolved.Clear()
	n.indexed.Clear()
	n.rv.fset = nil
	n.rv.files = nil
	n.rv.renamed = nil
	if n.g.universe == nil {
		n.factsMap = nil
		if n.types != nil {
			n.g.byTypes.Delete(n.types)
			n.types = nil
		}
	}
}

func (n *node) weight(fset *token.FileSet, syntax []*ast.File, skipped int) int64 {
	w := int64(-skipped)
	for _, f := range syntax {
		w += int64(fset.File(f.FileStart).Size())
	}
	if n.mode == modeSig {
		w /= 4
	}
	return w
}

func (n *node) read() ([][]byte, error) {
	files := n.files()
	srcs := make([][]byte, len(files))
	if n.g.opts.Store != nil && (n.immutable() || len(n.pkg.Sums) == len(files)) {
		return srcs, nil
	}
	for i, f := range files {
		b, err := n.readSource(f)
		if err != nil {
			return nil, err
		}
		srcs[i] = b
	}
	return srcs, nil
}

func (n *node) check(ctx context.Context, srcs [][]byte) error {
	files := n.files()
	fset := token.NewFileSet()
	if n.g.opts.Levers.SharedImports {
		fset = n.g.fset
	}
	pmode := parseMode(n.mode, n.run)
	var syntax []*ast.File
	var typeErrs []error
	var rerr error
	n.phase(ctx, "parse", func() {
		if n.g.want != nil && n.strippable() && pmode&parser.SkipObjectResolution != 0 {
			var ok bool
			if syntax, ok = n.parseKept(fset, files, srcs); ok {
				return
			}
		}
		for i, name := range files {
			src := srcs[i]
			if src == nil {
				b, err := n.readSource(name)
				if err != nil {
					rerr = err
					return
				}
				src = b
				if n.collectFixes() {
					srcs[i] = b
				}
			}
			src = cgoLines(n.pkg.Dir, name, src, n.pkg.CgoFiles)
			f, err := parser.ParseFile(fset, name, src, pmode)
			if err != nil {
				typeErrs = append(typeErrs, err)
			}
			if f != nil {
				syntax = append(syntax, f)
			}
		}
	})
	if rerr != nil {
		return rerr
	}
	if !n.collectFixes() {
		srcs = nil
	}
	before := 0
	if n.g.want != nil && n.strippable() {
		before = declBytes(syntax)
	}
	stripped := n.stripBodies(syntax) > 0
	skipped := 0
	if stripped {
		skipped = before - declBytes(syntax)
	}
	w := n.weight(fset, syntax, skipped)
	wait := budgetWait.Start()
	n.g.budget.acquire(w)
	wait()
	defer n.g.budget.release(w)
	imp := &importer{n: n, fset: fset, imports: map[string]*types.Package{"unsafe": types.Unsafe}}
	conf := types.Config{
		Importer:         imp,
		IgnoreFuncBodies: !n.bodies(),
		FakeImportC:      len(n.pkg.Compiled) == 0,
		Sizes:            types.SizesFor("gc", n.g.env.GOARCH),
		GoVersion:        n.goVersion(),
		Error: func(err error) {
			var te types.Error
			if stripped && errors.As(err, &te) && te.Soft && unusedImport(te.Msg) {
				return
			}
			typeErrs = append(typeErrs, err)
		},
	}
	var info *types.Info
	if n.mode != modeSig {
		info = sizedInfo(fset, syntax, skipped)
	}
	var pkg *types.Package
	n.phase(ctx, "typecheck", func() { pkg, _ = conf.Check(n.pkg.Path(), fset, syntax, info) })
	if len(typeErrs) > 0 {
		n.depErrors = true
		if n.mode == modeFull {
			n.findings = append(n.findings, n.typecheckFindings(fset, typeErrs)...)
			n.noteIllTyped(true)
		}
	}
	if n.mode == modeFull || (n.mode != modeSig && len(typeErrs) == 0) {
		n.run = n.pruneRun(syntax, info)
		if err := n.analyze(ctx, fset, syntax, pkg, info, imp.imports, len(typeErrs) > 0); err != nil && (n.mode == modeFull || len(n.pkg.CgoFiles) == 0) {
			return err
		} else if err != nil {
			n.depErrors = true
		}
		if n.mode != modeFull && len(n.pkg.CgoFiles) > 0 && len(n.analyzerErrs) > 0 {
			n.analyzerErrs = nil
			n.depErrors = true
		}
		if len(n.fixes) > 0 {
			n.fileHashes = collectFileHashes(files, srcs, n.fixes)
		}
	}
	syntax, info, srcs = nil, nil, nil
	var data []byte
	var werr error
	n.phase(ctx, "exportencode", func() { data, werr = gcshallow.IExportShallow(fset, pkg, nil) })
	if werr != nil {
		return fmt.Errorf("%s: export data: %w", n.pkg.ID, werr)
	}
	n.export = data
	if n.keyed() {
		n.phase(ctx, "outhash", func() {
			if n.exportable() {
				n.out = n.exportOut()
				return
			}
			n.out = n.outHash(pkg)
		})
	}
	return nil
}

func (n *node) typecheckFindings(fset *token.FileSet, errs []error) []finding {
	var out []finding
	add := func(p token.Position, msg string) {
		out = append(out, finding{File: n.sourcePath(p.Filename), Line: p.Line, Col: p.Column, Offset: p.Offset, Rule: typecheckRule, Message: msg})
	}
	for _, err := range errs {
		var list scanner.ErrorList
		var te types.Error
		switch {
		case errors.As(err, &list):
			for _, e := range list {
				add(e.Pos, e.Msg)
			}
		case errors.As(err, &te):
			add(goPosition(fset, te.Pos), te.Msg)
		default:
			add(token.Position{}, err.Error())
		}
	}
	return out
}

func (n *node) outHash(pkg *types.Package) cache.Key {
	if !n.g.opts.Levers.Cutoff {
		return n.key
	}
	var b bytes.Buffer
	b.WriteString(fingerprint(pkg))
	for _, h := range n.records.Heads {
		write(&b, h.Analyzer, h.Obj, h.Type)
	}
	write(&b, string(n.records.Stream))
	for _, d := range n.deps {
		write(&b, d.pkg.ID, string(d.out[:]))
	}
	return sha256.Sum256(b.Bytes())
}

type importer struct {
	n       *node
	fset    *token.FileSet
	imports map[string]*types.Package
}

func (i *importer) Import(path string) (*types.Package, error) { return i.ImportFrom(path, "", 0) }

func (i *importer) ImportFrom(path, _ string, _ types.ImportMode) (*types.Package, error) {
	if path == "unsafe" {
		return types.Unsafe, nil
	}
	id := path
	if m, ok := i.n.pkg.ImportMap[path]; ok {
		id = m
	}
	if p := i.imports[path]; p != nil && p.Complete() {
		return p, nil
	}
	d := i.n.g.byID[id]
	if d == nil {
		return nil, fmt.Errorf("package %q has no export data", id)
	}
	if i.n.g.opts.Levers.SharedImports {
		end := i.n.span("exportdecode")
		p, err := d.decoded()
		end()
		if err == nil {
			i.imports[path] = p
		}
		return p, err
	}
	return i.read(d)
}

func (i *importer) read(d *node) (*types.Package, error) {
	if p := i.imports[d.pkg.Path()]; p != nil && p.Complete() {
		return p, nil
	}
	for _, x := range d.deps {
		if _, err := i.read(x); err != nil {
			return nil, err
		}
	}
	data := d.exportData()
	if data == nil {
		return nil, fmt.Errorf("package %q has no export data", d.pkg.ID)
	}
	return gcshallow.IImportShallow(i.fset, gcshallow.GetPackagesFromMap(i.imports), data, d.pkg.Path(), nil)
}

func (n *node) decoded() (*types.Package, error) {
	n.decodeOnce.Do(func() { n.decodeErr = n.decode() })
	if n.decodeErr != nil {
		return nil, n.decodeErr
	}
	return n.types, nil
}

func (n *node) decode() error {
	if n.types.Complete() {
		return nil
	}
	for _, d := range n.deps {
		if _, err := d.decoded(); err != nil {
			return err
		}
	}
	defer nodeDecode.Start()()
	view := map[string]*types.Package{"unsafe": types.Unsafe}
	var walk func(*node)
	walk = func(d *node) {
		for _, x := range d.deps {
			if _, ok := view[x.pkg.Path()]; !ok {
				view[x.pkg.Path()] = x.types
				walk(x)
			}
		}
	}
	walk(n)
	view[n.pkg.Path()] = n.types
	if n.exportFile != "" {
		return n.readExport(view)
	}
	data := n.exportData()
	if data == nil {
		return fmt.Errorf("package %q has no export data", n.pkg.ID)
	}
	if _, err := gcshallow.IImportShallow(n.g.fset, gcshallow.GetPackagesFromMap(view), data, n.pkg.Path(), nil); err != nil {
		return err
	}
	n.export = nil
	return nil
}

func (n *node) noteIllTyped(ill bool) {
	if ill && n.mode == modeFull && n.g.opts.SkipOnIllTyped {
		n.g.illTyped.Store(true)
	}
}

func (n *node) analyze(ctx context.Context, fset *token.FileSet, syntax []*ast.File, pkg *types.Package, info *types.Info, imports map[string]*types.Package, illTyped bool) error {
	if n.g.illTyped.Load() {
		n.cut = true
		n.g.cut.Store(true)
		return nil
	}
	if len(n.run) == 0 {
		return nil
	}
	defer n.installResultNames(pkg, fset)()
	facts := newFactStore(n, imports)
	if n.skipsIR() {
		irSkips.Store(pkg, factless)
		defer irSkips.Delete(pkg)
	}
	var module *analysis.Module
	if m := n.pkg.Module; m != nil {
		module = &analysis.Module{Path: m.Path, Version: m.Version, GoVersion: m.GoVersion}
	}
	results := make([]any, len(n.run))
	found := make([][]finding, len(n.run))
	var foundFixes [][]port.FindingFix
	var fixCtx *fixCollector
	if n.collectFixes() {
		foundFixes = make([][]port.FindingFix, len(n.run))
		fixCtx = newFixCollector(n, fset, syntax)
	}
	errs := make([]error, len(n.run))
	ignored, other := n.ignoredFiles(), n.otherFiles()
	if n.otherErr != nil {
		return fmt.Errorf("%s: listing the non-Go files: %w", n.pkg.ID, n.otherErr)
	}
	typesSizes := types.SizesFor("gc", n.g.env.GOARCH)
	var index map[*analysis.Analyzer]int
	var done []chan struct{}
	var remConsumers []atomic.Int32
	runOne := func(i int, a *analysis.Analyzer) {
		if illTyped && !syntaxOnly()[a.Name] {
			errs[i] = errSkipped
			return
		}
		of := make(map[*analysis.Analyzer]any, len(a.Requires))
		for _, r := range a.Requires {
			j := index[r]
			<-done[j]
			if errs[j] != nil {
				errs[i] = errSkipped
				return
			}
			of[r] = results[j]
			if remConsumers[j].Add(-1) == 0 {
				results[j] = nil
			}
		}
		if sem := n.g.anSem; sem != nil {
			sem <- struct{}{}
			defer func() { <-sem }()
		}
		pass := &analysis.Pass{
			Analyzer:     a,
			Fset:         fset,
			Files:        syntax,
			OtherFiles:   other,
			IgnoredFiles: ignored,
			Pkg:          pkg,
			TypesInfo:    info,
			TypesSizes:   typesSizes,
			ResultOf:     of,
			ReadFile:     os.ReadFile,
			Module:       module,
			Report: func(d analysis.Diagnostic) {
				if !n.reports[a] {
					return
				}
				p := goPosition(fset, d.Pos)
				if p.Filename != "" && filepath.Ext(p.Filename) != ".go" && filepath.Base(p.Filename) != "go.mod" {
					return
				}
				col := p.Column
				lineOnly, to, ranged := typedapi.ParseCategory(d.Category)
				if lineOnly {
					col = 0
				}
				from := 0
				if ranged {
					from = p.Line
				}
				idx := len(found[i])
				found[i] = append(found[i], finding{File: n.sourcePath(p.Filename), Line: p.Line, Col: col, Offset: p.Offset, Rule: n.g.report[a], Message: d.Message, From: from, To: to})
				if fixCtx != nil && len(d.SuggestedFixes) > 0 {
					if sfs := fixCtx.collect(d.SuggestedFixes); len(sfs) > 0 {
						foundFixes[i] = append(foundFixes[i], port.FindingFix{Finding: idx, Fixes: sfs})
					}
				}
				for k, r := range d.Related {
					rp := p
					if q := goPosition(fset, r.Pos); q.Filename == p.Filename {
						rp = q
					}
					found[i] = append(found[i], finding{File: n.sourcePath(rp.Filename), Line: rp.Line, Col: rp.Column, Offset: rp.Offset, Rule: n.g.report[a], Message: a.Name + port.RelatedInfo + r.Message, MainFile: n.sourcePath(p.Filename), MainLine: p.Line, MainCol: p.Column, Nth: k + 1})
				}
			},
		}
		var res any
		var err error
		n.within(ctx, "an:"+a.Name, func(ctx context.Context) {
			facts.bind(ctx, pass, a)
			end := n.irSpan(a)
			res, err = n.g.runAnalyzer(a, pass)
			end()
		})
		if err != nil {
			if p, ok := errors.AsType[*typedapi.AnalyzerPanicError](err); ok {
				p.Package, p.Initial = pkg.Name(), n.root
			}
			errs[i] = &AnalyzerError{Package: n.pkg.ID, Analyzer: a.Name, Err: err}
			return
		}
		if len(remConsumers) > 0 && remConsumers[i].Load() > 0 {
			results[i] = res
		}
	}
	if len(n.run) == 1 {
		runOne(0, n.run[0])
	} else {
		index = make(map[*analysis.Analyzer]int, len(n.run))
		done = make([]chan struct{}, len(n.run))
		remConsumers = make([]atomic.Int32, len(n.run))
		for i, a := range n.run {
			index[a] = i
			done[i] = make(chan struct{})
		}
		for _, a := range n.run {
			for _, r := range a.Requires {
				remConsumers[index[r]].Add(1)
			}
		}
		var wg sync.WaitGroup
		for i, a := range n.run {
			wg.Go(func() {
				defer close(done[i])
				runOne(i, a)
			})
		}
		wg.Wait()
	}
	results = nil
	seq := 0
	for i := range n.run {
		if errs[i] != nil {
			if !errors.Is(errs[i], errSkipped) {
				n.analyzerErrs = append(n.analyzerErrs, errs[i])
			}
			continue
		}
		base := len(n.findings)
		for _, f := range found[i] {
			if f.Nth == 0 {
				seq++
				f.Seq = seq
			}
			n.findings = append(n.findings, f)
		}
		if fixCtx != nil {
			for _, ff := range foundFixes[i] {
				ff.Finding += base
				n.fixes = append(n.fixes, ff)
			}
		}
	}
	if fixCtx != nil && len(n.fixes) > 0 {
		n.pkgNames = collectPkgNames(pkg, n)
	}
	var recs factSet
	var err error
	n.phase(ctx, "factsencode", func() { recs, err = facts.encode() })
	if err != nil {
		return fmt.Errorf("%s: facts: %w", n.pkg.ID, err)
	}
	n.records = recs
	n.hasFacts = len(recs.Heads) > 0
	return nil
}

func (n *node) irSpan(a *analysis.Analyzer) func() {
	switch {
	case a.Name != irAnalyzer:
		return func() {}
	case n.mode == modeFull:
		return irRoot.Start()
	}
	return irDep.Start()
}

var errSkipped = errors.New("a required analyzer failed")

func declBytes(files []*ast.File) int {
	size := 0
	for _, f := range files {
		for _, d := range f.Decls {
			size += int(d.End() - d.Pos())
		}
	}
	return size
}

func sizedInfo(fset *token.FileSet, files []*ast.File, skipped int) *types.Info {
	size := -skipped
	for _, f := range files {
		size += fset.File(f.FileStart).Size()
	}
	return &types.Info{
		Types:        make(map[ast.Expr]types.TypeAndValue, size/36),
		Defs:         make(map[*ast.Ident]types.Object, size/200),
		Uses:         make(map[*ast.Ident]types.Object, size/52),
		Implicits:    make(map[ast.Node]types.Object),
		Instances:    make(map[*ast.Ident]types.Instance),
		Selections:   make(map[*ast.SelectorExpr]*types.Selection, size/1000),
		Scopes:       make(map[ast.Node]*types.Scope, size/140),
		FileVersions: make(map[*ast.File]string, len(files)),
	}
}

func (n *node) keyed() bool {
	o := n.g.opts
	return o.Store != nil || o.DepStore != nil || o.Universe != nil
}
