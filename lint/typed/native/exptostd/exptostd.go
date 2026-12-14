// Package exptostd is vxc's own port of the exptostd analyzer of github.com/ldez/exptostd v0.4.5 (Apache-2.0), with the same findings, messages and suggested fixes as the hosted one.
// It reports the golang.org/x/exp functions, constraints and imports that the standard library replaces.
package exptostd

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/build"
	"go/printer"
	"go/token"
	"go/types"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

// Analyzer is exptostd with its default settings.
var Analyzer = newAnalyzer()

const (
	pkgExpMaps        = "golang.org/x/exp/maps"
	pkgExpSlices      = "golang.org/x/exp/slices"
	pkgExpConstraints = "golang.org/x/exp/constraints"

	pkgMaps   = "maps"
	pkgSlices = "slices"
	pkgComp   = "cmp"

	go123   = 123
	go121   = 121
	goDevel = 666
)

type result struct {
	shouldKeepImport bool
	diagnostics      []analysis.Diagnostic
}

type stdReplacement[T ast.Expr] struct {
	minGo     int
	text      string
	suggested func(callExpr T) (analysis.SuggestedFix, error)
}

type analyzer struct {
	mapsPkgReplacements        map[string]stdReplacement[*ast.CallExpr]
	slicesPkgReplacements      map[string]stdReplacement[*ast.CallExpr]
	constraintsPkgReplacements map[string]stdReplacement[*ast.SelectorExpr]
}

func newAnalyzer() *analysis.Analyzer {
	l := &analyzer{
		mapsPkgReplacements: map[string]stdReplacement[*ast.CallExpr]{
			"Keys":       {minGo: go123, text: "slices.AppendSeq(make([]T, 0, len(data)), maps.Keys(data))", suggested: suggestedFixForKeysOrValues},
			"Values":     {minGo: go123, text: "slices.AppendSeq(make([]T, 0, len(data)), maps.Values(data))", suggested: suggestedFixForKeysOrValues},
			"Equal":      {minGo: go121, text: "maps.Equal()"},
			"EqualFunc":  {minGo: go121, text: "maps.EqualFunc()"},
			"Clone":      {minGo: go121, text: "maps.Clone()"},
			"Copy":       {minGo: go121, text: "maps.Copy()"},
			"DeleteFunc": {minGo: go121, text: "maps.DeleteFunc()"},
			"Clear":      {minGo: go121, text: "clear()", suggested: suggestedFixForClear},
		},
		slicesPkgReplacements: map[string]stdReplacement[*ast.CallExpr]{
			"Equal":            {minGo: go121, text: "slices.Equal()"},
			"EqualFunc":        {minGo: go121, text: "slices.EqualFunc()"},
			"Compare":          {minGo: go121, text: "slices.Compare()"},
			"CompareFunc":      {minGo: go121, text: "slices.CompareFunc()"},
			"Index":            {minGo: go121, text: "slices.Index()"},
			"IndexFunc":        {minGo: go121, text: "slices.IndexFunc()"},
			"Contains":         {minGo: go121, text: "slices.Contains()"},
			"ContainsFunc":     {minGo: go121, text: "slices.ContainsFunc()"},
			"Insert":           {minGo: go121, text: "slices.Insert()"},
			"Delete":           {minGo: go121, text: "slices.Delete()"},
			"DeleteFunc":       {minGo: go121, text: "slices.DeleteFunc()"},
			"Replace":          {minGo: go121, text: "slices.Replace()"},
			"Clone":            {minGo: go121, text: "slices.Clone()"},
			"Compact":          {minGo: go121, text: "slices.Compact()"},
			"CompactFunc":      {minGo: go121, text: "slices.CompactFunc()"},
			"Grow":             {minGo: go121, text: "slices.Grow()"},
			"Clip":             {minGo: go121, text: "slices.Clip()"},
			"Reverse":          {minGo: go121, text: "slices.Reverse()"},
			"Sort":             {minGo: go121, text: "slices.Sort()"},
			"SortFunc":         {minGo: go121, text: "slices.SortFunc()"},
			"SortStableFunc":   {minGo: go121, text: "slices.SortStableFunc()"},
			"IsSorted":         {minGo: go121, text: "slices.IsSorted()"},
			"IsSortedFunc":     {minGo: go121, text: "slices.IsSortedFunc()"},
			"Min":              {minGo: go121, text: "slices.Min()"},
			"MinFunc":          {minGo: go121, text: "slices.MinFunc()"},
			"Max":              {minGo: go121, text: "slices.Max()"},
			"MaxFunc":          {minGo: go121, text: "slices.MaxFunc()"},
			"BinarySearch":     {minGo: go121, text: "slices.BinarySearch()"},
			"BinarySearchFunc": {minGo: go121, text: "slices.BinarySearchFunc()"},
		},
		constraintsPkgReplacements: map[string]stdReplacement[*ast.SelectorExpr]{
			"Ordered": {minGo: go121, text: "cmp.Ordered", suggested: suggestedFixForConstraintsOrder},
		},
	}
	return &analysis.Analyzer{
		Name:     "exptostd",
		Doc:      "Detects functions from golang.org/x/exp/ that can be replaced by std functions.",
		Run:      l.run,
		Requires: []*analysis.Analyzer{inspect.Analyzer},
	}
}

func (a *analyzer) run(pass *analysis.Pass) (any, error) {
	insp, ok := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	if !ok {
		return nil, nil
	}
	goVersion := getGoVersion(pass)
	nodeFilter := []ast.Node{
		(*ast.CallExpr)(nil),
		(*ast.FuncDecl)(nil),
		(*ast.TypeSpec)(nil),
		(*ast.ImportSpec)(nil),
	}
	imports := map[string]*ast.ImportSpec{}
	var shouldKeepExpMaps bool
	var resultExpSlices result
	resultExpConstraints := &result{}
	insp.Preorder(nodeFilter, func(n ast.Node) {
		switch node := n.(type) {
		case *ast.ImportSpec:
			if node.Name == nil || node.Name.Name == "" {
				imports[trimImportPath(node)] = node
			}
		case *ast.CallExpr:
			selExpr, ok := node.Fun.(*ast.SelectorExpr)
			if !ok {
				return
			}
			ident, ok := selExpr.X.(*ast.Ident)
			if !ok {
				return
			}
			switch ident.Name {
			case pkgMaps:
				diagnostic, usage := a.detectPackageUsage(pass, a.mapsPkgReplacements, selExpr, ident, node, pkgExpMaps, goVersion)
				if usage {
					pass.Report(diagnostic)
				}
				shouldKeepExpMaps = shouldKeepExpMaps || !usage
			case pkgSlices:
				diagnostic, usage := a.detectPackageUsage(pass, a.slicesPkgReplacements, selExpr, ident, node, pkgExpSlices, goVersion)
				if usage {
					resultExpSlices.diagnostics = append(resultExpSlices.diagnostics, diagnostic)
				}
				resultExpSlices.shouldKeepImport = resultExpSlices.shouldKeepImport || !usage
			}
		case *ast.FuncDecl:
			if node.Type.TypeParams != nil {
				for _, field := range node.Type.TypeParams.List {
					a.detectConstraintsUsage(pass, field.Type, resultExpConstraints, goVersion)
				}
			}
		case *ast.TypeSpec:
			if node.TypeParams != nil {
				for _, field := range node.TypeParams.List {
					a.detectConstraintsUsage(pass, field.Type, resultExpConstraints, goVersion)
				}
			}
			interfaceType, ok := node.Type.(*ast.InterfaceType)
			if !ok {
				return
			}
			for _, method := range interfaceType.Methods.List {
				switch exp := method.Type.(type) {
				case *ast.BinaryExpr:
					a.detectConstraintsUsage(pass, exp.X, resultExpConstraints, goVersion)
					a.detectConstraintsUsage(pass, exp.Y, resultExpConstraints, goVersion)
				case *ast.SelectorExpr:
					a.detectConstraintsUsage(pass, exp, resultExpConstraints, goVersion)
				}
			}
		}
	})
	a.suggestReplaceImport(pass, imports, shouldKeepExpMaps, pkgExpMaps, pkgMaps)
	if resultExpSlices.shouldKeepImport {
		for _, diagnostic := range resultExpSlices.diagnostics {
			pass.Report(diagnostic)
		}
	} else {
		a.suggestReplaceImport(pass, imports, resultExpSlices.shouldKeepImport, pkgExpSlices, pkgSlices)
	}
	a.suggestReplaceImport(pass, imports, resultExpConstraints.shouldKeepImport, pkgExpConstraints, pkgComp)
	return nil, nil
}

func (a *analyzer) detectPackageUsage(pass *analysis.Pass, replacements map[string]stdReplacement[*ast.CallExpr], selExpr *ast.SelectorExpr, ident *ast.Ident, callExpr *ast.CallExpr, importPath string, goVersion int) (analysis.Diagnostic, bool) {
	rp, ok := replacements[selExpr.Sel.Name]
	if !ok {
		return analysis.Diagnostic{}, false
	}
	if rp.minGo > goVersion {
		return analysis.Diagnostic{}, false
	}
	if !isPackageUsed(pass, ident, importPath) {
		return analysis.Diagnostic{}, false
	}
	diagnostic := analysis.Diagnostic{
		Pos:     callExpr.Pos(),
		Message: fmt.Sprintf("%s.%s() can be replaced by %s", importPath, selExpr.Sel.Name, rp.text),
	}
	if rp.suggested != nil {
		fix, err := rp.suggested(callExpr)
		if err != nil {
			diagnostic.Message = fmt.Sprintf("Suggested fix error: %v", err)
		} else {
			diagnostic.SuggestedFixes = append(diagnostic.SuggestedFixes, fix)
		}
	}
	return diagnostic, true
}

func (a *analyzer) detectConstraintsUsage(pass *analysis.Pass, expr ast.Expr, res *result, goVersion int) {
	switch selExpr := expr.(type) {
	case *ast.SelectorExpr:
		ident, ok := selExpr.X.(*ast.Ident)
		if !ok {
			return
		}
		if !isPackageUsed(pass, ident, pkgExpConstraints) {
			return
		}
		rp, ok := a.constraintsPkgReplacements[selExpr.Sel.Name]
		if !ok {
			res.shouldKeepImport = true
			return
		}
		if rp.minGo > goVersion {
			res.shouldKeepImport = true
			return
		}
		diagnostic := analysis.Diagnostic{
			Pos:     selExpr.Pos(),
			Message: fmt.Sprintf("%s.%s can be replaced by %s", pkgExpConstraints, selExpr.Sel.Name, rp.text),
		}
		if rp.suggested != nil {
			fix, err := rp.suggested(selExpr)
			if err != nil {
				diagnostic.Message = fmt.Sprintf("Suggested fix error: %v", err)
			} else {
				diagnostic.SuggestedFixes = append(diagnostic.SuggestedFixes, fix)
			}
		}
		pass.Report(diagnostic)
	case *ast.BinaryExpr:
		a.detectConstraintsUsage(pass, selExpr.X, res, goVersion)
		a.detectConstraintsUsage(pass, selExpr.Y, res, goVersion)
	case *ast.UnaryExpr:
		a.detectConstraintsUsage(pass, selExpr.X, res, goVersion)
	}
}

func (a *analyzer) suggestReplaceImport(pass *analysis.Pass, imports map[string]*ast.ImportSpec, shouldKeep bool, importPath, stdPackage string) {
	imp, ok := imports[importPath]
	if !ok || shouldKeep {
		return
	}
	src := trimImportPath(imp)
	pass.Report(analysis.Diagnostic{
		Pos:     imp.Pos(),
		End:     imp.End(),
		Message: fmt.Sprintf("Import statement '%s' may be replaced by '%s'", src, stdPackage),
		SuggestedFixes: []analysis.SuggestedFix{{
			TextEdits: []analysis.TextEdit{{
				Pos:     imp.Path.Pos(),
				End:     imp.Path.End(),
				NewText: []byte(string(imp.Path.Value[0]) + stdPackage + string(imp.Path.Value[0])),
			}},
		}},
	})
}

func isPackageUsed(pass *analysis.Pass, ident *ast.Ident, importPath string) bool {
	obj := pass.TypesInfo.Uses[ident]
	if obj == nil {
		return false
	}
	pkg, ok := obj.(*types.PkgName)
	if !ok {
		return false
	}
	return pkg.Imported().Path() == importPath
}

func getGoVersion(pass *analysis.Pass) int {
	if !slices.Contains(build.Default.ReleaseTags, "go1.22") {
		return 0
	}
	pkgVersion := pass.Pkg.GoVersion()
	if pkgVersion == "" {
		return goDevel
	}
	raw := strings.TrimPrefix(pkgVersion, "go")
	idx := strings.IndexFunc(raw, func(r rune) bool {
		return (r < '0' || r > '9') && r != '.'
	})
	if idx != -1 {
		raw = raw[:idx]
	}
	vParts := strings.Split(raw, ".")
	v, err := strconv.Atoi(strings.Join(vParts[:2], ""))
	if err != nil {
		v = 116
	}
	return v
}

func trimImportPath(spec *ast.ImportSpec) string {
	return spec.Path.Value[1 : len(spec.Path.Value)-1]
}

func suggestedFixForClear(callExpr *ast.CallExpr) (analysis.SuggestedFix, error) {
	s := &ast.CallExpr{
		Fun:      ast.NewIdent("clear"),
		Args:     callExpr.Args,
		Ellipsis: callExpr.Ellipsis,
	}
	buf := bytes.NewBuffer(nil)
	if err := printer.Fprint(buf, token.NewFileSet(), s); err != nil {
		return analysis.SuggestedFix{}, fmt.Errorf("print suggested fix: %w", err)
	}
	return analysis.SuggestedFix{
		TextEdits: []analysis.TextEdit{{
			Pos:     callExpr.Pos(),
			End:     callExpr.End(),
			NewText: buf.Bytes(),
		}},
	}, nil
}

func suggestedFixForKeysOrValues(callExpr *ast.CallExpr) (analysis.SuggestedFix, error) {
	s := &ast.CallExpr{
		Fun: &ast.SelectorExpr{
			X:   &ast.Ident{Name: "slices"},
			Sel: &ast.Ident{Name: "AppendSeq"},
		},
		Args: []ast.Expr{
			&ast.CallExpr{
				Fun: &ast.Ident{Name: "make"},
				Args: []ast.Expr{
					&ast.ArrayType{Elt: &ast.Ident{Name: "FIXME"}},
					&ast.BasicLit{Kind: token.INT, Value: "0"},
					&ast.CallExpr{
						Fun:  &ast.Ident{Name: "len"},
						Args: callExpr.Args,
					},
				},
			},
			callExpr,
		},
	}
	buf := bytes.NewBuffer(nil)
	if err := printer.Fprint(buf, token.NewFileSet(), s); err != nil {
		return analysis.SuggestedFix{}, fmt.Errorf("print suggested fix: %w", err)
	}
	return analysis.SuggestedFix{
		TextEdits: []analysis.TextEdit{{
			Pos:     callExpr.Pos(),
			End:     callExpr.End(),
			NewText: buf.Bytes(),
		}},
	}, nil
}

func suggestedFixForConstraintsOrder(selExpr *ast.SelectorExpr) (analysis.SuggestedFix, error) {
	s := &ast.SelectorExpr{
		X:   &ast.Ident{Name: pkgComp},
		Sel: &ast.Ident{Name: "Ordered"},
	}
	buf := bytes.NewBuffer(nil)
	if err := printer.Fprint(buf, token.NewFileSet(), s); err != nil {
		return analysis.SuggestedFix{}, fmt.Errorf("print suggested fix: %w", err)
	}
	return analysis.SuggestedFix{
		TextEdits: []analysis.TextEdit{{
			Pos:     selExpr.Pos(),
			End:     selExpr.End(),
			NewText: buf.Bytes(),
		}},
	}, nil
}
