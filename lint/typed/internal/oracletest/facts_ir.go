package oracletest

import (
	"fmt"
	"go/types"
	"maps"
	"reflect"
	"slices"
	"unsafe"

	upnilness "github.com/versatile-sh/vxc/tools/staticcheck/analysis/facts/nilness"
	uppurity "github.com/versatile-sh/vxc/tools/staticcheck/analysis/facts/purity"
	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed/native/facts/nilness"
	"github.com/versatile-sh/vxc/lint/typed/native/facts/purity"
	"github.com/versatile-sh/vxc/lint/typed/native/sa5012"
)

type hostedRun struct {
	pass  *analysis.Pass
	diags []analysis.Diagnostic
}

var hostedEvenRun, hostedEven = func() (*analysis.Analyzer, *analysis.Analyzer) {
	up := hostedRegistry["SA5012"].Analyzer
	run := &analysis.Analyzer{
		Name: up.Name, Doc: up.Doc, Requires: up.Requires, FactTypes: up.FactTypes, ResultType: reflect.TypeFor[*hostedRun](),
		Run: func(pass *analysis.Pass) (any, error) {
			shadow := *pass
			var ds []analysis.Diagnostic
			shadow.Report = func(d analysis.Diagnostic) { ds = append(ds, d) }
			_, err := up.Run(&shadow)
			return &hostedRun{pass: pass, diags: ds}, err
		},
	}
	report := &analysis.Analyzer{
		Name: up.Name, Doc: up.Doc, URL: up.URL, Requires: []*analysis.Analyzer{run},
		Run: func(pass *analysis.Pass) (any, error) {
			for _, d := range pass.ResultOf[run].(*hostedRun).diags {
				pass.Report(d)
			}
			return nil, nil
		},
	}
	return run, report
}()

var _ = func() bool {
	hosted["SA5012"] = hostedEven
	facts["SA4017"] = purityFacts
	facts["SA4023"] = nilnessFacts
	facts["SA5012"] = evenFacts
	return true
}()

func nilnessPass(r *upnilness.Result) *analysis.Pass {
	field := reflect.ValueOf(r).Elem().Field(0)
	return *(**analysis.Pass)(unsafe.Pointer(field.UnsafeAddr()))
}

func purityPass(r uppurity.Result) *analysis.Pass {
	closure := *(*unsafe.Pointer)(unsafe.Pointer(&r))
	return (*struct {
		fn   uintptr
		pass *analysis.Pass
	})(closure).pass
}

func checked(pass, of *analysis.Pass, a *analysis.Analyzer) *analysis.Pass {
	if of == nil || of.Analyzer != a || of.Pkg != pass.Pkg {
		panic(fmt.Sprintf("the pass of the hosted %s could not be read from its result", a.Name))
	}
	return of
}

func factCandidates(pass *analysis.Pass) (map[*types.Package]bool, []types.Object) {
	pkgs := map[*types.Package]bool{}
	closure(pass.Pkg, pkgs)
	c := candidates{objects: map[types.Object]bool{}, types: map[types.Type]bool{}}
	for _, obj := range pass.TypesInfo.Defs {
		c.object(obj)
	}
	for pkg := range pkgs {
		for _, name := range pkg.Scope().Names() {
			c.object(pkg.Scope().Lookup(name))
		}
	}
	var out []types.Object
	for obj := range c.objects {
		if obj.Pkg() == nil {
			continue
		}
		out = append(out, obj)
		if fn, ok := obj.(*types.Func); ok {
			for v := range fn.Signature().Params().Variables() {
				if !c.objects[v] {
					out = append(out, v)
				}
			}
		}
	}
	return pkgs, out
}

func listed(pass, hp *analysis.Pass, typ reflect.Type, objs []types.Object, text func(analysis.Fact) string, native map[string]bool) (hosted, ours []string) {
	theirs := map[string]bool{}
	for _, f := range hp.AllObjectFacts() {
		theirs[described(pass, "listed", f.Object, text(f.Fact))] = true
	}
	for _, obj := range objs {
		fact := reflect.New(typ.Elem()).Interface().(analysis.Fact)
		if hp.ImportObjectFact(obj, fact) {
			theirs[described(pass, "listed", obj, text(fact))] = true
		}
	}
	return slices.Collect(maps.Keys(theirs)), slices.Collect(maps.Keys(native))
}

func described(pass *analysis.Pass, kind string, obj types.Object, text string) string {
	return fmt.Sprintf("%s %s %s at %s: %s", kind, obj.Pkg().Path(), obj, pass.Fset.Position(obj.Pos()), text)
}

func nilnessFacts(pass *analysis.Pass) (hosted, native []string) {
	theirs := pass.ResultOf[upnilness.Analysis].(*upnilness.Result)
	ours := pass.ResultOf[nilness.Analyzer].(*nilness.Lookup)
	hp := checked(pass, nilnessPass(theirs), upnilness.Analysis)
	pkgs, objs := factCandidates(pass)
	for _, f := range hp.AllObjectFacts() {
		pkgs[f.Object.Pkg()] = true
	}
	mine := map[string]bool{}
	for pkg := range pkgs {
		for obj, rets := range ours.Objects(pkg) {
			mine[described(pass, "listed", obj, fmt.Sprintf("nilness: %v", rets))] = true
		}
	}
	hosted, native = listed(pass, hp, reflect.TypeOf(upnilness.Analysis.FactTypes[0]), objs, func(f analysis.Fact) string { return fmt.Sprint(f) }, mine)
	for _, obj := range objs {
		fn, ok := obj.(*types.Func)
		if !ok {
			continue
		}
		for i := range fn.Signature().Results().Len() {
			hosted = append(hosted, described(pass, fmt.Sprintf("asked %d", i), fn, fmt.Sprint(theirs.Nilness(fn, i))))
			native = append(native, described(pass, fmt.Sprintf("asked %d", i), fn, fmt.Sprint(ours.Nilness(fn, i))))
		}
	}
	slices.Sort(hosted)
	slices.Sort(native)
	return hosted, native
}

func purityFacts(pass *analysis.Pass) (hosted, native []string) {
	theirs := pass.ResultOf[uppurity.Analyzer].(uppurity.Result)
	ours := pass.ResultOf[purity.Analyzer].(*purity.Lookup)
	hp := checked(pass, purityPass(theirs), uppurity.Analyzer)
	pkgs, objs := factCandidates(pass)
	for _, f := range hp.AllObjectFacts() {
		pkgs[f.Object.Pkg()] = true
	}
	mine := map[string]bool{}
	for pkg := range pkgs {
		for _, obj := range ours.Objects(pkg) {
			mine[described(pass, "listed", obj, "pure")] = true
		}
	}
	hosted, native = listed(pass, hp, reflect.TypeOf(uppurity.Analyzer.FactTypes[0]), objs, func(analysis.Fact) string { return "pure" }, mine)
	for _, obj := range objs {
		if fn, ok := obj.(*types.Func); ok {
			hosted = append(hosted, described(pass, "asked", fn, fmt.Sprint(theirs(fn))))
			native = append(native, described(pass, "asked", fn, fmt.Sprint(ours.Pure(fn))))
		}
	}
	slices.Sort(hosted)
	slices.Sort(native)
	return hosted, native
}

func evenFacts(pass *analysis.Pass) (hosted, native []string) {
	hp := pass.ResultOf[hostedEvenRun].(*hostedRun).pass
	ours := pass.ResultOf[sa5012.Facts].(*sa5012.Lookup)
	pkgs, objs := factCandidates(pass)
	for _, f := range hp.AllObjectFacts() {
		pkgs[f.Object.Pkg()] = true
	}
	mine := map[string]bool{}
	for pkg := range pkgs {
		for _, obj := range ours.Objects(pkg) {
			mine[described(pass, "listed", obj, "even")] = true
		}
	}
	hosted, native = listed(pass, hp, reflect.TypeOf(hostedEvenRun.FactTypes[0]), objs, func(analysis.Fact) string { return "even" }, mine)
	typ := reflect.TypeOf(hostedEvenRun.FactTypes[0]).Elem()
	for _, obj := range objs {
		if _, ok := obj.(*types.Var); !ok {
			continue
		}
		fact := reflect.New(typ).Interface().(analysis.Fact)
		hosted = append(hosted, described(pass, "asked", obj, fmt.Sprint(hp.ImportObjectFact(obj, fact))))
		native = append(native, described(pass, "asked", obj, fmt.Sprint(ours.Even(obj))))
	}
	slices.Sort(hosted)
	slices.Sort(native)
	return hosted, native
}
