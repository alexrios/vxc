package mutate

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"

	"github.com/versatile-sh/vxc/audit/report"
)

const mapOrderVotes = 5

type lineSpan struct{ from, to int }

func mapOrderSpans(dir string, files []string) map[string][]lineSpan {
	fset := token.NewFileSet()
	parsed := map[string]*ast.File{}
	fields := map[string]bool{}
	for _, name := range files {
		f, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, 0)
		if err != nil {
			continue
		}
		parsed[name] = f
		ast.Inspect(f, func(x ast.Node) bool {
			if st, ok := x.(*ast.StructType); ok {
				for _, fl := range st.Fields.List {
					if _, isMap := fl.Type.(*ast.MapType); isMap {
						for _, n := range fl.Names {
							fields[n.Name] = true
						}
					}
				}
			}
			return true
		})
	}
	out := map[string][]lineSpan{}
	for name, f := range parsed {
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if ok && fn.Body != nil && rangesMap(fn, fields) {
				out[name] = append(out[name], lineSpan{fset.Position(fn.Pos()).Line, fset.Position(fn.End()).Line})
			}
		}
	}
	return out
}

func rangesMap(fn *ast.FuncDecl, fields map[string]bool) bool {
	idents := map[string]bool{}
	addFields := func(l *ast.FieldList) {
		if l == nil {
			return
		}
		for _, fl := range l.List {
			if _, ok := fl.Type.(*ast.MapType); ok {
				for _, n := range fl.Names {
					idents[n.Name] = true
				}
			}
		}
	}
	addFields(fn.Type.Params)
	addFields(fn.Type.Results)
	found := false
	ast.Inspect(fn.Body, func(x ast.Node) bool {
		switch v := x.(type) {
		case *ast.FuncLit:
			addFields(v.Type.Params)
			addFields(v.Type.Results)
		case *ast.ValueSpec:
			if _, ok := v.Type.(*ast.MapType); ok {
				for _, n := range v.Names {
					idents[n.Name] = true
				}
			}
			for k, val := range v.Values {
				if k < len(v.Names) && mapValue(val) {
					idents[v.Names[k].Name] = true
				}
			}
		case *ast.AssignStmt:
			for k, l := range v.Lhs {
				id, ok := l.(*ast.Ident)
				if !ok {
					continue
				}
				switch {
				case len(v.Rhs) == len(v.Lhs) && mapValue(v.Rhs[k]):
					idents[id.Name] = true
				case len(v.Rhs) == 1 && k == 0 && mapValue(v.Rhs[0]):
					idents[id.Name] = true
				}
			}
		}
		return true
	})
	ast.Inspect(fn.Body, func(x ast.Node) bool {
		switch v := x.(type) {
		case *ast.RangeStmt:
			if mapOperand(v.X, idents, fields) {
				found = true
			}
		case *ast.CallExpr:
			if sel, ok := v.Fun.(*ast.SelectorExpr); ok {
				if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "maps" && (sel.Sel.Name == "Keys" || sel.Sel.Name == "Values" || sel.Sel.Name == "All") {
					found = true
				}
			}
		}
		return !found
	})
	return found
}

func mapValue(e ast.Expr) bool {
	switch v := e.(type) {
	case *ast.CompositeLit:
		_, ok := v.Type.(*ast.MapType)
		return ok
	case *ast.TypeAssertExpr:
		_, ok := v.Type.(*ast.MapType)
		return ok
	case *ast.CallExpr:
		if id, ok := v.Fun.(*ast.Ident); ok && id.Name == "make" && len(v.Args) > 0 {
			_, isMap := v.Args[0].(*ast.MapType)
			return isMap
		}
	}
	return false
}

func mapOperand(e ast.Expr, idents, fields map[string]bool) bool {
	switch v := e.(type) {
	case *ast.Ident:
		return idents[v.Name]
	case *ast.SelectorExpr:
		return fields[v.Sel.Name]
	case *ast.ParenExpr:
		return mapOperand(v.X, idents, fields)
	}
	return mapValue(e)
}

func (p *pkgRun) markMapOrder() {
	spans := mapOrderSpans(p.pkg.Dir, p.pkg.GoFiles)
	for i, s := range p.sites {
		for _, sp := range spans[s.File] {
			if s.At >= sp.from && s.At <= sp.to {
				if p.mapOrder == nil {
					p.mapOrder = map[int]bool{}
				}
				p.mapOrder[i] = true
				break
			}
		}
	}
}

func (p *pkgRun) voteMapOrder(ctx context.Context) error {
	if p.opts.Recheck == RecheckOff {
		return nil
	}
	p.markMapOrder()
	standalone := p.standaloneSupersedes()
	for i := range p.mutants {
		s := p.mutants[i].Status
		if p.hit[i] || standalone[i] || !p.mapOrder[i] || (s != report.Killed && s != report.Survived) || p.holdVerify(i, nil) {
			continue
		}
		if err := p.voteMutant(ctx, i); err != nil {
			return err
		}
	}
	return nil
}

func (p *pkgRun) voteMutant(ctx context.Context, i int) error {
	p.result.Revoted++
	var votes []report.Status
	set := map[testID]bool{}
	seen := map[report.Status]bool{}
	for len(votes) < mapOrderVotes {
		a := p.verdictAlone(ctx, i)
		p.charge(i, a.wall, a.runs)
		if a.err != nil {
			return a.err
		}
		votes = append(votes, a.status)
		seen[a.status] = true
		for _, k := range a.killers {
			set[k] = true
		}
		if seen[report.Killed] && seen[report.Survived] {
			break
		}
	}
	p.markVoted(i)
	m := &p.mutants[i]
	final := votes[0]
	switch {
	case len(seen) == 1:
	case seen[report.Killed] && seen[report.Survived] && len(seen) == 2 && p.opts.Verdict != VerdictVotes:
		final = report.Nondeterministic
	default:
		final = report.Unstable
	}
	if len(seen) > 1 {
		m.Votes = votes
	}
	m.KilledBy = displayTests(p.pkg.ImportPath, sortedIDs(set))
	if final == report.Killed {
		p.killedBy[i] = p.killingTests(i, set)
	}
	if final == report.Nondeterministic {
		m.NondeterministicBy = m.KilledBy
		p.killedBy[i] = nil
	}
	if final != m.Status {
		p.reclassify(i, final)
	}
	return nil
}

func (p *pkgRun) markVoted(i int) {
	if p.voted == nil {
		p.voted = map[int]bool{}
	}
	p.voted[i] = true
}
