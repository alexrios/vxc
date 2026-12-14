// Package paralleltest is the paralleltest linter of github.com/kunwardeep/paralleltest v1.0.16, owned by vxc: a test
// that does not call t.Parallel, a table of subtests that does not, and loop variables reused inside parallel subtests.
package paralleltest

import (
	"go/ast"
	"go/types"
	"go/version"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ast/inspector"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

const doc = `check that tests use t.Parallel() method
It also checks that the t.Parallel is used if multiple tests cases are run as part of single test.
As part of ensuring parallel tests works as expected it checks for reinitializing of the range value
over the test cases.(https://tinyurl.com/y6555cy6)
With the -checkcleanup flag, it also checks that defer is not used with t.Parallel (use t.Cleanup instead).`

// Analyzer is the paralleltest analyzer with the default settings.
var Analyzer = New(typedapi.ParalleltestSettings{})

// New returns the analyzer for the given settings, as the hosted paralleltest reads them: the loop-variable check
// is on for a package before go1.22 and off for the others, as the hosted wrapper switches it.
func New(s typedapi.ParalleltestSettings) *analysis.Analyzer {
	scoped := newChecker(s, true)
	loopVar := newChecker(s, false)
	return &analysis.Analyzer{
		Name: "paralleltest",
		Doc:  doc,
		Run: func(pass *analysis.Pass) (any, error) {
			report := pass.Report
			pass.Report = func(d analysis.Diagnostic) {
				d.Message = strings.TrimRight(d.Message, "\n")
				report(d)
			}
			if v := pass.Pkg.GoVersion(); v == "" || version.Compare(v, "go1.22") >= 0 {
				return scoped.run(pass)
			}
			return loopVar.run(pass)
		},
	}
}

// Configure builds the analyzer from a linters.settings.paralleltest entry.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeSettings[typedapi.ParalleltestSettings]("paralleltest", m)
	if err != nil {
		return nil, err
	}
	return New(s), nil
}

type checker struct {
	ignoreMissing         bool
	ignoreMissingSubtests bool
	ignoreLoopVar         bool
	checkCleanup          bool
}

func newChecker(s typedapi.ParalleltestSettings, ignoreLoopVar bool) *checker {
	return &checker{
		ignoreMissing:         s.IgnoreMissing,
		ignoreMissingSubtests: s.IgnoreMissingSubtests,
		ignoreLoopVar:         ignoreLoopVar,
		checkCleanup:          s.CheckCleanup,
	}
}

type testFunctionAnalysis struct {
	funcHasParallelMethod,
	funcCantParallelMethod,
	rangeStatementOverTestCasesExists,
	rangeStatementHasParallelMethod,
	rangeStatementCantParallelMethod,
	funcHasDeferStatement bool
	loopVariableUsedInRun *string
	numberOfTestRun       int
	positionOfTestRunNode []ast.Node
	rangeNode             ast.Node
	deferStatements       []ast.Node
}

type testRunAnalysis struct {
	hasParallel           bool
	cantParallel          bool
	numberOfTestRun       int
	positionOfTestRunNode []ast.Node
}

func (a *checker) analyzeTestRun(pass *analysis.Pass, n ast.Node, testVar string) testRunAnalysis {
	var analysis testRunAnalysis

	if methodRunIsCalledInTestFunction(n, testVar) {
		innerTestVar := getRunCallbackParameterName(n)
		analysis.numberOfTestRun++

		if callExpr, ok := n.(*ast.CallExpr); ok && len(callExpr.Args) > 1 {
			if funcLit, ok := callExpr.Args[1].(*ast.FuncLit); ok {
				ast.Inspect(funcLit, func(p ast.Node) bool {
					if !analysis.hasParallel {
						analysis.hasParallel = methodParallelIsCalledInTestFunction(p, innerTestVar)
					}
					if !analysis.cantParallel {
						analysis.cantParallel = parallelBlockingMethodIsCalledInTestFunction(p, innerTestVar)
					}
					return true
				})
			} else if ident, ok := callExpr.Args[1].(*ast.Ident); ok {
				foundFunc := false
				for _, file := range pass.Files {
					for _, decl := range file.Decls {
						if funcDecl, ok := decl.(*ast.FuncDecl); ok && funcDecl.Name.Name == ident.Name {
							foundFunc = true
							isReceivingTestContext, testParamName := isFunctionReceivingTestContext(funcDecl)
							if isReceivingTestContext {
								ast.Inspect(funcDecl, func(p ast.Node) bool {
									if !analysis.hasParallel {
										analysis.hasParallel = methodParallelIsCalledInTestFunction(p, testParamName)
									}
									return true
								})
							}
						}
					}
				}
				if !foundFunc {
					analysis.hasParallel = false
				}
			} else if builderCall, ok := callExpr.Args[1].(*ast.CallExpr); ok {
				analysis.hasParallel = a.checkBuilderFunctionForParallel(pass, builderCall)
			}
		}

		if !analysis.hasParallel && !analysis.cantParallel {
			analysis.positionOfTestRunNode = append(analysis.positionOfTestRunNode, n)
		}
	}

	return analysis
}

func (a *checker) analyzeTestFunction(pass *analysis.Pass, funcDecl *ast.FuncDecl) {
	var analysis testFunctionAnalysis

	isTest, testVar := isTestFunction(funcDecl)
	if !isTest {
		return
	}

	for _, l := range funcDecl.Body.List {
		switch v := l.(type) {
		case *ast.DeferStmt:
			if a.checkCleanup {
				analysis.funcHasDeferStatement = true
				analysis.deferStatements = append(analysis.deferStatements, v)
			}

		case *ast.ExprStmt:
			ast.Inspect(v, func(n ast.Node) bool {
				if !analysis.funcHasParallelMethod {
					analysis.funcHasParallelMethod = methodParallelIsCalledInTestFunction(n, testVar)
				}
				if !analysis.funcCantParallelMethod {
					analysis.funcCantParallelMethod = parallelBlockingMethodIsCalledInTestFunction(n, testVar)
				}
				runAnalysis := a.analyzeTestRun(pass, n, testVar)
				analysis.numberOfTestRun += runAnalysis.numberOfTestRun
				analysis.positionOfTestRunNode = append(analysis.positionOfTestRunNode, runAnalysis.positionOfTestRunNode...)
				return true
			})

		case *ast.RangeStmt:
			analysis.rangeNode = v

			var loopVars []types.Object
			for _, expr := range []ast.Expr{v.Key, v.Value} {
				if id, ok := expr.(*ast.Ident); ok {
					loopVars = append(loopVars, pass.TypesInfo.ObjectOf(id))
				}
			}

			ast.Inspect(v, func(n ast.Node) bool {
				if r, ok := n.(*ast.ExprStmt); ok {
					if methodRunIsCalledInRangeStatement(r.X, testVar) {
						innerTestVar := getRunCallbackParameterName(r.X)
						analysis.rangeStatementOverTestCasesExists = true

						if !analysis.rangeStatementHasParallelMethod {
							analysis.rangeStatementHasParallelMethod = methodParallelIsCalledInMethodRun(r.X, innerTestVar)
						}
						if !analysis.rangeStatementCantParallelMethod {
							analysis.rangeStatementCantParallelMethod = parallelBlockingMethodIsCalledInMethodRun(r.X, innerTestVar)
						}
						if !a.ignoreLoopVar && analysis.loopVariableUsedInRun == nil {
							if run, ok := r.X.(*ast.CallExpr); ok {
								analysis.loopVariableUsedInRun = loopVarReferencedInRun(run, loopVars, pass.TypesInfo)
							}
						}

						if callExpr, ok := r.X.(*ast.CallExpr); ok && len(callExpr.Args) > 1 {
							if funcLit, ok := callExpr.Args[1].(*ast.FuncLit); ok {
								ast.Inspect(funcLit, func(p ast.Node) bool {
									runAnalysis := a.analyzeTestRun(pass, p, innerTestVar)
									analysis.numberOfTestRun += runAnalysis.numberOfTestRun
									analysis.positionOfTestRunNode = append(analysis.positionOfTestRunNode, runAnalysis.positionOfTestRunNode...)
									return true
								})
							}
						}
					}
				}
				return true
			})
		}
	}

	if analysis.rangeStatementCantParallelMethod {
		analysis.funcCantParallelMethod = true
	}

	if !a.ignoreMissing && !analysis.funcHasParallelMethod && !analysis.funcCantParallelMethod {
		pass.Reportf(funcDecl.Pos(), "Function %s missing the call to method parallel\n", funcDecl.Name.Name)
	}

	if analysis.rangeStatementOverTestCasesExists && analysis.rangeNode != nil {
		if !analysis.rangeStatementHasParallelMethod && !analysis.rangeStatementCantParallelMethod {
			if !a.ignoreMissing && !a.ignoreMissingSubtests {
				pass.Reportf(analysis.rangeNode.Pos(), "Range statement for test %s missing the call to method parallel in test Run\n", funcDecl.Name.Name)
			}
		} else if analysis.loopVariableUsedInRun != nil && !a.ignoreLoopVar {
			pass.Reportf(analysis.rangeNode.Pos(), "Range statement for test %s does not reinitialise the variable %s\n", funcDecl.Name.Name, *analysis.loopVariableUsedInRun)
		}
	}

	if !a.ignoreMissing && !a.ignoreMissingSubtests {
		if analysis.numberOfTestRun > 1 && len(analysis.positionOfTestRunNode) > 0 {
			for _, n := range analysis.positionOfTestRunNode {
				pass.Reportf(n.Pos(), "Function %s missing the call to method parallel in the test run\n", funcDecl.Name.Name)
			}
		}
	}

	if a.checkCleanup && analysis.funcHasParallelMethod && analysis.funcHasDeferStatement {
		for _, deferStmt := range analysis.deferStatements {
			pass.Reportf(deferStmt.Pos(), "Function %s uses defer with t.Parallel, use t.Cleanup instead to ensure cleanup runs after parallel subtests complete", funcDecl.Name.Name)
		}
	}
}

func (a *checker) checkBuilderFunctionForParallel(pass *analysis.Pass, builderCall *ast.CallExpr) bool {
	var builderFuncName string
	switch fun := builderCall.Fun.(type) {
	case *ast.Ident:
		builderFuncName = fun.Name
	case *ast.SelectorExpr:
		builderFuncName = fun.Sel.Name
	default:
		return false
	}

	if builderFuncName == "" {
		return false
	}

	for _, file := range pass.Files {
		for _, decl := range file.Decls {
			funcDecl, ok := decl.(*ast.FuncDecl)
			if !ok || funcDecl.Name.Name != builderFuncName {
				continue
			}

			hasParallel := false
			ast.Inspect(funcDecl, func(n ast.Node) bool {
				returnStmt, ok := n.(*ast.ReturnStmt)
				if !ok || len(returnStmt.Results) == 0 {
					return true
				}

				for _, result := range returnStmt.Results {
					if funcLit, ok := result.(*ast.FuncLit); ok {
						var paramName string
						if funcLit.Type != nil && funcLit.Type.Params != nil && len(funcLit.Type.Params.List) > 0 {
							param := funcLit.Type.Params.List[0]
							if len(param.Names) > 0 {
								paramName = param.Names[0].Name
							}
						}

						if paramName != "" {
							ast.Inspect(funcLit, func(p ast.Node) bool {
								if methodParallelIsCalledInTestFunction(p, paramName) {
									hasParallel = true
									return false
								}
								return true
							})

							if hasParallel {
								return false
							}
						}
					}
				}
				return true
			})

			return hasParallel
		}
	}

	return false
}

func (a *checker) run(pass *analysis.Pass) (any, error) {
	inspector := inspector.New(pass.Files)

	nodeFilter := []ast.Node{
		(*ast.FuncDecl)(nil),
	}

	inspector.Preorder(nodeFilter, func(node ast.Node) {
		funcDecl := node.(*ast.FuncDecl)
		if !strings.HasSuffix(pass.Fset.File(funcDecl.Pos()).Name(), "_test.go") {
			return
		}
		a.analyzeTestFunction(pass, funcDecl)
	})

	return nil, nil
}

func methodParallelIsCalledInMethodRun(node ast.Node, testVar string) bool {
	return targetMethodIsCalledInMethodRun(node, testVar, "Parallel")
}

func parallelBlockingMethodIsCalledInMethodRun(node ast.Node, testVar string) bool {
	return targetMethodIsCalledInMethodRun(node, testVar, "Setenv") ||
		targetMethodIsCalledInMethodRun(node, testVar, "Chdir")
}

func targetMethodIsCalledInMethodRun(node ast.Node, testVar, targetMethod string) bool {
	var called bool
	switch callExp := node.(type) {
	case *ast.CallExpr:
		for _, arg := range callExp.Args {
			if !called {
				ast.Inspect(arg, func(n ast.Node) bool {
					if !called {
						called = exprCallHasMethod(n, testVar, targetMethod)
						return true
					}
					return false
				})
			}
		}
	}
	return called
}

func methodParallelIsCalledInTestFunction(node ast.Node, testVar string) bool {
	return exprCallHasMethod(node, testVar, "Parallel")
}

func methodRunIsCalledInRangeStatement(node ast.Node, testVar string) bool {
	return exprCallHasMethod(node, testVar, "Run")
}

func methodRunIsCalledInTestFunction(node ast.Node, testVar string) bool {
	return exprCallHasMethod(node, testVar, "Run")
}

func parallelBlockingMethodIsCalledInTestFunction(node ast.Node, testVar string) bool {
	return exprCallHasMethod(node, testVar, "Setenv") ||
		exprCallHasMethod(node, testVar, "Chdir")
}

func exprCallHasMethod(node ast.Node, receiverName, methodName string) bool {
	switch n := node.(type) {
	case *ast.CallExpr:
		if fun, ok := n.Fun.(*ast.SelectorExpr); ok {
			if receiver, ok := fun.X.(*ast.Ident); ok {
				return receiver.Name == receiverName && fun.Sel.Name == methodName
			}
		}
	}
	return false
}

func getRunCallbackParameterName(node ast.Node) string {
	if n, ok := node.(*ast.CallExpr); ok {
		if len(n.Args) < 2 {
			return ""
		}
		funcArg := n.Args[1]
		if fun, ok := funcArg.(*ast.FuncLit); ok {
			if len(fun.Type.Params.List) < 1 {
				return ""
			}
			firstArg := fun.Type.Params.List[0]
			if len(firstArg.Names) < 1 {
				return ""
			}
			return firstArg.Names[0].Name
		}
	}
	return ""
}

func isFunctionReceivingTestContext(funcDecl *ast.FuncDecl) (bool, string) {
	testMethodPackageType := "testing"
	testMethodStruct := "T"

	if funcDecl.Type.Params != nil && len(funcDecl.Type.Params.List) != 1 {
		return false, ""
	}

	param := funcDecl.Type.Params.List[0]
	if starExp, ok := param.Type.(*ast.StarExpr); ok {
		if selectExpr, ok := starExp.X.(*ast.SelectorExpr); ok {
			if selectExpr.Sel.Name == testMethodStruct {
				if s, ok := selectExpr.X.(*ast.Ident); ok {
					if len(param.Names) > 0 {
						return s.Name == testMethodPackageType, param.Names[0].Name
					}
				}
			}
		}
	}

	return false, ""
}

func isTestFunction(funcDecl *ast.FuncDecl) (bool, string) {
	testMethodPackageType := "testing"
	testMethodStruct := "T"
	testPrefix := "Test"

	if !strings.HasPrefix(funcDecl.Name.Name, testPrefix) {
		return false, ""
	}

	if funcDecl.Type.Params != nil && len(funcDecl.Type.Params.List) != 1 {
		return false, ""
	}

	param := funcDecl.Type.Params.List[0]
	if starExp, ok := param.Type.(*ast.StarExpr); ok {
		if selectExpr, ok := starExp.X.(*ast.SelectorExpr); ok {
			if selectExpr.Sel.Name == testMethodStruct {
				if s, ok := selectExpr.X.(*ast.Ident); ok {
					if len(param.Names) > 0 {
						return s.Name == testMethodPackageType, param.Names[0].Name
					}
				}
			}
		}
	}

	return false, ""
}

func loopVarReferencedInRun(call *ast.CallExpr, vars []types.Object, typeInfo *types.Info) (found *string) {
	if len(call.Args) != 2 {
		return
	}

	ast.Inspect(call.Args[1], func(n ast.Node) bool {
		ident, ok := n.(*ast.Ident)
		if !ok {
			return true
		}
		for _, o := range vars {
			if typeInfo.ObjectOf(ident) == o {
				found = &ident.Name
			}
		}
		return true
	})

	return
}
