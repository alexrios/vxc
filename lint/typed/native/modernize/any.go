// adapted from golang.org/x/tools@v0.52.0/go/analysis/passes/modernize/any.go

// Copyright 2024 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package modernize runs the sub-analyzers of golang.org/x/tools modernize as one native linter.
package modernize

import (
	"go/ast"

	"github.com/versatile-sh/vxc/lint/typed/native/internal/xtools/versions"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
)

// AnyAnalyzer is the any sub-analyzer of the modernize suite.
var AnyAnalyzer = &analysis.Analyzer{
	Name:     "any",
	Doc:      docOf("any"),
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      runAny,
	URL:      "https://pkg.go.dev/golang.org/x/tools/go/analysis/passes/modernize#hdr-Analyzer_any",
}

func runAny(pass *analysis.Pass) (any, error) {
	for curFile := range filesUsingGoVersion(pass, versions.Go1_18) {
		for curIface := range curFile.Preorder((*ast.InterfaceType)(nil)) {
			iface := curIface.Node().(*ast.InterfaceType)

			if iface.Methods.NumFields() == 0 {

				if lookup(pass.TypesInfo, curIface, "any") == builtinAny {
					pass.Report(analysis.Diagnostic{
						Pos:     iface.Pos(),
						End:     iface.End(),
						Message: "interface{} can be replaced by any",
						SuggestedFixes: []analysis.SuggestedFix{{
							Message: "Replace interface{} by any",
							TextEdits: []analysis.TextEdit{
								{
									Pos:     iface.Pos(),
									End:     iface.End(),
									NewText: []byte("any"),
								},
							},
						}},
					})
				}
			}
		}
	}
	return nil, nil
}
