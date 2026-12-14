// Package formatter is part of the ginkgolinter translation.
package formatter

import (
	"bytes"
	"go/ast"
	"go/printer"
	"go/token"
)

// GoFmtFormatter prints Go source with gofmt.
type GoFmtFormatter struct {
	fset *token.FileSet
}

// NewGoFmtFormatter returns a formatter that prints Go source with gofmt.
func NewGoFmtFormatter(fset *token.FileSet) *GoFmtFormatter {
	return &GoFmtFormatter{fset: fset}
}

// Format renders the expression as Go source.
func (f GoFmtFormatter) Format(exp ast.Expr) string {
	var buf bytes.Buffer
	_ = printer.Fprint(&buf, f.fset, exp)
	return buf.String()
}
