package smell

import (
	"bytes"
	"go/ast"
	"go/token"
	"slices"
	"strings"

	"github.com/versatile-sh/vxc/audit/report"
)

type fileCtx struct {
	rel     string
	src     []byte
	fset    *token.FileSet
	tf      *token.File
	testing string
	time    string
	pkg     *pkgInfo
	probing bool
	out     []report.Finding
}

type scope struct {
	test       string
	names      []string
	declNames  []string
	shadow     int
	inGo       int
	assertion  bool
	fails      bool
	flow       *flow
	bound      map[string]bool
	failOnDecl bool
	helperCall bool
	eff        effect
	ifs        []bool
	loops      []ast.Node
}

type frame struct {
	added   int
	shadow  bool
	goInc   bool
	resetGo bool
	savedGo int
	pushed  bool
	loop    bool
	marker  bool
}

func newFileCtx(rel string, fset *token.FileSet, f *ast.File, src []byte) *fileCtx {
	c := &fileCtx{rel: rel, src: src, fset: fset, tf: fset.File(f.Pos())}
	for _, imp := range f.Imports {
		switch strings.Trim(imp.Path.Value, "\"`") {
		case "testing":
			c.testing = importName(imp, "testing")
		case "time":
			c.time = importName(imp, "time")
		}
	}
	return c
}

func importName(imp *ast.ImportSpec, def string) string {
	if imp.Name == nil {
		return def
	}
	if imp.Name.Name == "_" || imp.Name.Name == "." {
		return ""
	}
	return imp.Name.Name
}

func (c *fileCtx) add(r rule, pos token.Pos, test string, evidence []byte) {
	if c.probing {
		return
	}
	p := c.fset.Position(pos)
	c.out = append(c.out, report.Finding{
		Rule:     r.id,
		Name:     r.name,
		Severity: r.severity,
		File:     c.rel,
		Line:     p.Line,
		Column:   p.Column,
		Test:     test,
		Message:  r.message,
		Hint:     r.hint,
		Evidence: clip(evidence),
	})
}

func (c *fileCtx) span(from, to token.Pos) []byte {
	return c.src[c.tf.Offset(from):c.tf.Offset(to)]
}

func (c *fileCtx) text(n ast.Node) []byte {
	return c.span(n.Pos(), n.End())
}

func (c *fileCtx) isTestingSel(e ast.Expr, names ...string) bool {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok || c.testing == "" {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == c.testing && slices.Contains(names, sel.Sel.Name)
}

func (c *fileCtx) isTestingParam(e ast.Expr) bool {
	if star, ok := e.(*ast.StarExpr); ok {
		return c.isTestingSel(star.X, "T", "B", "F")
	}
	return c.isTestingSel(e, "TB")
}

func (c *fileCtx) testParamNames(fl *ast.FieldList) []string {
	var names []string
	if fl == nil {
		return nil
	}
	for _, f := range fl.List {
		if !c.isTestingParam(f.Type) {
			continue
		}
		for _, n := range f.Names {
			if n.Name != "_" {
				names = append(names, n.Name)
			}
		}
	}
	return names
}

func (c *fileCtx) isTestFunc(fd *ast.FuncDecl) (string, bool) {
	name := fd.Name.Name
	if fd.Recv != nil || fd.Type.TypeParams != nil || !strings.HasPrefix(name, "Test") || !startsUpper(name[4:]) {
		return "", false
	}
	params := fd.Type.Params.List
	if len(params) != 1 || len(params[0].Names) > 1 {
		return "", false
	}
	star, ok := params[0].Type.(*ast.StarExpr)
	if !ok || !c.isTestingSel(star.X, "T") {
		return "", false
	}
	if len(params[0].Names) == 0 {
		return "", true
	}
	return params[0].Names[0].Name, true
}

func (c *fileCtx) funcDecl(fd *ast.FuncDecl) {
	if fd.Body == nil {
		return
	}
	pname, isTest := c.isTestFunc(fd)
	s := c.declScope(fd, isTest)
	c.walk(fd.Body, s)
	switch {
	case isTest && isEmptyBody(fd.Body, pname):
		c.add(ruleEmptyTest, fd.Name.Pos(), s.test, c.span(fd.Pos(), fd.Body.Lbrace))
	case isTest && !s.assertion:
		c.add(ruleNoAssertion, fd.Name.Pos(), s.test, c.span(fd.Pos(), fd.Body.Lbrace))
	case isTest && s.eff.weakOnly() && !readsProduced(fd):
		c.add(ruleWeakAssertion, fd.Name.Pos(), s.test, c.span(fd.Pos(), fd.Body.Lbrace))
	case isTest && s.eff.mockOnly():
		c.add(ruleMockOnly, fd.Name.Pos(), s.test, c.span(fd.Pos(), fd.Body.Lbrace))
	case !isTest && fd.Recv == nil && !hasSpecialPrefix(fd.Name.Name) && s.failOnDecl && !s.helperCall:
		c.add(ruleMissingHelper, fd.Name.Pos(), "", c.span(fd.Pos(), fd.Body.Lbrace))
	}
}

func (c *fileCtx) declScope(fd *ast.FuncDecl, isTest bool) *scope {
	s := &scope{names: c.testParamNames(fd.Type.Params), flow: c.pkg.flowOf(fd), bound: map[string]bool{}}
	s.declNames = slices.Clone(s.names)
	if isTest {
		s.test = fd.Name.Name
	}
	return s
}

func (c *fileCtx) probe(fd *ast.FuncDecl) (bool, effect) {
	s := c.declScope(fd, false)
	if len(s.names) == 0 && (fd.Recv == nil || len(c.pkg.fieldT) == 0) {
		return false, effect{}
	}
	c.probing = true
	c.walk(fd.Body, s)
	c.probing = false
	return s.fails, s.eff
}

func isEmptyBody(body *ast.BlockStmt, pname string) bool {
	for _, st := range body.List {
		es, ok := st.(*ast.ExprStmt)
		if !ok {
			return false
		}
		call, ok := es.X.(*ast.CallExpr)
		if !ok || len(call.Args) != 0 {
			return false
		}
		recv, _, name := callee(call)
		if recv == nil || pname == "" || recv.Name != pname || (name != "Parallel" && name != "Helper") {
			return false
		}
	}
	return true
}

func callee(call *ast.CallExpr) (recv *ast.Ident, qualifier, name string) {
	switch fn := funExpr(call).(type) {
	case *ast.Ident:
		return nil, "", fn.Name
	case *ast.SelectorExpr:
		switch x := ast.Unparen(fn.X).(type) {
		case *ast.Ident:
			return x, x.Name, fn.Sel.Name
		case *ast.SelectorExpr:
			return nil, x.Sel.Name, fn.Sel.Name
		}
		return nil, "", fn.Sel.Name
	}
	return nil, "", ""
}

func (c *fileCtx) walk(root ast.Node, s *scope) {
	var stack []frame
	ast.Inspect(root, func(n ast.Node) bool {
		if n == nil {
			s.leave(stack[len(stack)-1])
			stack = stack[:len(stack)-1]
			return true
		}
		var f frame
		switch x := n.(type) {
		case *ast.FuncLit:
			f = c.enterLit(x, s)
			f.marker = true
			s.loops = append(s.loops, nil)
		case *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt, *ast.ForStmt, *ast.RangeStmt:
			s.ifs = append(s.ifs, false)
			f.pushed = true
			switch x.(type) {
			case *ast.ForStmt, *ast.RangeStmt:
				f.loop = true
				s.loops = append(s.loops, n)
			}
		case *ast.GoStmt:
			s.inGo++
			f.goInc = true
		case *ast.CallExpr:
			c.call(x, s)
			if isGoCall(x) {
				s.inGo++
				f.goInc = true
			}
		case *ast.AssignStmt:
			c.bind(x.Lhs, x.Rhs, s)
		case *ast.ValueSpec:
			c.bind(identExprs(x.Names), x.Values, s)
		case *ast.IfStmt:
			c.ifStmt(x, s)
			s.ifs = append(s.ifs, weakCond(x.Cond, s.flow))
			f.pushed = true
		}
		stack = append(stack, f)
		return true
	})
}

func (c *fileCtx) enterLit(lit *ast.FuncLit, s *scope) frame {
	added := c.testParamNames(lit.Type.Params)
	f := frame{added: len(added), savedGo: s.inGo, resetGo: len(added) > 0}
	s.names = append(s.names, added...)
	for _, fld := range lit.Type.Params.List {
		for _, n := range fld.Names {
			f.shadow = f.shadow || slices.Contains(s.declNames, n.Name)
		}
	}
	if f.shadow {
		s.shadow++
	}
	if f.resetGo {
		s.inGo = 0
	}
	s.ifs = append(s.ifs, false)
	f.pushed = true
	return f
}

func (s *scope) leave(f frame) {
	if f.pushed {
		s.ifs = s.ifs[:len(s.ifs)-1]
	}
	if f.loop || f.marker {
		s.loops = s.loops[:len(s.loops)-1]
	}
	s.names = s.names[:len(s.names)-f.added]
	if f.shadow {
		s.shadow--
	}
	if f.goInc {
		s.inGo--
	}
	if f.resetGo {
		s.inGo = f.savedGo
	}
}

func (c *fileCtx) call(x *ast.CallExpr, s *scope) {
	recv, qualifier, name := callee(x)
	if recv != nil {
		c.methodCall(x, recv, name, s)
	}
	if eff, ok := c.assertEffect(x, recv, qualifier, name, s); ok {
		s.record(eff)
	}
	if !c.probing && recv != nil && c.time != "" && recv.Name == c.time && name == "Sleep" && !c.deadlinePoll(s) {
		c.add(ruleSleep, x.Pos(), s.test, c.text(x))
	}
	if has(equalFuncs, name) && len(x.Args) >= 2 {
		c.checkSame(x, x.Args[len(x.Args)-2], x.Args[len(x.Args)-1], s, false)
	}
}

func (c *fileCtx) methodCall(x *ast.CallExpr, recv *ast.Ident, name string, s *scope) {
	if !slices.Contains(s.names, recv.Name) {
		return
	}
	if has(failMethods, name) {
		s.record(s.failEffect())
	} else if has(assertMethods, name) {
		s.assertion = true
		if name == "Run" && !runsLiteral(x) {
			s.eff.strong = true
		}
	}
	if s.inGo > 0 && has(goroutineBad, name) {
		c.add(ruleFatalInGoroutine, x.Pos(), s.test, c.text(x))
	}
	if s.shadow > 0 || !slices.Contains(s.declNames, recv.Name) {
		return
	}
	if has(failMethods, name) {
		s.failOnDecl = true
	}
	if name == "Helper" {
		s.helperCall = true
	}
}

func (s *scope) record(e effect) {
	s.assertion = true
	s.fails = true
	s.eff.merge(e)
}

func (s *scope) failEffect() effect {
	if n := len(s.ifs); n > 0 && s.ifs[n-1] {
		return effect{weak: true}
	}
	return effect{strong: true}
}

func runsLiteral(x *ast.CallExpr) bool {
	if len(x.Args) != 2 {
		return false
	}
	_, ok := ast.Unparen(x.Args[1]).(*ast.FuncLit)
	return ok
}

func isGoCall(x *ast.CallExpr) bool {
	sel, ok := ast.Unparen(x.Fun).(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Go" {
		return false
	}
	return slices.ContainsFunc(x.Args, func(a ast.Expr) bool {
		_, lit := ast.Unparen(a).(*ast.FuncLit)
		return lit
	})
}

func identExprs(ids []*ast.Ident) []ast.Expr {
	out := make([]ast.Expr, len(ids))
	for i, id := range ids {
		out[i] = id
	}
	return out
}

func (c *fileCtx) assertEffect(x *ast.CallExpr, recv *ast.Ident, qualifier, name string, s *scope) (effect, bool) {
	_, isSel := funExpr(x).(*ast.SelectorExpr)
	switch {
	case isSel && has(mockMethods, name):
		return effect{mock: true}, true
	case isSel && (hasAssertPrefix(name) || hasAssertPrefix(qualifier)):
		return c.prefixedEffect(x, qualifier, name, s), true
	case !isSel && qualifier == "" && name == "panic":
		return effect{strong: true}, true
	case c.failsOnField(x, name):
		return s.failEffect(), true
	case recv != nil:
		if eff, ok := c.boundEffect(x, recv.Name, name, s); ok {
			return eff, true
		}
	}
	if c.passesTest(x, s) {
		eff, ok := c.pkg.callEffect(x, name)
		return c.settleArgs(eff, x, s), ok
	}
	return effect{}, false
}

func (c *fileCtx) prefixedEffect(x *ast.CallExpr, qualifier, name string, s *scope) effect {
	if isConstructor(name) {
		return effect{}
	}
	if eff, ok := c.pkg.internalEffect(x); ok {
		return c.settleArgs(eff, x, s)
	}
	if has(weakTestify, name) && (qualifier == "assert" || qualifier == "require") {
		return weakCall(name, argAt(x, 1), s)
	}
	return effect{strong: true}
}

func (c *fileCtx) boundEffect(x *ast.CallExpr, recv, name string, s *scope) (effect, bool) {
	external, ok := s.bound[recv]
	if !ok {
		return effect{}, false
	}
	if external {
		if has(weakTestify, name) {
			return weakCall(name, argAt(x, 0), s), true
		}
		return effect{strong: true}, true
	}
	eff, asserts := c.pkg.methodEffect(name)
	return c.settleArgs(eff, x, s), asserts
}

func (c *fileCtx) failsOnField(x *ast.CallExpr, name string) bool {
	sel, ok := funExpr(x).(*ast.SelectorExpr)
	return ok && has(failMethods, name) && c.pkg.isTestingField(sel.X)
}

func (c *fileCtx) bind(lhs, rhs []ast.Expr, s *scope) {
	if len(rhs) != 1 {
		return
	}
	call, ok := ast.Unparen(rhs[0]).(*ast.CallExpr)
	if !ok || !c.passesTest(call, s) {
		return
	}
	external := c.pkg.external(call)
	for _, l := range lhs {
		if id, ok := l.(*ast.Ident); ok && id.Name != "_" {
			s.bound[id.Name] = external
		}
	}
}

func (c *fileCtx) passesTest(x *ast.CallExpr, s *scope) bool {
	for _, a := range x.Args {
		if id, ok := a.(*ast.Ident); ok && slices.Contains(s.names, id.Name) || c.pkg.isTestingField(a) {
			return true
		}
	}
	return false
}

func (c *fileCtx) ifStmt(x *ast.IfStmt, s *scope) {
	bin, ok := ast.Unparen(x.Cond).(*ast.BinaryExpr)
	if ok && (bin.Op == token.EQL || bin.Op == token.NEQ) {
		c.checkSame(bin, bin.X, bin.Y, s, true)
	}
}

func (c *fileCtx) checkSame(at ast.Node, a, b ast.Expr, s *scope, operator bool) {
	if c.probing || !bytes.Equal(c.text(a), c.text(b)) || !pure(a) || !pure(b) {
		return
	}
	if operator && !c.pkg.nonFloat(a, s.flow) {
		return
	}
	c.add(ruleTautology, at.Pos(), s.test, c.text(at))
}

func pure(e ast.Expr) bool {
	ok := true
	ast.Inspect(e, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CallExpr:
			ok = ok && isSizeBuiltin(x)
		case *ast.FuncLit:
			ok = false
		case *ast.UnaryExpr:
			ok = ok && x.Op != token.ARROW
		}
		return ok
	})
	return ok
}

func isSizeBuiltin(x *ast.CallExpr) bool {
	id, isIdent := x.Fun.(*ast.Ident)
	return isIdent && (id.Name == "len" || id.Name == "cap")
}
