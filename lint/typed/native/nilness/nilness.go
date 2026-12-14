// Package nilness is the nilness pass of golang.org/x/tools/go/analysis/passes, owned by vxc: nil dereferences and degenerate nil comparisons over the SSA input.
package nilness

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/buildssa"
	"golang.org/x/tools/go/ssa"

	"github.com/versatile-sh/vxc/lint/typed/native/internal/xtools/typeparams"
)

// Analyzer reports the same findings as the x/tools nilness pass, over the same SSA input.
var Analyzer = &analysis.Analyzer{
	Name:     "nilness",
	Doc:      "check for redundant or impossible nil comparisons",
	URL:      "https://pkg.go.dev/golang.org/x/tools/go/analysis/passes/nilness",
	Run:      run,
	Requires: []*analysis.Analyzer{buildssa.Analyzer},
}

func run(pass *analysis.Pass) (any, error) {
	ssainput := pass.ResultOf[buildssa.Analyzer].(*buildssa.SSA)
	for _, fn := range ssainput.SrcFuncs {
		runFunc(pass, fn)
	}
	return nil, nil
}

func runFunc(pass *analysis.Pass, fn *ssa.Function) {
	if hasCgoUnsafeArgs(fn) {
		return
	}
	c := &checker{pass: pass, seen: make([]bool, len(fn.Blocks))}
	if fn.Blocks != nil {
		c.visit(fn.Blocks[0], make([]fact, 0, 20))
	}
}

type checker struct {
	pass *analysis.Pass
	seen []bool
}

func (c *checker) reportf(category string, pos token.Pos, format string, args ...any) {
	if pos.IsValid() {
		c.pass.Report(analysis.Diagnostic{
			Pos:      pos,
			Category: category,
			Message:  fmt.Sprintf(format, args...),
		})
	}
}

func (c *checker) notNil(stack []fact, instr ssa.Instruction, v ssa.Value, descr string) {
	if nilnessOf(stack, v) == isnil {
		c.reportf("nilderef", instr.Pos(), "%s", descr)
	}
}

func (c *checker) visit(b *ssa.BasicBlock, stack []fact) {
	if c.seen[b.Index] {
		return
	}
	c.seen[b.Index] = true

	c.checkUses(b, stack)
	c.checkValues(b, stack)

	if binop, tsucc, fsucc := eq(b); binop != nil {
		xnil := nilnessOf(stack, binop.X)
		ynil := nilnessOf(stack, binop.Y)

		if ynil != unknown && xnil != unknown && (xnil == isnil || ynil == isnil) {
			c.visitDecidedCond(b, stack, binop, xnil, ynil, tsucc, fsucc)
			return
		}

		if xnil == isnil || ynil == isnil {
			c.visitNilCond(b, stack, binop, xnil, tsucc, fsucc)
			return
		}
	}

	c.visitTypeAssertBranch(b, stack)

	for _, d := range b.Dominees() {
		c.visit(d, stack)
	}
}

func (c *checker) checkUses(b *ssa.BasicBlock, stack []fact) {
	for _, instr := range b.Instrs {
		switch instr := instr.(type) {
		case ssa.CallInstruction:

			cc := instr.Common()
			if !cc.IsInvoke() || !typeparams.IsTypeParam(cc.Value.Type()) {
				c.notNil(stack, instr, cc.Value, "nil dereference in "+cc.Description())
			}
		case *ssa.FieldAddr:
			c.notNil(stack, instr, instr.X, "nil dereference in field selection")
		case *ssa.IndexAddr:
			c.checkIndexAddr(stack, instr)
		case *ssa.MapUpdate:
			c.notNil(stack, instr, instr.Map, "nil dereference in map update")
		case *ssa.Range:

			c.notNil(stack, instr, instr.X, "range over nil map")
		case *ssa.Slice:

			if is[*types.Pointer](instr.X.Type().Underlying()) {
				c.notNil(stack, instr, instr.X, "nil dereference in slice operation")
			}
		case *ssa.Store:
			c.notNil(stack, instr, instr.Addr, "nil dereference in store")
		case *ssa.TypeAssert:
			if !instr.CommaOk {
				c.notNil(stack, instr, instr.X, "nil dereference in type assertion")
			}
		case *ssa.UnOp:
			switch instr.Op {
			case token.MUL:
				c.notNil(stack, instr, instr.X, "nil dereference in load")
			case token.ARROW:

				c.notNil(stack, instr, instr.X, "receive from nil channel")
			}
		case *ssa.Send:

			c.notNil(stack, instr, instr.Chan, "send to nil channel")
		}
	}
}

func (c *checker) checkIndexAddr(stack []fact, instr *ssa.IndexAddr) {
	switch typeparams.CoreType(instr.X.Type()).(type) {
	case *types.Pointer:
		c.notNil(stack, instr, instr.X, "nil dereference in array index operation")
	case *types.Slice:

		if isRangeIndex(instr) {
			c.notNil(stack, instr, instr.X, "range of nil slice")
		} else {
			c.notNil(stack, instr, instr.X, "index of nil slice")
		}
	}
}

func (c *checker) checkValues(b *ssa.BasicBlock, stack []fact) {
	for _, instr := range b.Instrs {
		switch instr := instr.(type) {
		case *ssa.Panic:
			if nilnessOf(stack, instr.X) == isnil {
				c.reportf("nilpanic", instr.Pos(), "panic with nil value")
			}
		case *ssa.SliceToArrayPointer:
			nn := nilnessOf(stack, instr.X)
			if nn == isnil && slice2ArrayPtrLen(instr) > 0 {
				c.reportf("conversionpanic", instr.Pos(), "nil slice being cast to an array of len > 0 will always panic")
			}
		}
	}
}

func (c *checker) visitDecidedCond(b *ssa.BasicBlock, stack []fact, binop *ssa.BinOp, xnil, ynil nilness, tsucc, fsucc *ssa.BasicBlock) {
	var adj string
	if (xnil == ynil) == (binop.Op == token.EQL) {
		adj = "tautological"
	} else {
		adj = "impossible"
	}
	c.reportf("cond", binop.Pos(), "%s condition: %s %s %s", adj, xnil, binop.Op, ynil)

	var skip *ssa.BasicBlock
	if xnil == ynil {
		skip = fsucc
	} else {
		skip = tsucc
	}
	for _, d := range b.Dominees() {
		if d == skip && len(d.Preds) == 1 {
			continue
		}
		c.visit(d, stack)
	}
}

func (c *checker) visitNilCond(b *ssa.BasicBlock, stack []fact, binop *ssa.BinOp, xnil nilness, tsucc, fsucc *ssa.BasicBlock) {
	var newFacts facts
	if xnil == isnil {

		newFacts = expandFacts(fact{binop.Y, isnil})
	} else {

		newFacts = expandFacts(fact{binop.X, isnil})
	}

	for _, d := range b.Dominees() {

		s := stack
		if len(d.Preds) == 1 {
			switch d {
			case tsucc:
				s = append(s, newFacts...)
			case fsucc:
				s = append(s, newFacts.negate()...)
			}
		}
		c.visit(d, s)
	}
}

func (c *checker) visitTypeAssertBranch(b *ssa.BasicBlock, stack []fact) {
	if If, ok := b.Instrs[len(b.Instrs)-1].(*ssa.If); ok {

		cond, fsucc := If.Cond, b.Succs[1]
		if unop, ok := cond.(*ssa.UnOp); ok && unop.Op == token.NOT {
			cond, fsucc = unop.X, b.Succs[0]
		}

		if extract1, ok := cond.(*ssa.Extract); ok && extract1.Index == 1 {
			if assert, ok := extract1.Tuple.(*ssa.TypeAssert); ok &&
				isNillable(assert.AssertedType) {
				for _, pinstr := range *assert.Referrers() {
					if extract0, ok := pinstr.(*ssa.Extract); ok &&
						extract0.Index == 0 &&
						extract0.Tuple == extract1.Tuple {
						for _, d := range b.Dominees() {
							if len(d.Preds) == 1 && d == fsucc {
								c.visit(d, append(stack, fact{extract0, isnil}))
							}
						}
					}
				}
			}
		}
	}
}

type fact struct {
	value   ssa.Value
	nilness nilness
}

func (f fact) negate() fact { return fact{f.value, -f.nilness} }

type nilness int

const (
	isnonnil         = -1
	unknown  nilness = 0
	isnil            = 1
)

var nilnessStrings = []string{"non-nil", "unknown", "nil"}

func (n nilness) String() string { return nilnessStrings[n+1] }

func nilnessOf(stack []fact, v ssa.Value) nilness {

	switch v := v.(type) {

	case *ssa.ChangeInterface:
		if underlying := nilnessOf(stack, v.X); underlying != unknown {
			return underlying
		}
	case *ssa.MakeInterface:

		tparam, ok := types.Unalias(v.X.Type()).(*types.TypeParam)
		if !ok {
			return isnonnil
		}

		if terms, err := typeparams.NormalTerms(tparam.Constraint()); err == nil && len(terms) > 0 {
			return isnonnil
		}

	case *ssa.Slice:
		if underlying := nilnessOf(stack, v.X); underlying != unknown {
			return underlying
		}
	case *ssa.SliceToArrayPointer:
		nn := nilnessOf(stack, v.X)
		if slice2ArrayPtrLen(v) > 0 {
			if nn == isnil {

				return unknown
			}

			return isnonnil
		}

		if nn != unknown {
			return nn
		}
	}

	switch v := v.(type) {
	case *ssa.Alloc,
		*ssa.FieldAddr,
		*ssa.FreeVar,
		*ssa.Function,
		*ssa.Global,
		*ssa.IndexAddr,
		*ssa.MakeChan,
		*ssa.MakeClosure,
		*ssa.MakeMap,
		*ssa.MakeSlice:
		return isnonnil

	case *ssa.Const:
		if v.IsNil() {
			return isnil
		} else {
			return unknown
		}
	}

	for _, f := range stack {
		if f.value == v {
			return f.nilness
		}
	}
	return unknown
}

func slice2ArrayPtrLen(v *ssa.SliceToArrayPointer) int64 {
	return v.Type().(*types.Pointer).Elem().Underlying().(*types.Array).Len()
}

func eq(b *ssa.BasicBlock) (op *ssa.BinOp, tsucc, fsucc *ssa.BasicBlock) {
	if If, ok := b.Instrs[len(b.Instrs)-1].(*ssa.If); ok {
		if binop, ok := If.Cond.(*ssa.BinOp); ok {
			switch binop.Op {
			case token.EQL:
				return binop, b.Succs[0], b.Succs[1]
			case token.NEQ:
				return binop, b.Succs[1], b.Succs[0]
			}
		}
	}
	return nil, nil, nil
}

func expandFacts(f fact) []fact {
	ff := []fact{f}

Loop:
	for {
		switch v := f.value.(type) {
		case *ssa.ChangeInterface:
			f = fact{v.X, f.nilness}
			ff = append(ff, f)
		default:
			break Loop
		}
	}

	return ff
}

type facts []fact

func (ff facts) negate() facts {
	nn := make([]fact, len(ff))
	for i, f := range ff {
		nn[i] = f.negate()
	}
	return nn
}

func is[T any](x any) bool {
	_, ok := x.(T)
	return ok
}

func isNillable(t types.Type) bool {
	switch t := typeparams.CoreType(t).(type) {
	case *types.Pointer,
		*types.Map,
		*types.Signature,
		*types.Chan,
		*types.Interface,
		*types.Slice:
		return true
	case *types.Basic:
		return t == types.Typ[types.UnsafePointer]
	}
	return false
}

func isRangeIndex(instr *ssa.IndexAddr) bool {

	if incr, ok := instr.Index.(*ssa.BinOp); ok && incr.Op == token.ADD {
		if b := incr.Block(); b.Comment == "rangeindex.loop" {
			if If, ok := b.Instrs[len(b.Instrs)-1].(*ssa.If); ok {
				if cond := If.Cond.(*ssa.BinOp); cond.X == incr && cond.Op == token.LSS {
					if call, ok := cond.Y.(*ssa.Call); ok {
						common := call.Common()
						if blt, ok := common.Value.(*ssa.Builtin); ok && blt.Name() == "len" {
							return common.Args[0] == instr.X
						}
					}
				}
			}
		}
	}
	return false
}

func hasCgoUnsafeArgs(fn *ssa.Function) bool {
	for ; fn != nil; fn = fn.Parent() {
		if decl, ok := fn.Syntax().(*ast.FuncDecl); ok && decl != nil {
			for _, d := range directives(decl.Doc) {
				if d.Tool == "go" && d.Name == "cgo_unsafe_args" {
					return true
				}
			}
		}

	}
	return false
}

func directives(g *ast.CommentGroup) (res []ast.Directive) {
	if g != nil {
		for _, c := range g.List {
			if d, ok := ast.ParseDirective(c.Slash, c.Text); ok {
				res = append(res, d)
			}
		}
	}
	return
}
