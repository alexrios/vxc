package perf

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"regexp/syntax"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/versatile-sh/vxc/audit/report"
)

type walker struct {
	u            *unit
	s            *fileSet
	stack        []ast.Node
	covered      map[token.Pos]bool
	out          []report.Finding
	regexpName   string
	filepathName string
	fmtName      string
}

type litKind int

const (
	litNone litKind = iota
	litContains
	litPrefix
	litSuffix
	litEqual
)

type litRe struct {
	lit    string
	kind   litKind
	inline bool
}

var compileFuncs = []string{"MustCompile", "Compile", "MustCompilePOSIX"}

var onceFuncs = []string{"Do", "OnceFunc", "OnceValue", "OnceValues"}

func (w *walker) run() {
	w.regexpName = w.u.importName("regexp")
	w.filepathName = w.u.importName("path/filepath")
	w.fmtName = w.u.importName("fmt")
	w.stack = append(w.stack, w.u.file)
	tf := w.u.fset.File(w.u.file.Package)
	for _, d := range w.u.file.Decls {
		if w.mayMatch(w.u.src[tf.Offset(d.Pos()):tf.Offset(d.End())]) {
			w.inspect(d)
		}
	}
}

func (w *walker) inspect(root ast.Node) {
	ast.Inspect(root, func(n ast.Node) bool {
		if n == nil {
			w.stack = w.stack[:len(w.stack)-1]
			return true
		}
		w.visit(n)
		w.stack = append(w.stack, n)
		return true
	})
}

func (w *walker) mayMatch(decl []byte) bool {
	has := func(words ...string) bool {
		return slices.ContainsFunc(words, func(s string) bool { return bytes.Contains(decl, []byte(s)) })
	}
	return has("for") && has("+", "defer") ||
		w.fmtName != "" && has("Sprintf") ||
		w.filepathName != "" && has("Walk") ||
		w.regexpName != "" && has("Compile", "MatchString", "FindString", "ReplaceAllString")
}

func (w *walker) visit(n ast.Node) {
	switch n := n.(type) {
	case *ast.CallExpr:
		w.call(n)
	case *ast.DeferStmt:
		if releasesResource(n.Call) && w.repeats(n, nil) {
			w.add(ruleDeferInLoop, n.Pos(), ruleDeferInLoop.message, ruleDeferInLoop.hint, "")
		}
	case *ast.AssignStmt:
		w.concat(n)
	}
}

func (w *walker) add(r rule, pos token.Pos, message, hint, patch string) {
	p := w.u.fset.Position(pos)
	f := report.Finding{
		Rule:     r.id,
		Name:     r.name,
		Severity: r.severity,
		File:     w.u.rel,
		Line:     p.Line,
		Column:   p.Column,
		Message:  message,
		Hint:     hint,
		Evidence: w.u.lineOf(pos),
		Fix: &report.Fix{
			Explanation: r.why,
			Prompt:      fmt.Sprintf("In %s at line %d (%s): %s. Fix: %s. Keep the behaviour identical and run the package tests.", w.u.rel, p.Line, r.name, message, hint),
			Patch:       patch,
		},
	}
	w.out = append(w.out, f)
}

func (w *walker) isPkg(x ast.Expr, name string) bool {
	id, ok := x.(*ast.Ident)
	return ok && name != "" && id.Name == name && (w.u.onlyQualifies(name) || w.u.resolver().object(id) == nil)
}

func (w *walker) loops(n ast.Node) []ast.Node {
	var out []ast.Node
	child := n
	for i := len(w.stack) - 1; i >= 0; i-- {
		switch p := w.stack[i].(type) {
		case *ast.FuncDecl, *ast.FuncLit:
			return out
		case *ast.ForStmt:
			if child == ast.Node(p.Body) || child == ast.Node(p.Cond) || child == ast.Node(p.Post) {
				out = append(out, p)
			}
		case *ast.RangeStmt:
			if child == ast.Node(p.Body) {
				out = append(out, p)
			}
		}
		child = w.stack[i]
	}
	return out
}

func (w *walker) inLoop(n ast.Node) bool {
	return len(w.loops(n)) > 0
}

func (w *walker) nearestFunc() int {
	for i := len(w.stack) - 1; i >= 0; i-- {
		switch w.stack[i].(type) {
		case *ast.FuncDecl, *ast.FuncLit:
			return i
		}
	}
	return -1
}

func (w *walker) call(c *ast.CallExpr) {
	sel, ok := c.Fun.(*ast.SelectorExpr)
	if !ok {
		return
	}
	switch sel.Sel.Name {
	case "Sprintf":
		w.sprintf(c, sel)
	case "Walk":
		if w.isPkg(sel.X, w.filepathName) {
			w.walkCall(c)
		}
	case "MustCompile", "Compile", "MustCompilePOSIX":
		if w.isPkg(sel.X, w.regexpName) {
			w.perCall(c)
		}
	case "MatchString", "FindString", "ReplaceAllString":
		w.match(c, sel)
	}
}

func (w *walker) match(c *ast.CallExpr, sel *ast.SelectorExpr) {
	switch {
	case w.regexpName == "":
	case w.isPkg(sel.X, w.regexpName):
		w.regexpMatch(c, sel)
	default:
		w.regexpMethod(c, sel)
	}
}

func (w *walker) sprintf(c *ast.CallExpr, sel *ast.SelectorExpr) {
	if len(c.Args) != 2 || c.Ellipsis.IsValid() {
		return
	}
	verb, ok := stringConst(c.Args[0])
	if !ok || (verb != "%d" && verb != "%s") {
		return
	}
	want := kindInteger
	hint := "use strconv.Itoa when the argument is an int, strconv.FormatInt or FormatUint for other integer types"
	if verb == "%s" {
		want = kindString
		hint = "use the argument itself, or call Error or String when it is an error or a Stringer"
	}
	if !hasKind(c.Args[1]) || (w.u.test && !w.inLoop(c)) || !w.isPkg(sel.X, w.fmtName) || w.u.resolver().kindOfExpr(c.Args[1]) != want {
		return
	}
	w.add(ruleSprintfSimple, c.Pos(), ruleSprintfSimple.message, hint, "")
}

func (w *walker) regexpMatch(c *ast.CallExpr, sel *ast.SelectorExpr) {
	if sel.Sel.Name != "MatchString" || len(c.Args) != 2 {
		return
	}
	pat, ok := stringConst(c.Args[0])
	if !ok {
		return
	}
	if lit, kind := classify(pat, false); kind != litNone {
		w.literal(c, "MatchString", litRe{lit: lit, kind: kind}, "")
	}
}

func (w *walker) regexpMethod(c *ast.CallExpr, sel *ast.SelectorExpr) {
	name := sel.Sel.Name
	lr, ok := w.literalRegexp(sel.X)
	if !ok {
		return
	}
	patch := ""
	if name == "MatchString" && lr.inline && len(c.Args) == 1 {
		patch = w.literalPatch(c, lr)
	}
	if lr.inline {
		if inner, ok := unparen(sel.X).(*ast.CallExpr); ok {
			w.covered[inner.Pos()] = true
		}
	}
	w.literal(c, name, lr, patch)
}

func (w *walker) literal(c *ast.CallExpr, method string, lr litRe, patch string) {
	msg := fmt.Sprintf("regexp pattern %q is a plain %s: %s adds nothing over the strings package", lr.lit, lr.describe(), method)
	w.add(ruleLiteralRegexp, c.Pos(), msg, lr.hint(method), patch)
}

func (l litRe) describe() string {
	switch l.kind {
	case litPrefix:
		return "literal with a ^ prefix anchor"
	case litSuffix:
		return "literal with a $ suffix anchor"
	case litEqual:
		return "literal with both anchors"
	}
	return "literal"
}

func (l litRe) hint(method string) string {
	switch method {
	case "ReplaceAllString":
		if l.kind == litContains {
			return "use strings.ReplaceAll when the replacement has no $ (it is a template in regexp)"
		}
		return "guard with strings.HasPrefix or strings.HasSuffix, then strings.TrimPrefix or strings.TrimSuffix and add the replacement"
	case "FindString":
		return "use strings.Contains, HasPrefix or HasSuffix: when it matches, the match is the literal itself"
	}
	switch l.kind {
	case litPrefix:
		return "use strings.HasPrefix"
	case litSuffix:
		return "use strings.HasSuffix"
	case litEqual:
		return "compare the string with =="
	}
	return "use strings.Contains"
}

func (w *walker) perCall(c *ast.CallExpr) {
	if len(c.Args) != 1 || w.covered[c.Pos()] {
		return
	}
	if _, ok := stringConst(c.Args[0]); !ok {
		return
	}
	fn := w.nearestFunc()
	if fn < 0 || w.exempt(fn, c) {
		return
	}
	loop := w.inLoop(c)
	if !loop && w.inTestFunc() {
		return
	}
	msg := ruleCompilePerCall.message
	if loop {
		msg += ", and here it runs on every iteration of a loop"
	}
	w.add(ruleCompilePerCall, c.Pos(), msg, ruleCompilePerCall.hint, w.hoistPatch(c))
}

func (w *walker) exempt(fn int, c *ast.CallExpr) bool {
	if p := w.parent(); p != nil {
		if a, ok := p.(*ast.AssignStmt); ok && a.Tok == token.ASSIGN {
			return true
		}
	}
	switch f := w.stack[fn].(type) {
	case *ast.FuncDecl:
		return f.Recv == nil && f.Name.Name == "init"
	case *ast.FuncLit:
		if fn == 0 {
			return false
		}
		outer, ok := w.stack[fn-1].(*ast.CallExpr)
		if !ok || !slices.Contains(outer.Args, ast.Expr(f)) {
			return false
		}
		sel, ok := outer.Fun.(*ast.SelectorExpr)
		return ok && slices.Contains(onceFuncs, sel.Sel.Name)
	}
	return false
}

func (w *walker) parent() ast.Node {
	if len(w.stack) == 0 {
		return nil
	}
	return w.stack[len(w.stack)-1]
}

func (w *walker) inTestFunc() bool {
	if !w.u.test {
		return false
	}
	for _, n := range w.stack {
		if f, ok := n.(*ast.FuncDecl); ok && f.Recv == nil {
			for _, p := range []string{"Test", "Benchmark", "Fuzz", "Example"} {
				if strings.HasPrefix(f.Name.Name, p) {
					return true
				}
			}
		}
	}
	return false
}

func (w *walker) compileCall(e ast.Expr) (string, bool, bool) {
	c, ok := unparen(e).(*ast.CallExpr)
	if !ok || len(c.Args) != 1 {
		return "", false, false
	}
	sel, ok := c.Fun.(*ast.SelectorExpr)
	if !ok || !w.isPkg(sel.X, w.regexpName) || !slices.Contains(compileFuncs, sel.Sel.Name) {
		return "", false, false
	}
	pat, ok := stringConst(c.Args[0])
	return pat, sel.Sel.Name == "MustCompilePOSIX", ok
}

func (w *walker) literalRegexp(x ast.Expr) (litRe, bool) {
	x = unparen(x)
	inline := true
	name := ""
	if id, ok := x.(*ast.Ident); ok {
		name = id.Name
		if !w.u.boundTo(id.Name, w.holdsLiteralRegexp) {
			return litRe{}, false
		}
		if _, isVar := w.u.resolver().object(id).(*types.Var); !isVar {
			return litRe{}, false
		}
		x = w.u.resolver().declValue(id)
		inline = false
		if x == nil {
			return litRe{}, false
		}
	}
	pat, posix, ok := w.compileCall(x)
	if !ok {
		return litRe{}, false
	}
	lit, kind := classify(pat, posix)
	if kind == litNone || name != "" && w.s.reassigned(name) {
		return litRe{}, false
	}
	return litRe{lit: lit, kind: kind, inline: inline}, true
}

func (w *walker) holdsLiteralRegexp(b binding) bool {
	return slices.ContainsFunc(b.values, func(v ast.Expr) bool {
		pat, posix, ok := w.compileCall(v)
		if !ok {
			return false
		}
		_, kind := classify(pat, posix)
		return kind != litNone
	})
}

func (rs *resolver) declValue(id *ast.Ident) ast.Expr {
	var names, values []ast.Expr
	switch d := rs.decl(id).(type) {
	case *ast.AssignStmt:
		names, values = d.Lhs, d.Rhs
	case *ast.ValueSpec:
		for _, n := range d.Names {
			names = append(names, n)
		}
		values = d.Values
	default:
		return nil
	}
	for i, n := range names {
		if n, ok := n.(*ast.Ident); ok && n.Name == id.Name {
			switch {
			case len(values) == len(names):
				return values[i]
			case len(values) == 1 && i == 0:
				return values[0]
			}
		}
	}
	return nil
}

func classify(pattern string, posix bool) (string, litKind) {
	flags := syntax.Perl
	if posix {
		flags = syntax.POSIX
	}
	re, err := syntax.Parse(pattern, flags)
	if err != nil {
		return "", litNone
	}
	lit := func(r *syntax.Regexp) (string, bool) {
		if r.Op != syntax.OpLiteral || r.Flags&syntax.FoldCase != 0 || len(r.Rune) == 0 {
			return "", false
		}
		s := string(r.Rune)
		return s, utf8.ValidString(s) && !strings.ContainsRune(s, utf8.RuneError)
	}
	if s, ok := lit(re); ok {
		return s, litContains
	}
	if re.Op != syntax.OpConcat {
		return "", litNone
	}
	subs := re.Sub
	begin := len(subs) > 0 && subs[0].Op == syntax.OpBeginText
	end := len(subs) > 0 && subs[len(subs)-1].Op == syntax.OpEndText
	if begin {
		subs = subs[1:]
	}
	if end && len(subs) > 0 {
		subs = subs[:len(subs)-1]
	}
	if len(subs) != 1 || (!begin && !end) {
		return "", litNone
	}
	s, ok := lit(subs[0])
	if !ok {
		return "", litNone
	}
	switch {
	case begin && end:
		return s, litEqual
	case begin:
		return s, litPrefix
	}
	return s, litSuffix
}

func (w *walker) concat(a *ast.AssignStmt) {
	if len(a.Lhs) != 1 || len(a.Rhs) != 1 {
		return
	}
	id, ok := a.Lhs[0].(*ast.Ident)
	if !ok {
		return
	}
	left := id
	switch a.Tok {
	case token.ADD_ASSIGN:
	case token.ASSIGN:
		b, ok := a.Rhs[0].(*ast.BinaryExpr)
		if !ok || b.Op != token.ADD {
			return
		}
		if left, ok = b.X.(*ast.Ident); !ok || left.Name != id.Name {
			return
		}
	default:
		return
	}
	if !w.repeats(a, func(l ast.Node) bool { return !boundedLoop(l) }) || !w.u.mayBeString(id.Name) {
		return
	}
	rs := w.u.resolver()
	if obj, isVar := rs.object(id).(*types.Var); !isVar || rs.object(left) != types.Object(obj) {
		return
	}
	decl, ok := rs.stringDecl(id)
	if !ok {
		return
	}
	if w.repeats(a, func(l ast.Node) bool { return l.Pos() > decl && !boundedLoop(l) }) {
		w.add(ruleConcatInLoop, a.Pos(), ruleConcatInLoop.message, ruleConcatInLoop.hint, "")
	}
}

func (rs *resolver) stringDecl(id *ast.Ident) (token.Pos, bool) {
	switch d := rs.decl(id).(type) {
	case *ast.ValueSpec:
		if t, ok := d.Type.(*ast.Ident); ok && t.Name == "string" && rs.object(t) == nil {
			return d.Pos(), true
		}
		if d.Type == nil {
			if v := rs.declValue(id); v != nil {
				_, ok := stringConst(v)
				return d.Pos(), ok
			}
		}
	case *ast.AssignStmt:
		if d.Tok == token.DEFINE {
			if v := rs.declValue(id); v != nil {
				_, ok := stringConst(v)
				return d.Pos(), ok
			}
		}
	}
	return 0, false
}

func unparen(e ast.Expr) ast.Expr {
	for {
		p, ok := e.(*ast.ParenExpr)
		if !ok {
			return e
		}
		e = p.X
	}
}

func stringConst(e ast.Expr) (string, bool) {
	switch e := unparen(e).(type) {
	case *ast.BasicLit:
		if e.Kind != token.STRING {
			return "", false
		}
		s, err := strconv.Unquote(e.Value)
		return s, err == nil
	case *ast.BinaryExpr:
		if e.Op != token.ADD {
			return "", false
		}
		l, ok1 := stringConst(e.X)
		r, ok2 := stringConst(e.Y)
		return l + r, ok1 && ok2
	}
	return "", false
}

var releaseNames = map[string]bool{"Close": true, "Unlock": true, "RUnlock": true, "Done": true, "Stop": true, "Release": true, "Rollback": true, "Cancel": true}

func releasesResource(c *ast.CallExpr) bool {
	switch f := c.Fun.(type) {
	case *ast.SelectorExpr:
		return releaseNames[f.Sel.Name]
	case *ast.Ident:
		return f.Name == "cancel" || f.Name == "release" || f.Name == "unlock"
	}
	return false
}

const maxFixedIterations = 16

func (w *walker) repeats(n ast.Node, counts func(ast.Node) bool) bool {
	for _, l := range w.loops(n) {
		if (counts == nil || counts(l)) && !w.singleShot(n, l) {
			return true
		}
	}
	return false
}

func (w *walker) singleShot(n, loop ast.Node) bool {
	child := n
	captured := false
	for i := len(w.stack) - 1; i >= 0 && w.stack[i] != loop; i-- {
		switch w.stack[i].(type) {
		case *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt:
			captured = true
		}
	}
	for i := len(w.stack) - 1; i >= 0; i-- {
		var list []ast.Stmt
		switch p := w.stack[i].(type) {
		case *ast.BlockStmt:
			list = p.List
		case *ast.CaseClause:
			list = p.Body
		case *ast.CommClause:
			list = p.Body
		case *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt, *ast.IfStmt, *ast.LabeledStmt:
		default:
			return false
		}
		if done, exits := exitsAfter(list, child, captured); done {
			return exits
		}
		child = w.stack[i]
	}
	return false
}

func exitsAfter(list []ast.Stmt, child ast.Node, captured bool) (done, exits bool) {
	idx := slices.IndexFunc(list, func(s ast.Stmt) bool { return ast.Node(s) == child })
	if idx < 0 {
		return false, false
	}
	for _, s := range list[idx+1:] {
		switch s := s.(type) {
		case *ast.ReturnStmt:
			return true, true
		case *ast.BranchStmt:
			return true, s.Tok == token.BREAK && s.Label == nil && !captured
		}
		if jumpsBack(s) {
			return true, false
		}
	}
	return false, false
}

func jumpsBack(s ast.Stmt) bool {
	found := false
	ast.Inspect(s, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.BranchStmt:
			if n.Tok == token.CONTINUE || n.Tok == token.GOTO || n.Label != nil {
				found = true
			}
		}
		return !found
	})
	return found
}

func smallInt(e ast.Expr) bool {
	lit, ok := unparen(e).(*ast.BasicLit)
	if !ok || lit.Kind != token.INT {
		return false
	}
	n, err := strconv.ParseInt(lit.Value, 0, 64)
	return err == nil && n >= 0 && n <= maxFixedIterations
}

func boundedLoop(l ast.Node) bool {
	switch l := l.(type) {
	case *ast.RangeStmt:
		if _, ok := unparen(l.X).(*ast.CompositeLit); ok {
			return true
		}
		return smallInt(l.X)
	case *ast.ForStmt:
		init, ok := l.Init.(*ast.AssignStmt)
		if !ok || init.Tok != token.DEFINE || len(init.Lhs) != 1 || len(init.Rhs) != 1 || !smallInt(init.Rhs[0]) {
			return false
		}
		v, ok := init.Lhs[0].(*ast.Ident)
		cond, isBin := l.Cond.(*ast.BinaryExpr)
		if !ok || !isBin || (cond.Op != token.LSS && cond.Op != token.LEQ) || !smallInt(cond.Y) {
			return false
		}
		if x, isID := cond.X.(*ast.Ident); !isID || x.Name != v.Name {
			return false
		}
		post, ok := l.Post.(*ast.IncDecStmt)
		if !ok || post.Tok != token.INC {
			return false
		}
		x, isID := post.X.(*ast.Ident)
		return isID && x.Name == v.Name
	}
	return false
}
