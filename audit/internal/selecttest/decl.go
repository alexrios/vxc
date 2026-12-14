package selecttest

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

type decl struct {
	kind    string
	key     string
	names   []string
	recv    string
	start   int
	end     int
	text    string
	header  string
	pure    bool
	idents  map[string]bool
	imports []string
}

type unit struct {
	pkg        string
	decls      []decl
	directives []string
	cgo        bool
}

type delta struct {
	op  string
	old *decl
	cur *decl
}

func parseUnit(name string, src []byte) (unit, error) {
	if src == nil {
		return unit{}, nil
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name, src, parser.SkipObjectResolution)
	if err != nil {
		return unit{}, fmt.Errorf("parse %s: %w", name, err)
	}
	u := unit{pkg: f.Name.Name, directives: directiveLines(src)}
	seen := map[string]int{}
	for _, d := range f.Decls {
		for _, dc := range declsOf(fset, d, &u) {
			if dc.kind == "import" {
				u.mergeImports(dc)
				continue
			}
			seen[dc.key]++
			if n := seen[dc.key]; n > 1 {
				dc.key += "#" + strconv.Itoa(n)
			}
			u.decls = append(u.decls, dc)
		}
	}
	return u, nil
}

func (u *unit) mergeImports(dc decl) {
	for i := range u.decls {
		if u.decls[i].kind == "import" {
			u.decls[i].imports = append(u.decls[i].imports, dc.imports...)
			slices.Sort(u.decls[i].imports)
			u.decls[i].text = strings.Join(u.decls[i].imports, "\n")
			u.decls[i].end = dc.end
			return
		}
	}
	slices.Sort(dc.imports)
	dc.text = strings.Join(dc.imports, "\n")
	u.decls = append(u.decls, dc)
}

func directiveLines(src []byte) []string {
	var out []string
	for _, line := range strings.Split(string(src), "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "//go:") && !strings.HasPrefix(t, "//go:generate") || strings.HasPrefix(t, "//export ") || strings.HasPrefix(t, "// +build") || strings.HasPrefix(t, "//line ") || strings.HasPrefix(t, "/*line ") || strings.Contains(t, "#cgo") {
			out = append(out, t)
		}
	}
	slices.Sort(out)
	return out
}

func printNode(fset *token.FileSet, n any) string {
	var b bytes.Buffer
	if err := printer.Fprint(&b, fset, n); err != nil {
		return ""
	}
	return b.String()
}

func extent(fset *token.FileSet, n ast.Node) (int, int) {
	return fset.Position(n.Pos()).Line, fset.Position(n.End()).Line
}

func declsOf(fset *token.FileSet, d ast.Decl, u *unit) []decl {
	switch d := d.(type) {
	case *ast.FuncDecl:
		return []decl{funcDecl(fset, d)}
	case *ast.GenDecl:
		return genDecls(fset, d, u)
	}
	return nil
}

func funcDecl(fset *token.FileSet, d *ast.FuncDecl) decl {
	start, end := extent(fset, d)
	dc := decl{kind: "func", key: "func " + d.Name.Name, names: []string{d.Name.Name}, start: start, end: end, text: printNode(fset, d), idents: identsOf(d)}
	body := d.Body
	d.Body = nil
	dc.header = printNode(fset, d)
	d.Body = body
	switch {
	case d.Recv != nil && len(d.Recv.List) == 1:
		dc.kind, dc.recv = "method", recvName(d.Recv.List[0].Type)
		dc.key = "method " + dc.recv + "." + d.Name.Name
	case d.Name.Name == "init":
		dc.kind = "init"
	}
	return dc
}

func recvName(e ast.Expr) string {
	for {
		switch t := e.(type) {
		case *ast.StarExpr:
			e = t.X
		case *ast.ParenExpr:
			e = t.X
		case *ast.IndexExpr:
			e = t.X
		case *ast.IndexListExpr:
			e = t.X
		case *ast.Ident:
			return t.Name
		default:
			return "?"
		}
	}
}

func genDecls(fset *token.FileSet, d *ast.GenDecl, u *unit) []decl {
	if d.Tok == token.IMPORT {
		for _, sp := range d.Specs {
			if is, ok := sp.(*ast.ImportSpec); ok && is.Path.Value == `"C"` {
				u.cgo = true
			}
		}
		start, end := extent(fset, d)
		dc := decl{kind: "import", key: "import", start: start, end: end}
		for _, sp := range d.Specs {
			if is, ok := sp.(*ast.ImportSpec); ok {
				name := ""
				if is.Name != nil {
					name = is.Name.Name
				}
				dc.imports = append(dc.imports, name+" "+is.Path.Value)
			}
		}
		return []decl{dc}
	}
	kind := d.Tok.String()
	if d.Tok == token.CONST && len(d.Specs) > 1 && implicitConsts(d) {
		start, end := extent(fset, d)
		dc := decl{kind: kind, start: start, end: end, text: printNode(fset, d), pure: true, idents: identsOf(d)}
		for _, sp := range d.Specs {
			dc.names = append(dc.names, specNames(sp)...)
		}
		dc.key = kind + " group " + strings.Join(dc.names, ",")
		return []decl{dc}
	}
	var out []decl
	for _, sp := range d.Specs {
		start, end := extent(fset, sp)
		names := specNames(sp)
		dc := decl{kind: kind, names: names, start: start, end: end, text: printNode(fset, sp), pure: specPure(d.Tok, sp), idents: identsOf(sp)}
		dc.key = kind + " " + strings.Join(names, ",")
		out = append(out, dc)
	}
	return out
}

func implicitConsts(d *ast.GenDecl) bool {
	for _, sp := range d.Specs {
		vs, ok := sp.(*ast.ValueSpec)
		if !ok || len(vs.Values) == 0 || mentionsIota(vs) {
			return true
		}
	}
	return false
}

func mentionsIota(n ast.Node) bool {
	found := false
	ast.Inspect(n, func(x ast.Node) bool {
		if id, ok := x.(*ast.Ident); ok && id.Name == "iota" {
			found = true
		}
		return !found
	})
	return found
}

func specNames(sp ast.Spec) []string {
	switch sp := sp.(type) {
	case *ast.ValueSpec:
		out := make([]string, 0, len(sp.Names))
		for _, n := range sp.Names {
			out = append(out, n.Name)
		}
		return out
	case *ast.TypeSpec:
		return []string{sp.Name.Name}
	}
	return nil
}

func specPure(tok token.Token, sp ast.Spec) bool {
	vs, ok := sp.(*ast.ValueSpec)
	if !ok {
		return false
	}
	for _, n := range vs.Names {
		if n.Name == "_" {
			return false
		}
	}
	if tok == token.CONST {
		return true
	}
	for _, v := range vs.Values {
		if !pureExpr(v) {
			return false
		}
	}
	return true
}

func pureExpr(e ast.Expr) bool {
	switch e := e.(type) {
	case *ast.BasicLit, *ast.Ident, *ast.FuncLit:
		return true
	case *ast.CallExpr:
		return pureCall(e)
	case *ast.ParenExpr:
		return pureExpr(e.X)
	case *ast.UnaryExpr:
		return e.Op != token.ARROW && pureExpr(e.X)
	case *ast.BinaryExpr:
		return e.Op != token.QUO && e.Op != token.REM && pureExpr(e.X) && pureExpr(e.Y)
	case *ast.KeyValueExpr:
		return pureExpr(e.Key) && pureExpr(e.Value)
	case *ast.CompositeLit:
		for _, el := range e.Elts {
			if !pureExpr(el) {
				return false
			}
		}
		return true
	}
	return false
}

var pureCalls = map[string]bool{"errors.New": true, "fmt.Errorf": true, "fmt.Sprintf": true}

func pureCall(e *ast.CallExpr) bool {
	sel, ok := e.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok || !pureCalls[pkg.Name+"."+sel.Sel.Name] {
		return false
	}
	for _, a := range e.Args {
		if !pureExpr(a) {
			return false
		}
	}
	return true
}

func identsOf(n ast.Node) map[string]bool {
	out := map[string]bool{}
	ast.Inspect(n, func(x ast.Node) bool {
		if id, ok := x.(*ast.Ident); ok {
			out[id.Name] = true
		}
		return true
	})
	return out
}

func diffDecls(oldU, newU unit) []delta {
	oldBy := map[string]*decl{}
	for i := range oldU.decls {
		oldBy[oldU.decls[i].key] = &oldU.decls[i]
	}
	var out []delta
	matched := map[string]bool{}
	for i := range newU.decls {
		cur := &newU.decls[i]
		old, ok := oldBy[cur.key]
		switch {
		case !ok:
			out = append(out, delta{op: "added", cur: cur})
		case old.text != cur.text:
			matched[cur.key] = true
			out = append(out, delta{op: "changed", old: old, cur: cur})
		default:
			matched[cur.key] = true
		}
	}
	for i := range oldU.decls {
		if d := &oldU.decls[i]; !matched[d.key] {
			out = append(out, delta{op: "removed", old: d})
		}
	}
	return out
}

func (s *selector) bail(why string) bool {
	s.why = why
	return false
}

func (s *selector) units(c change) (unit, unit, bool) {
	oldSrc, err := s.baseSource(c.File)
	if err != nil {
		s.bail("base source unreadable")
		return unit{}, unit{}, false
	}
	newSrc, err := os.ReadFile(filepath.Join(s.dir, filepath.FromSlash(c.File)))
	if err != nil {
		newSrc = nil
	}
	oldU, err1 := parseUnit(c.File, oldSrc)
	newU, err2 := parseUnit(c.File, newSrc)
	if err1 != nil || err2 != nil || oldU.cgo || newU.cgo {
		s.bail("unparsable or cgo file")
		return unit{}, unit{}, false
	}
	if oldSrc != nil && newSrc != nil && oldU.pkg != newU.pkg || !slices.Equal(oldU.directives, newU.directives) {
		s.bail("package clause or directive changed")
		return unit{}, unit{}, false
	}
	return oldU, newU, true
}

func (s *selector) declChange(c change, importPath string) bool {
	oldU, newU, ok := s.units(c)
	if !ok {
		return false
	}
	added := map[string]bool{}
	for _, d := range newU.decls {
		if d.kind == "type" {
			added[d.names[0]] = true
		}
	}
	for _, d := range oldU.decls {
		if d.kind == "type" {
			delete(added, d.names[0])
		}
	}
	if !slices.Equal(initOrder(oldU, newU), initOrder(newU, oldU)) {
		return s.bail("initialization order changed")
	}
	for _, dl := range diffDecls(oldU, newU) {
		if !s.applyDelta(c, importPath, dl, added) {
			if s.why == "" {
				s.why = dl.op + " " + declLabel(dl)
			}
			return false
		}
	}
	return true
}

func initOrder(u, other unit) []string {
	shared := map[string]bool{}
	for _, d := range other.decls {
		shared[d.key] = true
	}
	var out []string
	for _, d := range u.decls {
		if (d.kind == "var" || d.kind == "init") && shared[d.key] {
			out = append(out, d.key)
		}
	}
	return out
}

func (s *selector) applyDelta(c change, importPath string, dl delta, addedTypes map[string]bool) bool {
	switch dl.op {
	case "added":
		return s.addedInert(*dl.cur, addedTypes, importPath)
	case "removed":
		return s.changedDecl(c, importPath, *dl.old, nil)
	}
	return s.changedDecl(c, importPath, *dl.old, dl.cur)
}

func (s *selector) addedInert(d decl, addedTypes map[string]bool, importPath string) bool {
	switch d.kind {
	case "import":
		return s.importsSafe(nil, d.imports)
	case "func", "const", "type":
		return true
	case "method":
		return addedTypes[d.recv] || !s.declaredAtBase(importPath, d.recv)
	case "var":
		return d.pure
	}
	return false
}

func (s *selector) declaredAtBase(importPath, typ string) bool {
	idx, ok := s.mentionIndex()
	if !ok {
		return true
	}
	for _, f := range idx.files {
		if f.pkg != importPath {
			continue
		}
		for _, d := range f.decls {
			if d.kind == "type" && slices.Contains(d.names, typ) {
				return true
			}
		}
	}
	return false
}

func (s *selector) changedDecl(c change, importPath string, old decl, cur *decl) bool {
	switch old.kind {
	case "import":
		var now []string
		if cur != nil {
			now = cur.imports
		}
		return s.importsSafe(old.imports, now)
	case "func", "init":
		s.coverRange(c.File, old, "declaration "+old.key+" changed")
		return old.kind == "func" || cur != nil
	case "method":
		if cur != nil && cur.header != old.header {
			return false
		}
		s.coverRange(c.File, old, "declaration "+old.key+" changed")
		return cur != nil
	case "const", "var":
		if !old.pure || (cur != nil && !cur.pure) {
			return false
		}
		names := slices.Clone(old.names)
		if cur != nil {
			names = append(names, cur.names...)
		}
		return s.mentions(c, importPath, old, names)
	}
	return false
}

func (s *selector) coverRange(file string, d decl, reason string) {
	s.coverRanges(file, []lineRange{{Start: d.start, End: d.end}}, func(string, lineRange) string { return reason })
}

type mentionFile struct {
	rel   string
	pkg   string
	test  bool
	decls []decl
}

type mentionIndex struct {
	files []mentionFile
}

func (s *selector) mentionIndex() (*mentionIndex, bool) {
	if s.idx != nil {
		return s.idx, true
	}
	idx := &mentionIndex{}
	for _, p := range s.pkgs {
		for _, group := range [][]string{p.GoFiles, p.TestGoFiles, p.XTestGoFiles} {
			for _, name := range group {
				rel, err := filepath.Rel(s.dir, filepath.Join(p.Dir, name))
				if err != nil {
					return nil, false
				}
				rel = filepath.ToSlash(rel)
				src, err := s.sourceAtBase(rel)
				if err != nil {
					return nil, false
				}
				u, err := parseUnit(rel, src)
				if err != nil {
					return nil, false
				}
				idx.files = append(idx.files, mentionFile{rel: rel, pkg: p.ImportPath, test: strings.HasSuffix(rel, "_test.go"), decls: u.decls})
			}
		}
	}
	s.idx = idx
	return idx, true
}

func (s *selector) sourceAtBase(rel string) ([]byte, error) {
	if s.names[rel] {
		return s.baseSource(rel)
	}
	return os.ReadFile(filepath.Join(s.dir, filepath.FromSlash(rel)))
}

func (s *selector) baseSource(rel string) ([]byte, error) {
	out, err := run(s.ctx, s.dir, "git", "ls-tree", "--name-only", s.base, "--", rel)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(string(out)) == "" {
		return nil, nil
	}
	return run(s.ctx, s.dir, "git", "show", s.base+":./"+rel)
}

func (s *selector) mentions(c change, importPath string, origin decl, names []string) bool {
	idx, ok := s.mentionIndex()
	if !ok {
		return false
	}
	pending := slices.Clone(names)
	done := map[string]bool{}
	for len(pending) > 0 {
		name := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if done[name] || name == "_" {
			continue
		}
		done[name] = true
		for _, f := range idx.files {
			for _, d := range f.decls {
				if !d.idents[name] || (f.rel == c.File && d.start == origin.start && d.end == origin.end) {
					continue
				}
				next, ok := s.mentionEffect(f, d, name)
				if !ok {
					return s.bail("mentioned by " + d.kind + " " + d.key + " in " + f.rel)
				}
				pending = append(pending, next...)
			}
		}
	}
	return true
}

func (s *selector) mentionEffect(f mentionFile, d decl, name string) ([]string, bool) {
	reason := "mentions changed " + name
	switch {
	case f.test:
		s.perPkg[f.pkg] = appendUnique(s.perPkg[f.pkg], reason+" in "+f.rel)
		return nil, true
	case d.kind == "func" || d.kind == "method" || d.kind == "init":
		s.coverRange(f.rel, d, reason)
		return nil, true
	case (d.kind == "const" || d.kind == "var") && d.pure:
		return d.names, true
	}
	return nil, false
}

func declLabel(dl delta) string {
	if dl.cur != nil {
		return dl.cur.kind + " " + dl.cur.key
	}
	return dl.old.kind + " " + dl.old.key
}

var registering = []string{"image/", "crypto/", "net/http/pprof", "expvar", "time/tzdata", "database/sql", "plugin", "unsafe", "runtime/cgo"}

func (s *selector) importsSafe(old, cur []string) bool {
	oldSet, curSet := map[string]bool{}, map[string]bool{}
	for _, v := range old {
		oldSet[v] = true
	}
	for _, v := range cur {
		curSet[v] = true
	}
	for _, v := range append(slices.Clone(old), cur...) {
		if oldSet[v] != curSet[v] && !s.safeImport(v) {
			return s.bail("import " + v)
		}
	}
	return true
}

func (s *selector) safeImport(spec string) bool {
	name, quoted, _ := strings.Cut(spec, " ")
	path, err := strconv.Unquote(quoted)
	if err != nil || name == "_" || name == "." {
		return false
	}
	first, _, _ := strings.Cut(path, "/")
	if strings.Contains(first, ".") || s.moduleRoot(first) {
		return false
	}
	for _, p := range registering {
		if path == strings.TrimSuffix(p, "/") || strings.HasPrefix(path, p) && strings.HasSuffix(p, "/") {
			return false
		}
	}
	return true
}

func (s *selector) moduleRoot(first string) bool {
	for _, p := range s.pkgs {
		if f, _, _ := strings.Cut(p.ImportPath, "/"); f == first {
			return true
		}
	}
	return false
}
