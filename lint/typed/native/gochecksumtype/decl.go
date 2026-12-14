package gochecksumtype

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

type sumTypeDecl struct {
	TypeName string
	Pos      token.Pos
	Location string
}

type sumTypeDef struct {
	Decl     sumTypeDecl
	Ty       *types.Interface
	Variants []types.Object
}

type unsealedError struct {
	Decl sumTypeDecl
}

func (e unsealedError) Pos() token.Pos { return e.Decl.Pos }

func (e unsealedError) Error() string {
	return fmt.Sprintf(
		"interface '%s' is not sealed "+
			"(sealing requires at least one unexported method)",
		e.Decl.TypeName)
}

type notFoundError struct {
	Decl sumTypeDecl
}

func (e notFoundError) Pos() token.Pos { return e.Decl.Pos }

func (e notFoundError) Error() string {
	return fmt.Sprintf("type '%s' is not defined", e.Decl.TypeName)
}

type notInterfaceError struct {
	Decl sumTypeDecl
}

func (e notInterfaceError) Pos() token.Pos { return e.Decl.Pos }

func (e notInterfaceError) Error() string {
	return fmt.Sprintf("type '%s' is not an interface", e.Decl.TypeName)
}

func findSumTypeDecls(fset *token.FileSet, files []*ast.File) ([]sumTypeDecl, error) {
	var decls []sumTypeDecl
	var retErr error
	for _, file := range files {
		ast.Inspect(file, func(node ast.Node) bool {
			if node == nil {
				return true
			}
			decl, ok := node.(*ast.GenDecl)
			if !ok || decl.Doc == nil {
				return true
			}
			var tspec *ast.TypeSpec
			for _, spec := range decl.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok {
					continue
				}
				tspec = ts
			}
			for _, line := range decl.Doc.List {
				if !strings.HasPrefix(line.Text, "//sumtype:decl") {
					continue
				}
				if tspec == nil {
					retErr = notFoundError{Decl: sumTypeDecl{
						TypeName: "",
						Pos:      decl.Pos(),
						Location: fset.Position(decl.Pos()).String(),
					}}
					return false
				}
				pos := tspec.Pos()
				decls = append(decls, sumTypeDecl{
					TypeName: tspec.Name.Name,
					Pos:      pos,
					Location: fset.Position(pos).String(),
				})
				break
			}
			return true
		})
	}
	return decls, retErr
}

func findSumTypeDefs(pass *analysis.Pass, decls []sumTypeDecl) ([]sumTypeDef, []error) {
	defs := make([]sumTypeDef, 0, len(decls))
	errs := make([]error, 0, len(decls))
	for _, decl := range decls {
		def, err := newSumTypeDef(pass, decl)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		defs = append(defs, *def)
	}
	return defs, errs
}

func newSumTypeDef(pass *analysis.Pass, decl sumTypeDecl) (*sumTypeDef, error) {
	pkg := pass.Pkg
	obj := pkg.Scope().Lookup(decl.TypeName)
	if obj == nil {
		return nil, notFoundError{decl}
	}
	iface, ok := obj.Type().Underlying().(*types.Interface)
	if !ok {
		return nil, notInterfaceError{decl}
	}
	hasUnexported := false
	for i := range iface.NumMethods() {
		if !iface.Method(i).Exported() {
			hasUnexported = true
			break
		}
	}
	if !hasUnexported {
		return nil, unsealedError{decl}
	}
	names := pkg.Scope().Names()
	def := &sumTypeDef{
		Decl:     decl,
		Ty:       iface,
		Variants: make([]types.Object, 0, len(names)),
	}
	for _, name := range names {
		obj, ok := pkg.Scope().Lookup(name).(*types.TypeName)
		if !ok {
			continue
		}
		ty, ok := obj.Type().(*types.Named)
		if !ok {
			continue
		}
		if types.Identical(ty.Underlying(), iface) {
			continue
		}
		if ty.TypeParams() != nil {
			continue
		}
		if types.Implements(ty, iface) || types.Implements(types.NewPointer(ty), iface) {
			def.Variants = append(def.Variants, obj)
		}
	}
	return def, nil
}

func factToTypeDefs(fset *token.FileSet, pkg *types.Package, fact *sumTypeFact) []sumTypeDef {
	defs := make([]sumTypeDef, 0, len(fact.Definitions))
	for _, definition := range fact.Definitions {
		obj := pkg.Scope().Lookup(definition.TypeName)
		if obj == nil {
			continue
		}
		iface, ok := obj.Type().Underlying().(*types.Interface)
		if !ok {
			continue
		}
		location := pkg.Path() + "." + definition.TypeName
		if position := fset.Position(obj.Pos()); position.IsValid() {
			location = position.String()
		}
		def := sumTypeDef{
			Decl: sumTypeDecl{
				TypeName: definition.TypeName,
				Pos:      token.NoPos,
				Location: location,
			},
			Ty:       iface,
			Variants: make([]types.Object, 0, len(definition.Variants)),
		}
		for _, name := range definition.Variants {
			if vObj := pkg.Scope().Lookup(name); vObj != nil {
				def.Variants = append(def.Variants, vObj)
			}
		}
		defs = append(defs, def)
	}
	return defs
}

func (def *sumTypeDef) missing(tys []types.Type, includeSharedInterfaces bool) []types.Object {
	var missing []types.Object
	for _, v := range def.Variants {
		found := false
		varty := indirect(v.Type())
		for _, ty := range tys {
			ty = indirect(ty)
			if types.Identical(varty, ty) {
				found = true
				break
			}
			if includeSharedInterfaces && implements(varty, ty) {
				found = true
				break
			}
		}
		if !found && !isInterface(varty) {
			missing = append(missing, v)
		}
	}
	return missing
}

func isInterface(ty types.Type) bool {
	_, ok := indirect(ty).Underlying().(*types.Interface)
	return ok
}

func indirect(ty types.Type) types.Type {
	if ty, ok := ty.(*types.Pointer); ok {
		return indirect(ty.Elem())
	}
	return ty
}

func implements(varty, interfaceType types.Type) bool {
	if interf, ok := interfaceType.Underlying().(*types.Interface); ok {
		return types.Implements(varty, interf) || types.Implements(types.NewPointer(varty), interf)
	}
	return false
}
