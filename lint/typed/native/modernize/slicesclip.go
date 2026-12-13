// adapted from golang.org/x/tools@v0.52.0/go/analysis/passes/modernize/slicesclip.go

// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package modernize

import (
	"fmt"
	"go/ast"
	"go/types"

	"github.com/versatile-sh/vxc/lint/typed/native/internal/xtools/versions"
	"github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/astutil"
	"github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/refactor"
	"github.com/versatile-sh/vxc/lint/typed/native/modernize/internal/xtools/typesinternal"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/types/typeutil"
)

var slicesClipAnalyzer = &analysis.Analyzer{
	Name: "slicesclip",
	Doc:  docOf("slicesclip"),
	Requires: []*analysis.Analyzer{
		inspect.Analyzer,
	},
	Run: slicesclip,
	URL: "https://pkg.go.dev/golang.org/x/tools/go/analysis/passes/modernize#hdr-Analyzer_slicesclip",
}

func slicesclip(pass *analysis.Pass) (any, error) {
	if within(pass, "slices", "runtime") {
		return nil, nil
	}
	info := pass.TypesInfo

	isLenX := func(e, x ast.Expr) bool {
		call, ok := e.(*ast.CallExpr)
		if !ok || len(call.Args) != 1 {
			return false
		}
		return typeutil.Callee(info, call) == builtinLen &&
			astutil.EqualSyntax(call.Args[0], x)
	}

	for curFile := range filesUsingGoVersion(pass, versions.Go1_21) {
		file := curFile.Node().(*ast.File)

		for curSlice := range curFile.Preorder((*ast.SliceExpr)(nil)) {
			slice := curSlice.Node().(*ast.SliceExpr)
			_, ok := info.TypeOf(slice.X).Underlying().(*types.Slice)
			if !slice.Slice3 || slice.Low != nil || !ok {
				continue
			}

			if isLenX(slice.High, slice.X) && isLenX(slice.Max, slice.X) && typesinternal.NoEffects(info, slice.X) {

				prefix, edits := refactor.AddImport(info, file, "slices", "slices", "Clip", slice.Pos())
				sx := astutil.Format(pass.Fset, slice.X)
				pass.Report(analysis.Diagnostic{
					Pos:     slice.Pos(),
					End:     slice.End(),
					Message: "x[:len(x):len(x)] can be simplified using slices.Clip",
					SuggestedFixes: []analysis.SuggestedFix{{
						Message: fmt.Sprintf("Replace with slices.Clip(%s)", sx),
						TextEdits: append(edits, analysis.TextEdit{
							Pos:     slice.Pos(),
							End:     slice.End(),
							NewText: fmt.Appendf(nil, "%sClip(%s)", prefix, sx),
						}),
					}},
				})
			}
		}
	}

	return nil, nil
}
