package errorlint

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/constant"
	"go/printer"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

func lintFmtErrorfCalls(fset *token.FileSet, info types.Info, multipleWraps bool) []analysis.Diagnostic {
	var lints []analysis.Diagnostic
	for expr, t := range info.Types {
		if t.Type.String() != "error" {
			continue
		}
		call, ok := isFmtErrorfCallExpr(info, expr)
		if !ok {
			continue
		}
		formatVerbs, ok := printfFormatStringVerbs(info, call)
		if !ok {
			continue
		}
		args := call.Args[1:]
		if !multipleWraps {
			wrapCount := 0
			for i := 0; i < len(args) && i < len(formatVerbs); i++ {
				arg := args[i]
				if !implementsError(info.Types[arg].Type) {
					continue
				}
				verb := formatVerbs[i]
				if verb.format == "w" {
					wrapCount++
					if wrapCount > 1 {
						lints = append(lints, analysis.Diagnostic{
							Message: "only one %w verb is permitted per format string",
							Pos:     arg.Pos(),
						})
						break
					}
				}
				if wrapCount == 0 {
					lints = append(lints, analysis.Diagnostic{
						Message: "non-wrapping format verb for fmt.Errorf. Use `%w` to format errors",
						Pos:     args[i].Pos(),
					})
					break
				}
			}
			continue
		}
		var lint *analysis.Diagnostic
		argIndex := 0
		for _, verb := range formatVerbs {
			if verb.index != -1 {
				argIndex = verb.index
			} else {
				argIndex++
			}
			if verb.format == "w" || verb.format == "T" {
				continue
			}
			if argIndex-1 >= len(args) {
				continue
			}
			arg := args[argIndex-1]
			if !implementsError(info.Types[arg].Type) {
				continue
			}
			strStart := call.Args[0].Pos()
			if lint == nil {
				lint = &analysis.Diagnostic{
					Message: "non-wrapping format verb for fmt.Errorf. Use `%w` to format errors",
					Pos:     arg.Pos(),
				}
			}
			fixMessage := "Use `%w` to format errors"
			if len(lint.SuggestedFixes) > 0 {
				fixMessage += fmt.Sprintf(" (%d)", len(lint.SuggestedFixes)+1)
			}
			lint.SuggestedFixes = append(lint.SuggestedFixes, analysis.SuggestedFix{
				Message: fixMessage,
				TextEdits: []analysis.TextEdit{{
					Pos:     strStart + token.Pos(verb.formatOffset) + 1,
					End:     strStart + token.Pos(verb.formatOffset) + 2,
					NewText: []byte("w"),
				}},
			})
		}
		if lint != nil {
			lints = append(lints, *lint)
		}
	}
	return lints
}

func printfFormatStringVerbs(info types.Info, call *ast.CallExpr) ([]verb, bool) {
	if len(call.Args) <= 1 {
		return nil, false
	}
	strLit, ok := call.Args[0].(*ast.BasicLit)
	if !ok {
		return nil, false
	}
	formatString := constant.StringVal(info.Types[strLit].Value)
	pp := printfParser{str: formatString}
	verbs, err := pp.parseAllVerbs()
	if err != nil {
		return nil, false
	}
	return verbs, true
}

func isFmtErrorfCallExpr(info types.Info, expr ast.Expr) (*ast.CallExpr, bool) {
	call, ok := expr.(*ast.CallExpr)
	if !ok {
		return nil, false
	}
	fn, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return nil, false
	}
	obj := info.Uses[fn.Sel]
	pkg := obj.Pkg()
	if pkg != nil && pkg.Name() == "fmt" && obj.Name() == "Errorf" {
		return call, true
	}
	return nil, false
}

func lintErrorComparisons(info *typesInfoExt) []analysis.Diagnostic {
	var lints []analysis.Diagnostic
	for expr := range info.TypesInfo.Types {
		binExpr, ok := expr.(*ast.BinaryExpr)
		if !ok {
			continue
		}
		if binExpr.Op != token.EQL && binExpr.Op != token.NEQ {
			continue
		}
		if isNil(binExpr.X) || isNil(binExpr.Y) {
			continue
		}
		if !isErrorType(info.TypesInfo, binExpr.X) && !isErrorType(info.TypesInfo, binExpr.Y) {
			continue
		}
		if defaults().comparison(info, binExpr.X, binExpr.Y) {
			continue
		}
		if isNodeInErrorIsFunc(info, binExpr) {
			continue
		}
		diagnostic := analysis.Diagnostic{
			Message: fmt.Sprintf("comparing with %s will fail on wrapped errors. Use errors.Is to check for a specific error", binExpr.Op),
			Pos:     binExpr.Pos(),
		}
		var errVar, targetErr ast.Expr
		if isErrorType(info.TypesInfo, binExpr.Y) && !isErrorType(info.TypesInfo, binExpr.X) {
			errVar = binExpr.Y
			targetErr = binExpr.X
		} else {
			errVar = binExpr.X
			targetErr = binExpr.Y
		}
		replacement := fmt.Sprintf("errors.Is(%s, %s)", exprToString(errVar), exprToString(targetErr))
		if binExpr.Op == token.NEQ {
			replacement = "!" + replacement
		}
		diagnostic.SuggestedFixes = []analysis.SuggestedFix{{
			Message: "Use errors.Is() to compare errors",
			TextEdits: []analysis.TextEdit{{
				Pos:     binExpr.Pos(),
				End:     binExpr.End(),
				NewText: []byte(replacement),
			}},
		}}
		lints = append(lints, diagnostic)
	}
	for scope := range info.TypesInfo.Scopes {
		switchStmt, ok := scope.(*ast.SwitchStmt)
		if !ok {
			continue
		}
		if !isErrorType(info.TypesInfo, switchStmt.Tag) {
			continue
		}
		var problematicCaseClause *ast.CaseClause
	outer:
		for _, stmt := range switchStmt.Body.List {
			caseClause := stmt.(*ast.CaseClause)
			for _, caseExpr := range caseClause.List {
				if isNil(caseExpr) {
					continue
				}
				if !defaults().comparison(info, switchStmt.Tag, caseExpr) {
					problematicCaseClause = caseClause
					break outer
				}
			}
		}
		if problematicCaseClause == nil {
			continue
		}
		if isNodeInErrorIsFunc(info, switchStmt) {
			continue
		}
		if !switchComparesNonNil(switchStmt) {
			continue
		}
		diagnostic := analysis.Diagnostic{
			Message: "switch on an error will fail on wrapped errors. Use errors.Is to check for specific errors",
			Pos:     problematicCaseClause.Pos(),
		}
		newSwitchStmt := &ast.SwitchStmt{
			Init: switchStmt.Init,
			Tag:  nil,
			Body: &ast.BlockStmt{List: make([]ast.Stmt, len(switchStmt.Body.List))},
		}
		switchTagExpr := switchStmt.Tag
		for i, stmt := range switchStmt.Body.List {
			origCaseClause := stmt.(*ast.CaseClause)
			newCaseClause := &ast.CaseClause{Body: origCaseClause.Body}
			if len(origCaseClause.List) == 0 {
				newCaseClause.List = nil
				newSwitchStmt.Body.List[i] = newCaseClause
				continue
			}
			newCaseClause.List = make([]ast.Expr, 0, len(origCaseClause.List))
			for _, caseExpr := range origCaseClause.List {
				if isNil(caseExpr) {
					newCaseClause.List = append(newCaseClause.List, &ast.BinaryExpr{X: switchTagExpr, Op: token.EQL, Y: caseExpr})
					continue
				}
				newCaseClause.List = append(newCaseClause.List, &ast.CallExpr{
					Fun:  &ast.SelectorExpr{X: ast.NewIdent("errors"), Sel: ast.NewIdent("Is")},
					Args: []ast.Expr{switchTagExpr, caseExpr},
				})
			}
			newSwitchStmt.Body.List[i] = newCaseClause
		}
		var buf bytes.Buffer
		printer.Fprint(&buf, token.NewFileSet(), newSwitchStmt)
		diagnostic.SuggestedFixes = []analysis.SuggestedFix{{
			Message: "Convert to errors.Is() for error comparisons",
			TextEdits: []analysis.TextEdit{{
				Pos:     switchStmt.Pos(),
				End:     switchStmt.End(),
				NewText: buf.Bytes(),
			}},
		}}
		lints = append(lints, diagnostic)
	}
	return lints
}

func exprToString(expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.SelectorExpr:
		return exprToString(e.X) + "." + e.Sel.Name
	case *ast.StarExpr:
		return "*" + exprToString(e.X)
	case *ast.UnaryExpr:
		return e.Op.String() + exprToString(e.X)
	case *ast.BinaryExpr:
		return exprToString(e.X) + " " + e.Op.String() + " " + exprToString(e.Y)
	case *ast.CallExpr:
		var args []string
		for _, arg := range e.Args {
			args = append(args, exprToString(arg))
		}
		return exprToString(e.Fun) + "(" + strings.Join(args, ", ") + ")"
	case *ast.ParenExpr:
		return "(" + exprToString(e.X) + ")"
	case *ast.IndexExpr:
		return exprToString(e.X) + "[" + exprToString(e.Index) + "]"
	case *ast.BasicLit:
		return e.Value
	case *ast.TypeAssertExpr:
		return exprToString(e.X) + ".(" + exprToString(e.Type) + ")"
	default:
		return "/* complex expression */"
	}
}

func isNil(ex ast.Expr) bool {
	ident, ok := ex.(*ast.Ident)
	return ok && ident.Name == "nil"
}

func isErrorType(info *types.Info, ex ast.Expr) bool {
	t := info.Types[ex].Type
	return t != nil && t.String() == "error"
}

func isNodeInErrorIsFunc(info *typesInfoExt, node ast.Node) bool {
	funcDecl := info.containingFuncDecl(node)
	if funcDecl == nil {
		return false
	}
	if funcDecl.Name.Name != "Is" {
		return false
	}
	if funcDecl.Recv == nil {
		return false
	}
	if params := funcDecl.Type.Params.List; len(params) != 1 || info.TypesInfo.Types[params[0].Type].Type.String() != "error" {
		return false
	}
	if params := funcDecl.Type.Results.List; len(params) != 1 || info.TypesInfo.Types[params[0].Type].Type.String() != "bool" {
		return false
	}
	return true
}

func switchComparesNonNil(switchStmt *ast.SwitchStmt) bool {
	for _, caseBlock := range switchStmt.Body.List {
		caseClause, ok := caseBlock.(*ast.CaseClause)
		if !ok {
			continue
		}
		for _, clause := range caseClause.List {
			switch clause := clause.(type) {
			case nil:
				continue
			case *ast.Ident:
				if clause.Name == "nil" {
					continue
				}
			}
			return true
		}
	}
	return false
}

func declFor(varName, baseType string, isPointerType bool) string {
	if isPointerType {
		return fmt.Sprintf("%s := &%s{}", varName, baseType)
	}
	return fmt.Sprintf("var %s %s", varName, baseType)
}

func lintErrorTypeAssertions(info *typesInfoExt) []analysis.Diagnostic {
	var lints []analysis.Diagnostic
	for expr := range info.TypesInfo.Types {
		typeAssert, ok := expr.(*ast.TypeAssertExpr)
		if !ok {
			continue
		}
		if !isErrorTypeAssertion(*info.TypesInfo, typeAssert) {
			continue
		}
		if isNodeInErrorIsFunc(info, typeAssert) {
			continue
		}
		if !implementsError(info.TypesInfo.Types[typeAssert.Type].Type) {
			continue
		}
		diagnostic := analysis.Diagnostic{
			Message: "type assertion on error will fail on wrapped errors. Use errors.As to check for specific errors",
			Pos:     typeAssert.Pos(),
		}
		targetType := exprToString(typeAssert.Type)
		errExpr := exprToString(typeAssert.X)
		baseType, isPointerType := strings.CutPrefix(targetType, "*")
		parent := info.nodeParent[typeAssert]
		if assign, ok := parent.(*ast.AssignStmt); ok && len(assign.Lhs) == 2 {
			if id, ok := assign.Lhs[0].(*ast.Ident); ok {
				varName := generateErrorVarName(id.Name, baseType)
				ifParent, isIfInit := info.nodeParent[assign].(*ast.IfStmt)
				if isIfInit && ifParent.Init == assign {
					replacement := fmt.Sprintf("%s\nif errors.As(%s, &%s)", declFor(varName, baseType, isPointerType), errExpr, varName)
					diagnostic.SuggestedFixes = []analysis.SuggestedFix{{
						Message: "Use errors.As() for type assertions on errors",
						TextEdits: []analysis.TextEdit{{
							Pos:     ifParent.Pos(),
							End:     ifParent.Body.Pos(),
							NewText: []byte(replacement),
						}},
					}}
					lints = append(lints, diagnostic)
					continue
				}
				okName := "ok"
				if len(assign.Lhs) > 1 {
					if okIdent, okOk := assign.Lhs[1].(*ast.Ident); okOk && okIdent.Name != "_" {
						okName = okIdent.Name
					}
				}
				replacement := fmt.Sprintf("%s\n%s := errors.As(%s, &%s)", declFor(varName, baseType, isPointerType), okName, errExpr, varName)
				diagnostic.SuggestedFixes = []analysis.SuggestedFix{{
					Message: "Use errors.As() for type assertions on errors",
					TextEdits: []analysis.TextEdit{{
						Pos:     assign.Pos(),
						End:     assign.End(),
						NewText: []byte(replacement),
					}},
				}}
				lints = append(lints, diagnostic)
				continue
			}
		}
		if _, ok := parent.(*ast.IfStmt); ok {
			varName := generateErrorVarName("target", baseType)
			replacement := fmt.Sprintf("%s\nif errors.As(%s, &%s)", declFor(varName, baseType, isPointerType), errExpr, varName)
			diagnostic.SuggestedFixes = []analysis.SuggestedFix{{
				Message: "Use errors.As() for type assertions on errors",
				TextEdits: []analysis.TextEdit{{
					Pos:     typeAssert.Pos(),
					End:     typeAssert.End(),
					NewText: []byte(replacement),
				}},
			}}
			lints = append(lints, diagnostic)
			continue
		}
		varName := generateErrorVarName("target", baseType)
		replacement := fmt.Sprintf("func() %s {\n\t%s\n\t_ = errors.As(%s, &%s)\n\treturn %s\n}()",
			targetType, declFor(varName, baseType, isPointerType), errExpr, varName, varName)
		diagnostic.SuggestedFixes = []analysis.SuggestedFix{{
			Message: "Use errors.As() for type assertions on errors",
			TextEdits: []analysis.TextEdit{{
				Pos:     typeAssert.Pos(),
				End:     typeAssert.End(),
				NewText: []byte(replacement),
			}},
		}}
		lints = append(lints, diagnostic)
	}
	for scope := range info.TypesInfo.Scopes {
		typeSwitch, ok := scope.(*ast.TypeSwitchStmt)
		if !ok {
			continue
		}
		var typeAssert *ast.TypeAssertExpr
		switch t := typeSwitch.Assign.(type) {
		case *ast.ExprStmt:
			typeAssert = t.X.(*ast.TypeAssertExpr)
		case *ast.AssignStmt:
			typeAssert = t.Rhs[0].(*ast.TypeAssertExpr)
		}
		if !isErrorTypeAssertion(*info.TypesInfo, typeAssert) {
			continue
		}
		if isNodeInErrorIsFunc(info, typeSwitch) {
			continue
		}
		diagnostic := analysis.Diagnostic{
			Message: "type switch on error will fail on wrapped errors. Use errors.As to check for specific errors",
			Pos:     typeAssert.Pos(),
		}
		errExpr := typeAssert.X
		canFix := true
		var assignIdent *ast.Ident
		var useShadowVar bool
		if assignStmt, ok := typeSwitch.Assign.(*ast.AssignStmt); ok && len(assignStmt.Lhs) == 1 {
			if id, ok := assignStmt.Lhs[0].(*ast.Ident); ok {
				if exprToString(errExpr) == id.Name {
					canFix = false
				} else {
					assignIdent = id
					useShadowVar = true
				}
			}
		}
		varDecls := []ast.Stmt{}
		typeToVar := make(map[ast.Expr]string)
		caseTypes := []ast.Expr{}
		for _, stmt := range typeSwitch.Body.List {
			caseClause := stmt.(*ast.CaseClause)
			for _, typeExpr := range caseClause.List {
				if typeExpr != nil && !isNil(typeExpr) {
					caseTypes = append(caseTypes, typeExpr)
				}
			}
		}
		for i, typeExpr := range caseTypes {
			varName := fmt.Sprintf("errCase%d", i)
			if useShadowVar || (assignIdent != nil && i == 0) {
				varName = assignIdent.Name
			}
			var duplicate bool
			for j := 0; j < i; j++ {
				if typeToVar[caseTypes[j]] == varName {
					duplicate = true
					break
				}
			}
			if duplicate {
				varName = fmt.Sprintf("%s%d", varName, i)
			}
			typeToVar[typeExpr] = varName
			varDecls = append(varDecls, &ast.DeclStmt{
				Decl: &ast.GenDecl{
					Tok: token.VAR,
					Specs: []ast.Spec{&ast.ValueSpec{
						Names: []*ast.Ident{ast.NewIdent(varName)},
						Type:  typeExpr,
					}},
				},
			})
		}
		newSwitchStmt := &ast.SwitchStmt{Body: &ast.BlockStmt{List: make([]ast.Stmt, len(typeSwitch.Body.List))}}
		blockStmt := &ast.BlockStmt{List: append(varDecls, newSwitchStmt)}
		for i, stmt := range typeSwitch.Body.List {
			caseClause := stmt.(*ast.CaseClause)
			newCaseClause := &ast.CaseClause{Body: caseClause.Body}
			if len(caseClause.List) == 0 {
				newSwitchStmt.Body.List[i] = newCaseClause
				continue
			}
			newCaseClause.List = make([]ast.Expr, len(caseClause.List))
			for j, typeExpr := range caseClause.List {
				if isNil(typeExpr) {
					newCaseClause.List[j] = &ast.BinaryExpr{X: errExpr, Op: token.EQL, Y: typeExpr}
					continue
				}
				newCaseClause.List[j] = &ast.CallExpr{
					Fun: &ast.SelectorExpr{X: ast.NewIdent("errors"), Sel: ast.NewIdent("As")},
					Args: []ast.Expr{
						errExpr,
						&ast.UnaryExpr{Op: token.AND, X: ast.NewIdent(typeToVar[typeExpr])},
					},
				}
			}
			if assignIdent != nil && len(caseClause.List) > 0 {
				oldVarName := assignIdent.Name
				newVarName := typeToVar[caseClause.List[0]]
				if oldVarName != newVarName {
					visitor := func(n ast.Node) bool {
						if ident, ok := n.(*ast.Ident); ok && ident.Name == oldVarName {
							ident.Name = newVarName
						}
						return true
					}
					for _, bodyStmt := range newCaseClause.Body {
						ast.Inspect(bodyStmt, visitor)
					}
				}
			}
			newSwitchStmt.Body.List[i] = newCaseClause
		}
		if canFix {
			var buf bytes.Buffer
			printer.Fprint(&buf, token.NewFileSet(), blockStmt)
			diagnostic.SuggestedFixes = []analysis.SuggestedFix{{
				Message: "Convert type switch to use errors.As",
				TextEdits: []analysis.TextEdit{{
					Pos:     typeSwitch.Pos(),
					End:     typeSwitch.End(),
					NewText: buf.Bytes(),
				}},
			}}
		}
		lints = append(lints, diagnostic)
	}
	return lints
}

func isErrorTypeAssertion(info types.Info, typeAssert *ast.TypeAssertExpr) bool {
	return info.Types[typeAssert.X].Type.String() == "error"
}

func implementsError(t types.Type) bool {
	mset := types.NewMethodSet(t)
	for i := 0; i < mset.Len(); i++ {
		if mset.At(i).Kind() != types.MethodVal {
			continue
		}
		obj := mset.At(i).Obj()
		if obj.Name() == "Error" && obj.Type().String() == "func() string" {
			return true
		}
	}
	return false
}

func generateErrorVarName(originalName, typeName string) string {
	if originalName != "_" {
		return originalName
	}
	if lastDot := strings.LastIndex(typeName, "."); lastDot >= 0 {
		typeName = typeName[lastDot+1:]
	}
	if len(typeName) > 0 {
		firstChar := strings.ToLower(typeName[:1])
		if len(typeName) > 1 {
			return firstChar + typeName[1:]
		}
		return firstChar
	}
	return "anErr"
}
