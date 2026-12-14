// Package types classifies the interface kinds the ireturn port inspects.
package types

import (
	"fmt"
	"go/ast"
	"go/token"

	"golang.org/x/tools/go/analysis"
)

// IFace is one interface found in the results of a function.
type IFace struct {
	Name string
	Type IType

	Pos      token.Pos
	FuncName string
	OfType   string
}

// NewIssue returns an IFace of the given name and kind.
func NewIssue(name string, interfaceType IType) IFace {
	return IFace{
		Name: name,

		Type: interfaceType,
	}
}

// Enrich records the function and position of the declaration.
func (i *IFace) Enrich(f *ast.FuncDecl) {
	i.FuncName = f.Name.Name
	i.Pos = f.Pos()
}

// String is the diagnostic message of the interface.
func (i IFace) String() string {
	if i.Type != Generic {
		return fmt.Sprintf("%s returns interface (%s)", i.FuncName, i.Name)
	}

	if i.OfType != "" {
		return fmt.Sprintf("%s returns generic interface (%s) of type param %s", i.FuncName, i.Name, i.OfType)
	}

	return fmt.Sprintf("%s returns generic interface (%s)", i.FuncName, i.Name)
}

// HashString identifies the interface by position and message.
func (i IFace) HashString() string {
	return fmt.Sprintf("%v-%s", i.Pos, i.String())
}

// ExportDiagnostic returns the interface as an analysis diagnostic.
func (i IFace) ExportDiagnostic() analysis.Diagnostic {
	return analysis.Diagnostic{
		Pos:     i.Pos,
		Message: i.String(),
	}
}
