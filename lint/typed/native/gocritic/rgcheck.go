package gocritic

import (
	"go/ast"
	"go/token"
	"strconv"
	"sync"
)

type rgChecker func(r *rgRun, n ast.Node)

var ruleguardCheckers = sync.OnceValue(func() map[string]rgRule {
	return map[string]rgRule{
		"argOrder":              rule(checkArgOrder, (*ast.CallExpr)(nil)),
		"assignOp":              rule(checkAssignOp, (*ast.AssignStmt)(nil)),
		"badCall":               rule(checkBadCall, (*ast.CallExpr)(nil)),
		"badLock":               rule(checkBadLock, (*ast.BlockStmt)(nil), (*ast.CaseClause)(nil), (*ast.CommClause)(nil)),
		"badSorting":            rule(checkBadSorting, (*ast.AssignStmt)(nil)),
		"badSyncOnceFunc":       rule(checkBadSyncOnceFunc, (*ast.CallExpr)(nil), (*ast.BlockStmt)(nil), (*ast.CaseClause)(nil), (*ast.CommClause)(nil)),
		"deferUnlambda":         rule(checkDeferUnlambda, (*ast.DeferStmt)(nil)),
		"dupArg":                rule(checkDupArg, (*ast.CallExpr)(nil)),
		"dynamicFmtString":      rule(checkDynamicFmtString, (*ast.CallExpr)(nil)),
		"emptyDecl":             rule(checkEmptyDecl, (*ast.GenDecl)(nil)),
		"emptyStringTest":       rule(checkEmptyStringTest, (*ast.BinaryExpr)(nil)),
		"equalFold":             rule(checkEqualFold, (*ast.CallExpr)(nil), (*ast.BinaryExpr)(nil)),
		"exposedSyncMutex":      rule(checkExposedSyncMutex, (*ast.GenDecl)(nil)),
		"externalErrorReassign": rule(checkExternalErrorReassign, (*ast.AssignStmt)(nil)),
		"flagDeref":             rule(checkFlagDeref, (*ast.StarExpr)(nil)),
		"httpNoBody":            rule(checkHttpNoBody, (*ast.CallExpr)(nil)),
		"indexAlloc":            rule(checkIndexAlloc, (*ast.CallExpr)(nil)),
		"offBy1":                rule(checkOffBy1, (*ast.IndexExpr)(nil), (*ast.SliceExpr)(nil), (*ast.BlockStmt)(nil), (*ast.CaseClause)(nil), (*ast.CommClause)(nil)),
		"preferDecodeRune":      rule(checkPreferDecodeRune, (*ast.IndexExpr)(nil)),
		"preferFilepathJoin":    rule(checkPreferFilepathJoin, (*ast.BinaryExpr)(nil)),
		"preferFprint":          rule(checkPreferFprint, (*ast.CallExpr)(nil)),
		"preferStringWriter":    rule(checkPreferStringWriter, (*ast.CallExpr)(nil)),
		"preferWriteByte":       rule(checkPreferWriteByte, (*ast.CallExpr)(nil)),
		"redundantSprint":       rule(checkRedundantSprint, (*ast.CallExpr)(nil)),
		"regexpMust":            rule(checkRegexpMust, (*ast.CallExpr)(nil)),
		"returnAfterHttpError":  rule(checkReturnAfterHttpError, (*ast.IfStmt)(nil)),
		"sliceClear":            rule(checkSliceClear, (*ast.ForStmt)(nil)),
		"sloppyLen":             rule(checkSloppyLen, (*ast.BinaryExpr)(nil)),
		"sprintfQuotedString":   rule(checkSprintfQuotedString, (*ast.CallExpr)(nil)),
		"stringConcatSimplify":  rule(checkStringConcatSimplify, (*ast.CallExpr)(nil)),
		"stringXbytes":          rule(checkStringXbytes, (*ast.CallExpr)(nil), (*ast.BinaryExpr)(nil)),
		"stringsCompare":        rule(checkStringsCompare, (*ast.BinaryExpr)(nil)),
		"switchTrue":            rule(checkSwitchTrue, (*ast.SwitchStmt)(nil)),
		"syncMapLoadAndDelete":  rule(checkSyncMapLoadAndDelete, (*ast.BlockStmt)(nil), (*ast.CaseClause)(nil), (*ast.CommClause)(nil)),
		"timeExprSimplify":      rule(checkTimeExprSimplify, (*ast.BinaryExpr)(nil)),
		"uncheckedInlineErr":    rule(checkUncheckedInlineErr, (*ast.IfStmt)(nil)),
		"unslice":               rule(checkUnslice, (*ast.SliceExpr)(nil)),
		"valSwap":               rule(checkValSwap, (*ast.BlockStmt)(nil), (*ast.CaseClause)(nil), (*ast.CommClause)(nil)),
		"wrapperFunc":           rule(checkWrapperFunc, (*ast.CallExpr)(nil), (*ast.BinaryExpr)(nil), (*ast.IfStmt)(nil), (*ast.BlockStmt)(nil), (*ast.CaseClause)(nil), (*ast.CommClause)(nil)),
		"yodaStyleExpr":         rule(checkYodaStyleExpr, (*ast.BinaryExpr)(nil)),
		"zeroByteRepeat":        rule(checkZeroByteRepeat, (*ast.CallExpr)(nil)),
	}
})

func call2(n ast.Node, nargs int) (*ast.CallExpr, bool) {
	c, ok := n.(*ast.CallExpr)
	return c, ok && !c.Ellipsis.IsValid() && len(c.Args) == nargs
}

var argOrderFuncs = sync.OnceValue(func() [][2]string {
	return [][2]string{
		{"strings", "HasPrefix"}, {"bytes", "HasPrefix"}, {"strings", "HasSuffix"}, {"bytes", "HasSuffix"},
		{"strings", "Contains"}, {"bytes", "Contains"}, {"strings", "TrimPrefix"}, {"bytes", "TrimPrefix"},
		{"strings", "TrimSuffix"}, {"bytes", "TrimSuffix"}, {"strings", "Split"}, {"bytes", "Split"},
	}
})

func checkArgOrder(r *rgRun, n ast.Node) {
	c, ok := call2(n, 2)
	if !ok {
		return
	}
	for _, f := range argOrderFuncs() {
		if !r.isPkgSel(c.Fun, f[0], f[1]) {
			continue
		}
		lit, s := c.Args[0], c.Args[1]
		if (r.isConst(lit) || r.isConstSlice(lit)) && !r.isConst(s) && !r.isConstSlice(s) {
			if _, isIdent := lit.(*ast.Ident); !isIdent {
				r.report(n, nil, []capture{{"lit", lit}, {"s", s}}, "$lit and $s arguments order looks reversed", "")
			}
		}
		return
	}
}

func checkAssignOp(r *rgRun, n ast.Node) {
	lhs, rhs, ok := singleAssign2(n)
	if !ok {
		return
	}
	b, ok := rhs.(*ast.BinaryExpr)
	if !ok || !eq(lhs, b.X) || !r.isPure(lhs) {
		return
	}
	caps := []capture{{"x", lhs}, {"y", b.Y}}
	if isIntLit(b.Y, 1) && b.Op == token.ADD {
		r.report(n, nil, caps, "replace `$$` with `$x++`", "")
		return
	}
	if isIntLit(b.Y, 1) && b.Op == token.SUB {
		r.report(n, nil, caps, "replace `$$` with `$x--`", "")
		return
	}
	switch b.Op {
	case token.ADD, token.SUB, token.MUL, token.QUO, token.REM, token.AND, token.OR, token.XOR, token.SHL, token.SHR, token.AND_NOT:
		r.report(n, nil, caps, "replace `$$` with `$x "+b.Op.String()+"= $y`", "")
	}
}

func singleAssign2(n ast.Node) (ast.Expr, ast.Expr, bool) {
	s, ok := n.(*ast.AssignStmt)
	if !ok {
		return nil, nil, false
	}
	return singleAssign(s, token.ASSIGN)
}

var badCallFuncs = sync.OnceValue(func() []dupSig {
	return []dupSig{{"strings", "Replace", 4, nil}, {"bytes", "Replace", 4, nil}, {"strings", "SplitN", 3, nil}, {"bytes", "SplitN", 3, nil}}
})

func checkBadCall(r *rgRun, n ast.Node) {
	c, ok := n.(*ast.CallExpr)
	if !ok {
		return
	}
	for _, f := range badCallFuncs() {
		if cc, ok := r.pkgCall(n, f.pkg, f.fn, f.nargs); ok {
			last := cc.Args[len(cc.Args)-1]
			if r.isZeroInt(last) {
				r.report(n, last, nil, "suspicious arg 0, probably meant -1", "")
				return
			}
		}
	}
	if !c.Ellipsis.IsValid() && len(c.Args) == 1 {
		if isIdentNamed(c.Fun, "append") {
			r.report(n, nil, nil, "no-op append call, probably missing arguments", "")
			return
		}
		if r.isPkgSel(c.Fun, "filepath", "Join") {
			r.report(n, nil, nil, "suspicious Join on 1 argument", "")
		}
	}
}

type dupSig struct {
	pkg, fn string
	nargs   int
	dup     []int
}

var dupSigs = sync.OnceValue(func() []dupSig {
	return []dupSig{
		{"", "copy", 2, []int{0, 1}},
		{"cmp", "Compare", 2, []int{0, 1}},
		{"maps", "Equal", 2, []int{0, 1}},
		{"math", "Dim", 2, []int{0, 1}},
		{"math", "Max", 2, []int{0, 1}},
		{"math", "Min", 2, []int{0, 1}},
		{"reflect", "Copy", 2, []int{0, 1}},
		{"reflect", "DeepEqual", 2, []int{0, 1}},
		{"slices", "Compare", 2, []int{0, 1}},
		{"slices", "Equal", 2, []int{0, 1}},
		{"strings", "Contains", 2, []int{0, 1}},
		{"strings", "Compare", 2, []int{0, 1}},
		{"strings", "EqualFold", 2, []int{0, 1}},
		{"strings", "HasPrefix", 2, []int{0, 1}},
		{"strings", "HasSuffix", 2, []int{0, 1}},
		{"strings", "Index", 2, []int{0, 1}},
		{"strings", "LastIndex", 2, []int{0, 1}},
		{"strings", "Split", 2, []int{0, 1}},
		{"strings", "SplitAfter", 2, []int{0, 1}},
		{"strings", "SplitAfterN", 3, []int{0, 1}},
		{"strings", "SplitN", 3, []int{0, 1}},
		{"strings", "Replace", 4, []int{1, 2}},
		{"strings", "ReplaceAll", 3, []int{1, 2}},
		{"bytes", "Contains", 2, []int{0, 1}},
		{"bytes", "Compare", 2, []int{0, 1}},
		{"bytes", "Equal", 2, []int{0, 1}},
		{"bytes", "EqualFold", 2, []int{0, 1}},
		{"bytes", "HasPrefix", 2, []int{0, 1}},
		{"bytes", "HasSuffix", 2, []int{0, 1}},
		{"bytes", "Index", 2, []int{0, 1}},
		{"bytes", "LastIndex", 2, []int{0, 1}},
		{"bytes", "Split", 2, []int{0, 1}},
		{"bytes", "SplitAfter", 2, []int{0, 1}},
		{"bytes", "SplitAfterN", 3, []int{0, 1}},
		{"bytes", "SplitN", 3, []int{0, 1}},
		{"bytes", "Replace", 4, []int{1, 2}},
		{"bytes", "ReplaceAll", 3, []int{1, 2}},
		{"types", "Identical", 2, []int{0, 1}},
		{"types", "IdenticalIgnoreTags", 2, []int{0, 1}},
		{"draw", "Draw", 5, []int{0, 2}},
	}
})

func checkDupArg(r *rgRun, n ast.Node) {
	c, ok := n.(*ast.CallExpr)
	if !ok || c.Ellipsis.IsValid() {
		return
	}
	if len(c.Args) == 1 {
		if sel, ok := c.Fun.(*ast.SelectorExpr); ok {
			switch sel.Sel.Name {
			case "Equal", "Equals", "Compare", "Cmp":
				if eq(sel.X, c.Args[0]) && r.isPure(sel.X) {
					r.report(n, nil, nil, "suspicious method call with the same argument and receiver", "")
					return
				}
			}
		}
	}
	for _, s := range dupSigs() {
		if len(c.Args) != s.nargs {
			continue
		}
		if s.pkg == "" {
			if !isIdentNamed(c.Fun, s.fn) {
				continue
			}
		} else if !r.isPkgSel(c.Fun, s.pkg, s.fn) {
			continue
		}
		x := c.Args[s.dup[0]]
		if eq(x, c.Args[s.dup[1]]) && r.isPure(x) {
			r.report(n, nil, nil, "suspicious duplicated args in $$", "")
			return
		}
	}
}

var flagFuncs = sync.OnceValue(func() []string {
	return []string{"Bool", "Duration", "Float64", "Int", "Int64", "String", "Uint", "Uint64"}
})

func checkFlagDeref(r *rgRun, n ast.Node) {
	s, ok := n.(*ast.StarExpr)
	if !ok {
		return
	}
	c, ok := s.X.(*ast.CallExpr)
	if !ok {
		return
	}
	for _, f := range flagFuncs() {
		if r.isPkgSel(c.Fun, "flag", f) {
			r.report(n, nil, nil, "immediate deref in $$ is most likely an error; consider using flag."+f+"Var", "")
			return
		}
	}
}

func checkRegexpMust(r *rgRun, n ast.Node) {
	for _, f := range []string{"Compile", "CompilePOSIX"} {
		if c, ok := r.pkgCall(n, "regexp", f, 1); ok && r.isConst(c.Args[0]) {
			r.report(n, nil, []capture{{"pat", c.Args[0]}}, "for const patterns like $pat, use regexp.Must"+f, "")
			return
		}
	}
}

func checkSloppyLen(r *rgRun, n ast.Node) {
	b, ok := n.(*ast.BinaryExpr)
	if !ok || !isIntLit(b.Y, 0) {
		return
	}
	c, ok := call2(b.X, 1)
	if !ok || !isIdentNamed(c.Fun, "len") {
		return
	}
	switch b.Op {
	case token.GEQ:
		r.report(n, nil, nil, "$$ is always true", "")
	case token.LSS:
		r.report(n, nil, nil, "$$ is always false", "")
	case token.LEQ:
		r.report(n, nil, []capture{{"x", c.Args[0]}}, "$$ can be len($x) == 0", "")
	}
}

func checkSwitchTrue(r *rgRun, n ast.Node) {
	s, ok := n.(*ast.SwitchStmt)
	if !ok || s.Tag == nil || !isIdentNamed(s.Tag, "true") {
		return
	}
	if s.Init == nil {
		r.report(n, nil, nil, "replace 'switch true {}' with 'switch {}'", "")
		return
	}
	r.report(n, nil, []capture{{"x", s.Init}}, "replace 'switch $x; true {}' with 'switch $x; {}'", "")
}

func checkUnslice(r *rgRun, n ast.Node) {
	s, ok := n.(*ast.SliceExpr)
	if !ok || s.Low != nil || s.High != nil || !r.isString(s.X) && !r.isSlice(s.X) {
		return
	}
	r.report(n, nil, []capture{{"s", s.X}}, "could simplify $$ to $s", "$s")
}

func checkValSwap(r *rgRun, n ast.Node) {
	for _, list := range stmtLists(n) {
		scan(list, func(stmts []ast.Stmt, from int) (int, bool) {
			if from+3 > len(stmts) {
				return 0, false
			}
			tmp, y, ok := singleAssign(stmts[from], token.DEFINE)
			if !ok {
				return 0, false
			}
			y2, x, ok := singleAssign(stmts[from+1], token.ASSIGN)
			if !ok || !eq(y, y2) {
				return 0, false
			}
			x2, tmp2, ok := singleAssign(stmts[from+2], token.ASSIGN)
			if !ok || !eq(x, x2) || !eq(tmp, tmp2) {
				return 0, false
			}
			r.reportList(stmts[from:from+3], []capture{{"tmp", tmp}, {"y", y}, {"x", x}}, "can re-write as `$y, $x = $x, $y`", "")
			return from + 3, true
		})
	}
}

func (r *rgRun) reportList(stmts []ast.Stmt, caps []capture, msg, suggest string) {
	root := &stmtRange{stmts}
	r.report(root, nil, caps, msg, suggest)
}

type stmtRange struct{ list []ast.Stmt }

func (s *stmtRange) Pos() token.Pos { return s.list[0].Pos() }

func (s *stmtRange) End() token.Pos { return s.list[len(s.list)-1].End() }

func stmtLists(n ast.Node) [][]ast.Stmt {
	switch n := n.(type) {
	case *ast.BlockStmt:
		return [][]ast.Stmt{n.List}
	case *ast.CaseClause:
		return [][]ast.Stmt{n.Body}
	case *ast.CommClause:
		return [][]ast.Stmt{n.Body}
	}
	return nil
}

func scan(stmts []ast.Stmt, try func(stmts []ast.Stmt, from int) (end int, ok bool)) {
	from := 0
	for from < len(stmts) {
		next := -1
		for j := from; j < len(stmts); j++ {
			if end, ok := try(stmts, j); ok {
				next = end
				break
			}
		}
		if next < 0 {
			return
		}
		from = next
	}
}

func idxCall(r *rgRun, x ast.Expr, pkg string) (*ast.CallExpr, bool) {
	return r.pkgCall(x, pkg, "Index", 2)
}

func checkOffBy1(r *rgRun, n ast.Node) {
	switch n := n.(type) {
	case *ast.IndexExpr:
		c, ok := call2(n.Index, 1)
		if ok && isIdentNamed(c.Fun, "len") && eq(n.X, c.Args[0]) && r.isPure(n.X) && r.isSlice(n.X) {
			r.report(n, nil, []capture{{"x", n.X}}, "index expr always panics; maybe you wanted $x[len($x)-1]?", "$x[len($x)-1]")
		}
	case *ast.SliceExpr:
		if n.Slice3 {
			return
		}
		for _, pkg := range []string{"strings", "bytes"} {
			if n.High == nil && n.Low != nil {
				if c, ok := idxCall(r, n.Low, pkg); ok && eq(n.X, c.Args[0]) {
					r.report(n, nil, nil, "Index() can return -1; maybe you wanted to do Index()+1", "")
					return
				}
			}
			if n.Low == nil && n.High != nil {
				if c, ok := idxCall(r, n.High, pkg); ok && eq(n.X, c.Args[0]) {
					r.report(n, nil, nil, "Index() can return -1; maybe you wanted to do Index()+1", "")
					return
				}
			}
		}
	default:
		for _, list := range stmtLists(n) {
			for _, from := range []bool{true, false} {
				msg := "Index() can return -1; maybe you wanted to do $s[:$i+1]"
				if from {
					msg = "Index() can return -1; maybe you wanted to do $s[$i+1:]"
				}
				for _, pkg := range []string{"strings", "bytes"} {
					for _, tok := range []token.Token{token.DEFINE, token.ASSIGN} {
						offBy1Slicing(r, list, pkg, tok, from, msg)
					}
				}
			}
		}
	}
}

func offBy1Slicing(r *rgRun, list []ast.Stmt, pkg string, tok token.Token, from bool, msg string) {
	scan(list, func(stmts []ast.Stmt, j int) (int, bool) {
		if j+2 > len(stmts) {
			return 0, false
		}
		i, rhs, ok := singleAssign(stmts[j], token.DEFINE)
		if !ok {
			return 0, false
		}
		c, ok := idxCall(r, rhs, pkg)
		if !ok {
			return 0, false
		}
		_, rhs2, ok := singleAssign(stmts[j+1], tok)
		if !ok {
			return 0, false
		}
		sl, ok := rhs2.(*ast.SliceExpr)
		if !ok || sl.Slice3 {
			return 0, false
		}
		if from {
			if sl.High != nil || sl.Low == nil || !eq(sl.Low, i) {
				return 0, false
			}
		} else if sl.Low != nil || sl.High == nil || !eq(sl.High, i) {
			return 0, false
		}
		if r.text(c.Args[0]) != r.text(sl.X) {
			return 0, false
		}
		r.report(&stmtRange{stmts[j : j+2]}, sl.X, []capture{{"s", c.Args[0]}, {"i", i}}, msg, "")
		return j + 2, true
	})
}

func stringsOnly(r *rgRun, x ast.Expr, nargs int) (*ast.CallExpr, bool) {
	return r.pkgCall(x, "strings", "Index", nargs)
}

func checkWrapperFunc(r *rgRun, n ast.Node) {
	switch n := n.(type) {
	case *ast.CallExpr:
		wrapperCall(r, n)
	case *ast.BinaryExpr:
		wrapperIndex(r, n)
	case *ast.IfStmt:
		if r.goAtLeast(1, 18) {
			wrapperCutIf(r, n)
		}
	default:
		if r.goAtLeast(1, 18) {
			for _, list := range stmtLists(n) {
				wrapperCutList(r, list, cutBoth)
				wrapperCutList(r, list, cutFirst, cutSecond)
			}
		}
	}
}

func wrapperCall(r *rgRun, n *ast.CallExpr) {
	if n.Ellipsis.IsValid() {
		return
	}
	a := n.Args
	rep := func(msg string) { r.report(n, nil, nil, msg, "") }
	if sel, ok := selectorOf(n.Fun, "Add"); ok && len(a) == 1 && isNegOne(a[0]) && r.isNamed(sel.X, "sync", "WaitGroup") {
		rep("use WaitGroup.Done method in `$$`")
		return
	}
	if sel, ok := selectorOf(n.Fun, "Truncate"); ok && len(a) == 1 && isIntLit(a[0], 0) && r.isNamed(sel.X, "bytes", "Buffer") {
		rep("use Buffer.Reset method in `$$`")
		return
	}
	switch {
	case r.isPkgSel(n.Fun, "http", "HandlerFunc") && len(a) == 1 && isTextSel(a[0], "http", "NotFound"):
		rep("use http.NotFoundHandler method in `$$`")
	case r.isPkgSel(n.Fun, "strings", "SplitN") && len(a) == 3 && isNegOne(a[2]):
		rep("use strings.Split method in `$$`")
	case r.isPkgSel(n.Fun, "strings", "Replace") && len(a) == 4 && isNegOne(a[3]):
		rep("use strings.ReplaceAll method in `$$`")
	case r.isPkgSel(n.Fun, "strings", "Map") && len(a) == 2 && isTextSel(a[0], "unicode", "ToTitle"):
		rep("use strings.ToTitle method in `$$`")
	case r.isPkgSel(n.Fun, "bytes", "SplitN") && len(a) == 3 && isIdentNamed(a[0], "b") && isDotBytes(a[1]) && isNegOne(a[2]):
		rep("use bytes.Split method in `$$`")
	case r.isPkgSel(n.Fun, "bytes", "Replace") && len(a) == 4 && isNegOne(a[3]):
		rep("use bytes.ReplaceAll method in `$$`")
	case r.isPkgSel(n.Fun, "bytes", "Map") && len(a) == 2:
		for _, f := range []string{"ToUpper", "ToLower", "ToTitle"} {
			if isTextSel(a[0], "unicode", f) {
				rep("use bytes." + f + " method in `$$`")
				return
			}
		}
	case r.isPkgSel(n.Fun, "draw", "DrawMask") && len(a) == 7 && isIdentNamed(a[4], "nil") && isImagePointLit(a[5]):
		rep("use draw.Draw method in `$$`")
	}
}

func isDotBytes(x ast.Expr) bool {
	c, ok := x.(*ast.CallExpr)
	if !ok || c.Ellipsis.IsValid() || len(c.Args) != 1 {
		return false
	}
	at, ok := c.Fun.(*ast.ArrayType)
	if !ok || at.Len != nil || !isIdentNamed(at.Elt, "byte") {
		return false
	}
	lit, ok := c.Args[0].(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return false
	}
	s, err := strconv.Unquote(lit.Value)
	return err == nil && s == "."
}

func isImagePointLit(x ast.Expr) bool {
	c, ok := x.(*ast.CompositeLit)
	return ok && len(c.Elts) == 0 && c.Type != nil && isTextSel(c.Type, "image", "Point")
}

var indexFamily = sync.OnceValue(func() [][2]string {
	return [][2]string{{"Index", "Contains"}, {"IndexAny", "ContainsAny"}, {"IndexRune", "ContainsRune"}}
})

func wrapperIndex(r *rgRun, n *ast.BinaryExpr) {
	if (n.Op != token.GEQ || !isIntLit(n.Y, 0)) && (n.Op != token.NEQ || !isNegOne(n.Y)) {
		return
	}
	for _, pkg := range []string{"strings", "bytes"} {
		for _, f := range indexFamily() {
			if c, ok := r.pkgCall(n.X, pkg, f[0], 2); ok {
				r.report(n, nil, []capture{{"s1", c.Args[0]}, {"s2", c.Args[1]}}, "", pkg+"."+f[1]+"($s1, $s2)")
				return
			}
		}
	}
}

func isCutTo(x ast.Expr, s, i ast.Expr) bool {
	sl, ok := x.(*ast.SliceExpr)
	return ok && sl.Low == nil && !sl.Slice3 && sl.High != nil && eq(sl.X, s) && eq(sl.High, i)
}

func isCutFrom(x ast.Expr, s, i ast.Expr) bool {
	sl, ok := x.(*ast.SliceExpr)
	if !ok || sl.High != nil || sl.Slice3 || sl.Low == nil || !eq(sl.X, s) {
		return false
	}
	b, ok := sl.Low.(*ast.BinaryExpr)
	return ok && b.Op == token.ADD && eq(b.X, i) && isIntLit(b.Y, 1)
}

func multiAssign(s ast.Stmt) (lhs, rhs []ast.Expr, ok bool) {
	a, ok := s.(*ast.AssignStmt)
	if !ok || a.Tok != token.ASSIGN {
		return nil, nil, false
	}
	return a.Lhs, a.Rhs, true
}

type cutCaps struct {
	i, s, sep, x, y ast.Expr
}

func (c cutCaps) list() []capture {
	return []capture{{"i", c.i}, {"s", c.s}, {"sep", c.sep}, {"x", c.x}, {"y", c.y}}
}

func cutHead(r *rgRun, init ast.Stmt) (cutCaps, bool) {
	i, rhs, ok := singleAssign(init, token.DEFINE)
	if !ok {
		return cutCaps{}, false
	}
	c, ok := stringsOnly(r, rhs, 2)
	if !ok {
		return cutCaps{}, false
	}
	return cutCaps{i: i, s: c.Args[0], sep: c.Args[1]}, true
}

func cutBoth(st ast.Stmt, k cutCaps) (cutCaps, bool) {
	lhs, rhs, ok := multiAssign(st)
	if !ok || len(lhs) != 2 || len(rhs) != 2 || !isCutTo(rhs[0], k.s, k.i) || !isCutFrom(rhs[1], k.s, k.i) {
		return k, false
	}
	k.x, k.y = lhs[0], lhs[1]
	return k, true
}

func cutFirst(st ast.Stmt, k cutCaps) (cutCaps, bool) {
	lhs, rhs, ok := singleAssign(st, token.ASSIGN)
	if !ok || !isCutTo(rhs, k.s, k.i) {
		return k, false
	}
	k.x = lhs
	return k, true
}

func cutSecond(st ast.Stmt, k cutCaps) (cutCaps, bool) {
	lhs, rhs, ok := singleAssign(st, token.ASSIGN)
	if !ok || !isCutFrom(rhs, k.s, k.i) {
		return k, false
	}
	k.y = lhs
	return k, true
}

type cutMatcher func(ast.Stmt, cutCaps) (cutCaps, bool)

func cutTail(stmts []ast.Stmt, from int, k cutCaps, parts ...cutMatcher) (cutCaps, int, bool) {
	captures := k
	for i := from; i < len(stmts); i++ {
		next, ok := parts[0](stmts[i], captures)
		if !ok {
			continue
		}
		if len(parts) == 1 {
			return next, i, true
		}
		captures, parts = next, parts[1:]
	}
	return k, 0, false
}

const cutSuggest = "$x, $y, _ = strings.Cut($s, $sep)"

func wrapperCutList(r *rgRun, list []ast.Stmt, parts ...cutMatcher) {
	scan(list, func(stmts []ast.Stmt, j int) (int, bool) {
		k, ok := cutHead(r, stmts[j])
		if !ok {
			return 0, false
		}
		nk, end, ok := cutTail(stmts, j+1, k, parts...)
		if !ok {
			return 0, false
		}
		r.report(&stmtRange{stmts[j : end+1]}, nil, nk.list(), "", cutSuggest)
		return end + 1, true
	})
}

func wrapperCutIf(r *rgRun, n *ast.IfStmt) {
	if n.Init == nil || n.Else != nil {
		return
	}
	k, ok := cutHead(r, n.Init)
	if !ok {
		return
	}
	b, ok := n.Cond.(*ast.BinaryExpr)
	if !ok || !eq(b.X, k.i) || (b.Op != token.NEQ || !isNegOne(b.Y)) && (b.Op != token.GEQ || !isIntLit(b.Y, 0)) {
		return
	}
	for _, parts := range [][]cutMatcher{{cutBoth}, {cutFirst, cutSecond}} {
		if nk, _, ok := cutTail(n.Body.List, 0, k, parts...); ok {
			r.report(n, nil, nk.list(), "", "if $x, $y, ok = strings.Cut($s, $sep); ok { ... }")
			return
		}
	}
}
