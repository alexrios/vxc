package mutate

import (
	"bytes"
	"context"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/report"
)

func oracleSample(mutants []report.Mutant, n int) []report.Mutant {
	var killed, survived []report.Mutant
	for _, m := range mutants {
		switch m.Status {
		case report.Killed:
			killed = append(killed, m)
		case report.Survived:
			survived = append(survived, m)
		}
	}
	byKey := func(ms []report.Mutant) {
		sort.SliceStable(ms, func(i, j int) bool { return ms[i].Key < ms[j].Key })
	}
	byKey(killed)
	byKey(survived)
	ns := min(len(survived), n/2)
	nk := min(len(killed), n-ns)
	ns = min(len(survived), n-nk)
	sample := append(killed[:nk:nk], survived[:ns]...)
	byKey(sample)
	return sample
}

type oracleCheck struct {
	verdict string
	checked bool
	err     error
}

func runOracle(ctx context.Context, opts Options, pkgs []golist.Package, out *report.Mutation, tmp string) (*report.Oracle, error) {
	byPath := map[string]golist.Package{}
	for _, p := range pkgs {
		byPath[p.ImportPath] = p
	}
	walls := map[testID]int64{}
	for _, t := range out.Tests {
		walls[testID{Pkg: t.Package, Name: t.Name}] = t.IsolatedMS
	}
	sample := oracleSample(out.Mutants, opts.Oracle)
	checks := make([]oracleCheck, len(sample))
	fset, imp := oracleImporter(ctx, opts, pkgs)
	parallel(1, len(sample), func(i int) {
		o := oracleRun{fset: fset, imp: imp, opts: opts, pkg: byPath[sample[i].Package], byPath: byPath, dir: filepath.Join(tmp, "oracle", fmt.Sprint(i)), walls: walls}
		checks[i] = o.check(ctx, sample[i])
	})
	res := &report.Oracle{Mismatches: []string{}}
	for i, c := range checks {
		if c.err != nil {
			return nil, fmt.Errorf("oracle %s %s: %w", sample[i].Key, sample[i].Function, c.err)
		}
		if !c.checked {
			continue
		}
		res.Checked++
		if c.verdict == string(sample[i].Status) {
			res.Agree++
			continue
		}
		res.Disagree++
		res.Mismatches = append(res.Mismatches, fmt.Sprintf("%s %s schemata=%s real=%s", sample[i].Key, sample[i].Function, sample[i].Status, c.verdict))
	}
	return res, nil
}

type oracleRun struct {
	fset   *token.FileSet
	imp    types.Importer
	opts   Options
	pkg    golist.Package
	byPath map[string]golist.Package
	dir    string
	walls  map[testID]int64
}

func (o oracleRun) check(ctx context.Context, m report.Mutant) oracleCheck {
	variants := []bool{false}
	if m.Operator == engine.Extreme {
		variants = []bool{false, true}
	}
	for _, early := range variants {
		verdict, built, err := o.verdict(ctx, m, early)
		if err != nil || built {
			return oracleCheck{verdict: verdict, checked: built, err: err}
		}
	}
	return oracleCheck{}
}

func (o oracleRun) verdict(ctx context.Context, m report.Mutant, early bool) (string, bool, error) {
	name := filepath.Base(m.File)
	orig := filepath.Join(o.pkg.Dir, name)
	src, err := os.ReadFile(orig)
	if err != nil {
		return "", false, fmt.Errorf("read %s: %w", name, err)
	}
	typed, err := o.typedPackage()
	if err != nil {
		return "", false, err
	}
	mutated, err := realMutant(typed, o.opts.ops, name, src, m, early)
	if err != nil {
		return "", false, err
	}
	dst := filepath.Join(o.dir, fmt.Sprint(early), name)
	if err := engine.WriteFile(dst, mutated); err != nil {
		return "", false, err
	}
	overlay, err := engine.WriteOverlay(filepath.Join(o.dir, fmt.Sprintf("overlay-%t.json", early)), map[string]string{orig: dst})
	if err != nil {
		return "", false, err
	}
	return o.runCovering(ctx, m, overlay)
}

func (o oracleRun) runCovering(ctx context.Context, m report.Mutant, overlay string) (string, bool, error) {
	timedOut := false
	for gi, st := range o.groups(m) {
		binary := filepath.Join(filepath.Dir(overlay), fmt.Sprintf("bin-%s-%d", strings.TrimSuffix(filepath.Base(overlay), ".json"), gi), engine.TestBinaryName(st.pkg))
		_, reason, err := goTestBuild(ctx, st.dir, childEnv(o.opts.Env), binary, o.opts.tagArgs("-overlay", overlay)...)
		if err != nil {
			return "", false, err
		}
		if reason != "" {
			return "", false, nil
		}
		res := runBinary(ctx, st.dir, childEnv(o.opts.Env), o.timeout(st), binary, "-test.count=1", "-test.run", quoteNames(st.names))
		_ = os.RemoveAll(filepath.Dir(binary))
		switch {
		case res.Err != nil:
			return "", false, res.Err
		case res.TimedOut:
			timedOut = true
		case res.Failed:
			return string(report.Killed), true, nil
		}
	}
	if timedOut {
		return string(report.TimedOut), true, nil
	}
	return string(report.Survived), true, nil
}

type oracleGroup struct {
	dir   string
	pkg   string
	names []string
}

func (o oracleRun) groups(m report.Mutant) []oracleGroup {
	var groups []oracleGroup
	index := map[string]int{}
	for _, id := range parseTests(m.Package, m.Covering) {
		i, ok := index[id.Pkg]
		if !ok {
			i = len(groups)
			index[id.Pkg] = i
			groups = append(groups, oracleGroup{dir: o.byPath[id.Pkg].Dir, pkg: id.Pkg})
		}
		groups[i].names = append(groups[i].names, id.Name)
	}
	return groups
}

func (o oracleRun) timeout(g oracleGroup) time.Duration {
	var base int64
	for _, n := range g.names {
		base += o.walls[testID{Pkg: g.pkg, Name: n}]
	}
	run := time.Duration(o.opts.TimeoutFactor * float64(base) * float64(time.Millisecond))
	return max(o.opts.MinTimeout, run)
}

func (o oracleRun) typedPackage() (*engine.Typed, error) {
	srcs := map[string][]byte{}
	for _, name := range o.pkg.GoFiles {
		src, err := os.ReadFile(filepath.Join(o.pkg.Dir, name))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", name, err)
		}
		srcs[name] = src
	}
	if o.imp != nil {
		return engine.TypeCheckWith(o.fset, o.imp, o.pkg.Name, srcs)
	}
	return engine.TypeCheck(o.pkg.Name, srcs)
}

func realMutant(typed *engine.Typed, ops engine.OpSet, name string, src []byte, m report.Mutant, early bool) ([]byte, error) {
	file, ok := typed.Files[name]
	if !ok {
		return nil, fmt.Errorf("file %s not parsed", name)
	}
	fset := typed.Fset
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil || engine.FuncName(fset, fn) != m.Function || !spansLine(fset, fn, m) {
			continue
		}
		if m.Operator == engine.Extreme {
			return extremeMutant(fset, src, fn, early)
		}
		return expressionMutant(typed, ops, funcUnit(m.Package, name, fset, src, fn), m)
	}
	if m.Operator != engine.Extreme {
		for _, decl := range file.Decls {
			if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok == token.VAR {
				for _, u := range varUnits(m.Package, name, fset, src, gen) {
					if u.label == m.Function && u.line <= m.Line && m.Line <= u.endLine {
						return expressionMutant(typed, ops, u, m)
					}
				}
			}
		}
	}
	return nil, fmt.Errorf("function %s at %s:%d not found", m.Function, name, m.Line)
}

func spansLine(fset *token.FileSet, fn *ast.FuncDecl, m report.Mutant) bool {
	if m.Operator == engine.Extreme {
		return fset.Position(fn.Pos()).Line == m.Line
	}
	return fset.Position(fn.Pos()).Line <= m.Line && m.Line <= fset.Position(fn.End()).Line
}

func extremeMutant(fset *token.FileSet, src []byte, fn *ast.FuncDecl, early bool) ([]byte, error) {
	zero, ok := engine.ZeroReturn(fset, fn)
	if !ok {
		return nil, fmt.Errorf("%s: no zero return", fn.Name.Name)
	}
	open, end := fset.Position(fn.Body.Lbrace).Offset, fset.Position(fn.Body.Rbrace).Offset+1
	if early {
		return append(append(append([]byte(nil), src[:open+1]...), zero+";"...), src[open+1:]...), nil
	}
	pad := strings.Repeat("\n", bytes.Count(src[open:end], []byte("\n")))
	return append(append(append([]byte(nil), src[:open]...), "{ "+zero+" }"+pad...), src[end:]...), nil
}

func expressionMutant(typed *engine.Typed, ops engine.OpSet, u unit, m report.Mutant) ([]byte, error) {
	fset := typed.Fset
	src := u.src
	cfg := engine.Config{Ops: ops, Typed: typed, File: u.file, Signature: u.sig}
	exprs, _ := engine.Collect(fset, src, u.body, cfg)
	for _, es := range exprs {
		if exprKey(u, es.Operator, es.Variant, es.Start-u.declStart, es.End-u.declStart) == m.Key {
			return applyReal(src, es.Real), nil
		}
	}
	return nil, fmt.Errorf("%s mutant %s in %s not found", m.Operator, m.Key, m.Function)
}

func applyReal(src []byte, edits []engine.TextEdit) []byte {
	sorted := slices.Clone(edits)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Start > sorted[j].Start })
	out := slices.Clone(src)
	for _, e := range sorted {
		out = append(out[:e.Start:e.Start], append([]byte(e.Text), out[e.End:]...)...)
	}
	return out
}
