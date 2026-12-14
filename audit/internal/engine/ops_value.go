package engine

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strconv"
)

var bitwiseFlip = map[token.Token]token.Token{token.AND: token.OR, token.OR: token.AND, token.XOR: token.AND, token.AND_NOT: token.AND}

var mathFlip = map[token.Token]token.Token{token.AND: token.OR, token.OR: token.AND}

var shiftFlip = map[token.Token]token.Token{token.SHL: token.SHR, token.SHR: token.SHL}

func valueWrap(typ, mutated string) func(int, string) string {
	return func(id int, inner string) string {
		return fmt.Sprintf("func() %s { if vxauditMutant() == %d { return %s }; return %s }()", typ, id, mutated, inner)
	}
}

func (c *collector) numericType(e ast.Expr) (string, bool) {
	t := c.cfg.Typed
	if t == nil || t.Info == nil || !t.typedNumeric(e) {
		return "", false
	}
	return t.Spell(c.cfg.File, t.typeOf(e))
}

func (c *collector) unary(u *ast.UnaryExpr) {
	operator, head, edit := "", negHead, "+"
	switch {
	case u.Op == token.SUB && c.cfg.Ops[InvertNegatives]:
		operator = InvertNegatives
	case u.Op == token.ADD && c.cfg.Ops[UnaryPlus]:
		operator, head, edit = UnaryPlus, plusHead, "-"
	default:
		return
	}
	if c.cfg.Typed.IsZero(u.X) {
		return
	}
	typ, ok := c.numericType(u)
	if !ok {
		return
	}
	start, operand := c.off(u.Pos()), c.off(u.X.Pos())
	original := collapse(c.text(start, c.off(u.End())))
	replacement := collapse(c.text(operand, c.off(u.End())))
	if u.Op == token.ADD {
		replacement = "-" + replacement
	}
	c.add(operator, u, Site{
		Original:    original,
		Replacement: replacement,
		pieces: []Piece{
			{start, operand, head(typ)},
			{operand, c.off(u.End()), arithTail},
		},
		Real: []TextEdit{{start, start + 1, edit}},
	})
}

func plusHead(typ string) func(int, string) string {
	return func(id int, _ string) string {
		return fmt.Sprintf("func(x %[1]s) %[1]s { if vxauditMutant() == %[2]d { return -x }; return x }(", typ, id)
	}
}

func negHead(typ string) func(int, string) string {
	return func(id int, _ string) string {
		return fmt.Sprintf("func(x %[1]s) %[1]s { if vxauditMutant() == %[2]d { return x }; return -x }(", typ, id)
	}
}

func (c *collector) shift(operator string, b *ast.BinaryExpr, to token.Token) {
	t := c.cfg.Typed
	if t == nil || t.Info == nil || t.constant(b) {
		return
	}
	left, ok := c.numericType(b)
	if !ok || !types.Identical(t.typeOf(b), t.typeOf(b.X)) {
		return
	}
	right, ok := c.countType(b.Y)
	if !ok {
		return
	}
	original, mutated, _ := c.flipped(b, to, false)
	opStart := c.off(b.OpPos)
	opEnd := opStart + len(b.Op.String())
	c.add(operator, b, Site{
		Original:    original,
		Replacement: collapse(mutated),
		pieces: []Piece{
			{c.off(b.Pos()), opStart, shiftHead(left, right, b.Op, to)},
			{opStart, opEnd, dropText},
			{opEnd, c.off(b.End()), arithTail},
		},
		Real: []TextEdit{{opStart, opEnd, to.String()}},
	})
}

func (c *collector) countType(e ast.Expr) (string, bool) {
	t := c.cfg.Typed
	if t.constant(e) {
		return "uint", true
	}
	if !t.typedNumeric(e) {
		return "", false
	}
	return t.Spell(c.cfg.File, t.typeOf(e))
}

func shiftHead(left, right string, from, to token.Token) func(int, string) string {
	return func(id int, inner string) string {
		return fmt.Sprintf("func(x %[1]s, y %[2]s) %[1]s { if vxauditMutant() == %[3]d { return x %[4]s y }; return x %[5]s y }(%[6]s, ", left, right, id, to, from, inner)
	}
}

func (c *collector) expressionRemove(b *ast.BinaryExpr) {
	if c.cfg.Typed.ConstValue(b.X) != nil || c.cfg.Typed.ConstValue(b.Y) != nil {
		return
	}
	original := collapse(c.text(c.off(b.Pos()), c.off(b.End())))
	neutral := "true"
	wrap := func(id int, inner string) string { return fmt.Sprintf("(vxauditMutant() == %d || (%s))", id, inner) }
	if b.Op == token.LOR {
		neutral = "false"
		wrap = func(id int, inner string) string { return fmt.Sprintf("(vxauditMutant() != %d && (%s))", id, inner) }
	}
	for _, side := range []struct {
		variant     string
		target      ast.Expr
		replacement ast.Expr
	}{{"left", b.X, b.Y}, {"right", b.Y, b.X}} {
		start, end := c.off(side.target.Pos()), c.off(side.target.End())
		c.add(ExpressionRemove, b, Site{
			Variant:     side.variant,
			Original:    original,
			Replacement: collapse(c.text(c.off(side.replacement.Pos()), c.off(side.replacement.End()))),
			pieces:      []Piece{{start, end, wrap}},
			Real:        []TextEdit{{start, end, neutral}},
		})
	}
}

func (c *collector) literal(l *ast.BasicLit) {
	ops := c.cfg.Ops
	if !ops[NumbersIncrementer] && !ops[NumbersDecrementer] && !ops[ConstReplacement] || c.isKey(l) {
		return
	}
	t := c.cfg.Typed
	if t == nil || t.Info == nil {
		return
	}
	val := t.ConstValue(l)
	typ := t.typeOf(l)
	if val == nil || typ == nil {
		return
	}
	basic, ok := types.Unalias(typ).Underlying().(*types.Basic)
	if !ok || basic.Info()&types.IsUntyped != 0 || types.TypeString(types.Unalias(typ), nil) == "io/fs.FileMode" {
		return
	}
	spelled, ok := t.Spell(c.cfg.File, typ)
	if !ok {
		return
	}
	switch {
	case l.Kind == token.STRING && basic.Info()&types.IsString != 0:
		c.stringLiteral(l, val, spelled)
	case (l.Kind == token.INT || l.Kind == token.FLOAT) && basic.Info()&types.IsNumeric != 0 && basic.Info()&types.IsComplex == 0:
		c.numberLiteral(l, val, basic, spelled)
	}
}

func (c *collector) isKey(l *ast.BasicLit) bool {
	kv, ok := c.parent().(*ast.KeyValueExpr)
	return ok && kv.Key == ast.Expr(l)
}

func (c *collector) valueSite(operator, variant string, l *ast.BasicLit, spelled, replacement string) {
	original := c.text(c.off(l.Pos()), c.off(l.End()))
	c.add(operator, l, Site{
		Variant:     variant,
		Original:    collapse(original),
		Replacement: replacement,
		wrap:        valueWrap(spelled, replacement),
		Real:        []TextEdit{{c.off(l.Pos()), c.off(l.End()), replacement}},
	})
}

func (c *collector) stringLiteral(l *ast.BasicLit, val constant.Value, spelled string) {
	if c.cfg.Ops[ConstReplacement] && constant.StringVal(val) != "" {
		c.valueSite(ConstReplacement, "empty", l, spelled, `""`)
	}
}

func (c *collector) numberLiteral(l *ast.BasicLit, val constant.Value, basic *types.Basic, spelled string) {
	integer := basic.Info()&types.IsInteger != 0
	if integer {
		val = constant.ToInt(val)
		if val.Kind() != constant.Int {
			return
		}
	}
	if c.cfg.Ops[NumbersIncrementer] {
		c.step(NumbersIncrementer, 1, l, val, basic, spelled)
	}
	if c.cfg.Ops[NumbersDecrementer] {
		c.step(NumbersDecrementer, -1, l, val, basic, spelled)
	}
	if !c.cfg.Ops[ConstReplacement] {
		return
	}
	for _, repl := range []int64{0, 1, -1} {
		next := constant.MakeInt64(repl)
		if !numberFits(basic, next) || constant.Compare(constant.ToFloat(val), token.EQL, constant.ToFloat(next)) {
			continue
		}
		c.valueSite(ConstReplacement, strconv.FormatInt(repl, 10), l, spelled, strconv.FormatInt(repl, 10))
	}
}

func (c *collector) step(operator string, delta int64, l *ast.BasicLit, val constant.Value, basic *types.Basic, spelled string) {
	next := constant.BinaryOp(val, token.ADD, constant.MakeInt64(delta))
	if basic.Info()&types.IsInteger == 0 {
		f, _ := constant.Float64Val(val)
		f += float64(delta)
		c.valueSite(operator, "", l, spelled, strconv.FormatFloat(f, 'g', -1, 64))
		return
	}
	if numberFits(basic, next) {
		c.valueSite(operator, "", l, spelled, next.ExactString())
	}
}

func numberFits(basic *types.Basic, v constant.Value) bool {
	if basic.Info()&types.IsInteger == 0 {
		return true
	}
	lo, hi := intRange(basic.Kind())
	return constant.Compare(v, token.GEQ, lo) && constant.Compare(v, token.LEQ, hi)
}

func intRange(kind types.BasicKind) (constant.Value, constant.Value) {
	switch kind {
	case types.Int8:
		return constant.MakeInt64(-1 << 7), constant.MakeInt64(1<<7 - 1)
	case types.Int16:
		return constant.MakeInt64(-1 << 15), constant.MakeInt64(1<<15 - 1)
	case types.Int32:
		return constant.MakeInt64(-1 << 31), constant.MakeInt64(1<<31 - 1)
	case types.Uint8:
		return constant.MakeInt64(0), constant.MakeInt64(1<<8 - 1)
	case types.Uint16:
		return constant.MakeInt64(0), constant.MakeInt64(1<<16 - 1)
	case types.Uint32:
		return constant.MakeInt64(0), constant.MakeInt64(1<<32 - 1)
	case types.Uint, types.Uint64, types.Uintptr:
		return constant.MakeInt64(0), constant.MakeUint64(1<<64 - 1)
	}
	return constant.MakeInt64(-1 << 63), constant.MakeInt64(1<<63 - 1)
}

func (c *collector) returnZero(r *ast.ReturnStmt) {
	f := c.fn()
	if !c.cfg.Ops[ReturnZero] || f == nil || !f.results {
		return
	}
	var results []ast.Expr
	for _, field := range f.typ.Results.List {
		for range max(len(field.Names), 1) {
			results = append(results, field.Type)
		}
	}
	if len(r.Results) != len(results) {
		return
	}
	for i, e := range r.Results {
		typ, ok := PrintExpr(c.fset, results[i])
		if !ok || isZeroLiteral(e) {
			continue
		}
		start, end := c.off(e.Pos()), c.off(e.End())
		c.add(ReturnZero, e, Site{
			Variant:     strconv.Itoa(i),
			Original:    collapse(c.text(start, end)),
			Replacement: "zero value",
			wrap: func(id int, inner string) string {
				return fmt.Sprintf("func() %[1]s { if vxauditMutant() == %[2]d { var vxauditZero %[1]s; return vxauditZero }; return %[3]s }()", typ, id, inner)
			},
			Real: []TextEdit{{start, end, fmt.Sprintf("func() %[1]s { var vxauditZero %[1]s; return vxauditZero }()", typ)}},
		})
	}
}

func isZeroLiteral(e ast.Expr) bool {
	switch v := e.(type) {
	case *ast.Ident:
		return v.Name == "nil" || v.Name == "false"
	case *ast.BasicLit:
		return v.Value == "0" || v.Value == "0.0" || v.Value == `""` || v.Value == "``"
	case *ast.CompositeLit:
		return len(v.Elts) == 0
	}
	return false
}
