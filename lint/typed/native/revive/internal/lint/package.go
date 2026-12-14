package lint

import (
	"errors"
	"go/ast"
	"go/token"
	"go/types"
	"go/version"
	"sync"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/astutils"
	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/typeparams"
)

// Go versions that rules compare the package against.
const (
	Go111 = "1.11"
	Go115 = "1.15"
	Go118 = "1.18"
	Go121 = "1.21"
	Go122 = "1.22"
	Go124 = "1.24"
	Go125 = "1.25"
	Go126 = "1.26"
)

// Package is the package of a pass: its files, types and Go version.
type Package struct {
	CommentsChecked bool
	MethodNames     map[string]map[string]MethodName
	Fset            *token.FileSet
	files           map[string]*File
	goVersion       string
	std             stdImporter
	typesOnce       sync.Once
	typesPkg        *types.Package
	typesInfo       *types.Info
	sortable        map[string]bool
	mainOnce        sync.Once
	main            bool
}

type stdImporter map[string]*types.Package

func (s stdImporter) Import(path string) (*types.Package, error) {
	if pkg, ok := s[path]; ok {
		return pkg, nil
	}
	return nil, errors.New("could not import " + path)
}

// NewPackage shares the syntax and standard library types of the analysis pass.
func NewPackage(fset *token.FileSet, std map[string]*types.Package, goVersion string) *Package {
	return &Package{Fset: fset, files: map[string]*File{}, std: std, goVersion: goVersion}
}

// Files returns the files of the package by name.
func (p *Package) Files() map[string]*File { return p.files }

// IsMain reports whether a file of the package is in package main.
func (p *Package) IsMain() bool {
	p.mainOnce.Do(func() {
		for _, f := range p.files {
			if f.isMain() {
				p.main = true
				return
			}
		}
	})
	return p.main
}

func (p *Package) typeCheck() {
	files := make([]*ast.File, 0, len(p.files))
	for _, f := range p.files {
		files = append(files, f.AST)
	}
	p.typesInfo = &types.Info{
		Types:  map[ast.Expr]types.TypeAndValue{},
		Defs:   map[*ast.Ident]types.Object{},
		Uses:   map[*ast.Ident]types.Object{},
		Scopes: map[ast.Node]*types.Scope{},
	}
	if len(files) == 0 {
		return
	}
	config := types.Config{Error: func(error) {}, Importer: p.std}
	defer func() {
		if recover() != nil {
			p.typesPkg = nil
		}
	}()
	p.typesPkg, _ = config.Check(files[0].Name.Name, p.Fset, files, p.typesInfo)
}

// TypesPkg returns the types of the package.
func (p *Package) TypesPkg() *types.Package {
	p.typesOnce.Do(p.typeCheck)
	return p.typesPkg
}

// TypesInfo returns the partial type information of the package.
func (p *Package) TypesInfo() *types.Info {
	p.typesOnce.Do(p.typeCheck)
	return p.typesInfo
}

// Sortable returns the types of the package that implement sort.Interface.
func (p *Package) Sortable() map[string]bool { return p.sortable }

// TypeOf returns the type of expr, or nil without type information.
func (p *Package) TypeOf(expr ast.Expr) types.Type {
	return p.TypesInfo().TypeOf(expr)
}

// IsAtLeastGoVersion reports whether the package Go version is v or higher.
func (p *Package) IsAtLeastGoVersion(v string) bool {
	return version.Compare("go"+p.goVersion, "go"+v) >= 0
}

type sortableMethodsFlags int

const (
	bfLen sortableMethodsFlags = 1 << iota
	bfLess
	bfSwap
)

// ScanSortable records the types that have Len, Less and Swap methods.
func (p *Package) ScanSortable() {
	flags := map[string]sortableMethodsFlags{}
	for _, f := range p.files {
		for _, decl := range f.AST.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || len(fn.Recv.List) == 0 {
				continue
			}
			flags[typeparams.ReceiverType(fn)] |= sortableFlag(fn)
		}
	}
	p.sortable = make(map[string]bool, len(flags))
	for typ, ms := range flags {
		if ms == bfLen|bfLess|bfSwap {
			p.sortable[typ] = true
		}
	}
}

func sortableFlag(fn *ast.FuncDecl) sortableMethodsFlags {
	switch {
	case astutils.FuncSignatureIs(fn, "Len", []string{}, []string{"int"}):
		return bfLen
	case astutils.FuncSignatureIs(fn, "Less", []string{"int", "int"}, []string{"bool"}):
		return bfLess
	case astutils.FuncSignatureIs(fn, "Swap", []string{"int", "int"}, []string{}):
		return bfSwap
	}
	return 0
}

// GoVersion returns the package's target Go version without the go prefix.
func (p *Package) GoVersion() string { return p.goVersion }

// MethodName records a declaration's original spelling and file for case-insensitive name checks.
type MethodName struct{ File, Name string }
