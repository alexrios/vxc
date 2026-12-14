package mutate

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"strconv"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/engine"
)

var generatedLine = regexp.MustCompile(`^// Code generated .* DO NOT EDIT\.$`)

type site struct {
	ID          int
	Function    string
	File        string
	Line        int
	EndLine     int
	At          int
	Col         int
	Key         string
	Operator    string
	Original    string
	Replacement string
}

type rewritten struct {
	Src    []byte
	Sites  []site
	Others []string
	Arid   int
	orig   []byte
	edits  []engine.Edit
	spans  []engine.Span
}

type rewriteConfig struct {
	ops   engine.OpSet
	typed *engine.Typed
	arid  bool
}

func (c rewriteConfig) collect(file string, sig *ast.FuncType) engine.Config {
	cfg := engine.Config{Ops: c.ops, Typed: c.typed, File: file, Signature: sig}
	if c.arid {
		cfg.Skip = aridStmt
	}
	return cfg
}

func applyEdits(src []byte, edits []engine.Edit) ([]byte, []engine.Span) {
	if len(edits) == 0 {
		return nil, nil
	}
	return engine.ApplyEditsSpans(src, edits)
}

func parseSource(name string, src []byte, cfg rewriteConfig) (*token.FileSet, *ast.File, error) {
	if cfg.typed != nil {
		if file, ok := cfg.typed.Files[name]; ok {
			return cfg.typed.Fset, file, nil
		}
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, nil, fmt.Errorf("parse %s: %w", name, err)
	}
	return fset, file, nil
}

type unit struct {
	importPath string
	file       string
	recv       string
	name       string
	label      string
	decl       []byte
	src        []byte
	declStart  int
	sig        *ast.FuncType
	body       *ast.BlockStmt
	fn         *ast.FuncDecl
	line       int
	endLine    int
}

func funcUnit(importPath, file string, fset *token.FileSet, src []byte, fn *ast.FuncDecl) unit {
	recv := ""
	if fn.Recv != nil && len(fn.Recv.List) > 0 {
		recv, _ = engine.PrintExpr(fset, fn.Recv.List[0].Type)
	}
	return unit{
		importPath: importPath, file: file, recv: recv, name: fn.Name.Name, label: engine.FuncName(fset, fn),
		decl: declSource(fset, src, fn), src: src, declStart: fset.Position(fn.Pos()).Offset, sig: fn.Type, body: fn.Body, fn: fn,
		line: fset.Position(fn.Pos()).Line, endLine: fset.Position(fn.Body.End()).Line,
	}
}

func varUnits(importPath, file string, fset *token.FileSet, src []byte, decl *ast.GenDecl) []unit {
	var units []unit
	for _, spec := range decl.Specs {
		vs, ok := spec.(*ast.ValueSpec)
		if !ok || len(vs.Names) == 0 {
			continue
		}
		for _, value := range vs.Values {
			for _, lit := range outerFuncLits(value) {
				units = append(units, unit{
					importPath: importPath, file: file, name: vs.Names[0].Name, label: vs.Names[0].Name,
					decl: declSource(fset, src, vs), src: src, declStart: fset.Position(vs.Pos()).Offset, sig: lit.Type, body: lit.Body,
					line: fset.Position(lit.Pos()).Line, endLine: fset.Position(lit.Body.End()).Line,
				})
			}
		}
	}
	return units
}

func outerFuncLits(e ast.Expr) []*ast.FuncLit {
	var lits []*ast.FuncLit
	ast.Inspect(e, func(n ast.Node) bool {
		lit, ok := n.(*ast.FuncLit)
		if ok {
			lits = append(lits, lit)
		}
		return !ok
	})
	return lits
}

func rewriteSource(importPath, name string, src []byte, firstID int, cfg rewriteConfig) (rewritten, error) {
	fset, file, err := parseSource(name, src, cfg)
	if err != nil {
		return rewritten{}, err
	}
	if isGenerated(file) {
		return rewritten{Others: []string{digestOf(src)}}, nil
	}
	var sites []site
	var edits []engine.Edit
	var others []string
	arid := 0
	for _, decl := range file.Decls {
		units, extreme := declUnits(importPath, name, fset, src, decl, file.Name.Name, cfg)
		declSites := 0
		for _, u := range units {
			uSites, uEdits, uArid := unitSites(u, fset, src, firstID+len(sites), extreme, cfg)
			arid += uArid
			declSites += len(uSites)
			sites, edits = append(sites, uSites...), append(edits, uEdits...)
		}
		if declSites == 0 {
			others = append(others, digestOf(declSource(fset, src, decl)))
		}
	}
	rw := rewritten{Sites: sites, Others: others, Arid: arid, orig: src, edits: edits}
	rw.Src, rw.spans = applyEdits(src, edits)
	return rw, nil
}

func declUnits(importPath, name string, fset *token.FileSet, src []byte, decl ast.Decl, pkgName string, cfg rewriteConfig) ([]unit, bool) {
	switch d := decl.(type) {
	case *ast.FuncDecl:
		if !exprMutable(d, pkgName) || (!cfg.ops[engine.Extreme] || !mutable(d, pkgName)) && !cfg.ops.Expression() {
			return nil, false
		}
		return []unit{funcUnit(importPath, name, fset, src, d)}, mutable(d, pkgName)
	case *ast.GenDecl:
		if d.Tok == token.VAR && cfg.ops.Extended() {
			return varUnits(importPath, name, fset, src, d), false
		}
	}
	return nil, false
}

func unitSites(u unit, fset *token.FileSet, src []byte, firstID int, extreme bool, cfg rewriteConfig) ([]site, []engine.Edit, int) {
	var sites []site
	var edits []engine.Edit
	if cfg.arid && u.fn != nil && aridFunc(u.fn) {
		all, _, _ := unitSites(u, fset, src, firstID, extreme, rewriteConfig{ops: cfg.ops, typed: cfg.typed})
		return nil, nil, len(all)
	}
	base := site{Function: u.label, File: u.file, Line: u.line, EndLine: u.endLine}
	if cfg.ops[engine.Extreme] && extreme && u.fn != nil {
		if edit, ok := engine.ExtremeEdit(fset, u.fn, firstID); ok {
			s := base
			s.ID, s.At, s.Key, s.Operator = firstID, base.Line, mutantKey(u), engine.Extreme
			sites = append(sites, s)
			edits = append(edits, edit)
		}
	}
	if !cfg.ops.Expression() {
		return sites, edits, 0
	}
	exprs, skipped := engine.Collect(fset, src, u.body, cfg.collect(u.file, u.sig))
	for _, es := range exprs {
		s := base
		s.ID = firstID + len(sites)
		s.At, s.Col, s.Operator, s.Original, s.Replacement = es.Line, es.Col, es.Operator, es.Original, es.Replacement
		s.Key = exprKey(u, es.Operator, es.Variant, es.Start-u.declStart, es.End-u.declStart)
		sites = append(sites, s)
		for _, pc := range es.Placements() {
			edits = append(edits, engine.Edit{Start: pc.Start, End: pc.End, Rank: engine.Rank(es.Operator), ID: s.ID, Wrap: pc.Wrap})
		}
	}
	return sites, edits, skipped
}

func declSource(fset *token.FileSet, src []byte, node ast.Node) []byte {
	return src[fset.Position(node.Pos()).Offset:fset.Position(node.End()).Offset]
}

func digestOf(parts ...any) string {
	h := sha256.New()
	for _, part := range parts {
		switch v := part.(type) {
		case string:
			h.Write([]byte(v))
		case []byte:
			h.Write(v)
		}
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

func mutantKey(u unit) string {
	return digestOf(u.importPath, u.recv, u.name, u.decl)[:16]
}

func exprKey(u unit, operator, variant string, start, end int) string {
	if variant != "" {
		operator += "#" + variant
	}
	return digestOf(u.importPath, u.recv, u.name, u.decl, operator, strconv.Itoa(start), strconv.Itoa(end))[:16]
}

func isGenerated(file *ast.File) bool {
	for _, group := range file.Comments {
		if group.Pos() > file.Package {
			return false
		}
		for _, c := range group.List {
			if generatedLine.MatchString(c.Text) {
				return true
			}
		}
	}
	return false
}

func exprMutable(fn *ast.FuncDecl, pkgName string) bool {
	if fn.Body == nil || len(fn.Body.List) == 0 {
		return false
	}
	return fn.Recv != nil || pkgName != "main" || fn.Name.Name != "main"
}

func mutable(fn *ast.FuncDecl, pkgName string) bool {
	if fn.Body == nil || len(fn.Body.List) == 0 {
		return false
	}
	if fn.Recv != nil {
		return true
	}
	if fn.Name.Name == "init" {
		return false
	}
	return pkgName != "main" || fn.Name.Name != "main"
}

func quoteNames(names []string) string {
	quoted := make([]string, len(names))
	for i, n := range names {
		quoted[i] = regexp.QuoteMeta(n)
	}
	return "^(" + strings.Join(quoted, "|") + ")$"
}
