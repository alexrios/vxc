// Package gocritic ports github.com/go-critic/go-critic checker by checker.
// Configure selects the native checkers and resolves their parameters.
package gocritic

import (
	"fmt"
	"go/ast"
	"go/token"
	"io"
	"os"
	"sync"

	"github.com/go-critic/go-critic/linter"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"

	"github.com/versatile-sh/vxc/lint/typed/native/gocritic/settings"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

var warnings io.Writer = os.Stderr

// SetWarnings redirects warnings about checker settings and returns a function that restores the previous writer.
func SetWarnings(w io.Writer) func() {
	prev := warnings
	warnings = w
	return func() { warnings = prev }
}

var checkers = sync.OnceValue(func() map[string]checker {
	return map[string]checker{
		"appendAssign":             newAppendAssign,
		"appendCombine":            newAppendCombine,
		"badCond":                  newBadCond,
		"badRegexp":                newBadRegexp,
		"boolExprSimplify":         newBoolExprSimplify,
		"builtinShadow":            newBuiltinShadow,
		"builtinShadowDecl":        newBuiltinShadowDecl,
		"captLocal":                newCaptLocal,
		"caseOrder":                newCaseOrder,
		"codegenComment":           newCodegenComment,
		"commentFormatting":        newCommentFormatting,
		"commentedOutCode":         newCommentedOutCode,
		"commentedOutImport":       newCommentedOutImport,
		"defaultCaseOrder":         newDefaultCaseOrder,
		"deferInLoop":              newDeferInLoop,
		"deprecatedComment":        newDeprecatedComment,
		"docStub":                  newDocStub,
		"dupBranchBody":            newDupBranchBody,
		"dupCase":                  newDupCase,
		"dupImport":                newDupImport,
		"dupOption":                newDupOption,
		"dupSubExpr":               newDupSubExpr,
		"elseif":                   newElseif,
		"emptyFallthrough":         newEmptyFallthrough,
		"evalOrder":                newEvalOrder,
		"exitAfterDefer":           newExitAfterDefer,
		"filepathJoin":             newFilepathJoin,
		"flagName":                 newFlagName,
		"hexLiteral":               newHexLiteral,
		"hugeParam":                newHugeParam,
		"ifElseChain":              newIfElseChain,
		"importShadow":             newImportShadow,
		"initClause":               newInitClause,
		"mapKey":                   newMapKey,
		"methodExprCall":           newMethodExprCall,
		"nestingReduce":            newNestingReduce,
		"newDeref":                 newNewDeref,
		"nilValReturn":             newNilValReturn,
		"octalLiteral":             newOctalLiteral,
		"paramTypeCombine":         newParamTypeCombine,
		"ptrToRefParam":            newPtrToRefParam,
		"rangeAppendAll":           newRangeAppendAll,
		"rangeExprCopy":            newRangeExprCopy,
		"rangeValCopy":             newRangeValCopy,
		"regexpPattern":            newRegexpPattern,
		"regexpSimplify":           newRegexpSimplify,
		"singleCaseSwitch":         newSingleCaseSwitch,
		"sloppyReassign":           newSloppyReassign,
		"sloppyTypeAssert":         newSloppyTypeAssert,
		"sortSlice":                newSortSlice,
		"sqlQuery":                 newSqlQuery,
		"todoCommentWithoutDetail": newTodoCommentWithoutDetail,
		"tooManyResultsChecker":    newTooManyResultsChecker,
		"truncateCmp":              newTruncateCmp,
		"typeAssertChain":          newTypeAssertChain,
		"typeDefFirst":             newTypeDefFirst,
		"typeSwitchVar":            newTypeSwitchVar,
		"typeUnparen":              newTypeUnparen,
		"underef":                  newUnderef,
		"unlabelStmt":              newUnlabelStmt,
		"unlambda":                 newUnlambda,
		"unnamedResult":            newUnnamedResult,
		"unnecessaryBlock":         newUnnecessaryBlock,
		"unnecessaryDefer":         newUnnecessaryDefer,
		"weakCond":                 newWeakCond,
		"whyNoLint":                newWhyNoLint,
	}
})

func run(target string, quiet bool, pass *analysis.Pass, selected []*linter.CheckerInfo, report func(string, Warning)) error {
	ctx := newContext(pass, target)
	checks := checkers()
	rules := ruleguardCheckers()
	var embedded rgWalk
	steps := make([]walker, len(selected))
	var name string
	ctx.warn = func(w Warning) { report(name, w) }
	for i, check := range selected {
		warn := func(w Warning) { report(check.Name, w) }
		switch {
		case check.Name == "ruleguard":
			w, err := newRuleguard(pass, check.Params, warn, quiet)
			if err != nil {
				return &CheckerError{Name: check.Name, Err: err}
			}
			steps[i] = w
		case checks[check.Name] != nil:
			ctx.params = check.Params
			steps[i] = checks[check.Name](ctx)
		case rules[check.Name].check != nil:
			steps[i] = embedded.add(rules[check.Name], warn)
		default:
			return fmt.Errorf("gocritic: no native checker for %s", check.Name)
		}
	}
	for file := range pass.ResultOf[inspect.Analyzer].(*inspector.Inspector).Root().Children() {
		f := file.Node().(*ast.File)
		ctx.file = file
		embedded.walk(file, &rgRun{pass: pass, file: f, goVer: ctx.goVersion})
		for i, step := range steps {
			ctx.params = selected[i].Params
			name = selected[i].Name
			step.walkFile(f)
		}
	}
	return nil
}

// Analyzer is the default gocritic analyzer.
var Analyzer = mustConfigure()

func mustConfigure() *analysis.Analyzer {
	a, err := Configure(nil)
	if err != nil {
		panic(err)
	}
	return a
}

// Configure builds the analyzer for the linter settings m; settings the hosted linter rejects are rejected with its error.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	return configure(m, false)
}

// ConfigureQuiet suppresses nonfatal ruleguard logs as golangci-lint does during analysis.
func ConfigureQuiet(m map[string]any) (*analysis.Analyzer, error) {
	return configure(m, true)
}

func configure(m map[string]any, quiet bool) (*analysis.Analyzer, error) {
	var s typedapi.GocriticSettings
	if m != nil {
		var err error
		s, err = typedapi.DecodeSettings[typedapi.GocriticSettings]("gocritic", m)
		if err != nil {
			return nil, err
		}
	}
	prepare := sync.OnceValues(func() ([]*linter.CheckerInfo, error) {
		infos, err := settings.Select(s, checkerInfo(), warnings)
		if err != nil {
			return nil, err
		}
		params, err := settings.Params(s, infos, warnings)
		if err != nil {
			return nil, err
		}
		for _, p := range params {
			p.Param.Value = p.Value
		}
		return infos, nil
	})
	if len(m) > 0 {
		if _, err := prepare(); err != nil {
			return nil, fmt.Errorf("gocritic settings: %w", err)
		}
	}
	return &analysis.Analyzer{
		Name:     "gocritic",
		Doc:      "runs go-critic checkers with compatible gocritic settings",
		Requires: []*analysis.Analyzer{inspect.Analyzer},
		Run: func(pass *analysis.Pass) (any, error) {
			selected, err := prepare()
			if err != nil {
				return nil, err
			}
			err = run(s.Go, quiet, pass, selected, func(name string, w Warning) { pass.Report(diagnostic(name, w)) })
			if err != nil {
				return nil, err
			}
			return nil, nil
		},
	}, nil
}

// Warning is one go-critic finding: its position, its text and the optional edit that go-critic suggests for it.
type Warning struct {
	Pos  token.Pos
	Text string
	Fix  *analysis.TextEdit
}

func diagnostic(name string, w Warning) analysis.Diagnostic {
	d := analysis.Diagnostic{Pos: w.Pos, Message: name + ": " + w.Text}
	if w.Fix != nil {
		d.SuggestedFixes = []analysis.SuggestedFix{{TextEdits: []analysis.TextEdit{*w.Fix}}}
	}
	return d
}

// CheckerError identifies a checker that failed to initialize.
type CheckerError struct {
	Name string
	Err  error
}

// Error names the checker and its initialisation failure.
func (e *CheckerError) Error() string { return "gocritic: " + e.Name + ": " + e.Err.Error() }

// Unwrap returns the initialisation failure.
func (e *CheckerError) Unwrap() error { return e.Err }
