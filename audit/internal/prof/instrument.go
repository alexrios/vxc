package prof

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/internal/golist"
)

const (
	helperFile = "vxprof_probe_gen.go"
	cpuFile    = "vxprof_cpu_gen_linux.go"
	cpuOther   = "vxprof_cpu_gen_other.go"
	runFile    = "vxprof_run_gen_test.go"
	sampleWarm = 64
	sampleMask = 15
)

// FuncInfo identifies one probed function.
type FuncInfo struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	File string `json:"file"`
	Line int    `json:"line"`
}

// Instrumented is a package rewritten through an overlay: the source on disk is never touched.
type Instrumented struct {
	Overlay string
	Funcs   []FuncInfo
}

type edit struct {
	start, end int
	text       string
}

func applyEdits(src []byte, edits []edit) []byte {
	slices.SortFunc(edits, func(a, b edit) int { return b.start - a.start })
	out := slices.Clone(src)
	for _, e := range edits {
		out = append(out[:e.start], append([]byte(e.text), out[e.end:]...)...)
	}
	return out
}

func qualifiedName(prefix string, fd *ast.FuncDecl) string {
	if fd.Recv == nil || len(fd.Recv.List) == 0 {
		return prefix + "." + fd.Name.Name
	}
	t, star := fd.Recv.List[0].Type, false
	if s, ok := t.(*ast.StarExpr); ok {
		t, star = s.X, true
	}
	switch x := t.(type) {
	case *ast.IndexExpr:
		t = x.X
	case *ast.IndexListExpr:
		t = x.X
	}
	id, ok := t.(*ast.Ident)
	if !ok {
		return prefix + ".?." + fd.Name.Name
	}
	if star {
		return prefix + ".(*" + id.Name + ")." + fd.Name.Name
	}
	return prefix + "." + id.Name + "." + fd.Name.Name
}

func hasPragma(fd *ast.FuncDecl) bool {
	if fd.Doc == nil {
		return false
	}
	for _, c := range fd.Doc.List {
		if strings.HasPrefix(c.Text, "//go:no") || strings.HasPrefix(c.Text, "//go:linkname") || strings.HasPrefix(c.Text, "//go:cgo") {
			return true
		}
	}
	return false
}

type instrumenter struct {
	prefix string
	only   *regexp.Regexp
	skip   map[string]bool
	exact  bool
	funcs  []FuncInfo
}

var builtinCalls = map[string]bool{"len": true, "cap": true, "min": true, "max": true, "real": true, "imag": true, "complex": true,
	"bool": true, "byte": true, "rune": true, "string": true, "int": true, "int8": true, "int16": true, "int32": true, "int64": true,
	"uint": true, "uint8": true, "uint16": true, "uint32": true, "uint64": true, "uintptr": true, "float32": true, "float64": true}

const maxLeafStmts = 8

func isLeaf(fd *ast.FuncDecl) bool {
	if len(fd.Body.List) > maxLeafStmts {
		return false
	}
	leaf := true
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CallExpr:
			if id, ok := x.Fun.(*ast.Ident); !ok || !builtinCalls[id.Name] {
				leaf = false
			}
		case *ast.ForStmt, *ast.RangeStmt, *ast.GoStmt, *ast.DeferStmt, *ast.SelectStmt, *ast.FuncLit:
			leaf = false
		}
		return leaf
	})
	return leaf
}

func (in *instrumenter) probeText(fd *ast.FuncDecl, id int) string {
	if !in.exact && isLeaf(fd) {
		return fmt.Sprintf("vxprofTick(%d);", id)
	}
	return fmt.Sprintf("defer vxprofLeave(%d, vxprofEnter(%d));", id, id)
}

func (in *instrumenter) probeFile(path string, src []byte) ([]byte, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, src, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	var edits []edit
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Body == nil || hasPragma(fd) {
			continue
		}
		name := qualifiedName(in.prefix, fd)
		if (in.only != nil && !in.only.MatchString(name)) || in.skip[name] {
			continue
		}
		id := len(in.funcs)
		pos := fset.Position(fd.Name.Pos())
		in.funcs = append(in.funcs, FuncInfo{ID: id, Name: name, File: path, Line: pos.Line})
		off := fset.Position(fd.Body.Lbrace).Offset + 1
		edits = append(edits, edit{off, off, in.probeText(fd, id)})
	}
	return applyEdits(src, edits), nil
}

func rewriteTestMain(path string, src []byte) (out []byte, hooked, found bool, err error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, src, parser.ParseComments)
	if err != nil {
		return nil, false, false, fmt.Errorf("parse %s: %w", path, err)
	}
	var edits []edit
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Recv != nil || fd.Name.Name != "TestMain" || fd.Body == nil || len(fd.Type.Params.List) != 1 || len(fd.Type.Params.List[0].Names) != 1 {
			continue
		}
		param := fd.Type.Params.List[0].Names[0].Name
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) != 0 {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Run" {
				return true
			}
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == param {
				edits = append(edits, edit{fset.Position(call.Pos()).Offset, fset.Position(call.End()).Offset, "vxprofRun(" + param + ")"})
			}
			return true
		})
		if len(edits) == 0 {
			return src, false, true, nil
		}
		return applyEdits(src, edits), true, true, nil
	}
	return src, false, false, nil
}

func hasTestMain(path string) (bool, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		return false, fmt.Errorf("parse %s: %w", path, err)
	}
	for _, d := range f.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv == nil && fd.Name.Name == "TestMain" {
			return true, nil
		}
	}
	return false, nil
}

// Instrument rewrites the non-test sources of pkg so every function matching only counts calls and time.
// The rewritten files, a helper and a TestMain hook are written under dir and mapped by an overlay file.
func Instrument(pkg golist.Package, only *regexp.Regexp, skip map[string]bool, exact bool, dir string) (*Instrumented, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("instrument: %w", err)
	}
	prefix := pkg.ImportPath
	if pkg.Name == "main" {
		prefix = "main"
	}
	in := &instrumenter{prefix: prefix, only: only, skip: skip, exact: exact}
	replace := map[string]string{}
	for i, name := range pkg.GoFiles {
		path := filepath.Join(pkg.Dir, name)
		src, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("instrument: %w", err)
		}
		out, err := in.probeFile(path, src)
		if err != nil {
			return nil, err
		}
		tmp := filepath.Join(dir, fmt.Sprintf("src%d.go", i))
		if err := os.WriteFile(tmp, out, 0o600); err != nil {
			return nil, fmt.Errorf("instrument: %w", err)
		}
		replace[path] = tmp
	}
	mode, err := hookTestMain(pkg, dir, replace)
	if err != nil {
		return nil, err
	}
	if len(in.funcs) == 0 {
		return nil, errors.New("instrument: no function matches")
	}
	if err := writeHelpers(pkg, dir, replace, len(in.funcs), mode, exact); err != nil {
		return nil, err
	}
	overlay := filepath.Join(dir, "overlay.json")
	if _, err := engine.WriteOverlay(overlay, replace); err != nil {
		return nil, err
	}
	return &Instrumented{Overlay: overlay, Funcs: in.funcs}, nil
}

type mainMode int

const (
	mainNone mainMode = iota
	mainHooked
	mainForeign
)

func hookTestMain(pkg golist.Package, dir string, replace map[string]string) (mainMode, error) {
	mode := mainNone
	for _, name := range pkg.XTestGoFiles {
		ok, err := hasTestMain(filepath.Join(pkg.Dir, name))
		if err != nil {
			return mode, err
		}
		if ok {
			mode = mainForeign
		}
	}
	for i, name := range pkg.TestGoFiles {
		path := filepath.Join(pkg.Dir, name)
		src, err := os.ReadFile(path)
		if err != nil {
			return mode, fmt.Errorf("instrument: %w", err)
		}
		out, hooked, found, err := rewriteTestMain(path, src)
		if err != nil {
			return mode, err
		}
		if !found {
			continue
		}
		mode = mainForeign
		if !hooked {
			continue
		}
		mode = mainHooked
		tmp := filepath.Join(dir, fmt.Sprintf("test%d.go", i))
		if err := os.WriteFile(tmp, out, 0o600); err != nil {
			return mode, fmt.Errorf("instrument: %w", err)
		}
		replace[path] = tmp
	}
	return mode, nil
}

func writeHelpers(pkg golist.Package, dir string, replace map[string]string, n int, mode mainMode, exact bool) error {
	helper := filepath.Join(dir, "helper.go")
	warm, mask := sampleWarm, sampleMask
	if exact {
		warm, mask = 0, 0
	}
	if err := os.WriteFile(helper, []byte(fmt.Sprintf(helperSource, pkg.Name, n+1, warm, mask, mode == mainForeign)), 0o600); err != nil {
		return fmt.Errorf("instrument: %w", err)
	}
	replace[filepath.Join(pkg.Dir, helperFile)] = helper
	for name, src := range map[string]string{cpuFile: cpuLinuxSource, cpuOther: cpuOtherSource} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(fmt.Sprintf(src, pkg.Name)), 0o600); err != nil {
			return fmt.Errorf("instrument: %w", err)
		}
		replace[filepath.Join(pkg.Dir, name)] = path
	}
	run := fmt.Sprintf(runSource, pkg.Name)
	if mode == mainNone {
		run += mainSource
	}
	runPath := filepath.Join(dir, "run_test.go")
	if err := os.WriteFile(runPath, []byte(run), 0o600); err != nil {
		return fmt.Errorf("instrument: %w", err)
	}
	replace[filepath.Join(pkg.Dir, runFile)] = runPath
	return nil
}

const helperSource = `package %s

import (
	vxprofos "os"
	vxprofstrconv "strconv"
	vxprofstrings "strings"
	vxprofatomic "sync/atomic"
	vxproftime "time"
)

var (
	vxprofCalls [%[2]d]vxprofatomic.Int64
	vxprofNS    [%[2]d]vxprofatomic.Int64
	vxprofTimed [%[2]d]vxprofatomic.Int64
	vxprofDelay [%[2]d]int64
	vxprofDebt  [%[2]d]vxprofatomic.Int64
	vxprofEpoch = vxproftime.Now()
)

var vxprofCPUDelay = vxprofos.Getenv("VXPROF_CPUDELAY") != ""

const vxprofPeriodic = %[5]t

func vxprofSchedule() {
	vxproftime.AfterFunc(5*vxproftime.Millisecond, func() {
		vxprofFlush()
		vxprofSchedule()
	})
}

func init() {
	if vxprofPeriodic {
		vxprofSchedule()
	}
	data, err := vxprofos.ReadFile(vxprofos.Getenv("VXPROF_DELAYS"))
	if err != nil {
		return
	}
	for _, line := range vxprofstrings.Split(string(data), "\n") {
		f := vxprofstrings.Fields(line)
		if len(f) != 2 {
			continue
		}
		id, _ := vxprofstrconv.Atoi(f[0])
		ps, _ := vxprofstrconv.ParseInt(f[1], 10, 64)
		if id >= 0 && id < len(vxprofDelay) {
			vxprofDelay[id] = ps
		}
	}
}

func vxprofNow() int64 { return int64(vxproftime.Since(vxprofEpoch)) }

func vxprofEnter(id int) int64 {
	if n := vxprofCalls[id].Add(1); n > %[3]d && n&%[4]d != 0 {
		return -1
	}
	return vxprofNow()
}

func vxprofLeave(id int, start int64) {
	if start >= 0 {
		vxprofNS[id].Add(vxprofNow() - start)
		vxprofTimed[id].Add(1)
	}
	vxprofPay(id)
}

func vxprofTick(id int) {
	vxprofCalls[id].Add(1)
	vxprofPay(id)
}

func vxprofPay(id int) {
	d := vxprofDelay[id]
	if d == 0 {
		return
	}
	if debt := vxprofDebt[id].Add(d); debt >= 2000000 {
		vxprofDebt[id].Add(-debt)
		if vxprofCPUDelay {
			vxprofSpinCPU(debt / 1000)
			return
		}
		end := vxprofNow() + debt/1000
		for vxprofNow() < end {
		}
	}
}

func vxprofFlush() {
	path := vxprofos.Getenv("VXPROF_OUT")
	if path == "" {
		return
	}
	var b vxprofstrings.Builder
	for id := range vxprofCalls {
		calls, timed, ns := vxprofCalls[id].Load(), vxprofTimed[id].Load(), vxprofNS[id].Load()
		if timed > 0 && timed < calls {
			ns = int64(float64(ns) * float64(calls) / float64(timed))
		}
		b.WriteString(vxprofstrconv.Itoa(id) + " " + vxprofstrconv.FormatInt(calls, 10) + " " + vxprofstrconv.FormatInt(ns, 10) + "\n")
	}
	if vxprofos.WriteFile(path+".tmp", []byte(b.String()), 0o600) == nil {
		vxprofos.Rename(path+".tmp", path)
	}
}
`

const cpuLinuxSource = `package %s

import (
	vxprofruntime "runtime"
	vxprofsyscall "syscall"
	vxprofunsafe "unsafe"
)

func vxprofThreadCPU() int64 {
	var ts vxprofsyscall.Timespec
	vxprofsyscall.Syscall(vxprofsyscall.SYS_CLOCK_GETTIME, 3, uintptr(vxprofunsafe.Pointer(&ts)), 0)
	return ts.Nano()
}

func vxprofSpinCPU(ns int64) {
	vxprofruntime.LockOSThread()
	defer vxprofruntime.UnlockOSThread()
	end := vxprofThreadCPU() + ns
	for vxprofThreadCPU() < end {
	}
}
`

const cpuOtherSource = `//go:build !linux

package %s

func vxprofSpinCPU(ns int64) {
	end := vxprofNow() + ns
	for vxprofNow() < end {
	}
}
`

const runSource = `package %s

import (
	vxprofos "os"
	vxproftesting "testing"
)

func vxprofExit(code int) { vxprofos.Exit(code) }

func vxprofRun(m *vxproftesting.M) int {
	code := m.Run()
	vxprofFlush()
	return code
}
`

const mainSource = `
func TestMain(m *vxproftesting.M) {
	vxprofExit(vxprofRun(m))
}
`
