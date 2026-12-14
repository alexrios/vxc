package engine

import (
	"go/ast"
	"go/token"
	"sort"
	"strconv"
)

// ConstArith returns the arithmetic mutants inside const declarations and array lengths of file; a constant cannot call the mutant selector, so each is a real edit built on its own.
func ConstArith(fset *token.FileSet, src []byte, file *ast.File, typed *Typed) []Site {
	c := &collector{fset: fset, src: src, cfg: Config{Ops: OpSet{Arith: true}, Typed: typed}, claimed: map[ast.Node]bool{}}
	ast.Inspect(file, func(n ast.Node) bool {
		if arr, ok := n.(*ast.ArrayType); ok && arr.Len != nil {
			ast.Inspect(arr.Len, func(m ast.Node) bool {
				if b, ok := m.(*ast.BinaryExpr); ok {
					c.constArith(b)
				}
				return true
			})
			return true
		}
		decl, ok := n.(*ast.GenDecl)
		if !ok || decl.Tok != token.CONST {
			return true
		}
		for _, spec := range decl.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for _, v := range vs.Values {
				ast.Inspect(v, func(m ast.Node) bool {
					if b, ok := m.(*ast.BinaryExpr); ok {
						c.constArith(b)
					}
					return true
				})
			}
		}
		return false
	})
	sort.SliceStable(c.sites, func(i, j int) bool { return siteBefore(c.sites[i], c.sites[j]) })
	return c.sites
}

func (c *collector) constArith(b *ast.BinaryExpr) {
	to, ok := arithFlip[b.Op]
	if !ok {
		to, ok = remFlip[b.Op]
	}
	if !ok || c.cfg.Typed == nil || !c.cfg.Typed.IsNumeric(b) || !c.duplicable(b) {
		return
	}
	original, mutated, edit := c.flipped(b, to, false)
	c.add(Arith, b, Site{Original: original, Replacement: collapse(mutated), Real: []TextEdit{edit}})
}

// ConstNumbers returns the integer and float literals of file that the switchable form cannot mutate (untyped constants, array lengths, out-of-range values); each is a real edit built on its own.
func ConstNumbers(fset *token.FileSet, src []byte, file *ast.File, name string, typed *Typed, ops OpSet) []Site {
	want := OpSet{NumbersIncrementer: ops[NumbersIncrementer], NumbersDecrementer: ops[NumbersDecrementer]}
	if !want[NumbersIncrementer] && !want[NumbersDecrementer] {
		return nil
	}
	done := map[string]bool{}
	for _, d := range file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		handled, _ := Collect(fset, src, fn.Body, Config{Ops: want, Typed: typed, File: name, Signature: fn.Type})
		for _, s := range handled {
			done[s.Operator+":"+strconv.Itoa(s.Start)] = true
		}
	}
	c := &collector{fset: fset, src: src, cfg: Config{Ops: want, Typed: typed}, claimed: map[ast.Node]bool{}}
	ast.Inspect(file, func(n ast.Node) bool {
		l, ok := n.(*ast.BasicLit)
		if !ok || (l.Kind != token.INT && l.Kind != token.FLOAT) {
			return true
		}
		for _, step := range []struct {
			op    string
			delta int
		}{{NumbersIncrementer, 1}, {NumbersDecrementer, -1}} {
			if !want[step.op] || done[step.op+":"+strconv.Itoa(c.off(l.Pos()))] {
				continue
			}
			next, ok := stepLiteral(l, step.delta)
			if !ok {
				continue
			}
			start, end := c.off(l.Pos()), c.off(l.End())
			c.add(step.op, l, Site{Original: l.Value, Replacement: next, Real: []TextEdit{{start, end, next}}})
		}
		return true
	})
	sort.SliceStable(c.sites, func(i, j int) bool { return siteBefore(c.sites[i], c.sites[j]) })
	return c.sites
}

func stepLiteral(l *ast.BasicLit, delta int) (string, bool) {
	if l.Kind == token.INT {
		v, err := strconv.Atoi(l.Value)
		if err != nil {
			return "", false
		}
		return strconv.Itoa(v + delta), true
	}
	v, err := strconv.ParseFloat(l.Value, 64)
	if err != nil {
		return "", false
	}
	return strconv.FormatFloat(v+float64(delta), 'f', -1, 64), true
}
