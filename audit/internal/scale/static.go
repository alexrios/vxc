package scale

import (
	"fmt"
	"go/ast"
	"go/token"
	"regexp"
	"slices"
	"strings"
)

type hitSite struct {
	offset int
	args   []string
	callee string
}

type candidate struct {
	rule          rule
	unit          *unit
	line          int
	col           int
	fn            string
	target        string
	params        []string
	scale         []string
	snippet       string
	site          *hitSite
	id            string
	name          string
	seedID        int
	seedAt        int
	seedArgs      []string
	accum         bool
	solo          bool
	pair          bool
	partner       string
	partnerTarget string
	partnerSeed   int
	recv          bool
}

var searchName = regexp.MustCompile(`^(contains|includes|indexof|isin|stringinslice|inslice|slicecontains|ismember|member|has|find)[a-z0-9_]*$`)

var unsafeImports = []string{"os", "os/exec", "net", "database/sql", "syscall", "io/ioutil", "os/signal", "plugin", "unsafe", "runtime/debug"}

var unsafeHTTP = []string{"Get", "Post", "Head", "PostForm", "ListenAndServe", "ListenAndServeTLS", "Serve", "ServeFile", "ServeContent", "DefaultClient", "DefaultTransport", "DefaultServeMux", "Client", "Transport", "Server", "Handle", "HandleFunc"}

var heavyStd = map[string][]string{
	"strings":       {"Split", "SplitN", "SplitAfter", "Fields", "ToLower", "ToUpper", "Join", "Repeat", "ReplaceAll", "Replace", "Title", "ToTitle", "Map"},
	"bytes":         {"Split", "Fields", "ToLower", "ToUpper", "Join", "Repeat", "ReplaceAll"},
	"regexp":        {"MustCompile", "Compile", "MustCompilePOSIX"},
	"encoding/json": {"Marshal", "MarshalIndent", "Unmarshal"},
	"path/filepath": {"Abs", "Glob"},
	"slices":        {"Max", "Min", "Index", "Contains", "Equal", "Sorted", "Collect", "Clone", "Compact"},
	"maps":          {"Clone", "Keys", "Values"},
	"sort":          {"SearchStrings"},
}

var sortFuncs = map[string][]string{
	"sort":   {"Slice", "SliceStable", "Strings", "Ints", "Float64s", "Sort", "Stable"},
	"slices": {"Sort", "SortFunc", "SortStableFunc"},
}

var mutators = []string{"append", "copy", "delete", "clear"}

type walker struct {
	info    *pkgInfo
	u       *unit
	fd      *ast.FuncDecl
	params  map[string]bool
	stack   []ast.Node
	loopSet map[ast.Node]*loopFacts
	out     []candidate
	seen    map[string]bool
}

type loopFacts struct {
	defined map[string]bool
	changed map[string]bool
	grown   map[string]bool
}

func findCandidates(info *pkgInfo) []candidate {
	var out []candidate
	for _, u := range info.units {
		if u.test {
			continue
		}
		for _, d := range u.file.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil || !info.reachable[fd.Name.Name] || !probeable(u, fd) {
				continue
			}
			w := &walker{info: info, u: u, fd: fd, params: paramNames(fd), loopSet: map[ast.Node]*loopFacts{}, seen: map[string]bool{}}
			w.run()
			if len(w.out) == 0 && info.loopy(fd) {
				w.generic()
			}
			if stateful(fd) {
				w.accumulate()
			}
			out = append(out, w.out...)
		}
	}
	return out
}

func (w *walker) generic() {
	names := w.paramList()
	n := 0
	for i, f := range w.fieldTypes() {
		if i >= len(names) || names[i] == "_" || !scalableType(f) || n >= maxSolo {
			continue
		}
		n++
		w.add(ruleSuperlinear, w.fd.Pos(), map[string]bool{names[i]: true}, nil, nil)
		w.out[len(w.out)-1].solo = true
	}
}

const maxSolo = 3

func (w *walker) fieldTypes() []ast.Expr {
	var out []ast.Expr
	for _, fl := range []*ast.FieldList{w.fd.Recv, w.fd.Type.Params} {
		if fl == nil {
			continue
		}
		for _, f := range fl.List {
			if len(f.Names) == 0 {
				out = append(out, f.Type)
			}
			for range f.Names {
				out = append(out, f.Type)
			}
		}
	}
	return out
}

func scalableType(e ast.Expr) bool {
	switch t := e.(type) {
	case *ast.ArrayType, *ast.MapType, *ast.StarExpr, *ast.SelectorExpr, *ast.InterfaceType, *ast.Ellipsis:
		return true
	case *ast.Ident:
		switch t.Name {
		case "bool", "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64", "uintptr", "float32", "float64", "error", "rune", "byte", "any", "complex64", "complex128":
			return false
		}
		return true
	}
	return false
}

func (w *walker) accumulate() {
	before := len(w.out)
	w.add(ruleAccumulate, w.fd.Pos(), nil, nil, nil)
	if len(w.out) > before {
		w.out[len(w.out)-1].accum = true
		if w.fd.Recv != nil {
			w.pairs(w.out[len(w.out)-1])
		}
	}
}

var inverseName = regexp.MustCompile(`^(shift|pop|remove|delete|drop|del|consume|take|dequeue|next|get|find|lookup|close|clear|reset|release|put|unset|evict|cancel|finish|free|detach|unregister|rm)`)

func (w *walker) pairs(base candidate) {
	t, _, ok := recvType(w.fd)
	if !ok {
		return
	}
	n := 0
	for _, u := range w.info.units {
		if u.test {
			continue
		}
		for _, d := range u.file.Decls {
			o, ok := d.(*ast.FuncDecl)
			if !ok || o.Recv == nil || o.Body == nil || o.Name.Name == w.fd.Name.Name || n >= 2 || !w.info.reachable[o.Name.Name] || !probeable(u, o) {
				continue
			}
			ot, optr, ok := recvType(o)
			if !ok || ot != t || !inverseName.MatchString(strings.ToLower(o.Name.Name)) {
				continue
			}
			n++
			disp := t + "." + o.Name.Name
			if optr {
				disp = "(*" + t + ")." + o.Name.Name
			}
			c := base
			c.pair, c.partner, c.partnerTarget = true, disp, disp
			w.out = append(w.out, c)
		}
	}
}

func stateful(fd *ast.FuncDecl) bool {
	if fd.Recv != nil {
		return true
	}
	for _, f := range fd.Type.Params.List {
		switch t := f.Type.(type) {
		case *ast.StarExpr, *ast.MapType:
			return true
		case *ast.ArrayType:
			if t.Len == nil {
				return true
			}
		}
	}
	return false
}

func probeable(u *unit, fd *ast.FuncDecl) bool {
	if fd.Type.TypeParams != nil {
		return false
	}
	if fd.Recv != nil {
		if _, _, ok := recvType(fd); !ok {
			return false
		}
	}
	bad := false
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok && id.Obj == nil {
				if slices.Contains(unsafeImports, u.imports[id.Name]) {
					bad = true
				}
				if u.imports[id.Name] == "log" && (strings.HasPrefix(sel.Sel.Name, "Fatal") || strings.HasPrefix(sel.Sel.Name, "Panic")) {
					bad = true
				}
				if u.imports[id.Name] == "net/http" && slices.Contains(unsafeHTTP, sel.Sel.Name) {
					bad = true
				}
				if u.imports[id.Name] == "time" && sel.Sel.Name == "Sleep" {
					bad = true
				}
			}
		}
		return !bad
	})
	return !bad
}

func recvType(fd *ast.FuncDecl) (string, bool, bool) {
	t := fd.Recv.List[0].Type
	ptr := false
	if s, ok := t.(*ast.StarExpr); ok {
		t, ptr = s.X, true
	}
	id, ok := t.(*ast.Ident)
	if !ok {
		return "", false, false
	}
	return id.Name, ptr, true
}

func paramNames(fd *ast.FuncDecl) map[string]bool {
	out := map[string]bool{}
	for _, fl := range []*ast.FieldList{fd.Recv, fd.Type.Params} {
		if fl == nil {
			continue
		}
		for _, f := range fl.List {
			for _, n := range f.Names {
				out[n.Name] = true
			}
		}
	}
	return out
}

func (w *walker) paramList() []string {
	var out []string
	for _, fl := range []*ast.FieldList{w.fd.Recv, w.fd.Type.Params} {
		if fl == nil {
			continue
		}
		for _, f := range fl.List {
			if len(f.Names) == 0 {
				out = append(out, "_")
			}
			for _, n := range f.Names {
				out = append(out, n.Name)
			}
		}
	}
	return out
}

func (w *walker) target() (string, string) {
	name := w.fd.Name.Name
	if w.fd.Recv == nil {
		return name, name
	}
	t, ptr, _ := recvType(w.fd)
	if ptr {
		return "(*" + t + ")." + name, "(*" + t + ")." + name
	}
	return t + "." + name, t + "." + name
}

func (w *walker) run() {
	ast.Inspect(w.fd.Body, func(n ast.Node) bool {
		if n == nil {
			w.stack = w.stack[:len(w.stack)-1]
			return true
		}
		w.visit(n)
		w.stack = append(w.stack, n)
		return true
	})
}

func (w *walker) loops(child ast.Node) []ast.Node {
	var out []ast.Node
	for i := len(w.stack) - 1; i >= 0; i-- {
		switch p := w.stack[i].(type) {
		case *ast.FuncLit:
			return out
		case *ast.ForStmt:
			if child == ast.Node(p.Body) || child == ast.Node(p.Cond) || child == ast.Node(p.Post) {
				out = append([]ast.Node{p}, out...)
			}
		case *ast.RangeStmt:
			if child == ast.Node(p.Body) {
				out = append([]ast.Node{p}, out...)
			}
		}
		child = w.stack[i]
	}
	return out
}

func (w *walker) visit(n ast.Node) {
	switch n := n.(type) {
	case *ast.ForStmt, *ast.RangeStmt:
		w.nested(n)
	case *ast.CallExpr:
		w.call(n)
	case *ast.AssignStmt:
		w.concat(n)
	}
}

func (w *walker) facts(loop ast.Node) *loopFacts {
	if f, ok := w.loopSet[loop]; ok {
		return f
	}
	f := &loopFacts{defined: map[string]bool{}, changed: map[string]bool{}, grown: map[string]bool{}}
	w.loopSet[loop] = f
	ast.Inspect(loop, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			for i, l := range n.Lhs {
				if n.Tok == token.DEFINE {
					if id, ok := l.(*ast.Ident); ok {
						f.defined[id.Name] = true
					}
				} else if r := rootIdent(l); r != "" {
					f.changed[r] = true
				}
				if n.Tok == token.ASSIGN && i < len(n.Rhs) && len(n.Lhs) == len(n.Rhs) {
					if id, ok := l.(*ast.Ident); ok && isAppendTo(n.Rhs[i], id.Name) {
						f.grown[id.Name] = true
					}
				}
			}
		case *ast.IncDecStmt:
			if r := rootIdent(n.X); r != "" {
				f.changed[r] = true
			}
		case *ast.RangeStmt:
			for _, e := range []ast.Expr{n.Key, n.Value} {
				if id, ok := e.(*ast.Ident); ok {
					f.defined[id.Name] = true
				}
			}
		case *ast.ValueSpec:
			for _, id := range n.Names {
				f.defined[id.Name] = true
			}
		case *ast.UnaryExpr:
			if n.Op == token.AND {
				if r := rootIdent(n.X); r != "" {
					f.changed[r] = true
				}
			}
		case *ast.CallExpr:
			switch fun := n.Fun.(type) {
			case *ast.SelectorExpr:
				if r := rootIdent(fun.X); r != "" && w.u.imports[r] == "" {
					f.changed[r] = true
				}
				if len(n.Args) > 0 {
					if r := rootIdent(n.Args[0]); r != "" && (w.u.imports[rootIdent(fun.X)] == "sort" || w.u.imports[rootIdent(fun.X)] == "slices") {
						f.changed[r] = true
					}
				}
			case *ast.Ident:
				if slices.Contains(mutators, fun.Name) && len(n.Args) > 0 {
					if r := rootIdent(n.Args[0]); r != "" {
						f.changed[r] = true
					}
				}
			}
		}
		return true
	})
	return f
}

func isAppendTo(e ast.Expr, name string) bool {
	call, ok := e.(*ast.CallExpr)
	if !ok || len(call.Args) == 0 {
		return false
	}
	fn, ok := call.Fun.(*ast.Ident)
	if !ok || fn.Name != "append" {
		return false
	}
	id, ok := call.Args[0].(*ast.Ident)
	return ok && id.Name == name
}

func rootIdent(e ast.Expr) string {
	for {
		switch x := e.(type) {
		case *ast.Ident:
			return x.Name
		case *ast.SelectorExpr:
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		case *ast.StarExpr:
			e = x.X
		case *ast.ParenExpr:
			e = x.X
		case *ast.SliceExpr:
			e = x.X
		default:
			return ""
		}
	}
}

func (w *walker) names(n ast.Node, names, fields map[string]bool) {
	if n == nil {
		return
	}
	ast.Inspect(n, func(m ast.Node) bool {
		switch m := m.(type) {
		case *ast.SelectorExpr:
			if id, ok := m.X.(*ast.Ident); ok && w.u.imports[id.Name] != "" && id.Obj == nil {
				return false
			}
			fields[m.Sel.Name] = true
		case *ast.Ident:
			switch m.Name {
			case "len", "cap", "true", "false", "nil", "_", "string", "int", "append":
			default:
				if w.u.imports[m.Name] == "" || m.Obj != nil {
					names[m.Name] = true
				}
			}
		}
		return true
	})
}

func header(loop ast.Node) []ast.Node {
	switch l := loop.(type) {
	case *ast.RangeStmt:
		return []ast.Node{l.X}
	case *ast.ForStmt:
		var out []ast.Node
		if l.Cond != nil {
			out = append(out, l.Cond)
		}
		if a, ok := l.Init.(*ast.AssignStmt); ok {
			for _, r := range a.Rhs {
				out = append(out, r)
			}
		}
		return out
	}
	return nil
}

func loopVars(loop ast.Node) map[string]bool {
	out := map[string]bool{}
	switch l := loop.(type) {
	case *ast.RangeStmt:
		for _, e := range []ast.Expr{l.Key, l.Value} {
			if id, ok := e.(*ast.Ident); ok {
				out[id.Name] = true
			}
		}
	case *ast.ForStmt:
		if a, ok := l.Init.(*ast.AssignStmt); ok {
			for _, e := range a.Lhs {
				if id, ok := e.(*ast.Ident); ok {
					out[id.Name] = true
				}
			}
		}
	}
	return out
}

func (w *walker) headerNames(loop ast.Node) (map[string]bool, map[string]bool) {
	names, fields := map[string]bool{}, map[string]bool{}
	for _, h := range header(loop) {
		w.names(h, names, fields)
	}
	for v := range loopVars(loop) {
		delete(names, v)
	}
	return names, fields
}

func (w *walker) paths(n ast.Node, out map[string]bool) {
	if n == nil {
		return
	}
	var chain func(e ast.Expr) (string, bool)
	chain = func(e ast.Expr) (string, bool) {
		switch x := e.(type) {
		case *ast.Ident:
			return x.Name, true
		case *ast.SelectorExpr:
			base, ok := chain(x.X)
			if !ok {
				return "", false
			}
			return base + "." + x.Sel.Name, true
		case *ast.IndexExpr:
			return chain(x.X)
		case *ast.StarExpr:
			return chain(x.X)
		case *ast.ParenExpr:
			return chain(x.X)
		}
		return "", false
	}
	ast.Inspect(n, func(m ast.Node) bool {
		e, ok := m.(ast.Expr)
		if !ok {
			return true
		}
		switch e.(type) {
		case *ast.SelectorExpr, *ast.Ident, *ast.IndexExpr:
			if p, ok := chain(e); ok {
				root := p
				if i := strings.Index(p, "."); i >= 0 {
					root = p[:i]
				}
				if w.u.imports[root] == "" || w.params[root] {
					switch root {
					case "len", "cap", "true", "false", "nil", "_", "string", "int", "append":
					default:
						out[p] = true
					}
				}
				return false
			}
		}
		return true
	})
}

func (w *walker) headerPaths(loop ast.Node) map[string]bool {
	out := map[string]bool{}
	for _, h := range header(loop) {
		w.paths(h, out)
	}
	for v := range loopVars(loop) {
		delete(out, v)
	}
	return out
}

func rootOf(p string) string {
	if i := strings.Index(p, "."); i >= 0 {
		return p[:i]
	}
	return p
}

func (w *walker) nested(inner ast.Node) {
	outers := w.loops(inner)
	if len(outers) == 0 {
		return
	}
	in, inFields := w.headerNames(inner)
	if len(in) == 0 && len(inFields) == 0 {
		return
	}
	inPaths := w.headerPaths(inner)
	related := false
	allNames, allFields := map[string]bool{}, map[string]bool{}
	for _, o := range outers {
		on, of := w.headerNames(o)
		ov := loopVars(o)
		op := w.headerPaths(o)
		for p := range inPaths {
			if op[p] || ov[rootOf(p)] {
				related = true
			}
		}
		for k := range on {
			allNames[k] = true
		}
		for k := range of {
			allFields[k] = true
		}
	}
	if !related {
		return
	}
	for k := range in {
		allNames[k] = true
	}
	for k := range inFields {
		allFields[k] = true
	}
	r := ruleNestedLoop
	if compareFirst(inner) {
		r = ruleLinearSearch
	}
	w.add(r, inner.Pos(), allNames, allFields, nil)
}

func compareFirst(loop ast.Node) bool {
	var body *ast.BlockStmt
	switch l := loop.(type) {
	case *ast.RangeStmt:
		body = l.Body
	case *ast.ForStmt:
		body = l.Body
	}
	for _, s := range body.List {
		ifs, ok := s.(*ast.IfStmt)
		if !ok {
			continue
		}
		found := false
		ast.Inspect(ifs.Cond, func(n ast.Node) bool {
			if b, ok := n.(*ast.BinaryExpr); ok && b.Op == token.EQL {
				found = true
			}
			return true
		})
		return found
	}
	return false
}

func (w *walker) add(r rule, pos token.Pos, names, fields map[string]bool, site *hitSite) {
	p := w.u.fset.Position(pos)
	key := fmt.Sprintf("%s:%d", r.id, p.Line)
	if w.seen[key] {
		return
	}
	w.seen[key] = true
	var scale []string
	for k := range names {
		scale = append(scale, k)
	}
	for k := range fields {
		scale = append(scale, k)
	}
	slices.Sort(scale)
	display, target := w.target()
	params := w.paramList()
	w.out = append(w.out, candidate{
		rule: r, unit: w.u, line: p.Line, col: p.Column, fn: display, target: target, name: w.fd.Name.Name,
		params: params, scale: slices.Compact(scale), snippet: lineText(w.u, p.Line), site: site,
		seedAt: w.u.fset.Position(w.fd.Body.Lbrace).Offset + 1, seedArgs: seedable(params), recv: w.fd.Recv != nil,
	})
}

func seedable(params []string) []string {
	for _, p := range params {
		if p == "_" {
			return nil
		}
	}
	return params
}

func lineText(u *unit, line int) string {
	lines := strings.Split(string(u.src), "\n")
	if line < 1 || line > len(lines) {
		return ""
	}
	return strings.TrimSpace(lines[line-1])
}

func (w *walker) pkgFunc(e ast.Expr) (string, string) {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return "", ""
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok || id.Obj != nil {
		return "", ""
	}
	path := w.u.imports[id.Name]
	return path, sel.Sel.Name
}

func (w *walker) call(c *ast.CallExpr) {
	loops := w.loops(c)
	if len(loops) == 0 {
		return
	}
	inner := loops[len(loops)-1]
	f := w.facts(inner)
	path, name := w.pkgFunc(c.Fun)
	switch {
	case slices.Contains(sortFuncs[path], name):
		w.outsideArg(c, 0, loops, ruleSortLoop)
	case path == "slices" && (name == "Contains" || name == "Index" || name == "ContainsFunc" || name == "IndexFunc"):
		w.search(c, 0, loops)
	case (path == "slices" || path == "maps") && name == "Clone":
		w.outsideArg(c, 0, loops, ruleCopyLoop)
	}
	if id, ok := c.Fun.(*ast.Ident); ok {
		switch {
		case id.Name == "append" && w.copyAppend(c):
			w.outsideArg(c, 1, loops, ruleCopyLoop)
		case searchName.MatchString(strings.ToLower(id.Name)) && len(c.Args) >= 2:
			w.search(c, 0, loops)
		}
	}
	if sel, ok := c.Fun.(*ast.SelectorExpr); ok && path == "" && searchName.MatchString(strings.ToLower(sel.Sel.Name)) && len(c.Args) >= 1 {
		w.search(c, 0, loops)
	}
	w.repeated(c, loops, f)
	w.helper(c, loops, f)
}

func (w *walker) helper(c *ast.CallExpr, loops []ast.Node, f *loopFacts) {
	var name string
	var recv ast.Expr
	switch fun := c.Fun.(type) {
	case *ast.Ident:
		name = fun.Name
	case *ast.SelectorExpr:
		if w.u.imports[rootIdent(fun.X)] != "" {
			return
		}
		name, recv = fun.Sel.Name, fun.X
	default:
		return
	}
	if !w.info.loopFuncs[name] || name == w.fd.Name.Name {
		return
	}
	names, fields := w.callNames(c, recv)
	loopNames, loopFields := w.loopNameSets(loops)
	related := false
	for k := range names {
		if loopNames[k] || f.grown[k] || w.params[k] && recv != nil && rootIdent(recv) == k {
			related = true
		}
	}
	if !related {
		return
	}
	for k := range loopNames {
		names[k] = true
	}
	for k := range loopFields {
		fields[k] = true
	}
	w.add(ruleNestedLoop, c.Pos(), names, fields, nil)
}

func (w *walker) callNames(c *ast.CallExpr, recv ast.Expr) (names, fields map[string]bool) {
	names, fields = map[string]bool{}, map[string]bool{}
	for _, a := range c.Args {
		w.names(a, names, fields)
	}
	if recv != nil {
		w.names(recv, names, fields)
	}
	return names, fields
}

func (w *walker) loopNameSets(loops []ast.Node) (names, fields map[string]bool) {
	names, fields = map[string]bool{}, map[string]bool{}
	w.loopNames(loops, names, fields)
	return names, fields
}

func (w *walker) copyAppend(c *ast.CallExpr) bool {
	if len(c.Args) != 2 || !c.Ellipsis.IsValid() {
		return false
	}
	switch a := c.Args[0].(type) {
	case *ast.CompositeLit:
		return len(a.Elts) == 0
	case *ast.CallExpr:
		if _, ok := a.Fun.(*ast.ArrayType); ok && len(a.Args) == 1 {
			id, ok := a.Args[0].(*ast.Ident)
			return ok && id.Name == "nil"
		}
	case *ast.SliceExpr:
		return a.Slice3
	}
	return false
}

func (w *walker) invariantRoot(e ast.Expr, loops []ast.Node) (string, bool) {
	r := rootIdent(e)
	if r == "" || w.u.imports[r] != "" {
		return "", false
	}
	for _, l := range loops {
		if loopVars(l)[r] {
			return "", false
		}
	}
	return r, !w.facts(loops[len(loops)-1]).defined[r]
}

func (w *walker) outsideArg(c *ast.CallExpr, i int, loops []ast.Node, r rule) {
	if i >= len(c.Args) {
		return
	}
	root, ok := w.invariantRoot(c.Args[i], loops)
	if !ok {
		return
	}
	if r.id == ruleSortLoop.id && w.facts(loops[len(loops)-1]).grown[root] {
		return
	}
	names, fields := map[string]bool{root: true}, map[string]bool{}
	w.names(c.Args[i], names, fields)
	w.loopNames(loops, names, fields)
	w.add(r, c.Pos(), names, fields, nil)
}

func (w *walker) loopNames(loops []ast.Node, names, fields map[string]bool) {
	for _, l := range loops {
		n, f := w.headerNames(l)
		for k := range n {
			names[k] = true
		}
		for k := range f {
			fields[k] = true
		}
	}
}

func (w *walker) search(c *ast.CallExpr, i int, loops []ast.Node) {
	root, ok := w.invariantRoot(c.Args[i], loops)
	if !ok {
		root, ok = w.growable(c, loops)
		if !ok {
			return
		}
	}
	r := ruleLinearSearch
	if w.facts(loops[len(loops)-1]).grown[root] {
		r = ruleGrownSearch
	}
	names, fields := map[string]bool{root: true}, map[string]bool{}
	w.names(c.Args[i], names, fields)
	w.loopNames(loops, names, fields)
	w.add(r, c.Pos(), names, fields, nil)
}

func (w *walker) growable(c *ast.CallExpr, loops []ast.Node) (string, bool) {
	f := w.facts(loops[len(loops)-1])
	for _, a := range c.Args {
		if r := rootIdent(a); r != "" && f.grown[r] {
			return r, true
		}
	}
	return "", false
}

func (w *walker) concat(a *ast.AssignStmt) {
	loops := w.loops(a)
	if len(loops) == 0 || len(a.Lhs) != 1 || len(a.Rhs) != 1 {
		return
	}
	id, ok := a.Lhs[0].(*ast.Ident)
	if !ok {
		return
	}
	switch a.Tok {
	case token.ADD_ASSIGN:
	case token.ASSIGN:
		b, ok := a.Rhs[0].(*ast.BinaryExpr)
		if !ok || b.Op != token.ADD {
			return
		}
		left, ok := b.X.(*ast.Ident)
		if !ok || left.Name != id.Name {
			return
		}
	default:
		return
	}
	if !w.isString(id, loops[len(loops)-1]) {
		return
	}
	names, fields := map[string]bool{}, map[string]bool{}
	w.loopNames(loops, names, fields)
	if len(names) == 0 && len(fields) == 0 {
		return
	}
	w.add(ruleConcatLoop, a.Pos(), names, fields, nil)
}

func (w *walker) isString(id *ast.Ident, loop ast.Node) bool {
	if id.Obj == nil {
		return false
	}
	var declPos token.Pos
	str := false
	switch d := id.Obj.Decl.(type) {
	case *ast.ValueSpec:
		t, ok := d.Type.(*ast.Ident)
		str = ok && t.Name == "string"
		declPos = d.Pos()
	case *ast.AssignStmt:
		declPos = d.Pos()
		for i, l := range d.Lhs {
			if li, ok := l.(*ast.Ident); ok && li.Name == id.Name && i < len(d.Rhs) && len(d.Lhs) == len(d.Rhs) {
				lit, ok := d.Rhs[i].(*ast.BasicLit)
				str = ok && lit.Kind == token.STRING
			}
		}
	case *ast.Field:
		t, ok := d.Type.(*ast.Ident)
		str = ok && t.Name == "string"
		declPos = d.Pos()
	}
	return str && declPos < loop.Pos()
}

func (w *walker) repeated(c *ast.CallExpr, loops []ast.Node, f *loopFacts) {
	callee, ok := w.heavyCallee(c)
	if !ok || len(c.Args) == 0 || c.Ellipsis.IsValid() {
		return
	}
	var args []string
	for _, a := range c.Args {
		if !w.pure(a, f, loops) {
			return
		}
		args = append(args, w.text(a))
	}
	off, ok := w.insertion(c)
	if !ok {
		return
	}
	names, fields := map[string]bool{}, map[string]bool{}
	for _, a := range c.Args {
		w.names(a, names, fields)
	}
	w.loopNames(loops, names, fields)
	w.add(ruleRepeatedCall, c.Pos(), names, fields, &hitSite{offset: off, args: args, callee: callee})
}

func (w *walker) text(e ast.Expr) string {
	return string(w.u.src[w.u.fset.Position(e.Pos()).Offset:w.u.fset.Position(e.End()).Offset])
}

func (w *walker) heavyCallee(c *ast.CallExpr) (string, bool) {
	switch fun := c.Fun.(type) {
	case *ast.Ident:
		if w.info.loopFuncs[fun.Name] && fun.Obj == nil {
			return fun.Name, true
		}
	case *ast.SelectorExpr:
		path, name := w.pkgFunc(fun)
		if path == "" {
			return "", false
		}
		if slices.Contains(heavyStd[path], name) {
			return rootIdent(fun.X) + "." + name, true
		}
	}
	return "", false
}

func (w *walker) pure(e ast.Expr, f *loopFacts, loops []ast.Node) bool {
	switch x := e.(type) {
	case *ast.Ident:
		if w.u.imports[x.Name] != "" || x.Name == "true" || x.Name == "false" || x.Name == "nil" {
			return true
		}
		for _, l := range loops {
			if loopVars(l)[x.Name] {
				return false
			}
		}
		return !f.defined[x.Name] && !f.changed[x.Name]
	case *ast.BasicLit:
		return true
	case *ast.SelectorExpr:
		return w.pure(x.X, f, loops)
	case *ast.IndexExpr:
		return w.pure(x.X, f, loops) && w.pure(x.Index, f, loops)
	case *ast.ParenExpr:
		return w.pure(x.X, f, loops)
	case *ast.StarExpr:
		return w.pure(x.X, f, loops)
	case *ast.UnaryExpr:
		return x.Op != token.AND && x.Op != token.ARROW && w.pure(x.X, f, loops)
	case *ast.BinaryExpr:
		return w.pure(x.X, f, loops) && w.pure(x.Y, f, loops)
	case *ast.CallExpr:
		id, ok := x.Fun.(*ast.Ident)
		if !ok || (id.Name != "len" && id.Name != "cap") || len(x.Args) != 1 {
			return false
		}
		return w.pure(x.Args[0], f, loops)
	}
	return false
}

func (w *walker) insertion(c *ast.CallExpr) (int, bool) {
	var child ast.Node = c
	for i := len(w.stack) - 1; i >= 0; i-- {
		p := w.stack[i]
		switch p := p.(type) {
		case *ast.FuncLit:
			return 0, false
		case *ast.ExprStmt, *ast.GoStmt, *ast.DeferStmt:
			if child == ast.Node(c) {
				return 0, false
			}
		case *ast.BinaryExpr:
			if (p.Op == token.LAND || p.Op == token.LOR) && child == ast.Node(p.Y) {
				return 0, false
			}
		case *ast.IfStmt:
			if child == ast.Node(p.Else) {
				return 0, false
			}
		case *ast.ForStmt:
			if child != ast.Node(p.Body) {
				return 0, false
			}
		case *ast.RangeStmt:
			if child != ast.Node(p.Body) {
				return 0, false
			}
		case *ast.CaseClause, *ast.CommClause:
			return 0, false
		}
		if i > 0 {
			switch w.stack[i-1].(type) {
			case *ast.BlockStmt:
				if _, ok := p.(ast.Stmt); ok {
					return w.u.fset.Position(p.Pos()).Offset, true
				}
			}
		}
		child = p
	}
	return 0, false
}

func (c candidate) priority() int {
	switch {
	case c.rule.id == ruleSuperlinear.id:
		return 2
	case c.accum:
		return 1
	}
	return 0
}
