package engine

import (
	"errors"
	"fmt"
	"go/ast"
	"go/constant"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"path"
	"sort"
	"strconv"
	"sync"
)

// Typed is a parsed package with type information; imports resolve to empty packages unless an importer was given.
type Typed struct {
	Fset   *token.FileSet
	Files  map[string]*ast.File
	Info   *types.Info
	Pkg    *types.Package
	Errs   []string
	Issues []Issue

	mu    sync.Mutex
	names map[string]map[string]string
}

// Issue is one type error with the file and byte offset it was reported at.
type Issue struct {
	Msg    string
	File   string
	Offset int
}

type blindImporter struct{}

func (blindImporter) Import(importPath string) (*types.Package, error) {
	pkg := types.NewPackage(importPath, path.Base(importPath))
	pkg.MarkComplete()
	return pkg, nil
}

// NewExportImporter returns an importer that reads compiler export data from the files exports maps import paths to.
func NewExportImporter(fset *token.FileSet, exports map[string]string) types.Importer {
	lookup := func(importPath string) (io.ReadCloser, error) {
		file, ok := exports[importPath]
		if !ok || file == "" {
			return nil, fmt.Errorf("no export data for %s", importPath)
		}
		return os.Open(file)
	}
	return importer.ForCompiler(fset, "gc", lookup)
}

// TypeCheck parses srcs and type-checks them as package pkgName, ignoring errors from unresolved imports.
func TypeCheck(pkgName string, srcs map[string][]byte) (*Typed, error) {
	return TypeCheckWith(token.NewFileSet(), blindImporter{}, pkgName, srcs)
}

// TypeCheckWith is TypeCheck with the file set and importer to use; errors are kept in Errs.
func TypeCheckWith(fset *token.FileSet, imp types.Importer, pkgName string, srcs map[string][]byte) (*Typed, error) {
	t := &Typed{
		Fset:  fset,
		Files: map[string]*ast.File{},
		Info: &types.Info{
			Types: map[ast.Expr]types.TypeAndValue{},
			Defs:  map[*ast.Ident]types.Object{},
			Uses:  map[*ast.Ident]types.Object{},
		},
	}
	names := make([]string, 0, len(srcs))
	for name := range srcs {
		names = append(names, name)
	}
	sort.Strings(names)
	var list []*ast.File
	for _, name := range names {
		file, err := parser.ParseFile(t.Fset, name, srcs[name], parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", name, err)
		}
		t.Files[name] = file
		list = append(list, file)
	}
	_, blind := imp.(blindImporter)
	conf := types.Config{
		Importer:                 imp,
		Error:                    t.record,
		FakeImportC:              true,
		DisableUnusedImportCheck: blind,
	}
	t.Pkg, _ = conf.Check(pkgName, t.Fset, list, t.Info)
	return t, nil
}

func (t *Typed) record(err error) {
	var typeErr types.Error
	if !errors.As(err, &typeErr) {
		t.Errs = append(t.Errs, err.Error())
		return
	}
	t.Errs = append(t.Errs, typeErr.Msg)
	pos := t.Fset.Position(typeErr.Pos)
	t.Issues = append(t.Issues, Issue{Msg: typeErr.Msg, File: pos.Filename, Offset: pos.Offset})
}

func (t *Typed) basic(e ast.Expr) *types.Basic {
	tv, ok := t.Info.Types[e]
	if !ok || tv.Type == nil {
		return nil
	}
	b, _ := tv.Type.Underlying().(*types.Basic)
	return b
}

func (t *Typed) numeric(e ast.Expr) bool {
	b := t.basic(e)
	return b != nil && b.Info()&types.IsNumeric != 0
}

func (t *Typed) typedNumeric(e ast.Expr) bool {
	b := t.basic(e)
	return b != nil && b.Info()&types.IsNumeric != 0 && b.Info()&types.IsUntyped == 0
}

func (t *Typed) constant(e ast.Expr) bool {
	return t.Info.Types[e].Value != nil
}

func (t *Typed) constZero(e ast.Expr) bool {
	v := t.Info.Types[e].Value
	return v != nil && v.Kind() != constant.Unknown && constant.Sign(constant.ToComplex(v)) == 0
}

// ArithType returns the spelled type of an arithmetic expression of file when its operands share one numeric type.
func (t *Typed) ArithType(file string, b *ast.BinaryExpr) (string, bool) {
	if t == nil || t.Pkg == nil || !t.typedNumeric(b) || !t.numeric(b.X) || !t.numeric(b.Y) {
		return "", false
	}
	if b.Op == token.MUL && t.constZero(b.Y) {
		return "", false
	}
	result, ok := t.Info.Types[b]
	if !ok || result.Type == nil || !t.operandFits(result.Type, b.X) || !t.operandFits(result.Type, b.Y) {
		return "", false
	}
	return t.Spell(file, result.Type)
}

func (t *Typed) operandFits(result types.Type, e ast.Expr) bool {
	typ := t.typeOf(e)
	if types.Identical(result, typ) {
		return true
	}
	b, ok := typ.(*types.Basic)
	return ok && b.Info()&types.IsUntyped != 0 && t.constant(e)
}

func (t *Typed) typeOf(e ast.Expr) types.Type {
	tv, ok := t.Info.Types[e]
	if !ok {
		return nil
	}
	return tv.Type
}

// Spell writes typ as source text valid in file, reporting false when it has no such spelling there.
func (t *Typed) Spell(file string, typ types.Type) (string, bool) {
	if t == nil || t.Pkg == nil || typ == nil || !t.spellable(typ) {
		return "", false
	}
	names := t.importNames(file)
	ok := true
	text := types.TypeString(typ, func(p *types.Package) string {
		if p == t.Pkg {
			return ""
		}
		name, found := names[p.Path()]
		ok = ok && found
		return name
	})
	return text, ok
}

func (t *Typed) spellable(typ types.Type) bool {
	switch v := types.Unalias(typ).(type) {
	case *types.Basic:
		return v.Info()&types.IsUntyped == 0 && v.Kind() != types.UnsafePointer && v.Kind() != types.Invalid
	case *types.Named:
		return t.spellableNamed(v)
	case *types.Pointer:
		return t.spellable(v.Elem())
	case *types.Slice:
		return t.spellable(v.Elem())
	case *types.Array:
		return t.spellable(v.Elem())
	case *types.Map:
		return t.spellable(v.Key()) && t.spellable(v.Elem())
	}
	return false
}

func (t *Typed) spellableNamed(v *types.Named) bool {
	obj := v.Obj()
	if v.TypeParams().Len() != 0 || v.TypeArgs().Len() != 0 {
		return false
	}
	switch {
	case obj.Pkg() == nil:
		return true
	case obj.Pkg() == t.Pkg:
		return obj.Parent() == t.Pkg.Scope()
	}
	return obj.Exported() && obj.Parent() == obj.Pkg().Scope()
}

func (t *Typed) importNames(file string) map[string]string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if names, ok := t.names[file]; ok {
		return names
	}
	if t.names == nil {
		t.names = map[string]map[string]string{}
	}
	names := map[string]string{}
	t.names[file] = names
	f := t.Files[file]
	if f == nil {
		return names
	}
	actual := map[string]string{}
	for _, imp := range t.Pkg.Imports() {
		actual[imp.Path()] = imp.Name()
	}
	for _, spec := range f.Imports {
		importPath, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		name := actual[importPath]
		if spec.Name != nil {
			name = spec.Name.Name
		}
		if name != "" && name != "_" && name != "." {
			names[importPath] = name
		}
	}
	return names
}

// TypeOf returns the type go/types recorded for e, or nil.
func (t *Typed) TypeOf(e ast.Expr) types.Type {
	if t == nil || t.Info == nil {
		return nil
	}
	return t.typeOf(e)
}

// ConstValue returns the constant value of e, or nil when e is not constant.
func (t *Typed) ConstValue(e ast.Expr) constant.Value {
	if t == nil || t.Info == nil {
		return nil
	}
	return t.Info.Types[e].Value
}

// IsNumeric reports whether e is a numeric expression.
func (t *Typed) IsNumeric(e ast.Expr) bool {
	return t != nil && t.Info != nil && t.numeric(e)
}

// IsAddable reports whether e has a numeric or string type, so += applies to it.
func (t *Typed) IsAddable(e ast.Expr) bool {
	typ := t.TypeOf(e)
	if t == nil || t.Info == nil || typ == nil {
		return false
	}
	basic, ok := types.Unalias(typ).Underlying().(*types.Basic)
	return ok && basic.Info()&(types.IsNumeric|types.IsString) != 0 && basic.Info()&types.IsUntyped == 0
}

// IsZero reports whether e is a constant equal to zero.
func (t *Typed) IsZero(e ast.Expr) bool {
	return t != nil && t.Info != nil && t.constZero(e)
}

// IsError reports whether e has the predeclared error type.
func (t *Typed) IsError(e ast.Expr) bool {
	typ := t.TypeOf(e)
	return typ != nil && types.Identical(typ, types.Universe.Lookup("error").Type())
}

// Replacement finds another local variable of identical type that is visible at id, returning its name and the spelled type.
func (t *Typed) Replacement(file string, id *ast.Ident) (string, string, bool) {
	if t == nil || t.Pkg == nil || t.Info == nil {
		return "", "", false
	}
	v, ok := t.Info.Uses[id].(*types.Var)
	if !ok || v.IsField() || v.Parent() == nil || v.Parent() == t.Pkg.Scope() {
		return "", "", false
	}
	spelled, ok := t.Spell(file, v.Type())
	if !ok {
		return "", "", false
	}
	best := ""
	var bestPos token.Pos
	for s := t.Pkg.Scope().Innermost(id.Pos()); s != nil && s != t.Pkg.Scope(); s = s.Parent() {
		for _, name := range s.Names() {
			cand, ok := s.Lookup(name).(*types.Var)
			if !ok || cand == v || cand.IsField() || name == "_" || name == id.Name {
				continue
			}
			if _, seen := s.LookupParent(name, id.Pos()); seen != types.Object(cand) {
				continue
			}
			if !types.Identical(cand.Type(), v.Type()) {
				continue
			}
			if best == "" || cand.Pos() < bestPos {
				best, bestPos = name, cand.Pos()
			}
		}
	}
	return best, spelled, best != ""
}
