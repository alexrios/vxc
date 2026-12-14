package compat

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

type profileFile struct {
	fset *token.FileSet
	file *ast.File
}

// GorgonProfile decides which of our mutants Gorgon would generate, and how it names them.
type GorgonProfile struct {
	source func(string) []byte
	root   string
	files  map[string]*profileFile
	vars   map[string]map[siteKey]variableSite
}

// NewGorgonProfile reads sources through source; file names may be relative to root.
func NewGorgonProfile(root string, source func(string) []byte) *GorgonProfile {
	return &GorgonProfile{source: source, root: root, files: map[string]*profileFile{}, vars: map[string]map[siteKey]variableSite{}}
}

func (p *GorgonProfile) parsed(name string) *profileFile {
	if f, ok := p.files[name]; ok {
		return f
	}
	var pf *profileFile
	if p.source != nil {
		if data := p.source(name); data != nil {
			fset := token.NewFileSet()
			if file, err := parser.ParseFile(fset, filepath.Base(name), data, parser.ParseComments); err == nil {
				pf = &profileFile{fset: fset, file: file}
			}
		}
	}
	p.files[name] = pf
	return pf
}

// Name returns the Gorgon operator for m and whether Gorgon generates such a mutant at all.
func (p *GorgonProfile) Name(m Mutant) (string, bool) {
	switch m.Operator {
	case "extreme":
		return "empty_body", p.emptyBody(m)
	case "early-return-removal":
		return "early_return_removal", false
	case "return-zero":
		return p.referenceReturn(m)
	case "zero-return":
		return p.zeroKind(m), true
	case "const-replacement", "case-swap", "invert-loopctrl":
		return GorgonOperator(m.Operator), false
	case "if-true", "if-false":
		return GorgonOperator(m.Operator), p.ifRule(m)
	case "loop-condition":
		return "for_condition_false", p.forRule(m)
	case "for-true":
		return "for_condition_true", p.forRule(m)
	case "invert-assignments", "assign-compound":
		return "assignment_operator", p.assignRule(m)
	case "error-check-removal":
		return "error_check_removal", p.errorCheckRule(m)
	case "variable-replacement":
		sites := p.variableSites(m.File)
		_, ok := sites[siteKey{m.Line, m.Column}]
		return "variable_replacement", sites == nil || ok
	}
	return GorgonOperator(m.Operator), true
}

func (p *GorgonProfile) zeroKind(m Mutant) string {
	pf := p.parsed(m.File)
	name := "zero_value_return_numeric"
	if pf == nil {
		return name
	}
	ast.Inspect(pf.file, func(n ast.Node) bool {
		r, ok := n.(*ast.ReturnStmt)
		if !ok || len(r.Results) == 0 || !at(pf, r.Pos(), &m) {
			return true
		}
		switch e := r.Results[0].(type) {
		case *ast.BasicLit:
			if e.Kind == token.STRING {
				name = "zero_value_return_string"
			}
		case *ast.Ident:
			name = "zero_value_return_bool"
		case *ast.CallExpr:
			name = "zero_value_return_error"
		}
		return false
	})
	return name
}

func (p *GorgonProfile) ifRule(m Mutant) bool {
	pf := p.parsed(m.File)
	if pf == nil {
		return true
	}
	keep := true
	ast.Inspect(pf.file, func(n ast.Node) bool {
		s, ok := n.(*ast.IfStmt)
		if !ok || s.Cond == nil || !at(pf, s.Cond.Pos(), &m) {
			return true
		}
		if s.Init != nil {
			assign, ok := s.Init.(*ast.AssignStmt)
			keep = ok && assign.Tok != token.DEFINE
		}
		keep = keep && safeCondition(s.Cond)
		return false
	})
	return keep
}

func (p *GorgonProfile) assignRule(m Mutant) bool {
	pf := p.parsed(m.File)
	if pf == nil {
		return true
	}
	keep := true
	ast.Inspect(pf.file, func(n ast.Node) bool {
		s, ok := n.(*ast.AssignStmt)
		if !ok || !at(pf, s.Pos(), &m) {
			return true
		}
		keep = assignmentSite(s)
		return false
	})
	return keep
}

func (p *GorgonProfile) errorCheckRule(m Mutant) bool {
	pf := p.parsed(m.File)
	if pf == nil {
		return true
	}
	keep := true
	ast.Inspect(pf.file, func(n ast.Node) bool {
		s, ok := n.(*ast.IfStmt)
		if !ok || !(at(pf, s.If, &m) || len(s.Body.List) > 0 && at(pf, s.Body.List[0].Pos(), &m)) {
			return true
		}
		isReturn := false
		if len(s.Body.List) == 1 {
			_, isReturn = s.Body.List[0].(*ast.ReturnStmt)
		}
		keep = isReturn && s.Else == nil && s.Init == nil
		return false
	})
	return keep
}

func (p *GorgonProfile) forRule(m Mutant) bool {
	pf := p.parsed(m.File)
	if pf == nil {
		return true
	}
	keep := true
	ast.Inspect(pf.file, func(n ast.Node) bool {
		s, ok := n.(*ast.ForStmt)
		if !ok || s.Cond == nil || (!at(pf, s.Cond.Pos(), &m) && !at(pf, s.For, &m)) {
			return true
		}
		keep = safeCondition(s.Cond)
		return false
	})
	return keep
}

func safeCondition(e ast.Expr) bool {
	switch v := e.(type) {
	case *ast.Ident, *ast.BasicLit, *ast.SelectorExpr, *ast.CallExpr:
		return true
	case *ast.ParenExpr:
		return safeCondition(v.X)
	case *ast.UnaryExpr:
		return v.Op == token.NOT && safeCondition(v.X)
	case *ast.BinaryExpr:
		switch v.Op {
		case token.EQL, token.NEQ, token.LSS, token.LEQ, token.GTR, token.GEQ, token.LAND, token.LOR:
			return safeCondition(v.X) && safeCondition(v.Y)
		}
	}
	return false
}

func (p *GorgonProfile) emptyBody(m Mutant) bool {
	pf := p.parsed(m.File)
	if pf == nil {
		return true
	}
	for _, d := range pf.file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || pf.fset.Position(fn.Pos()).Line != m.Line {
			continue
		}
		if fn.Body == nil || len(fn.Body.List) == 0 || fn.Name.Name == "init" || fn.Name.Name == "main" {
			return false
		}
		if fn.Type.Results != nil && len(fn.Type.Results.List) > 0 {
			return false
		}
		return fn.Recv == nil || exportedName(fn.Name.Name) || concreteReceiver(fn)
	}
	return false
}

func exportedName(s string) bool {
	for _, r := range s {
		return unicode.IsUpper(r)
	}
	return false
}

func concreteReceiver(fn *ast.FuncDecl) bool {
	if len(fn.Recv.List) == 0 {
		return false
	}
	switch t := fn.Recv.List[0].Type.(type) {
	case *ast.Ident:
		return t.Name != "_" && t.Name != ""
	case *ast.StarExpr:
		id, ok := t.X.(*ast.Ident)
		return ok && id.Name != "_" && id.Name != ""
	}
	return false
}

func (p *GorgonProfile) referenceReturn(m Mutant) (string, bool) {
	pf := p.parsed(m.File)
	if pf == nil {
		return "pointer_returns", true
	}
	name, keep := "", false
	for _, d := range pf.file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			ret, ok := n.(*ast.ReturnStmt)
			if !ok || len(ret.Results) == 0 {
				return true
			}
			pos := pf.fset.Position(ret.Results[0].Pos())
			if pos.Line != m.Line || pos.Column != m.Column {
				return true
			}
			name, keep = referenceShape(ret.Results[0], resultType(fn))
			return false
		})
	}
	return name, keep
}

func resultType(fn *ast.FuncDecl) string {
	if fn.Type.Results == nil || len(fn.Type.Results.List) == 0 {
		return ""
	}
	switch t := fn.Type.Results.List[0].Type.(type) {
	case *ast.ArrayType:
		if t.Len == nil {
			return "[]"
		}
	case *ast.InterfaceType:
		if t.Methods == nil || len(t.Methods.List) == 0 {
			return "interface{}"
		}
	}
	return ""
}

func referenceShape(expr ast.Expr, ret string) (string, bool) {
	switch e := expr.(type) {
	case *ast.UnaryExpr:
		return "pointer_returns", e.Op == token.AND
	case *ast.CompositeLit:
		if _, ok := e.Type.(*ast.MapType); ok {
			return "map_returns", true
		}
		return "slice_returns", strings.HasPrefix(ret, "[]")
	case *ast.CallExpr:
		if id, ok := e.Fun.(*ast.Ident); ok && id.Name == "make" && len(e.Args) > 0 {
			_, isChan := e.Args[0].(*ast.ChanType)
			return "channel_returns", isChan
		}
	case *ast.BasicLit:
		return "interface_returns", ret == "interface{}" && (e.Kind == token.STRING || e.Kind == token.CHAR || e.Kind == token.INT)
	}
	return "pointer_returns", false
}

type siteKey struct{ line, col int }

type peerVar struct {
	name, typ string
	visible   token.Pos
}

func typeString(e ast.Expr) string {
	switch t := e.(type) {
	case nil:
		return ""
	case *ast.Ident:
		return t.Name
	case *ast.StarExpr:
		return "*" + typeString(t.X)
	case *ast.ArrayType:
		if t.Len == nil {
			return "[]" + typeString(t.Elt)
		}
		if bl, ok := t.Len.(*ast.BasicLit); ok {
			return "[" + bl.Value + "]" + typeString(t.Elt)
		}
		return "[]" + typeString(t.Elt)
	case *ast.MapType:
		return "map[" + typeString(t.Key) + "]" + typeString(t.Value)
	case *ast.ChanType:
		return "chan " + typeString(t.Value)
	case *ast.FuncType:
		return "func:opaque"
	case *ast.InterfaceType:
		return "interface{}"
	case *ast.StructType:
		return "struct{}"
	case *ast.SelectorExpr:
		if id, ok := t.X.(*ast.Ident); ok {
			return id.Name + "." + t.Sel.Name
		}
		return t.Sel.Name
	case *ast.ParenExpr:
		return typeString(t.X)
	}
	return ""
}

func resolveType(e ast.Expr, types map[string]string) string {
	switch t := e.(type) {
	case nil:
		return ""
	case *ast.Ident:
		if typ, ok := types[t.Name]; ok {
			return typ
		}
		if t.Name == "true" || t.Name == "false" {
			return "bool"
		}
		return ""
	case *ast.BasicLit:
		switch t.Kind {
		case token.INT:
			return "int"
		case token.FLOAT:
			return "float64"
		case token.STRING:
			return "string"
		case token.CHAR:
			return "rune"
		}
		return ""
	case *ast.UnaryExpr:
		if t.Op == token.NOT {
			return "bool"
		}
		return resolveType(t.X, types)
	case *ast.BinaryExpr:
		switch t.Op {
		case token.EQL, token.NEQ, token.LSS, token.LEQ, token.GTR, token.GEQ, token.LAND, token.LOR:
			return "bool"
		}
		if x := resolveType(t.X, types); x != "" {
			return x
		}
		return resolveType(t.Y, types)
	case *ast.CallExpr:
		return ""
	case *ast.ParenExpr:
		return resolveType(t.X, types)
	case *ast.StarExpr:
		if inner := resolveType(t.X, types); inner != "" {
			return "*" + inner
		}
		return ""
	}
	return typeString(e)
}

func collectVars(fn *ast.FuncDecl) ([]peerVar, map[string]string) {
	var vars []peerVar
	add := func(fl *ast.FieldList) {
		if fl == nil {
			return
		}
		for _, f := range fl.List {
			typ := typeString(f.Type)
			for _, n := range f.Names {
				if n.Name != "_" {
					vars = append(vars, peerVar{name: n.Name, typ: typ})
				}
			}
		}
	}
	add(fn.Type.Params)
	add(fn.Type.Results)
	types := map[string]string{}
	for _, v := range vars {
		if v.typ != "" {
			types[v.name] = v.typ
		}
	}
	if fn.Body == nil {
		return vars, types
	}
	for _, st := range fn.Body.List {
		switch s := st.(type) {
		case *ast.AssignStmt:
			if s.Tok != token.DEFINE {
				continue
			}
			for i, lhs := range s.Lhs {
				id, ok := lhs.(*ast.Ident)
				if !ok || id.Name == "_" {
					continue
				}
				var rhs ast.Expr
				if i < len(s.Rhs) {
					rhs = s.Rhs[i]
				}
				typ := resolveType(rhs, types)
				if typ != "" {
					types[id.Name] = typ
				}
				vars = append(vars, peerVar{name: id.Name, typ: typ, visible: s.End()})
			}
		case *ast.DeclStmt:
			gen, ok := s.Decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.VAR {
				continue
			}
			for _, spec := range gen.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				declared := ""
				if vs.Type != nil {
					declared = typeString(vs.Type)
				}
				for i, n := range vs.Names {
					if n.Name == "_" {
						continue
					}
					typ := declared
					if typ == "" && i < len(vs.Values) {
						typ = resolveType(vs.Values[i], types)
					}
					if typ != "" {
						types[n.Name] = typ
					}
					vars = append(vars, peerVar{name: n.Name, typ: typ, visible: vs.End()})
				}
			}
		}
	}
	return vars, types
}

func compatibleType(a, b string) bool {
	return a != "" && b != "" && a != "func:opaque" && b != "func:opaque" && a != "interface{}" && b != "interface{}" && a == b
}

func excludedParent(id *ast.Ident, parent ast.Node) bool {
	switch p := parent.(type) {
	case *ast.IncDecStmt:
		return true
	case *ast.SelectorExpr:
		return p.Sel == id
	case *ast.KeyValueExpr:
		return p.Key == id
	case *ast.AssignStmt:
		for _, l := range p.Lhs {
			if l == id {
				return true
			}
		}
	case *ast.RangeStmt:
		return p.Key == id || p.Value == id
	case *ast.TypeAssertExpr:
		return p.Type == id
	case *ast.CallExpr:
		return p.Fun == id
	case *ast.CompositeLit:
		return p.Type == id
	}
	return false
}

type variableSite struct {
	decl     bool
	late     bool
	name     string
	repl     string
	function string
}

func (p *GorgonProfile) variableSites(name string) map[siteKey]variableSite {
	pf := p.parsed(name)
	if pf == nil {
		return nil
	}
	if sites, ok := p.vars[name]; ok {
		return sites
	}
	sites := map[siteKey]variableSite{}
	for _, d := range pf.file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok {
			continue
		}
		vars, types := collectVars(fn)
		var stack []ast.Node
		ast.Inspect(fn, func(n ast.Node) bool {
			if n == nil {
				stack = stack[:len(stack)-1]
				return true
			}
			var parent ast.Node
			if len(stack) > 0 {
				parent = stack[len(stack)-1]
			}
			stack = append(stack, n)
			id, ok := n.(*ast.Ident)
			if !ok || id.Name == "_" || excludedParent(id, parent) {
				return true
			}
			typ, ok := types[id.Name]
			if !ok || typ == "" {
				return true
			}
			for _, v := range vars {
				if v.name != id.Name && compatibleType(v.typ, typ) {
					pos := pf.fset.Position(id.Pos())
					_, isField := parent.(*ast.Field)
					_, isSpec := parent.(*ast.ValueSpec)
					sites[siteKey{pos.Line, pos.Column}] = variableSite{decl: isField || isSpec, late: v.visible > id.Pos(), name: id.Name, repl: v.name, function: fn.Name.Name}
					break
				}
			}
			return true
		})
	}
	p.vars[name] = sites
	return sites
}

// MissingVariableSites lists the variable sites Gorgon mutates that no native mutant covers.
// A renamed declaration collides with the variable it takes the name of, and a use renamed to a variable declared further down is undefined, so neither compiles; a missing use is reported survived.
func (p *GorgonProfile) MissingVariableSites(have []Mutant) []Mutant {
	seen := map[string]map[siteKey]bool{}
	files := map[string]bool{}
	for _, m := range have {
		if m.Operator == "variable-replacement" {
			files[m.File] = true
			if seen[m.File] == nil {
				seen[m.File] = map[siteKey]bool{}
			}
			seen[m.File][siteKey{m.Line, m.Column}] = true
		}
	}
	var names []string
	for f := range files {
		names = append(names, f)
	}
	sort.Strings(names)
	var out []Mutant
	for _, f := range names {
		sites := p.variableSites(f)
		var keys []siteKey
		for k := range sites {
			if !seen[f][k] {
				keys = append(keys, k)
			}
		}
		sort.Slice(keys, func(i, j int) bool {
			if keys[i].line != keys[j].line {
				return keys[i].line < keys[j].line
			}
			return keys[i].col < keys[j].col
		})
		for _, k := range keys {
			out = append(out, Mutant{File: f, Function: sites[k].function, Operator: "variable-replacement", Line: k.line, Column: k.col, EndLine: k.line, EndColumn: k.col + len(sites[k].name), Original: sites[k].name, Replacement: sites[k].repl, Status: variableStatus(sites[k])})
		}
	}
	return out
}

func variableStatus(s variableSite) Status {
	if s.decl || s.late {
		return NotViable
	}
	return Lived
}

// MissingUnviableSites lists the switch defaults, arithmetic operators and assignments Gorgon mutates that we cannot build; its own compile step rejects them, so they count as compile errors.
func (p *GorgonProfile) MissingUnviableSites(have []Mutant) []Mutant {
	seen := map[string]bool{}
	files := map[string]bool{}
	kinds := map[string]bool{}
	for _, m := range have {
		files[m.File] = true
		kinds[m.Type] = true
		seen[fmt.Sprintf("%s:%d:%d:%s", m.File, m.Line, m.Column, m.Type)] = true
	}
	var names []string
	for f := range files {
		names = append(names, f)
	}
	sort.Strings(names)
	var out []Mutant
	for _, f := range names {
		pf := p.parsed(f)
		if pf == nil {
			continue
		}
		add := func(kind string, pos token.Pos, original string) {
			at := pf.fset.Position(pos)
			if !kinds[kind] || seen[fmt.Sprintf("%s:%d:%d:%s", f, at.Line, at.Column, kind)] {
				return
			}
			out = append(out, Mutant{File: f, Operator: kind, Type: kind, Line: at.Line, Column: at.Column, EndLine: at.Line, EndColumn: at.Column + len(original), Original: original, Status: NotViable})
		}
		for _, d := range pf.file.Decls {
			gen, ok := d.(*ast.GenDecl)
			if !ok || gen.Tok != token.CONST {
				continue
			}
			ast.Inspect(gen, func(n ast.Node) bool {
				switch v := n.(type) {
				case *ast.BinaryExpr:
					switch v.Op {
					case token.REM, token.AND, token.OR, token.SHL, token.SHR:
						add("binary_math", v.OpPos, v.Op.String())
					}
				case *ast.UnaryExpr:
					if v.Op == token.SUB || v.Op == token.ADD {
						add("sign_toggle", v.OpPos, v.Op.String())
					}
				}
				return true
			})
		}
		ast.Inspect(pf.file, func(n ast.Node) bool {
			switch v := n.(type) {
			case *ast.CaseClause:
				if v.List == nil {
					add("switch_remove_default", v.Case, "default")
				}
			case *ast.BinaryExpr:
				switch v.Op {
				case token.ADD:
					if !stringLiteral(v.X) && !stringLiteral(v.Y) {
						add("arithmetic_flip", v.OpPos, "+")
					}
				case token.SUB, token.MUL, token.QUO:
					add("arithmetic_flip", v.OpPos, v.Op.String())
				}
			case *ast.AssignStmt:
				if assignmentSite(v) {
					add("assignment_operator", v.TokPos, v.Tok.String())
				}
			}
			return true
		})
	}
	return out
}

func stringLiteral(e ast.Expr) bool {
	l, ok := e.(*ast.BasicLit)
	return ok && l.Kind == token.STRING
}

func assignmentSite(a *ast.AssignStmt) bool {
	if len(a.Lhs) != 1 || len(a.Rhs) != 1 {
		return false
	}
	switch a.Tok {
	case token.ADD_ASSIGN, token.SUB_ASSIGN, token.MUL_ASSIGN, token.QUO_ASSIGN:
		return true
	case token.ASSIGN:
		switch r := a.Rhs[0].(type) {
		case *ast.BasicLit:
			return r.Kind == token.INT || r.Kind == token.FLOAT
		case *ast.Ident:
			return r.Name != "true" && r.Name != "false" && r.Name != "nil"
		case *ast.BinaryExpr, *ast.CallExpr, *ast.UnaryExpr:
			return true
		}
	}
	return false
}

// Relocate moves m to the position Gorgon reports for the same site: the if statement for a forced condition, the operator for an assignment.
func (p *GorgonProfile) Relocate(m *Mutant) {
	switch m.Operator {
	case "if-true", "if-false", "invert-assignments", "assign-compound", "loop-condition", "extreme", "return-zero":
	default:
		return
	}
	pf := p.parsed(m.File)
	if pf == nil {
		return
	}
	ast.Inspect(pf.file, func(n ast.Node) bool {
		switch s := n.(type) {
		case *ast.FuncDecl:
			if m.Operator == "extreme" && pf.fset.Position(s.Pos()).Line == m.Line {
				m.Column = pf.fset.Position(s.Pos()).Column
				return false
			}
		case *ast.ForStmt:
			if m.Operator == "loop-condition" && s.Cond != nil && at(pf, s.Cond.Pos(), m) {
				pos := pf.fset.Position(s.For)
				m.Line, m.Column = pos.Line, pos.Column
				return false
			}
		case *ast.IfStmt:
			if (m.Operator == "if-true" || m.Operator == "if-false") && s.Cond != nil && at(pf, s.Cond.Pos(), m) {
				pos := pf.fset.Position(s.If)
				m.Line, m.Column = pos.Line, pos.Column
				return false
			}
		case *ast.ReturnStmt:
			if m.Operator == "return-zero" && len(s.Results) > 0 && at(pf, s.Results[0].Pos(), m) {
				pos := pf.fset.Position(s.Return)
				m.Line, m.Column = pos.Line, pos.Column
				return false
			}
		case *ast.AssignStmt:
			if (m.Operator == "invert-assignments" || m.Operator == "assign-compound") && at(pf, s.Pos(), m) {
				pos := pf.fset.Position(s.TokPos)
				m.Line, m.Column = pos.Line, pos.Column
				return false
			}
		}
		return true
	})
}

func at(pf *profileFile, pos token.Pos, m *Mutant) bool {
	p := pf.fset.Position(pos)
	return p.Line == m.Line && p.Column == m.Column
}
