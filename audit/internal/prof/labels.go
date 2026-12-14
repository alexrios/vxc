package prof

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/internal/golist"
)

const (
	labelKey   = "vxprof_test"
	wallMarker = "vxprof-wall "
	sharedName = "(shared)"
)

const labelHelperSource = `package %s

import (
	"context"
	"os"
	"runtime/pprof"
	"runtime/trace"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func vxprofRecord(w *os.File, lead, name string, n int, a, b, c int64) {
	var buf [192]byte
	line := append(buf[:0], lead...)
	line = append(line, name...)
	for i, v := range [3]int64{a, b, c} {
		if i >= n {
			break
		}
		line = append(line, ' ')
		line = strconv.AppendInt(line, v, 10)
	}
	line = append(line, '\n')
	w.Write(line)
}

var vxprofClocks sync.Map

var vxprofSerial bool

func vxprofParallel(t *testing.T) {
	if !vxprofSerial {
		t.Parallel()
	}
	for _, h := range vxprofStart {
		h(t.Name())
	}
	if c, ok := vxprofClocks.Load(t.Name()); ok {
		*c.(*time.Time) = time.Now()
	}
}

var vxprofErr = os.Stderr

var vxprofTempCalled atomic.Bool

func vxprofMark[T any](v T) T {
	vxprofTempCalled.Store(true)
	return v
}

var vxprofStart, vxprofEnd []func(name string)

func vxprofLabel(name string) func() {
	ctx := context.Background()
	var task *trace.Task
	if trace.IsEnabled() {
		ctx, task = trace.NewTask(ctx, name)
	}
	pprof.SetGoroutineLabels(pprof.WithLabels(ctx, pprof.Labels(%q, name)))
	clock := new(time.Time)
	vxprofClocks.Store(name, clock)
	done := func() {
		wall := time.Since(*clock).Nanoseconds()
		for _, h := range vxprofEnd {
			h(name)
		}
		pprof.SetGoroutineLabels(context.Background())
		if task != nil {
			task.End()
		}
		vxprofRecord(vxprofErr, "\n%s", name, 1, wall, 0, 0)
	}
	for _, h := range vxprofStart {
		h(name)
	}
	*clock = time.Now()
	return done
}
`

func labelHelper(pkgName string) []byte {
	return isolateImports(fmt.Appendf(nil, labelHelperSource, pkgName, labelKey, wallMarker))
}

func labelFile(path string, src []byte) (out []byte, pkgName string, n int, err error) {
	out, pkgName, n, _, err = labelFileOwners(path, src)
	return out, pkgName, n, err
}

func labelFileOwners(path string, src []byte) (out []byte, pkgName string, n int, owners []string, err error) {
	return labelFileWith(path, src, true)
}

func labelFileWith(path string, src []byte, wrapGo bool) (out []byte, pkgName string, n int, owners []string, err error) {
	out, pkgName, n, owners, _, err = labelFileAll(path, src, wrapGo)
	return out, pkgName, n, owners, err
}

func labelFileAll(path string, src []byte, wrapGo bool) (out []byte, pkgName string, n int, owners, names []string, err error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, "", 0, nil, nil, fmt.Errorf("parse %s: %w", path, err)
	}
	var edits []edit
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || !isTestFunc(fd) {
			continue
		}
		names = append(names, fd.Name.Name)
		off := fset.Position(fd.Body.Lbrace).Offset + 1
		edits = append(edits, edit{off, off, fmt.Sprintf("defer vxprofLabel(%q)();", fd.Name.Name)})
		edits = append(edits, parallelEdits(fset, fd)...)
		if ge := goEdits(fset, fd); wrapGo && len(ge) > 0 {
			edits = append(edits, ge...)
			owners = append(owners, fd.Name.Name)
		}
	}
	edits = append(edits, tempEdits(fset, f)...)
	return applyEdits(src, edits), f.Name.Name, len(edits), owners, names, nil
}

func tempOnlyFile(path string, src []byte) ([]byte, int) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, 0
	}
	edits := tempEdits(fset, f)
	return applyEdits(src, edits), len(edits)
}

func tempEdits(fset *token.FileSet, f *ast.File) []edit {
	osName, testingName := "", ""
	for _, imp := range f.Imports {
		p, _ := strconv.Unquote(imp.Path.Value)
		name := path.Base(p)
		if imp.Name != nil {
			name = imp.Name.Name
		}
		switch p {
		case "os":
			osName = name
		case "testing":
			testingName = name
		}
	}
	tb := map[string]bool{}
	if testingName != "" {
		ast.Inspect(f, func(n ast.Node) bool {
			var ft *ast.FuncType
			switch x := n.(type) {
			case *ast.FuncDecl:
				ft = x.Type
			case *ast.FuncLit:
				ft = x.Type
			default:
				return true
			}
			for _, fl := range ft.Params.List {
				typ := fl.Type
				if star, ok := typ.(*ast.StarExpr); ok {
					typ = star.X
				}
				sel, ok := typ.(*ast.SelectorExpr)
				if !ok || !isIdent(sel.X, testingName) || !slices.Contains([]string{"T", "TB", "B", "F"}, sel.Sel.Name) {
					continue
				}
				for _, id := range fl.Names {
					tb[id.Name] = true
				}
			}
			return true
		})
	}
	var edits []edit
	usedOS := false
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		id, ok := sel.X.(*ast.Ident)
		if !ok {
			return true
		}
		switch {
		case sel.Sel.Name == "TempDir" && len(call.Args) == 0 && tb[id.Name]:
			edits = append(edits, edit{fset.Position(call.Pos()).Offset, fset.Position(call.End()).Offset, "vxprofMark(" + id.Name + ").TempDir()"})
		case osName != "" && id.Name == osName && (sel.Sel.Name == "MkdirTemp" || sel.Sel.Name == "CreateTemp") && id.Obj == nil:
			edits = append(edits, edit{fset.Position(call.Fun.Pos()).Offset, fset.Position(call.Fun.End()).Offset, "vxprofMark(" + osName + "." + sel.Sel.Name + ")"})
			usedOS = true
		}
		return true
	})
	if usedOS {
		end := fset.Position(f.End()).Offset
		edits = append(edits, edit{end, end, "\nvar _ = " + osName + ".Getpid\n"})
	}
	return edits
}

func isIdent(e ast.Expr, name string) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == name
}

const ownerPrefix = "vxprofOwner_"

func goEdits(fset *token.FileSet, fd *ast.FuncDecl) []edit {
	var edits []edit
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		gs, ok := n.(*ast.GoStmt)
		if !ok || len(gs.Call.Args) != 0 {
			return true
		}
		lit, ok := gs.Call.Fun.(*ast.FuncLit)
		if !ok || len(lit.Type.Params.List) != 0 || lit.Type.Results != nil {
			return true
		}
		edits = append(edits,
			edit{fset.Position(lit.Pos()).Offset, fset.Position(lit.Pos()).Offset, ownerPrefix + fd.Name.Name + "("},
			edit{fset.Position(lit.End()).Offset, fset.Position(gs.Call.End()).Offset, ")"},
		)
		return true
	})
	return edits
}

func ownerHelper(owners []string) []byte {
	var b strings.Builder
	for _, name := range owners {
		fmt.Fprintf(&b, "\n//go:noinline\nfunc %s%s(f func()) { f() }\n", ownerPrefix, name)
	}
	return []byte(b.String())
}

func parallelEdits(fset *token.FileSet, fd *ast.FuncDecl) []edit {
	names := fd.Type.Params.List[0].Names
	if len(names) != 1 || names[0].Name == "_" {
		return nil
	}
	var edits []edit
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		if _, ok := n.(*ast.FuncLit); ok {
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) != 0 {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Parallel" {
			return true
		}
		if id, ok := sel.X.(*ast.Ident); ok && id.Name == names[0].Name {
			edits = append(edits, edit{fset.Position(call.Pos()).Offset, fset.Position(call.End()).Offset, "vxprofParallel(" + id.Name + ")"})
		}
		return true
	})
	return edits
}

func isTestFunc(fd *ast.FuncDecl) bool {
	if fd.Recv != nil || fd.Body == nil || !strings.HasPrefix(fd.Name.Name, "Test") || fd.Name.Name == "TestMain" {
		return false
	}
	if rest := strings.TrimPrefix(fd.Name.Name, "Test"); rest != "" && rest[0] >= 'a' && rest[0] <= 'z' {
		return false
	}
	ps := fd.Type.Params.List
	if len(ps) != 1 || len(ps[0].Names) > 1 {
		return false
	}
	star, ok := ps[0].Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "T"
}

// LabelTests writes an overlay that tags the goroutine of every top-level test with its name, so one process can be split by test.
// Goroutines started by a test inherit the tag; work they do after the test returns is still charged to it.
func LabelTests(pkg golist.Package, dir string) (string, error) {
	return labelTests(pkg, dir, nil)
}

func labelTests(pkg golist.Package, dir string, extras []labeledExtra) (string, error) {
	overlay, _, err := labelTestsNamed(pkg, dir, extras)
	return overlay, err
}

func labelTestsNamed(pkg golist.Package, dir string, extras []labeledExtra) (string, []string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", nil, fmt.Errorf("label: %w", err)
	}
	replace := map[string]string{}
	var names []string
	wrapGo := slices.ContainsFunc(extras, func(x labeledExtra) bool { return x.Name == blockExtra.Name })
	write := engine.WriteFile
	groups := [][]string{pkg.TestGoFiles, pkg.XTestGoFiles}
	for g, files := range groups {
		pkgName, any := "", false
		pending := map[string]string{}
		var groupOwners []string
		for i, name := range files {
			path := filepath.Join(pkg.Dir, name)
			src, err := os.ReadFile(path)
			if err != nil {
				return "", nil, fmt.Errorf("label: %w", err)
			}
			if !bytes.Contains(src, []byte("func Test")) {
				if out, n := tempOnlyFile(path, src); n > 0 {
					tmp := filepath.Join(dir, fmt.Sprintf("u%d_%d.go", g, i))
					if err := write(tmp, out); err != nil {
						return "", nil, fmt.Errorf("label: %w", err)
					}
					pending[path] = tmp
				}
				continue
			}
			out, pn, n, owners, fileNames, err := labelFileAll(path, src, wrapGo)
			if err != nil {
				return "", nil, err
			}
			pkgName = pn
			names = append(names, fileNames...)
			groupOwners = append(groupOwners, owners...)
			if n == 0 {
				continue
			}
			any = true
			tmp := filepath.Join(dir, fmt.Sprintf("t%d_%d.go", g, i))
			if err := write(tmp, out); err != nil {
				return "", nil, fmt.Errorf("label: %w", err)
			}
			replace[path] = tmp
		}
		if !any {
			continue
		}
		maps.Copy(replace, pending)
		tmp := filepath.Join(dir, fmt.Sprintf("helper%d_test.go", g))
		if err := write(tmp, append(labelHelper(pkgName), ownerHelper(groupOwners)...)); err != nil {
			return "", nil, fmt.Errorf("label: %w", err)
		}
		replace[filepath.Join(pkg.Dir, fmt.Sprintf("vxprof_label%d_test.go", g))] = tmp
		for _, x := range extras {
			xtmp := filepath.Join(dir, fmt.Sprintf("extra_%s%d_test.go", x.Name, g))
			if err := write(xtmp, x.Helper(pkgName)); err != nil {
				return "", nil, fmt.Errorf("label: %w", err)
			}
			replace[filepath.Join(pkg.Dir, fmt.Sprintf("vxprof_%s%d_test.go", x.Name, g))] = xtmp
		}
	}
	overlay := filepath.Join(dir, "overlay.json")
	if _, err := engine.WriteOverlay(overlay, replace); err != nil {
		return "", nil, err
	}
	return overlay, names, nil
}

var cacheRoot string

func testNames(pkg golist.Package) ([]string, error) {
	var names []string
	fset := token.NewFileSet()
	for _, name := range slices.Concat(pkg.TestGoFiles, pkg.XTestGoFiles) {
		f, err := parser.ParseFile(fset, filepath.Join(pkg.Dir, name), nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, fmt.Errorf("list tests: %w", err)
		}
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && isTestFunc(fd) {
				names = append(names, fd.Name.Name)
			}
		}
	}
	return names, nil
}

func cacheBase() string {
	if cacheRoot != "" {
		return cacheRoot
	}
	base, err := os.UserCacheDir()
	if err != nil {
		base = os.TempDir()
	}
	return filepath.Join(base, "vxprof")
}

const namesFile = "names.txt"

var selfStamp = sync.OnceValue(func() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	fi, err := os.Stat(exe)
	if err != nil {
		return ""
	}
	return fmt.Sprint(fi.Size(), fi.ModTime().UnixNano())
})

func labeledSources(pkg golist.Package, dir string, extras []labeledExtra) (string, []string, error) {
	if data, err := os.ReadFile(filepath.Join(dir, namesFile)); err == nil {
		return filepath.Join(dir, "overlay.json"), strings.Fields(string(data)), nil
	}
	overlay, names, err := labelTestsNamed(pkg, dir, extras)
	if err != nil {
		return "", nil, err
	}
	if err := engine.WriteFile(filepath.Join(dir, namesFile), []byte(strings.Join(names, "\n"))); err != nil {
		return "", nil, fmt.Errorf("label: %w", err)
	}
	return overlay, names, nil
}

func labelBinary(pkg golist.Package, tags string) string {
	return binaryPath(pkg, tags, "")
}

func nativeBinary(pkg golist.Package, tags string) string {
	return binaryPath(pkg, tags, "plain\x00")
}

func binaryPath(pkg golist.Package, tags, salt string) string {
	sum := sha256.Sum256([]byte(salt + pkg.ImportPath + "\x00" + pkg.Dir + "\x00" + tags))
	dir := filepath.Join(cacheBase(), "bin", hex.EncodeToString(sum[:])[:24])
	_ = os.MkdirAll(dir, 0o700)
	return filepath.Join(dir, engine.TestBinaryName(pkg.ImportPath))
}

func labelDir(pkg golist.Package) string { return labelDirFor(pkg, nil) }

func labelDirFor(pkg golist.Package, extras []labeledExtra) string {
	h := sha256.New()
	h.Write([]byte(labelHelperSource))
	h.Write([]byte(selfStamp()))
	for _, x := range extras {
		fmt.Fprintln(h, x.Name, string(x.Helper("p")))
	}
	fmt.Fprintln(h, pkg.ImportPath, pkg.Dir)
	for _, name := range slices.Concat(pkg.TestGoFiles, pkg.XTestGoFiles) {
		data, _ := os.ReadFile(filepath.Join(pkg.Dir, name))
		fmt.Fprintln(h, name, len(data))
		h.Write(data)
	}
	return filepath.Join(cacheBase(), "label", hex.EncodeToString(h.Sum(nil))[:24])
}

// SplitByLabel cuts the samples into one profile per value of the label key; samples without it go under the empty string.
func (p *Profile) SplitByLabel(key string) map[string]*Profile {
	out := map[string]*Profile{}
	idx := map[string][]int{}
	for i, s := range p.Samples {
		v := ""
		for _, l := range s.Labels {
			if l.Key == key {
				v = l.Str
			}
		}
		idx[v] = append(idx[v], i)
	}
	for v, is := range idx {
		q := *p
		q.Samples = make([]Sample, len(is))
		for j, i := range is {
			s := p.Samples[i]
			s.Labels = slices.DeleteFunc(slices.Clone(s.Labels), func(l Label) bool { return l.Key == key })
			q.Samples[j] = s
		}
		out[v] = &q
	}
	return out
}

func labeledPackage(ctx context.Context, o Options, pkg golist.Package, dir string) ([]*TestProfile, []*TestProfile, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, nil, fmt.Errorf("temp dir: %w", err)
	}
	extras := activeExtras(o)
	overlay, names, err := labeledSources(pkg, labelDirFor(pkg, extras), extras)
	if err != nil {
		return nil, nil, err
	}
	bin := labelBinary(pkg, o.Tags)
	tm := startTiming(ctx, pkg.ImportPath)
	defer tm.finish()

	releaseBuild := holdBuild(ctx)
	built := clock()
	err = engine.BuildTest(ctx, o.Root, pkg.ImportPath, o.Tags, overlay, bin)
	tm.BuildMS = ms(clock().Sub(built))
	releaseBuild()
	if err != nil {
		return nil, nil, err
	}
	run := "^Test"
	if o.Run != "" {
		re, err := regexp.Compile(o.Run)
		if err != nil {
			return nil, nil, fmt.Errorf("-run: %w", err)
		}
		names = slices.DeleteFunc(names, func(n string) bool { return !re.MatchString(n) })
		run = o.Run
	}
	byName := make(map[string]*TestProfile, len(names))
	out := make([]*TestProfile, len(names))
	for i, n := range names {
		out[i] = &TestProfile{Package: pkg.ImportPath, Name: n, Passed: true, cpu: &Profile{}, mem: &Profile{}}
		byName[n] = out[i]
	}
	shared := &TestProfile{Package: pkg.ImportPath, Name: sharedName, Passed: true, cpu: &Profile{}, mem: &Profile{}}
	byName[sharedName] = shared
	harness := &TestProfile{Package: pkg.ImportPath, Name: harnessName, Passed: true, cpu: &Profile{}, mem: &Profile{}}
	byName[harnessName] = harness
	idle := &TestProfile{Package: pkg.ImportPath, Name: idleName, Passed: true, cpu: &Profile{}, mem: &Profile{}}
	byName[idleName] = idle
	rtime := &TestProfile{Package: pkg.ImportPath, Name: runtimeName, Passed: true, cpu: &Profile{}, mem: &Profile{}}
	byName[runtimeName] = rtime
	var whole *Profile
	timed := slices.DeleteFunc(slices.Clone(extras), func(x labeledExtra) bool { return x.Own })
	for r := range o.Runs {
		spec, cleanHome := exactSpec(ctx, o, bin, pkg.Dir, run)
		spec.Count, spec.Extra = o.Repeat, extraArgs(timed, o, dir, r)
		if r == 0 && !allocExactOn(o) {
			spec.CPU = filepath.Join(dir, "all.cpu")
		}
		releaseRun, releaseExact := holdRun(ctx), holdExact(ctx)
		res, err := Exec(ctx, spec)
		releaseExact()
		releaseRun()
		cleanHome()
		if err != nil {
			return nil, nil, err
		}
		tm.ExactMS += ms(res.Wall)
		if err := collectExtras(timed, &labeledCollect{Options: o, Run: r, Dir: dir, Output: res.Output, Tests: byName}); err != nil {
			return nil, nil, err
		}
		walls, status := parseLabeledOutput(res.Output)
		sawFail := false
		for _, st := range status {
			sawFail = sawFail || st == statusFail
		}
		running := runningAtTimeout(res.Output)
		for _, tp := range out {
			tp.WallMS = append(tp.WallMS, float64(walls[tp.Name])/1e6/float64(o.Repeat))
			if !tp.Passed {
				continue
			}
			if st := status[tp.Name]; st == statusFail || (st == statusNone && !res.Passed && !sawFail && (running == nil || running[tp.Name])) {
				tp.Passed, tp.Output = false, tailOf(res.Output, failOutputBytes)
			}
		}
		if r == 0 && spec.CPU != "" {
			if whole, err = readProfile(spec.CPU); err != nil {
				return nil, nil, err
			}
		}
	}
	if o.AllocNativeReps > 0 && allocExactOn(o) {
		if err := runNativeSeries(ctx, o, pkg, dir, run, byName, tm); err != nil {
			return nil, nil, err
		}
	}
	own := slices.DeleteFunc(slices.Clone(extras), func(x labeledExtra) bool { return !x.Own })
	if len(own) > 0 {
		if err := runStable(ctx, o, pkg, bin, dir, byName, own, tm); err != nil {
			return nil, nil, err
		}
	}
	parts := map[string]*Profile{}
	if whole != nil {
		parts = whole.SplitByLabel(labelKey)
	}
	for name, p := range parts {
		if tp := byName[name]; tp != nil {
			tp.cpu = p
		}
	}
	summarizeAll(out, o.TopN)
	if p := parts[""]; p != nil && len(p.Samples) > 0 {
		shared.cpu = p
	}
	shared.summarize(o.TopN)
	harness.summarize(o.TopN)
	var extra []*TestProfile
	if len(shared.cpu.Samples) > 0 || shared.BlockNanos > 0 || shared.MutexNanos > 0 || shared.AllocBytes > 0 {
		extra = append(extra, shared)
	}
	if harness.AllocBytes > 0 {
		extra = append(extra, harness)
	}
	if idle.BlockNanos > 0 || idle.MutexNanos > 0 {
		extra = append(extra, idle)
	}
	if rtime.BlockNanos > 0 || rtime.MutexNanos > 0 {
		extra = append(extra, rtime)
	}
	return out, extra, nil
}

const (
	timeoutPanic  = "panic: test timed out after "
	runningHeader = "running tests:"
)

const (
	statusNone = iota
	statusPass
	statusFail
	failOutputBytes = 8192
)

func parseLabeledOutput(out string) (walls map[string]int64, status map[string]int) {
	walls, status = map[string]int64{}, map[string]int{}
	for _, line := range strings.Split(out, "\n") {
		switch {
		case strings.HasPrefix(line, wallMarker):
			f := strings.Fields(line[len(wallMarker):])
			if len(f) == 2 {
				if ns, err := strconv.ParseInt(f[1], 10, 64); err == nil {
					walls[f[0]] += ns
				}
			}
		case strings.HasPrefix(line, "--- FAIL: "):
			status[firstWord(line[len("--- FAIL: "):])] = statusFail
		case strings.HasPrefix(line, "--- PASS: "), strings.HasPrefix(line, "--- SKIP: "):
			n := firstWord(line[len("--- PASS: "):])
			if status[n] != statusFail {
				status[n] = statusPass
			}
		}
	}
	return walls, status
}

func runningAtTimeout(out string) map[string]bool {
	i := strings.Index(out, timeoutPanic)
	if i < 0 {
		return nil
	}
	lines := strings.Split(out[i:], "\n")
	var running map[string]bool
	listing := false
	for _, line := range lines[1:] {
		trimmed := strings.TrimSpace(line)
		switch {
		case trimmed == runningHeader:
			listing = true
			running = map[string]bool{}
		case listing && strings.HasPrefix(line, "\t") && strings.Contains(trimmed, " ("):
			name, _, _ := strings.Cut(firstWord(trimmed), "/")
			running[name] = true
		case listing:
			return running
		}
	}
	return running
}

func firstWord(s string) string {
	if i := strings.IndexAny(s, " \t"); i >= 0 {
		return s[:i]
	}
	return s
}

func tailOf(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return string(bytes.ToValidUTF8([]byte(s[len(s)-n:]), nil))
}
