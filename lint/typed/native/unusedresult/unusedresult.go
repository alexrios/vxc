// Code generated from golang.org/x/tools@v0.52.0/go/analysis/passes/unusedresult/unusedresult.go; DO NOT EDIT.

// Copyright 2015 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package unusedresult

import (
	"go/ast"
	"go/types"
	"sort"
	"strings"

	"github.com/versatile-sh/vxc/lint/typed/native/internal/xtools/astutil"
	"github.com/versatile-sh/vxc/lint/typed/native/internal/xtools/typesinternal"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
	"golang.org/x/tools/go/types/typeutil"
)

const docText = `check for unused results of calls to some functions

Some functions like fmt.Errorf return a result and have no side
effects, so it is always a mistake to discard the result. Other
functions may return an error that must not be ignored, or a cleanup
operation that must be called. This analyzer reports calls to
functions like these when the result of the call is ignored.

The set of functions may be controlled using flags.`

var Analyzer = &analysis.Analyzer{
	Name:     "unusedresult",
	Doc:      docText,
	URL:      "https://pkg.go.dev/golang.org/x/tools/go/analysis/passes/unusedresult",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

var funcs, stringMethods stringSetFlag

func init() {

	funcs = stringSetFlag{
		"context.WithCancel":      true,
		"context.WithDeadline":    true,
		"context.WithTimeout":     true,
		"context.WithValue":       true,
		"errors.New":              true,
		"fmt.Append":              true,
		"fmt.Appendf":             true,
		"fmt.Appendln":            true,
		"fmt.Errorf":              true,
		"fmt.Sprint":              true,
		"fmt.Sprintf":             true,
		"fmt.Sprintln":            true,
		"maps.All":                true,
		"maps.Clone":              true,
		"maps.Collect":            true,
		"maps.Equal":              true,
		"maps.EqualFunc":          true,
		"maps.Keys":               true,
		"maps.Values":             true,
		"slices.All":              true,
		"slices.AppendSeq":        true,
		"slices.Backward":         true,
		"slices.BinarySearch":     true,
		"slices.BinarySearchFunc": true,
		"slices.Chunk":            true,
		"slices.Clip":             true,
		"slices.Clone":            true,
		"slices.Collect":          true,
		"slices.Compact":          true,
		"slices.CompactFunc":      true,
		"slices.Compare":          true,
		"slices.CompareFunc":      true,
		"slices.Concat":           true,
		"slices.Contains":         true,
		"slices.ContainsFunc":     true,
		"slices.Delete":           true,
		"slices.DeleteFunc":       true,
		"slices.Equal":            true,
		"slices.EqualFunc":        true,
		"slices.Grow":             true,
		"slices.Index":            true,
		"slices.IndexFunc":        true,
		"slices.Insert":           true,
		"slices.IsSorted":         true,
		"slices.IsSortedFunc":     true,
		"slices.Max":              true,
		"slices.MaxFunc":          true,
		"slices.Min":              true,
		"slices.MinFunc":          true,
		"slices.Repeat":           true,
		"slices.Replace":          true,
		"slices.Sorted":           true,
		"slices.SortedFunc":       true,
		"slices.SortedStableFunc": true,
		"slices.Values":           true,
		"sort.Reverse":            true,
	}
	Analyzer.Flags.Var(&funcs, "funcs",
		"comma-separated list of functions whose results must be used")

	stringMethods.Set("Error,String")
	Analyzer.Flags.Var(&stringMethods, "stringmethods",
		"comma-separated list of names of methods of type func() string whose results must be used")
}

func run(pass *analysis.Pass) (any, error) {
	inspect := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)

	pkgFuncs := make(map[[2]string]bool, len(funcs))
	for s := range funcs {
		if i := strings.LastIndexByte(s, '.'); i > 0 {
			pkgFuncs[[2]string{s[:i], s[i+1:]}] = true
		}
	}

	nodeFilter := []ast.Node{
		(*ast.ExprStmt)(nil),
	}
	for cur := range inspect.Root().Preorder(nodeFilter...) {
		call, ok := ast.Unparen(cur.Node().(*ast.ExprStmt).X).(*ast.CallExpr)
		if !ok {
			continue
		}

		if inBenchmarkLoop(pass.TypesInfo, cur) {
			continue
		}

		fn, ok := typeutil.Callee(pass.TypesInfo, call).(*types.Func)
		if !ok {
			continue
		}
		if sig := fn.Signature(); sig.Recv() != nil {

			if types.Identical(sig, sigNoArgsStringResult) {
				if stringMethods[fn.Name()] {
					pass.ReportRangef(astutil.RangeOf(call.Pos(), call.Lparen),
						"result of (%s).%s call not used",
						sig.Recv().Type(), fn.Name())
				}
			}
		} else {

			if pkgFuncs[[2]string{fn.Pkg().Path(), fn.Name()}] {
				pass.ReportRangef(astutil.RangeOf(call.Pos(), call.Lparen),
					"result of %s.%s call not used",
					fn.Pkg().Path(), fn.Name())
			}
		}
	}
	return nil, nil
}

func inBenchmarkLoop(info *types.Info, cur inspector.Cursor) bool {

	if _, ok := cur.Parent().Node().(*ast.BlockStmt); !ok {
		return false
	}
	loop, ok := cur.Parent().Parent().Node().(*ast.ForStmt)
	if !ok {
		return false
	}
	cond, ok := ast.Unparen(loop.Cond).(*ast.CallExpr)
	if !ok {
		return false
	}
	fn, ok := typeutil.Callee(info, cond).(*types.Func)
	return ok && typesinternal.IsMethodNamed(fn, "testing", "B", "Loop")
}

var sigNoArgsStringResult = types.NewSignatureType(nil, nil, nil, nil, typesinternal.TupleOf(types.Typ[types.String]), false)

type stringSetFlag map[string]bool

func (ss *stringSetFlag) String() string {
	var items []string
	for item := range *ss {
		items = append(items, item)
	}
	sort.Strings(items)
	return strings.Join(items, ",")
}

func (ss *stringSetFlag) Set(s string) error {
	m := make(map[string]bool)
	if s != "" {
		for name := range strings.SplitSeq(s, ",") {
			if name == "" {
				continue
			}
			m[name] = true
		}
	}
	*ss = m
	return nil
}
