package smell

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"sync"
)

type fnInfo struct {
	decl    *ast.FuncDecl
	ctx     *fileCtx
	asserts bool
	eff     effect
	seen    int
	shared  bool
}

type pkgInfo struct {
	funcs   map[string]*fnInfo
	methods map[string][]*fnInfo
	fieldT  map[string]struct{}
	dir     string
	goFiles []string
	once    sync.Once
	results map[string][]bool
	flows   map[*ast.FuncDecl]*flow
	version int
	read    bool
}

var basicNonFloat = setOf(
	"string", "bool", "int", "int8", "int16", "int32", "int64",
	"uint", "uint8", "uint16", "uint32", "uint64", "uintptr", "byte", "rune",
)

func newPkgInfo(set *fileSet) *pkgInfo {
	p := &pkgInfo{
		funcs:   map[string]*fnInfo{},
		methods: map[string][]*fnInfo{},
		fieldT:  map[string]struct{}{},
		dir:     set.dir,
		goFiles: set.goFiles,
		flows:   map[*ast.FuncDecl]*flow{},
		version: 1,
	}
	var all []*fnInfo
	for _, u := range set.units {
		u.ctx.pkg = p
		p.indexFields(u)
		all = slices.Concat(all, p.indexFuncs(u))
	}
	p.settle(all)
	return p
}

func (p *pkgInfo) indexFields(u *fileUnit) {
	ast.Inspect(u.file, func(n ast.Node) bool {
		st, ok := n.(*ast.StructType)
		if !ok {
			return true
		}
		for _, f := range st.Fields.List {
			if !u.ctx.isTestingParam(f.Type) {
				continue
			}
			for _, name := range f.Names {
				p.fieldT[name.Name] = struct{}{}
			}
		}
		return true
	})
}

func (p *pkgInfo) indexFuncs(u *fileUnit) []*fnInfo {
	var out []*fnInfo
	for _, d := range u.file.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Body == nil {
			continue
		}
		if _, isTest := u.ctx.isTestFunc(fd); isTest {
			continue
		}
		fi := &fnInfo{decl: fd, ctx: u.ctx}
		out = append(out, fi)
		if fd.Recv != nil {
			p.methods[fd.Name.Name] = append(p.methods[fd.Name.Name], fi)
		} else {
			p.funcs[fd.Name.Name] = fi
		}
	}
	return out
}

func (p *pkgInfo) settle(all []*fnInfo) {
	for changed := true; changed; {
		changed = false
		for _, fi := range all {
			if fi.seen > 0 && (!fi.shared || fi.seen == p.version) {
				continue
			}
			p.read = false
			fi.seen = p.version
			fails, eff := fi.ctx.probe(fi.decl)
			fi.shared = p.read
			if fails && (!fi.asserts || fi.eff != eff) {
				fi.asserts, fi.eff = true, eff
				changed = true
				p.version++
			}
		}
	}
}

func (p *pkgInfo) flowOf(fd *ast.FuncDecl) *flow {
	fl := p.flows[fd]
	if fl == nil {
		fl = &flow{fd: fd}
		p.flows[fd] = fl
	}
	return fl
}

func (p *pkgInfo) external(call *ast.CallExpr) bool {
	switch fn := funExpr(call).(type) {
	case *ast.Ident:
		return p.funcs[fn.Name] == nil
	case *ast.SelectorExpr:
		return len(p.methods[fn.Sel.Name]) == 0
	}
	return true
}

func (p *pkgInfo) callEffect(call *ast.CallExpr, name string) (effect, bool) {
	if p.external(call) {
		if isConstructor(name) {
			return effect{}, true
		}
		return effect{strong: true}, true
	}
	eff, ok := p.internalEffect(call)
	if !ok {
		return effect{}, false
	}
	return eff, true
}

func (p *pkgInfo) internalEffect(call *ast.CallExpr) (effect, bool) {
	if p.external(call) {
		return effect{}, false
	}
	switch fn := funExpr(call).(type) {
	case *ast.Ident:
		fi := p.funcs[fn.Name]
		p.read = true
		return fi.eff, fi.asserts
	case *ast.SelectorExpr:
		return p.methodEffect(fn.Sel.Name)
	}
	return effect{}, false
}

func (p *pkgInfo) methodEffect(name string) (effect, bool) {
	var eff effect
	asserts := false
	for _, fi := range p.methods[name] {
		p.read = true
		if fi.asserts {
			asserts = true
			eff.merge(fi.eff)
		}
	}
	return eff, asserts
}

func (p *pkgInfo) isTestingField(e ast.Expr) bool {
	sel, ok := ast.Unparen(e).(*ast.SelectorExpr)
	return ok && has(p.fieldT, sel.Sel.Name)
}

func funExpr(call *ast.CallExpr) ast.Expr {
	fun := ast.Unparen(call.Fun)
	switch ix := fun.(type) {
	case *ast.IndexExpr:
		return ast.Unparen(ix.X)
	case *ast.IndexListExpr:
		return ast.Unparen(ix.X)
	}
	return fun
}

func (p *pkgInfo) nonFloat(e ast.Expr, fl *flow) bool {
	e = ast.Unparen(e)
	if id, ok := e.(*ast.Ident); ok {
		return fl != nil && p.nonFloatIdent(id.Name, fl.fd)
	}
	return p.exprNonFloat(e)
}

func (p *pkgInfo) nonFloatIdent(name string, fd *ast.FuncDecl) bool {
	defs, ok := 0, true
	ast.Inspect(fd, func(n ast.Node) bool {
		var proven, defined bool
		switch x := n.(type) {
		case *ast.Field:
			proven, defined = p.fieldDefines(x, name)
		case *ast.AssignStmt:
			proven, defined = p.assignDefines(x, name)
		case *ast.ValueSpec:
			proven, defined = p.specDefines(x, name)
		case *ast.RangeStmt:
			defined = isNamed(x.Key, name) || isNamed(x.Value, name)
		}
		if defined {
			defs++
			ok = ok && proven
		}
		return ok
	})
	return ok && defs > 0
}

func isNamed(e ast.Expr, name string) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == name
}

func (p *pkgInfo) fieldDefines(f *ast.Field, name string) (proven, defined bool) {
	for _, n := range f.Names {
		if n.Name == name {
			return nonFloatType(f.Type), true
		}
	}
	return false, false
}

func (p *pkgInfo) assignDefines(a *ast.AssignStmt, name string) (proven, defined bool) {
	if a.Tok != token.ASSIGN && a.Tok != token.DEFINE {
		return false, false
	}
	for i, l := range a.Lhs {
		if isNamed(l, name) {
			return p.rhsNonFloat(i, len(a.Lhs), a.Rhs), true
		}
	}
	return false, false
}

func (p *pkgInfo) specDefines(v *ast.ValueSpec, name string) (proven, defined bool) {
	for i, n := range v.Names {
		if n.Name != name {
			continue
		}
		if v.Type != nil {
			return nonFloatType(v.Type), true
		}
		return p.rhsNonFloat(i, len(v.Names), v.Values), true
	}
	return false, false
}

func (p *pkgInfo) rhsNonFloat(i, n int, rhs []ast.Expr) bool {
	if len(rhs) == n {
		return p.exprNonFloat(rhs[i])
	}
	if len(rhs) != 1 {
		return false
	}
	call, ok := ast.Unparen(rhs[0]).(*ast.CallExpr)
	if !ok {
		return false
	}
	return p.resultNonFloat(call, i)
}

func (p *pkgInfo) exprNonFloat(e ast.Expr) bool {
	switch x := ast.Unparen(e).(type) {
	case *ast.BasicLit:
		return x.Kind == token.INT || x.Kind == token.STRING || x.Kind == token.CHAR
	case *ast.SliceExpr:
		return true
	case *ast.Ident:
		return x.Name == "true" || x.Name == "false"
	case *ast.UnaryExpr:
		return x.Op == token.NOT
	case *ast.BinaryExpr:
		return x.Op == token.EQL || x.Op == token.NEQ || x.Op == token.LAND || x.Op == token.LOR
	case *ast.CallExpr:
		return p.callNonFloat(x)
	}
	return false
}

func (p *pkgInfo) callNonFloat(call *ast.CallExpr) bool {
	if id, ok := funExpr(call).(*ast.Ident); ok && (id.Name == "len" || id.Name == "cap" || has(basicNonFloat, id.Name)) {
		return p.funcs[id.Name] == nil
	}
	return p.resultNonFloat(call, 0)
}

func (p *pkgInfo) resultNonFloat(call *ast.CallExpr, i int) bool {
	id, ok := funExpr(call).(*ast.Ident)
	if !ok || p.funcs[id.Name] != nil {
		return false
	}
	p.once.Do(p.loadResults)
	res := p.results[id.Name]
	return i < len(res) && res[i]
}

func (p *pkgInfo) loadResults() {
	p.results = map[string][]bool{}
	fset := token.NewFileSet()
	for _, name := range p.goFiles {
		f, err := parser.ParseFile(fset, filepath.Join(p.dir, name), nil, parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv == nil {
				p.results[fd.Name.Name] = resultKinds(fd)
			}
		}
	}
}

func resultKinds(fd *ast.FuncDecl) []bool {
	var out []bool
	if fd.Type.Results == nil {
		return out
	}
	for _, f := range fd.Type.Results.List {
		for range max(1, len(f.Names)) {
			out = append(out, nonFloatType(f.Type))
		}
	}
	return out
}

func nonFloatType(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	return ok && has(basicNonFloat, id.Name)
}
