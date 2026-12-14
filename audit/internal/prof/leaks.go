package prof

import (
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/internal/golist"
)

const (
	leakMarker     = "vxprof-leak "
	leakSettleMS   = 100
	leakQuietMS    = 10
	leakFlagBytes  = 256 << 10
	leakNoiseBytes = 64 << 10
	leakBuildLabel = "leaks:"
)

const leakHelperSource = `package %[1]s

import (
	"fmt"
	"os"
	"runtime"
	"runtime/metrics"
	"strconv"
	"strings"
	"testing"
	"time"
)

type vxprofLeakG struct {
	id      uint64
	creator string
	site    string
}

type vxprofWin struct {
	name   string
	snap   map[uint64]bool
	base   uint64
	starts int
	child  uint64
}

type vxprofRec struct {
	name   string
	leaks  []vxprofLeakG
	grown  uint64
	starts int
}

var (
	vxprofPending []*vxprofRec
	vxprofWins    []*vxprofWin
	vxprofCharged map[uint64]bool
	vxprofWarm    bool
	vxprofBuf     = make([]byte, 1<<16)
	vxprofSnap    map[uint64]bool
	vxprofSnapN   int
	vxprofLast    uint64
	vxprofLastOK  bool
	vxprofLive    = []metrics.Sample{{Name: "/gc/heap/live:bytes"}}
)

func vxprofHeap() uint64 {
	runtime.GC()
	metrics.Read(vxprofLive)
	return vxprofLive[0].Value.Uint64()
}

func vxprofDump() []vxprofLeakG {
	var buf []byte
	for {
		n := runtime.Stack(vxprofBuf, true)
		if n < len(vxprofBuf) {
			buf = vxprofBuf[:n]
			break
		}
		vxprofBuf = make([]byte, 2*len(vxprofBuf))
	}
	var gs []vxprofLeakG
	for _, block := range strings.Split(string(buf), "\n\n") {
		lines := strings.Split(strings.TrimSpace(block), "\n")
		head := strings.Fields(lines[0])
		if len(head) < 2 || head[0] != "goroutine" {
			continue
		}
		id, err := strconv.ParseUint(head[1], 10, 64)
		if err != nil {
			continue
		}
		g := vxprofLeakG{id: id}
		for i := 1; i < len(lines); i++ {
			text, ok := strings.CutPrefix(lines[i], "created by ")
			if !ok {
				continue
			}
			g.creator, _, _ = strings.Cut(text, " in goroutine ")
			if i+1 < len(lines) {
				site, _, _ := strings.Cut(strings.TrimSpace(lines[i+1]), " +")
				g.site = site[strings.LastIndex(site, "/")+1:]
			}
		}
		gs = append(gs, g)
	}
	return gs
}

func vxprofScan(w *vxprofWin) []vxprofLeakG {
	var out []vxprofLeakG
	all := vxprofDump()
	vxprofSnap, vxprofSnapN = make(map[uint64]bool, len(all)), len(all)
	for _, g := range all {
		vxprofSnap[g.id] = true
	}
	for _, g := range all {
		if w.snap[g.id] || vxprofCharged[g.id] || g.creator == "" || strings.HasPrefix(g.creator, "testing.") || strings.HasPrefix(g.creator, "runtime.") {
			continue
		}
		out = append(out, g)
	}
	return out
}

func vxprofAlive(gs []vxprofLeakG) []vxprofLeakG {
	live := map[uint64]bool{}
	for _, g := range vxprofDump() {
		live[g.id] = true
	}
	var out []vxprofLeakG
	for _, g := range gs {
		if live[g.id] {
			out = append(out, g)
		}
	}
	return out
}

func vxprofSettle(gs []vxprofLeakG) []vxprofLeakG {
	deadline := time.Now().Add(%[2]d * time.Millisecond)
	quiet := time.Now().Add(%[5]d * time.Millisecond)
	for len(gs) > 0 {
		alive := vxprofAlive(gs)
		now := time.Now()
		if len(alive) < len(gs) {
			quiet = now.Add(%[5]d * time.Millisecond)
		}
		gs = alive
		if len(gs) == 0 || !now.Before(deadline) || !now.Before(quiet) {
			break
		}
		time.Sleep(time.Millisecond)
	}
	return gs
}

func vxprofTop(leaks []vxprofLeakG) string {
	count := map[string]int{}
	for _, g := range leaks {
		count[g.creator+" at "+g.site]++
	}
	best := ""
	for k, n := range count {
		if best == "" || n > count[best] || (n == count[best] && k < best) {
			best = k
		}
	}
	return best
}

func vxprofOpen(name string) {
	if !vxprofWarm {
		vxprofWarm = true
		vxprofDump()
		vxprofHeap()
	}
	for i, w := range vxprofWins {
		if w.name == name {
			vxprofWins = append(vxprofWins[:i], vxprofWins[i+1:]...)
			break
		}
	}
	if len(vxprofWins) == 0 {
		vxprofCharged = map[uint64]bool{}
	}
	w := &vxprofWin{name: name}
	w.starts = runtime.NumGoroutine()
	if vxprofSnap != nil && w.starts == vxprofSnapN {
		w.snap = vxprofSnap
	} else {
		w.snap = map[uint64]bool{}
		for _, g := range vxprofDump() {
			w.snap[g.id] = true
		}
	}
	if vxprofLastOK {
		w.base = vxprofLast
	} else {
		w.base = vxprofHeap()
	}
	vxprofLastOK = false
	vxprofWins = append(vxprofWins, w)
}

func vxprofGrown(w *vxprofWin, live uint64) (inclusive, grown uint64) {
	if live > w.base {
		inclusive = live - w.base
	}
	if inclusive > w.child+%[3]d {
		grown = ((inclusive - w.child) + 32<<10) &^ (64<<10 - 1)
	}
	return inclusive, grown
}

func vxprofEmit(r *vxprofRec, alive []vxprofLeakG, end int) {
	fmt.Fprintf(os.Stderr, "\nvxprof-leak %%s %%d %%d %%d %%d %%q\n", r.name, len(alive), r.grown, r.starts, end, vxprofTop(alive))
}

func vxprofClose(name string) {
	i := -1
	for j := len(vxprofWins) - 1; j >= 0; j-- {
		if vxprofWins[j].name == name {
			i = j
			break
		}
	}
	if i < 0 {
		return
	}
	w := vxprofWins[i]
	vxprofWins = append(vxprofWins[:i], vxprofWins[i+1:]...)
	leaks := vxprofScan(w)
	for _, g := range leaks {
		vxprofCharged[g.id] = true
	}
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	live := w.base
	if ms.HeapAlloc > w.base+%[3]d {
		live = vxprofHeap()
	}
	inclusive, grown := vxprofGrown(w, live)
	if grown >= %[4]d {
		time.Sleep(%[5]d * time.Millisecond)
		if again := vxprofHeap(); again < live {
			live = again
			inclusive, grown = vxprofGrown(w, live)
		}
	}
	vxprofLast, vxprofLastOK = live, true
	if len(vxprofWins) > 0 {
		vxprofWins[len(vxprofWins)-1].child += inclusive
	}
	vxprofPending = append(vxprofPending, &vxprofRec{name: name, leaks: leaks, grown: grown, starts: w.starts})
	if strings.Contains(name, "/") {
		return
	}
	var mine, rest []*vxprofRec
	var suspects []vxprofLeakG
	for _, r := range vxprofPending {
		if r.name == name || strings.HasPrefix(r.name, name+"/") {
			mine = append(mine, r)
			suspects = append(suspects, r.leaks...)
		} else {
			rest = append(rest, r)
		}
	}
	vxprofPending = rest
	alive := map[uint64]bool{}
	for _, g := range vxprofSettle(suspects) {
		alive[g.id] = true
	}
	end := runtime.NumGoroutine()
	for _, r := range mine {
		var still []vxprofLeakG
		for _, g := range r.leaks {
			if alive[g.id] {
				still = append(still, g)
			}
		}
		vxprofEmit(r, still, end)
	}
}

func vxprofSub(t *testing.T, name string, f func(*testing.T)) bool {
	return t.Run(name, func(c *testing.T) {
		vxprofOpen(c.Name())
		c.Cleanup(func() { vxprofClose(c.Name()) })
		f(c)
	})
}

func vxprofCleanup(t *testing.T, done func()) {
	t.Cleanup(done)
}

func init() {
	vxprofStart = append(vxprofStart, vxprofOpen)
	vxprofEnd = append(vxprofEnd, vxprofClose)
}
`

// Leak is what one test or subtest left behind: goroutines still alive after it returned (Flagged), and heap kept live (rounded to the nearest 64 KiB; under 64 KiB reads as 0).
// Heap kept by a test with no live goroutine is Retained, a separate category that is not a leak.
type Leak struct {
	Package         string `json:"package"`
	Name            string `json:"name"`
	Goroutines      int    `json:"leaked_goroutines"`
	GoroutinesStart int    `json:"goroutines_start"`
	GoroutinesEnd   int    `json:"goroutines_end"`
	TopCreator      string `json:"top_creator,omitempty"`
	RetainedBytes   int64  `json:"retained_bytes"`
	Approx          bool   `json:"approx,omitempty"`
	Flagged         bool   `json:"flagged"`
	Retained        bool   `json:"retained,omitempty"`
}

// ProfileLeaks runs every test of the selected packages in one process per package and reports, per test and per subtest, the goroutines left alive and the heap kept.
// A goroutine or retained byte is charged to the innermost test window open when it was created or retained; tests running in parallel are marked approximate.
func ProfileLeaks(ctx context.Context, o Options) ([]Leak, error) {
	o = o.withDefaults()
	pkgs, err := testedPackages(ctx, o)
	if err != nil {
		return nil, err
	}
	var out []Leak
	for _, pkg := range pkgs {
		leaks, err := leaksPackage(ctx, o, pkg)
		if err != nil {
			return nil, err
		}
		out = append(out, leaks...)
	}
	return out, nil
}

func leaksPackage(ctx context.Context, o Options, pkg golist.Package) ([]Leak, error) {
	overlay, err := leaksOverlay(pkg, filepath.Join(labelDirFor(pkg, nil), "leaks"))
	if err != nil {
		return nil, err
	}
	bin := labelBinary(pkg, leakBuildLabel+o.Tags)
	if err := engine.BuildTest(ctx, o.Root, pkg.ImportPath, o.Tags, overlay, bin); err != nil {
		return nil, err
	}
	run := "^Test"
	if o.Run != "" {
		if _, err := regexp.Compile(o.Run); err != nil {
			return nil, fmt.Errorf("-run: %w", err)
		}
		run = o.Run
	}
	res, err := Exec(ctx, RunSpec{Binary: bin, Dir: pkg.Dir, Run: run, Count: 1, Timeout: o.Timeout, Verbose: true, Extra: []string{"-test.parallel=1"}})
	if err != nil {
		return nil, err
	}
	leaks := parseLeakOutput(res.Output)
	for i := range leaks {
		leaks[i].Package = pkg.ImportPath
	}
	return leaks, nil
}

func leaksOverlay(pkg golist.Package, dir string) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("leaks: %w", err)
	}
	replace := map[string]string{}
	for g, files := range [][]string{pkg.TestGoFiles, pkg.XTestGoFiles} {
		pkgName, any := "", false
		var owners []string
		for i, name := range files {
			path := filepath.Join(pkg.Dir, name)
			src, err := os.ReadFile(path)
			if err != nil {
				return "", fmt.Errorf("leaks: %w", err)
			}
			out, pn, n, fileOwners, err := labelFileOwners(path, src)
			if err != nil {
				return "", err
			}
			pkgName = pn
			owners = append(owners, fileOwners...)
			out, subs, err := leakSubRewrite(path, out)
			if err != nil {
				return "", err
			}
			if n == 0 && subs == 0 {
				continue
			}
			any = true
			tmp := filepath.Join(dir, fmt.Sprintf("t%d_%d.go", g, i))
			if err := engine.WriteFile(tmp, out); err != nil {
				return "", fmt.Errorf("leaks: %w", err)
			}
			replace[path] = tmp
		}
		if !any {
			continue
		}
		tmp := filepath.Join(dir, fmt.Sprintf("helper%d_test.go", g))
		if err := engine.WriteFile(tmp, append(labelHelper(pkgName), ownerHelper(owners)...)); err != nil {
			return "", fmt.Errorf("leaks: %w", err)
		}
		replace[filepath.Join(pkg.Dir, fmt.Sprintf("vxprof_label%d_test.go", g))] = tmp
		xtmp := filepath.Join(dir, fmt.Sprintf("leaks%d_test.go", g))
		if err := engine.WriteFile(xtmp, isolateImports(fmt.Appendf(nil, leakHelperSource, pkgName, leakSettleMS, leakNoiseBytes, leakFlagBytes, leakQuietMS))); err != nil {
			return "", fmt.Errorf("leaks: %w", err)
		}
		replace[filepath.Join(pkg.Dir, fmt.Sprintf("vxprof_leaks%d_test.go", g))] = xtmp
	}
	overlay := filepath.Join(dir, "overlay.json")
	if _, err := engine.WriteOverlay(overlay, replace); err != nil {
		return "", err
	}
	return overlay, nil
}

func leakSubRewrite(path string, src []byte) ([]byte, int, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, src, parser.ParseComments)
	if err != nil {
		return nil, 0, fmt.Errorf("parse %s: %w", path, err)
	}
	tees := map[string]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		ft, ok := n.(*ast.FuncType)
		if !ok || ft.Params == nil {
			return true
		}
		for _, p := range ft.Params.List {
			if !isTestingT(p.Type) {
				continue
			}
			for _, nm := range p.Names {
				tees[nm.Name] = true
			}
		}
		return true
	})
	var edits []edit
	for _, d := range f.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok {
			edits = append(edits, cleanupEdits(fset, src, fd)...)
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) != 2 {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Run" {
			return true
		}
		id, ok := sel.X.(*ast.Ident)
		if !ok || !tees[id.Name] {
			return true
		}
		start, end := fset.Position(call.Pos()).Offset, fset.Position(call.Lparen).Offset+1
		edits = append(edits, edit{start, end, "vxprofSub(" + id.Name + ", "})
		return true
	})
	return applyEdits(src, edits), len(edits), nil
}

func cleanupEdits(fset *token.FileSet, src []byte, fd *ast.FuncDecl) []edit {
	if fd.Body == nil || len(fd.Body.List) == 0 || fd.Type.Params == nil || len(fd.Type.Params.List) != 1 || len(fd.Type.Params.List[0].Names) != 1 || !isTestingT(fd.Type.Params.List[0].Type) {
		return nil
	}
	ds, ok := fd.Body.List[0].(*ast.DeferStmt)
	if !ok {
		return nil
	}
	inner, ok := ds.Call.Fun.(*ast.CallExpr)
	if !ok {
		return nil
	}
	id, ok := inner.Fun.(*ast.Ident)
	tee := fd.Type.Params.List[0].Names[0].Name
	if !ok || id.Name != "vxprofLabel" || tee == "_" {
		return nil
	}
	start, end := fset.Position(ds.Pos()).Offset, fset.Position(ds.End()).Offset
	label := string(src[fset.Position(inner.Pos()).Offset:fset.Position(inner.End()).Offset])
	return []edit{{start, end, "vxprofCleanup(" + tee + ", " + label + ")"}}
}

func isTestingT(e ast.Expr) bool {
	star, ok := e.(*ast.StarExpr)
	if !ok {
		return false
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "T" {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == "testing"
}

func parseLeakOutput(out string) []Leak {
	parallel := map[string]bool{}
	var leaks []Leak
	for _, line := range strings.Split(out, "\n") {
		if name, ok := strings.CutPrefix(line, "=== PAUSE "); ok {
			parallel[strings.TrimSpace(name)] = true
			continue
		}
		rest, ok := strings.CutPrefix(line, leakMarker)
		if !ok {
			continue
		}
		f := strings.SplitN(rest, " ", 6)
		if len(f) != 6 {
			continue
		}
		n, errN := strconv.Atoi(f[1])
		b, errB := strconv.ParseInt(f[2], 10, 64)
		s, errS := strconv.Atoi(f[3])
		e, errE := strconv.Atoi(f[4])
		creator, errC := strconv.Unquote(f[5])
		if errN != nil || errB != nil || errS != nil || errE != nil || errC != nil {
			continue
		}
		l := Leak{Name: f[0], Goroutines: n, GoroutinesStart: s, GoroutinesEnd: e, TopCreator: creator, RetainedBytes: b, Approx: parallel[f[0]]}
		l.Flagged = l.Goroutines > 0
		l.Retained = l.Goroutines == 0 && l.RetainedBytes >= leakFlagBytes
		leaks = append(leaks, l)
	}
	slices.SortFunc(leaks, func(a, b Leak) int { return strings.Compare(a.Name, b.Name) })
	return leaks
}
