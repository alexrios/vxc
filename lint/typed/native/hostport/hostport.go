// Code generated from golang.org/x/tools@v0.52.0/go/analysis/passes/hostport/hostport.go; DO NOT EDIT.

// Copyright 2024 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package hostport

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strconv"

	typeindexanalyzer "github.com/versatile-sh/vxc/lint/typed/native/internal/xtools/analysis/typeindex"
	"github.com/versatile-sh/vxc/lint/typed/native/internal/xtools/typesinternal/typeindex"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/types/typeutil"
)

const Doc = `check format of addresses passed to net.Dial

This analyzer flags code that produce network address strings using
fmt.Sprintf, as in this example:

    addr := fmt.Sprintf("%s:%d", host, 12345) // "will not work with IPv6"
    ...
    conn, err := net.Dial("tcp", addr)       // "when passed to dial here"

The analyzer suggests a fix to use the correct approach, a call to
net.JoinHostPort:

    addr := net.JoinHostPort(host, "12345")
    ...
    conn, err := net.Dial("tcp", addr)

A similar diagnostic and fix are produced for a format string of "%s:%s".
`

var Analyzer = &analysis.Analyzer{
	Name:     "hostport",
	Doc:      Doc,
	URL:      "https://pkg.go.dev/golang.org/x/tools/go/analysis/passes/hostport",
	Requires: []*analysis.Analyzer{inspect.Analyzer, typeindexanalyzer.Analyzer},
	Run:      run,
}

func run(pass *analysis.Pass) (any, error) {
	var (
		index      = pass.ResultOf[typeindexanalyzer.Analyzer].(*typeindex.Index)
		info       = pass.TypesInfo
		fmtSprintf = index.Object("fmt", "Sprintf")
	)
	if !index.Used(fmtSprintf) {
		return nil, nil
	}

	checkAddr := func(e ast.Expr, dialCall *ast.CallExpr) {
		if call, ok := e.(*ast.CallExpr); ok &&
			len(call.Args) == 3 &&
			typeutil.Callee(info, call) == fmtSprintf {

			formatArg := call.Args[0]
			if tv := info.Types[formatArg]; tv.Value != nil {
				numericPort := false
				format := constant.StringVal(tv.Value)
				switch format {
				case "%s:%d":

					numericPort = true

				case "%s:%s":

				default:
					return
				}

				edits := []analysis.TextEdit{
					{

						Pos:     call.Fun.Pos(),
						End:     call.Fun.End(),
						NewText: []byte("net.JoinHostPort"),
					},
					{

						Pos: formatArg.Pos(),
						End: call.Args[1].Pos(),
					},
				}

				if numericPort {
					port := call.Args[2]

					var kPort int64 = -1
					if lit, ok := port.(*ast.BasicLit); ok && lit.Kind == token.INT {
						if v, err := strconv.ParseInt(lit.Value, 0, 64); err == nil {
							kPort = v
						}
					}
					if kPort >= 0 {

						edits = append(edits, analysis.TextEdit{
							Pos:     port.Pos(),
							End:     port.End(),
							NewText: fmt.Appendf(nil, `"%d"`, kPort),
						})
					} else {

						edits = append(edits, []analysis.TextEdit{
							{
								Pos:     port.Pos(),
								End:     port.Pos(),
								NewText: []byte(`fmt.Sprintf("%d", `),
							},
							{
								Pos:     port.End(),
								End:     port.End(),
								NewText: []byte(`)`),
							},
						}...)
					}
				}

				suffix := ""
				if dialCall != nil {
					suffix = fmt.Sprintf(" (passed to net.Dial at L%d)",
						pass.Fset.Position(dialCall.Pos()).Line)
				}

				pass.Report(analysis.Diagnostic{

					Pos:     formatArg.Pos(),
					End:     formatArg.End(),
					Message: fmt.Sprintf("address format %q does not work with IPv6%s", format, suffix),
					SuggestedFixes: []analysis.SuggestedFix{{
						Message:   "Replace fmt.Sprintf with net.JoinHostPort",
						TextEdits: edits,
					}},
				})
			}
		}
	}

	for _, callee := range []types.Object{
		index.Object("net", "Dial"),
		index.Object("net", "DialTimeout"),
		index.Selection("net", "Dialer", "Dial"),
	} {
		for curCall := range index.Calls(callee) {
			call := curCall.Node().(*ast.CallExpr)
			if len(call.Args) < 2 {

				continue
			}
			switch address := call.Args[1].(type) {
			case *ast.CallExpr:
				if len(call.Args) == 2 {

					checkAddr(address, nil)
				}

			case *ast.Ident:

				if addrVar, ok := info.Uses[address].(*types.Var); ok {
					if curId, ok := index.Def(addrVar); ok {

						switch parent := curId.Parent().Node().(type) {
						case *ast.AssignStmt:
							if len(parent.Rhs) == 1 {

								checkAddr(parent.Rhs[0], call)
							}

						case *ast.ValueSpec:
							if len(parent.Values) == 1 {

								checkAddr(parent.Values[0], call)
							}
						}
					}
				}
			}
		}
	}
	return nil, nil
}
