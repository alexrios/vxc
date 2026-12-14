package engine

import (
	"fmt"
	"go/ast"
	"go/token"
	"sort"
	"strings"
)

const maxDuplicatedText = 240

// TextEdit replaces src[Start:End] with Text.
type TextEdit struct {
	Start, End int
	Text       string
}

// Piece is one span of a site rewritten by Wrap, which receives the mutant ID and the already rewritten inner text.
type Piece struct {
	Start, End int
	Wrap       func(id int, inner string) string
}

// Site is one place an operator can mutate: its position, text and the edits that switch it on or apply it for real.
type Site struct {
	Operator    string
	Variant     string
	Start, End  int
	Line, Col   int
	EndLine     int
	Original    string
	Replacement string
	wrap        func(id int, inner string) string
	pieces      []Piece
	Real        []TextEdit
}

// Placements returns the spans to wrap to build the switchable (schemata) form of the site.
func (s Site) Placements() []Piece {
	if len(s.pieces) > 0 {
		return s.pieces
	}
	return []Piece{{s.Start, s.End, s.wrap}}
}

// Config selects the operators to collect, the type information to use and statements to skip entirely.
type Config struct {
	Ops       OpSet
	Typed     *Typed
	Skip      func(ast.Stmt) bool
	File      string
	Signature *ast.FuncType
}

type collector struct {
	fset    *token.FileSet
	src     []byte
	cfg     Config
	sites   []Site
	skipped int
	stack   []ast.Node
	funcs   []*funcContext
	claimed map[ast.Node]bool
}

var comparisons = map[token.Token]bool{token.EQL: true, token.NEQ: true, token.LSS: true, token.LEQ: true, token.GTR: true, token.GEQ: true}

var boundaryFlip = map[token.Token]token.Token{token.LSS: token.LEQ, token.LEQ: token.LSS, token.GTR: token.GEQ, token.GEQ: token.GTR}

var logicFlip = map[token.Token]token.Token{token.LAND: token.LOR, token.LOR: token.LAND}

var arithFlip = map[token.Token]token.Token{token.ADD: token.SUB, token.SUB: token.ADD, token.MUL: token.QUO, token.QUO: token.MUL}

var remFlip = map[token.Token]token.Token{token.REM: token.MUL}

var incdecFlip = map[token.Token]token.Token{token.INC: token.DEC, token.DEC: token.INC}

// Collect returns the sites under root in rewrite order, and how many were skipped by cfg.Skip.
func Collect(fset *token.FileSet, src []byte, root ast.Node, cfg Config) ([]Site, int) {
	c := &collector{fset: fset, src: src, cfg: cfg, claimed: map[ast.Node]bool{}}
	if body, ok := root.(*ast.BlockStmt); ok && cfg.Signature != nil {
		c.funcs = append(c.funcs, newFuncContext(cfg.Signature, body))
	}
	ast.Inspect(root, c.visit)
	sort.SliceStable(c.sites, func(i, j int) bool { return siteBefore(c.sites[i], c.sites[j]) })
	return c.sites, c.skipped
}

func siteBefore(a, b Site) bool {
	if a.Start != b.Start {
		return a.Start < b.Start
	}
	if a.End != b.End {
		return a.End > b.End
	}
	return Rank(a.Operator) < Rank(b.Operator)
}

func (c *collector) visit(n ast.Node) bool {
	if n == nil {
		c.leave()
		return true
	}
	if !c.enter(n) {
		return false
	}
	c.stack = append(c.stack, n)
	if lit, ok := n.(*ast.FuncLit); ok {
		c.funcs = append(c.funcs, newFuncContext(lit.Type, lit.Body))
	}
	return true
}

func (c *collector) leave() {
	if len(c.stack) == 0 {
		return
	}
	top := c.stack[len(c.stack)-1]
	c.stack = c.stack[:len(c.stack)-1]
	if _, ok := top.(*ast.FuncLit); ok {
		c.funcs = c.funcs[:len(c.funcs)-1]
	}
}

func (c *collector) enter(n ast.Node) bool {
	if s, ok := n.(ast.Stmt); ok && c.cfg.Skip != nil && c.cfg.Skip(s) {
		c.skipped += c.countUnder(s)
		return false
	}
	switch n := n.(type) {
	case *ast.ArrayType, *ast.FuncType, *ast.TypeSpec:
		return false
	case *ast.GenDecl:
		return n.Tok != token.CONST && n.Tok != token.TYPE
	case *ast.BinaryExpr:
		c.binary(n)
	case *ast.Ident:
		c.variable(n)
	case *ast.UnaryExpr:
		c.unary(n)
	case *ast.BasicLit:
		c.literal(n)
	case *ast.BlockStmt:
		c.statements(n.List)
	case *ast.CaseClause:
		c.statements(n.Body)
		c.caseClause(n)
		c.caseBodySwap(n)
	case *ast.CommClause:
		c.statements(n.Body)
	case *ast.ReturnStmt:
		c.returnZero(n)
		c.errorReturnNil(n)
		c.zeroLiteral(n)
	case *ast.IfStmt:
		c.ifStmt(n)
	case *ast.ForStmt:
		c.forStmt(n)
	case *ast.RangeStmt:
		c.rangeStmt(n)
	case *ast.SwitchStmt:
		c.switchStmt(n)
	case *ast.TypeSwitchStmt:
		c.defaultRemoval(n, n.Body)
	}
	return true
}

func (c *collector) countUnder(n ast.Node) int {
	sites, _ := Collect(c.fset, c.src, n, Config{Ops: c.cfg.Ops, Typed: c.cfg.Typed})
	return len(sites)
}

func (c *collector) off(p token.Pos) int {
	return c.fset.Position(p).Offset
}

func (c *collector) text(start, end int) string {
	return string(c.src[start:end])
}

func (c *collector) duplicable(n ast.Node) bool {
	start, end := c.off(n.Pos()), c.off(n.End())
	if end-start > maxDuplicatedText || strings.ContainsAny(c.text(start, end), "\r\n") {
		return false
	}
	return !hasFuncLit(n)
}

func hasFuncLit(n ast.Node) bool {
	found := false
	ast.Inspect(n, func(m ast.Node) bool {
		_, lit := m.(*ast.FuncLit)
		found = found || lit
		return !found
	})
	return found
}

func (c *collector) add(operator string, n ast.Node, s Site) {
	pos := c.fset.Position(n.Pos())
	s.Operator, s.Start, s.End, s.Line, s.Col = operator, c.off(n.Pos()), c.off(n.End()), pos.Line, pos.Column
	s.EndLine = c.fset.Position(n.End()).Line
	c.sites = append(c.sites, s)
}

func (c *collector) flipped(b *ast.BinaryExpr, to token.Token, parens bool) (string, string, TextEdit) {
	start, end := c.off(b.Pos()), c.off(b.End())
	opStart := c.off(b.OpPos)
	opEnd := opStart + len(b.Op.String())
	left, right := c.text(start, opStart), c.text(opEnd, end)
	if parens {
		left, right = "("+strings.TrimSpace(left)+")", "("+strings.TrimSpace(right)+")"
	}
	mutated := left + " " + to.String() + " " + right
	return collapse(c.text(start, end)), mutated, TextEdit{opStart, opEnd, " " + to.String() + " "}
}

func (c *collector) binary(b *ast.BinaryExpr) {
	if c.cfg.Ops[Cond] && comparisons[b.Op] {
		c.cond(b)
	}
	if to, ok := boundaryFlip[b.Op]; ok && c.cfg.Ops[Boundary] && c.duplicable(b) {
		c.flip(Boundary, b, to, false)
	}
	if to, ok := logicFlip[b.Op]; ok && c.cfg.Ops[Logic] && c.duplicable(b) {
		c.flip(Logic, b, to, true)
	}
	if to, ok := arithFlip[b.Op]; ok && c.cfg.Ops[Arith] {
		c.typedFlip(Arith, b, to)
	} else if ok && c.cfg.Ops[ArithFlip] {
		c.typedFlip(ArithFlip, b, to)
	}
	if to, ok := remFlip[b.Op]; ok && c.cfg.Ops[Arith] && c.cfg.Ops.Extended() {
		c.typedFlip(Arith, b, to)
	} else if ok && c.cfg.Ops[BinaryMath] {
		c.typedFlip(BinaryMath, b, to)
	}
	if to, ok := bitwiseFlip[b.Op]; ok && c.cfg.Ops[InvertBitwise] {
		c.typedFlip(InvertBitwise, b, to)
	} else if to, ok := mathFlip[b.Op]; ok && c.cfg.Ops[BinaryMath] {
		c.typedFlip(BinaryMath, b, to)
	}
	if to, ok := shiftFlip[b.Op]; ok && c.cfg.Ops[InvertBitwise] {
		c.shift(InvertBitwise, b, to)
	} else if ok && c.cfg.Ops[BinaryMath] {
		c.shift(BinaryMath, b, to)
	}
	if (b.Op == token.LAND || b.Op == token.LOR) && c.cfg.Ops[ExpressionRemove] {
		c.expressionRemove(b)
	}
}

func (c *collector) typedFlip(operator string, b *ast.BinaryExpr, to token.Token) {
	typ, ok := c.cfg.Typed.ArithType(c.cfg.File, b)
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
			{c.off(b.Pos()), opStart, arithHead(typ, b.Op, to)},
			{opStart, opEnd, dropText},
			{opEnd, c.off(b.End()), arithTail},
		},
		Real: []TextEdit{{opStart, opEnd, to.String()}},
	})
}

func arithHead(typ string, from, to token.Token) func(int, string) string {
	return func(id int, inner string) string {
		return fmt.Sprintf("func(x, y %[1]s) %[1]s { if vxauditMutant() == %[2]d { return x %[3]s y }; return x %[4]s y }(%[5]s, ", typ, id, to, from, inner)
	}
}

func dropText(int, string) string {
	return ""
}

func arithTail(_ int, inner string) string {
	return inner + ")"
}

func (c *collector) cond(b *ast.BinaryExpr) {
	original := collapse(c.text(c.off(b.Pos()), c.off(b.End())))
	c.add(Cond, b, Site{
		Original:    original,
		Replacement: "!(" + original + ")",
		wrap: func(id int, inner string) string {
			return fmt.Sprintf("((vxauditMutant() == %d) != (%s))", id, inner)
		},
		Real: []TextEdit{{c.off(b.Pos()), c.off(b.Pos()), "(!("}, {c.off(b.End()), c.off(b.End()), "))"}},
	})
}

func (c *collector) flip(operator string, b *ast.BinaryExpr, to token.Token, parens bool) {
	original, mutated, edit := c.flipped(b, to, parens)
	real := []TextEdit{edit}
	if parens {
		real = c.parenEdits(b, to)
	}
	c.add(operator, b, Site{
		Original:    original,
		Replacement: collapse(mutated),
		wrap: func(id int, inner string) string {
			return fmt.Sprintf("(vxauditMutant() == %d && (%s) || vxauditMutant() != %d && (%s))", id, mutated, id, inner)
		},
		Real: real,
	})
}

func (c *collector) parenEdits(b *ast.BinaryExpr, to token.Token) []TextEdit {
	start, end := c.off(b.Pos()), c.off(b.End())
	opStart := c.off(b.OpPos)
	return []TextEdit{{start, start, "(("}, {opStart, opStart + len(b.Op.String()), ") " + to.String() + " ("}, {end, end, "))"}}
}

func (c *collector) incdec(s *ast.IncDecStmt) {
	if c.duplicable(s) {
		c.add(IncDec, s, c.incdecSite(s, false))
	}
}

func (c *collector) incdecSite(s *ast.IncDecStmt, inline bool) Site {
	to := incdecFlip[s.Tok].String()
	tokStart := c.off(s.TokPos)
	mutated := c.text(c.off(s.Pos()), tokStart) + to
	return Site{
		Original:    collapse(c.text(c.off(s.Pos()), c.off(s.End()))),
		Replacement: collapse(mutated),
		wrap:        selectStatement(mutated, inline),
		Real:        []TextEdit{{tokStart, tokStart + len(s.Tok.String()), to}},
	}
}

func collapse(text string) string {
	out := strings.Join(strings.Fields(text), " ")
	if runes := []rune(out); len(runes) > 120 {
		return string(runes[:120]) + "..."
	}
	return out
}
