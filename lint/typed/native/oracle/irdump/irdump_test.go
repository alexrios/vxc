package irdump_test

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/versatile-sh/vxc/tools/staticcheck/analysis/facts/purity"
	upir "github.com/versatile-sh/vxc/tools/staticcheck/go/ir"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/ctrlflow"

	"github.com/versatile-sh/vxc/lint/typed"
	"github.com/versatile-sh/vxc/lint/typed/internal/oracletest"
	vxir "github.com/versatile-sh/vxc/lint/typed/native/ir"
	"github.com/versatile-sh/vxc/lint/typed/native/ir/buildir"
)

const irShown = 20

var upstreamBuildIR = purity.Analyzer.Requires[0]

type irVerdict struct {
	mu        sync.Mutex
	functions int
	packages  int
	failures  int
	diffs     []string
}

func (v *irVerdict) failed() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.failures++
}

func (v *irVerdict) add(functions int, diffs []string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.functions += functions
	v.packages++
	v.diffs = append(v.diffs, diffs...)
}

type irMode struct {
	name     string
	build    func(pass *analysis.Pass) []*vxir.Function
	upstream func(pass *analysis.Pass) []*upir.Function
	mutate   func([]*vxir.Function)
}

func skipEvenNames(fn *types.Func) bool { return len(fn.Name())%2 == 0 }

var irModes = []irMode{
	{name: "default"},
	{name: "skip-bodies", build: func(pass *analysis.Pass) []*vxir.Function {
		return builtSkipping(pass, vxir.LazyImports, skipEvenNames)
	}, upstream: func(pass *analysis.Pass) []*upir.Function {
		return builtUpstream(pass, upir.LazyImports, skipEvenNames)
	}},
	{name: "eager-imports", build: func(pass *analysis.Pass) []*vxir.Function { return eager(pass, true) }},
}

func eager(pass *analysis.Pass, noReturn bool) []*vxir.Function {
	return built(pass, vxir.GlobalDebug, noReturn)
}

func built(pass *analysis.Pass, mode vxir.BuilderMode, noReturn bool) []*vxir.Function {
	return builtWith(pass, mode, noReturn, nil)
}

func builtSkipping(pass *analysis.Pass, mode vxir.BuilderMode, skip func(*types.Func) bool) []*vxir.Function {
	return builtWith(pass, mode, true, skip)
}

func builtWith(pass *analysis.Pass, mode vxir.BuilderMode, noReturn bool, skip func(*types.Func) bool) []*vxir.Function {
	prog := vxir.NewProgram(pass.Fset, mode)
	if noReturn {
		prog.SetNoReturn(pass.ResultOf[ctrlflow.Analyzer].(*ctrlflow.CFGs).NoReturn)
	}
	if skip != nil {
		prog.SetSkipBody(skip)
	}
	for _, p := range pass.Pkg.Imports() {
		prog.CreatePackage(p, nil, nil, true)
	}
	pkg := prog.CreatePackage(pass.Pkg, pass.Files, pass.TypesInfo, false)
	pkg.Build()
	funcs := slices.Clone(pkg.Functions)
	var anons func(*vxir.Function)
	anons = func(f *vxir.Function) {
		for _, a := range f.AnonFuncs {
			funcs = append(funcs, a)
			anons(a)
		}
	}
	for _, f := range pkg.Functions {
		anons(f)
	}
	return funcs
}

func builtUpstream(pass *analysis.Pass, mode upir.BuilderMode, skip func(*types.Func) bool) []*upir.Function {
	prog := upir.NewProgram(pass.Fset, mode)
	prog.SetNoReturn(pass.ResultOf[ctrlflow.Analyzer].(*ctrlflow.CFGs).NoReturn)
	if skip != nil {
		prog.SetSkipBody(skip)
	}
	for _, p := range pass.Pkg.Imports() {
		prog.CreatePackage(p, nil, nil, true)
	}
	pkg := prog.CreatePackage(pass.Pkg, pass.Files, pass.TypesInfo, false)
	pkg.Build()
	funcs := slices.Clone(pkg.Functions)
	var anons func(*upir.Function)
	anons = func(f *upir.Function) {
		for _, a := range f.AnonFuncs {
			funcs = append(funcs, a)
			anons(a)
		}
	}
	for _, f := range pkg.Functions {
		anons(f)
	}
	return funcs
}

func caught[T any](build func() T) (out T, failure string) {
	defer func() {
		if r := recover(); r != nil {
			failure = fmt.Sprint(r)
		}
	}()
	return build(), ""
}

func upstreamFuncs(res any) []*upir.Function {
	return reflect.ValueOf(res).Elem().FieldByName("SrcFuncs").Interface().([]*upir.Function)
}

func irOracle(m irMode, v *irVerdict) typed.Analyzer {
	return typed.Analyzer{Linter: "staticcheck", Analyzer: &analysis.Analyzer{
		Name:     "irdump_" + strings.ReplaceAll(m.name, "-", "_"),
		Doc:      "the IR of vxc's copy of go/ir, compared with the vendored upstream one, function by function",
		Requires: []*analysis.Analyzer{upstreamBuildIR, buildir.Analyzer, ctrlflow.Analyzer},
		Run: func(pass *analysis.Pass) (any, error) {
			theirs := upstreamFuncs(pass.ResultOf[upstreamBuildIR])
			ours := pass.ResultOf[buildir.Analyzer].(*buildir.IR).SrcFuncs
			if m.upstream != nil {
				var up, vx string
				theirs, up = caught(func() []*upir.Function { return m.upstream(pass) })
				ours, vx = caught(func() []*vxir.Function { return m.build(pass) })
				if up != vx {
					v.add(0, []string{fmt.Sprintf("%s: upstream fails with %q, vxc with %q", pass.Pkg.Path(), up, vx)})
					return nil, nil
				}
				if up != "" {
					v.failed()
					return nil, nil
				}
			} else if m.build != nil {
				ours = m.build(pass)
			}
			if m.mutate != nil {
				m.mutate(ours)
			}
			v.add(len(theirs), compareIR(pass, theirs, ours))
			return nil, nil
		},
	}}
}

func compareIR(pass *analysis.Pass, theirs []*upir.Function, ours []*vxir.Function) []string {
	var diffs []string
	if len(theirs) != len(ours) {
		diffs = append(diffs, fmt.Sprintf("%s: %d source functions upstream, %d in vxc", pass.Pkg.Path(), len(theirs), len(ours)))
	}
	for i := range min(len(theirs), len(ours)) {
		var a, b bytes.Buffer
		upir.WriteFunction(&a, theirs[i])
		vxir.WriteFunction(&b, ours[i])
		dumpExtra(&a, pass.Fset, theirs[i])
		dumpExtra(&b, pass.Fset, ours[i])
		if !bytes.Equal(a.Bytes(), b.Bytes()) {
			diffs = append(diffs, fmt.Sprintf("%s: %s: %s", pass.Pkg.Path(), theirs[i].String(), firstDifference(a.String(), b.String())))
		}
	}
	return diffs
}

func firstDifference(a, b string) string {
	al, bl := strings.Split(a, "\n"), strings.Split(b, "\n")
	for i := range max(len(al), len(bl)) {
		var x, y string
		if i < len(al) {
			x = al[i]
		}
		if i < len(bl) {
			y = bl[i]
		}
		if x != y {
			return fmt.Sprintf("line %d: upstream %q, vxc %q", i+1, x, y)
		}
	}
	return "equal"
}

type dumper struct {
	buf  *bytes.Buffer
	fset *token.FileSet
	loc  map[any]string
}

func dumpExtra(buf *bytes.Buffer, fset *token.FileSet, fn any) {
	d := dumper{buf: buf, fset: fset, loc: map[any]string{}}
	f := reflect.ValueOf(fn)
	blocks := f.Elem().FieldByName("Blocks")
	for i := range blocks.Len() {
		b := blocks.Index(i)
		if b.IsNil() {
			continue
		}
		instrs := b.Elem().FieldByName("Instrs")
		for j := range instrs.Len() {
			if in := instrs.Index(j); !in.IsNil() {
				d.loc[in.Interface()] = fmt.Sprintf("b%d.%d", i, j)
			}
		}
	}
	fmt.Fprintf(buf, "# pos %s synthetic %q object %v\n", d.pos(f.MethodByName("Pos").Call(nil)[0].Interface().(token.Pos)), f.Elem().FieldByName("Synthetic").String(), f.MethodByName("Object").Call(nil)[0].Interface())
	for _, name := range []string{"Params", "FreeVars", "Locals", "AnonFuncs"} {
		list := f.Elem().FieldByName(name)
		for i := range list.Len() {
			fmt.Fprintf(buf, "# %s %d: %s\n", name, i, d.value(list.Index(i)))
		}
	}
	if r := f.Elem().FieldByName("Recover"); !r.IsNil() {
		fmt.Fprintf(buf, "# recover b%d\n", r.Elem().FieldByName("Index").Int())
	}
	sccs := f.Elem().FieldByName("SCCs")
	for i := range sccs.Len() {
		s := sccs.Index(i).Elem()
		fmt.Fprintf(buf, "# scc %d blocks %s preds %s succs %s\n", s.FieldByName("Index").Int(), indices(s.FieldByName("Blocks")), indices(s.FieldByName("Preds")), indices(s.FieldByName("Succs")))
	}
	if src, ok := f.MethodByName("Source").Call(nil)[0].Interface().(ast.Node); ok && src != nil && !reflect.ValueOf(src).IsNil() {
		forExpr := f.MethodByName("ValueForExpr")
		ast.Inspect(src, func(n ast.Node) bool {
			e, ok := n.(ast.Expr)
			if !ok {
				return true
			}
			out := forExpr.Call([]reflect.Value{reflect.ValueOf(&e).Elem()})
			if !out[0].IsNil() {
				fmt.Fprintf(buf, "# expr %T[%s,%s] %s addr %t\n", e, d.pos(e.Pos()), d.pos(e.End()), d.value(out[0]), out[1].Bool())
			}
			return true
		})
	}
	for i := range blocks.Len() {
		b := blocks.Index(i)
		if b.IsNil() {
			fmt.Fprintf(buf, "b%d nil\n", i)
			continue
		}
		be := b.Elem()
		scc := "-"
		if s := be.FieldByName("SCC"); !s.IsNil() {
			scc = strconv.Itoa(int(s.Elem().FieldByName("Index").Int()))
		}
		fmt.Fprintf(buf, "b%d %q preds %s succs %s scc %s dominees %s\n", be.FieldByName("Index").Int(), be.FieldByName("Comment").String(), indices(be.FieldByName("Preds")), indices(be.FieldByName("Succs")), scc, indices(b.MethodByName("Dominees").Call(nil)[0]))
		instrs := be.FieldByName("Instrs")
		for j := range instrs.Len() {
			in := instrs.Index(j)
			if in.IsNil() {
				fmt.Fprintf(buf, "  %d nil\n", j)
				continue
			}
			d.instruction(j, in.Elem())
		}
	}
}

func indices(list reflect.Value) string {
	var out []string
	for i := range list.Len() {
		e := list.Index(i)
		if e.IsNil() {
			out = append(out, "nil")
			continue
		}
		out = append(out, strconv.Itoa(int(e.Elem().FieldByName("Index").Int())))
	}
	return "[" + strings.Join(out, " ") + "]"
}

func (d dumper) pos(p token.Pos) string {
	if !p.IsValid() {
		return "-"
	}
	return d.fset.Position(p).String()
}

func (d dumper) value(v reflect.Value) string {
	if v.Kind() == reflect.Interface {
		if v.IsNil() {
			return "nil"
		}
		v = v.Elem()
	}
	if v.Kind() == reflect.Pointer && v.IsNil() {
		return "nil"
	}
	x := v.Interface()
	if l, ok := d.loc[x]; ok {
		if n, ok := x.(interface{ Name() string }); ok {
			return n.Name() + "@" + l
		}
		return l
	}
	name := ""
	if n, ok := x.(interface{ Name() string }); ok {
		name = n.Name()
	}
	typ := ""
	if t, ok := x.(interface{ Type() types.Type }); ok && t.Type() != nil {
		typ = t.Type().String()
	}
	pos := ""
	if p, ok := x.(interface{ Pos() token.Pos }); ok {
		pos = d.pos(p.Pos())
	}
	return fmt.Sprintf("%s:%s %s@%s", strings.TrimPrefix(fmt.Sprintf("%T", x), "*ir."), name, typ, pos)
}

func (d dumper) instruction(j int, p reflect.Value) {
	x := p.Interface()
	fmt.Fprintf(d.buf, "  %d %s pos %s", j, strings.TrimPrefix(fmt.Sprintf("%T", x), "*ir."), d.pos(x.(interface{ Pos() token.Pos }).Pos()))
	if refs := p.MethodByName("Referrers").Call(nil)[0]; !refs.IsNil() {
		var out []string
		list := refs.Elem()
		for k := range list.Len() {
			out = append(out, d.value(list.Index(k)))
		}
		fmt.Fprintf(d.buf, " referrers [%s]", strings.Join(out, ", "))
	}
	ops := p.MethodByName("Operands")
	rands := ops.Call([]reflect.Value{reflect.Zero(ops.Type().In(0))})[0]
	var out []string
	for k := range rands.Len() {
		r := rands.Index(k)
		if r.IsNil() {
			out = append(out, "nil")
			continue
		}
		out = append(out, d.value(r.Elem()))
	}
	fmt.Fprintf(d.buf, " operands [%s]", strings.Join(out, ", "))
	d.fields(p.Elem())
	d.buf.WriteByte('\n')
}

var (
	astNode   = reflect.TypeFor[ast.Node]()
	typesType = reflect.TypeFor[types.Type]()
	constVal  = reflect.TypeFor[constant.Value]()
	typesObj  = reflect.TypeFor[types.Object]()
)

func (d dumper) fields(s reflect.Value) {
	t := s.Type()
	for i := range t.NumField() {
		f := t.Field(i)
		v := s.Field(i)
		if f.Anonymous && v.Kind() == reflect.Struct {
			d.fields(v)
			continue
		}
		if !f.IsExported() {
			continue
		}
		fmt.Fprintf(d.buf, " %s=%s", f.Name, d.field(v))
	}
}

func (d dumper) field(v reflect.Value) string {
	switch {
	case v.Type().Implements(astNode) || v.Type() == astNode:
		if v.IsNil() {
			return "nil"
		}
		n := v.Interface().(ast.Node)
		return fmt.Sprintf("%T[%s,%s]", n, d.pos(n.Pos()), d.pos(n.End()))
	case v.Type() == typesType || v.Type() == constVal || v.Type() == typesObj || v.Type().Implements(typesType) || v.Type().Implements(typesObj):
		if v.IsNil() {
			return "nil"
		}
		return fmt.Sprint(v.Interface())
	}
	switch v.Kind() {
	case reflect.Struct:
		if v.Type().String() == "big.Int" {
			return fmt.Sprint(v.Addr().Interface())
		}
		var inner bytes.Buffer
		sub := dumper{buf: &inner, fset: d.fset, loc: d.loc}
		sub.fields(v)
		return "{" + strings.TrimSpace(inner.String()) + "}"
	case reflect.Slice, reflect.Array:
		var out []string
		for i := range v.Len() {
			out = append(out, d.field(v.Index(i)))
		}
		return "[" + strings.Join(out, " ") + "]"
	case reflect.Interface, reflect.Pointer:
		if v.IsNil() {
			return "nil"
		}
		if b := v.Elem(); b.Kind() == reflect.Struct && b.Type().Name() == "BasicBlock" {
			return "b" + strconv.Itoa(int(b.FieldByName("Index").Int()))
		}
		return d.value(v)
	case reflect.Func, reflect.Map, reflect.Chan:
		return v.Kind().String()
	}
	return fmt.Sprint(v.Interface())
}

func irCompare(t *testing.T, dir string, loader typed.Loader, m irMode) (*irVerdict, error) {
	t.Helper()
	vs, err := irCompareAll(t, dir, loader, []irMode{m})
	return vs[m.name], err
}

func irCompareAll(t *testing.T, dir string, loader typed.Loader, modes []irMode) (map[string]*irVerdict, error) {
	t.Helper()
	return irCompareWith(t, dir, loader, modes, false)
}

func irCompareWith(t *testing.T, dir string, loader typed.Loader, modes []irMode, brokenAllowed bool) (map[string]*irVerdict, error) {
	t.Helper()
	out := map[string]*irVerdict{}
	var as []typed.Analyzer
	for _, m := range modes {
		out[m.name] = &irVerdict{}
		as = append(as, irOracle(m, out[m.name]))
	}
	_, err := oracletest.AnalyseWith(t, dir, loader, as, brokenAllowed)
	return out, err
}

type irTotals map[string]*irVerdict

func (tot irTotals) add(t *testing.T, label string, vs map[string]*irVerdict) {
	t.Helper()
	for name, v := range vs {
		for _, d := range v.diffs[:min(irShown, len(v.diffs))] {
			t.Errorf("%s: %s: %s", label, name, d)
		}
		if tot[name] == nil {
			tot[name] = &irVerdict{}
		}
		tot[name].functions += v.functions
		tot[name].packages += v.packages
		tot[name].failures += v.failures
		tot[name].diffs = append(tot[name].diffs, v.diffs...)
	}
}

func (tot irTotals) report(t *testing.T) {
	t.Helper()
	for _, m := range irModes {
		v := tot[m.name]
		if v == nil {
			t.Errorf("%s: never run", m.name)
			continue
		}
		t.Logf("%s: %d functions in %d packages compared, %d differences, %d packages fail the same way on both sides", m.name, v.functions, v.packages, len(v.diffs), v.failures)
		if v.functions == 0 {
			t.Errorf("%s: no function compared", m.name)
		}
	}
}

func irFixtures(t *testing.T) []oracletest.Fixture {
	t.Helper()
	dirs, err := filepath.Glob(oracletest.Testdata("irdump", "go*"))
	if err != nil {
		t.Fatal(err)
	}
	out := oracletest.Fixtures(t)
	for _, d := range dirs {
		out = append(out, oracletest.Fixture{Set: "irdump", Check: "irdump", Version: filepath.Base(d), Dir: d})
	}
	return out
}

func irFixture(t *testing.T, version string) string {
	t.Helper()
	return oracletest.Fixture{Set: "irdump", Check: "irdump", Version: version, Dir: oracletest.Testdata("irdump", version)}.Module(t)
}

var unbuildableUpstream = map[string]string{
	"upstream/revive/go1.24": "revive's testdata is read by its own harness with per-sample configuration, so samples such as add_constant_default name symbols that no package declares; each package that fails to build is compared by how it fails on both sides",
	"upstream/wsl/go1.23":    "wsl's testdata is snippets: names with no declaration, unused locals and returns a function does not have, so a package fails to build and both sides are compared on that failure",
}

func TestTheIRCopyBuildsWhatUpstreamBuildsOnTestDataPart1of4(t *testing.T) { irCopyBuilds(t, 0) }
func TestTheIRCopyBuildsWhatUpstreamBuildsOnTestDataPart2of4(t *testing.T) { irCopyBuilds(t, 1) }
func TestTheIRCopyBuildsWhatUpstreamBuildsOnTestDataPart3of4(t *testing.T) { irCopyBuilds(t, 2) }
func TestTheIRCopyBuildsWhatUpstreamBuildsOnTestDataPart4of4(t *testing.T) { irCopyBuilds(t, 3) }

func irCopyBuilds(t *testing.T, part int) {
	t.Helper()
	t.Parallel()
	var mu sync.Mutex
	tot := irTotals{}
	var cov oracletest.Coverage
	t.Run("fixtures", func(t *testing.T) {
		t.Parallel()
		cov.List()
		for i, f := range irFixtures(t) {
			if i%oracletest.Parts != part {
				continue
			}
			cov.Plan("all")
			t.Run(filepath.Join(f.Set, f.Check, f.Version), func(t *testing.T) {
				cov.Start("all")
				t.Parallel()
				dir := f.Module(t)
				vs, err := irCompareWith(t, dir, oracletest.Loader(t, dir), irModes, unbuildableUpstream[filepath.Join(f.Set, f.Check, f.Version)] != "")
				if err != nil {
					t.Fatal(err)
				}
				if unbuildableUpstream[filepath.Join(f.Set, f.Check, f.Version)] == "" {
					for _, m := range irModes {
						if vs[m.name].functions == 0 {
							t.Errorf("%s: no function compared in %s", m.name, f.Dir)
						}
					}
				}
				mu.Lock()
				defer mu.Unlock()
				tot.add(t, f.Set+"/"+f.Check+"/"+f.Version, vs)
			})
		}
	})
	t.Cleanup(func() {
		if !cov.Whole("all") {
			t.Log("only some of the fixtures ran in this process, so the check that every mode compared a function is judged where they all ran")
			return
		}
		tot.report(t)
	})
}

func dropFirst(match func(vxir.Instruction) bool) func([]*vxir.Function) {
	return func(fns []*vxir.Function) {
		for _, fn := range fns {
			for _, b := range fn.Blocks {
				for i, in := range b.Instrs {
					if match(in) {
						b.Instrs = slices.Delete(b.Instrs, i, i+1)
						return
					}
				}
			}
		}
	}
}

func swapPhiEdges(fns []*vxir.Function) {
	for _, fn := range fns {
		for _, b := range fn.Blocks {
			for _, in := range b.Instrs {
				if phi, ok := in.(*vxir.Phi); ok && len(phi.Edges) > 1 && phi.Edges[0] != phi.Edges[1] {
					phi.Edges[0], phi.Edges[1] = phi.Edges[1], phi.Edges[0]
					return
				}
			}
		}
	}
}

func TestTheIRDumpOracleCatchesAWrongIR(t *testing.T) {
	dir := irFixture(t, "go1.23")
	wrong := []irMode{
		{name: "a dropped Store", mutate: dropFirst(func(in vxir.Instruction) bool { _, ok := in.(*vxir.Store); return ok })},
		{name: "a dropped Jump", mutate: dropFirst(func(in vxir.Instruction) bool { _, ok := in.(*vxir.Jump); return ok })},
		{name: "reversed referrers", mutate: reverseReferrers},
		{name: "a renamed block", mutate: func(fns []*vxir.Function) { fns[len(fns)-1].Blocks[0].Comment += "'" }},
		{name: "swapped phi edges", mutate: swapPhiEdges},
		{name: "no no-return facts", build: func(pass *analysis.Pass) []*vxir.Function { return eager(pass, false) }},
	}
	same, err := irCompare(t, dir, oracletest.Loader(t, dir), irMode{name: "same"})
	if err != nil {
		t.Fatal(err)
	}
	if len(same.diffs) != 0 || same.functions == 0 {
		t.Fatalf("the unchanged IR gives %d differences on %d functions", len(same.diffs), same.functions)
	}
	for _, m := range wrong {
		v, err := irCompare(t, dir, oracletest.Loader(t, dir), m)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s: %d differences on %d functions", m.name, len(v.diffs), v.functions)
		if len(v.diffs) == 0 {
			t.Errorf("%s was not caught", m.name)
		}
	}
}

func reverseReferrers(fns []*vxir.Function) {
	for _, fn := range fns {
		for _, b := range fn.Blocks {
			for _, in := range b.Instrs {
				if v, ok := in.(vxir.Value); ok {
					if refs := v.Referrers(); refs != nil && len(*refs) > 1 && (*refs)[0] != (*refs)[len(*refs)-1] {
						slices.Reverse(*refs)
						return
					}
				}
			}
		}
	}
}
