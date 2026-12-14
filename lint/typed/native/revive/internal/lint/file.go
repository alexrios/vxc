package lint

import (
	"bytes"
	"go/ast"
	"go/printer"
	"go/token"
	"go/types"
	"strings"
	"sync"
)

// File is a source file of a package.
type File struct {
	Name    string
	Pkg     *Package
	AST     *ast.File
	content []byte
	fset    *token.FileSet
}

// NewFile returns a file of pkg parsed as syntax.
func NewFile(name string, content []byte, syntax *ast.File, pkg *Package) *File {
	return &File{Name: name, content: content, AST: syntax, Pkg: pkg, fset: pkg.Fset}
}

// IsTest reports whether the file holds tests.
func (f *File) IsTest() bool { return strings.HasSuffix(f.Name, "_test.go") }

// IsImportable reports whether other packages can import the symbols defined in the file.
func (f *File) IsImportable() bool { return !f.IsTest() && !f.Pkg.IsMain() }

// Content returns the file's content.
func (f *File) Content() []byte { return f.content }

// ToPosition returns the line and column of pos.
func (f *File) ToPosition(pos token.Pos) token.Position { return f.fset.Position(pos) }

// Render prints a node.
func (f *File) Render(x any) string {
	var buf bytes.Buffer
	if err := printer.Fprint(&buf, f.fset, x); err != nil {
		panic(err)
	}
	return buf.String()
}

// CommentMap builds a comment map for the file.
func (f *File) CommentMap() ast.CommentMap {
	return ast.NewCommentMap(f.fset, f.AST, f.AST.Comments)
}

var basicTypeKinds = sync.OnceValue(func() map[types.BasicKind]string {
	return map[types.BasicKind]string{
		types.UntypedBool:    "bool",
		types.UntypedInt:     "int",
		types.UntypedRune:    "rune",
		types.UntypedFloat:   "float64",
		types.UntypedComplex: "complex128",
		types.UntypedString:  "string",
	}
})

// IsUntypedConst reports whether expr is an untyped constant and gives its default type.
func (f *File) IsUntypedConst(expr ast.Expr) (defType string, ok bool) {
	tv, err := types.Eval(f.fset, f.Pkg.TypesPkg(), expr.Pos(), f.Render(expr))
	if err != nil {
		return "", false
	}
	if b, ok := tv.Type.(*types.Basic); ok {
		if dt, ok := basicTypeKinds()[b.Kind()]; ok {
			return dt, true
		}
	}
	return "", false
}

func (f *File) isMain() bool { return f.AST.Name.Name == "main" }
