package perf

import (
	"go/ast"
	"go/token"
	"slices"
	"sort"
	"strings"
)

type edit struct {
	from int
	to   int
	text string
}

type editor struct {
	u     *unit
	edits []edit
	bad   bool
}

func (e *editor) replace(from, to token.Pos, text string) {
	e.edits = append(e.edits, edit{e.u.off(from), e.u.off(to), text})
}

func (e *editor) insertAt(off int, text string) {
	e.edits = append(e.edits, edit{off, off, text})
}

func (e *editor) lineStart(off int) int {
	return strings.LastIndexByte(string(e.u.src[:off]), '\n') + 1
}

func (e *editor) nextLineStart(off int) int {
	i := strings.IndexByte(string(e.u.src[off:]), '\n')
	if i < 0 {
		return len(e.u.src)
	}
	return off + i + 1
}

func blank(b []byte) bool {
	return len(strings.TrimSpace(string(b))) == 0
}

func (e *editor) deleteLines(from, to token.Pos) {
	a, b := e.u.off(from), e.u.off(to)
	ls := e.lineStart(a)
	end := e.nextLineStart(b)
	if !blank(e.u.src[ls:a]) || !blank(e.u.src[b:end]) {
		e.bad = true
		return
	}
	e.edits = append(e.edits, edit{ls, end, ""})
}

func (e *editor) inEdit(off int) bool {
	for _, ed := range e.edits {
		if off >= ed.from && off < ed.to {
			return true
		}
	}
	return false
}

func (e *editor) result() (string, bool) {
	if e.bad {
		return "", false
	}
	eds := slices.Clone(e.edits)
	sort.SliceStable(eds, func(i, j int) bool {
		if eds[i].from != eds[j].from {
			return eds[i].from < eds[j].from
		}
		return eds[i].to < eds[j].to
	})
	for i := 1; i < len(eds); i++ {
		if eds[i].from < eds[i-1].to || (eds[i].from == eds[i-1].from && eds[i].to == eds[i-1].to) {
			return "", false
		}
	}
	out := string(e.u.src)
	for i := len(eds) - 1; i >= 0; i-- {
		out = out[:eds[i].from] + eds[i].text + out[eds[i].to:]
	}
	return out, true
}

func (e *editor) importDecls() []*ast.GenDecl {
	var out []*ast.GenDecl
	for _, d := range e.u.file.Decls {
		if g, ok := d.(*ast.GenDecl); ok && g.Tok == token.IMPORT {
			out = append(out, g)
		}
	}
	return out
}

func (e *editor) ensureImport(path, def string) (string, bool) {
	if name := e.u.importName(path); name != "" {
		return name, true
	}
	if e.u.mentions(def) || e.u.pkgNameTaken(def) {
		e.bad = true
		return "", false
	}
	e.insertImport(path)
	return def, true
}

func (u *unit) pkgNameTaken(name string) bool {
	for _, imp := range u.file.Imports {
		if imp.Name != nil && imp.Name.Name == name {
			return true
		}
	}
	return false
}

func stdlib(path string) bool {
	first, _, _ := strings.Cut(path, "/")
	return !strings.Contains(first, ".")
}

type importGroup struct {
	specs []*ast.ImportSpec
}

func (e *editor) groups(d *ast.GenDecl) []importGroup {
	var gs []importGroup
	prevLine := -10
	for _, sp := range d.Specs {
		is := sp.(*ast.ImportSpec)
		line := e.u.fset.Position(is.Pos()).Line
		if line != prevLine+1 {
			gs = append(gs, importGroup{})
		}
		gs[len(gs)-1].specs = append(gs[len(gs)-1].specs, is)
		prevLine = e.u.fset.Position(is.End()).Line
	}
	return gs
}

func (e *editor) insertImport(path string) {
	decls := e.importDecls()
	if len(decls) == 0 {
		e.bad = true
		return
	}
	line := "\t" + `"` + path + `"` + "\n"
	for _, d := range decls {
		if !d.Lparen.IsValid() {
			continue
		}
		gs := e.groups(d)
		gi := -1
		for i, g := range gs {
			if stdlib(importPath(g.specs[0])) == stdlib(path) {
				gi = i
				if stdlib(path) {
					break
				}
			}
		}
		if gi < 0 {
			e.insertAt(e.nextLineStart(e.u.off(d.Lparen)), line+"\n")
			return
		}
		for _, sp := range gs[gi].specs {
			if importPath(sp) > path {
				e.insertAt(e.lineStart(e.u.off(sp.Pos())), line)
				return
			}
		}
		last := gs[gi].specs[len(gs[gi].specs)-1]
		e.insertAt(e.nextLineStart(e.u.off(last.End())), line)
		return
	}
	last := decls[len(decls)-1]
	e.insertAt(e.nextLineStart(e.u.off(last.End())), "import \""+path+"\"\n")
}

func (e *editor) dropImportIfUnused(path string) {
	name := e.u.importName(path)
	if name == "" {
		return
	}
	used := false
	ast.Inspect(e.u.file, func(n ast.Node) bool {
		if s, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := s.X.(*ast.Ident); ok && id.Name == name && e.u.resolver().object(id) == nil && !e.inEdit(e.u.off(id.Pos())) {
				used = true
			}
		}
		return !used
	})
	if used {
		return
	}
	for _, d := range e.importDecls() {
		for _, sp := range d.Specs {
			is := sp.(*ast.ImportSpec)
			if importPath(is) != path {
				continue
			}
			if d.Lparen.IsValid() {
				e.deleteLines(is.Pos(), is.End())
			} else {
				e.deleteLines(d.Pos(), d.End())
			}
			return
		}
	}
}
