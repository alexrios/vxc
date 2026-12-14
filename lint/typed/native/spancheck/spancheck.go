// Package spancheck is the spancheck linter of github.com/jjti/go-spancheck, owned by vxc: an OpenTelemetry or OpenCensus
// span that is not ended, or whose error is not set or recorded, with golangci-lint's spancheck settings.
package spancheck

import (
	"go/ast"
	"go/types"
	"log"
	"regexp"
	"slices"
	"strings"
	"sync"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/ctrlflow"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
	"golang.org/x/tools/go/cfg"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

const stackLen = 32

type spanType int

const (
	spanUnset spanType = iota
	spanOpenTelemetry
	spanOpenCensus
)

const (
	selNameEnd         = "End"
	selNameSetStatus   = "SetStatus"
	selNameRecordError = "RecordError"
)

var spanTypes = sync.OnceValue(func() map[string]spanType {
	return map[string]spanType{
		"opentelemetry": spanOpenTelemetry,
		"opencensus":    spanOpenCensus,
	}
})

var errorType = sync.OnceValue(func() *types.Interface {
	return types.Universe.Lookup("error").Type().Underlying().(*types.Interface)
})

// Analyzer reports what the hosted spancheck reports with golangci-lint's default settings.
var Analyzer = New(typedapi.SpancheckSettings{})

// New returns the analyzer for the given settings, as golangci-lint builds it from them.
func New(s typedapi.SpancheckSettings) *analysis.Analyzer {
	return newAnalyzer(settingsConfig(s))
}

func settingsConfig(s typedapi.SpancheckSettings) *checkConfig {
	cfg := newDefaultConfig()
	if len(s.Checks) > 0 {
		cfg.enabledChecks = s.Checks
	}
	if len(s.IgnoreCheckSignatures) > 0 {
		cfg.ignoreChecksSignaturesSlice = s.IgnoreCheckSignatures
	}
	if len(s.ExtraStartSpanSignatures) > 0 {
		cfg.startSpanMatchersSlice = append(slices.Clone(cfg.startSpanMatchersSlice), s.ExtraStartSpanSignatures...)
	}
	return cfg
}

// Configure builds the analyzer from a linters.settings.spancheck entry.
func Configure(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeSpancheck(m)
	if err != nil {
		return nil, err
	}
	return New(s), nil
}

// ConfigureGolangci builds the analyzer and logs its settings warnings in golangci-lint's [WARN] format.
func ConfigureGolangci(m map[string]any) (*analysis.Analyzer, error) {
	s, err := typedapi.DecodeSpancheck(m)
	if err != nil {
		return nil, err
	}
	cfg := settingsConfig(s)
	cfg.warnings = golangciLog{}
	return newAnalyzer(cfg), nil
}

func newAnalyzer(config *checkConfig) *analysis.Analyzer {
	finalize := sync.OnceFunc(config.finalize)

	return &analysis.Analyzer{
		Name: "spancheck",
		Doc:  "Checks for mistakes with OpenTelemetry/Census spans.",
		Run: func(pass *analysis.Pass) (any, error) {
			finalize()
			return run(config)(pass)
		},
		Requires: []*analysis.Analyzer{
			ctrlflow.Analyzer,
			inspect.Analyzer,
		},
	}
}

func run(config *checkConfig) func(*analysis.Pass) (interface{}, error) {
	return func(pass *analysis.Pass) (interface{}, error) {
		inspect := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)

		nodeFilter := []ast.Node{
			(*ast.FuncLit)(nil),
			(*ast.FuncDecl)(nil),
		}
		inspect.Preorder(nodeFilter, func(n ast.Node) {
			runFunc(pass, n, config)
		})

		return nil, nil
	}
}

type spanVar struct {
	stmt     ast.Node
	id       *ast.Ident
	vr       *types.Var
	spanType spanType
}

func runFunc(pass *analysis.Pass, node ast.Node, config *checkConfig) {

	var funcScope *types.Scope
	switch v := node.(type) {
	case *ast.FuncLit:
		funcScope = pass.TypesInfo.Scopes[v.Type]
	case *ast.FuncDecl:
		funcScope = pass.TypesInfo.Scopes[v.Type]
		fnSig := pass.TypesInfo.ObjectOf(v.Name).String()

		if config.startSpanMatchersCustomRegex != nil && config.startSpanMatchersCustomRegex.MatchString(fnSig) {
			return
		}
	}

	spanVars := make(map[*ast.Ident]spanVar)

	stack := make([]ast.Node, 0, stackLen)
	ast.Inspect(node, func(n ast.Node) bool {
		switch n.(type) {
		case *ast.FuncLit:
			if len(stack) > 0 {
				return false
			}
		case nil:
			stack = stack[:len(stack)-1]
			return true
		}
		stack = append(stack, n)

		sType, isStart := isSpanStart(pass.TypesInfo, n, config.startSpanMatchers)
		if !isStart {
			return true
		}

		if !isCall(stack[len(stack)-2]) {
			return true
		}

		stmt := stack[len(stack)-3]
		id := getID(stmt)
		if id == nil {
			pass.ReportRangef(n, "span is unassigned, probable memory leak")
			return true
		}

		if id.Name == "_" {
			pass.ReportRangef(id, "span is unassigned, probable memory leak")
		} else if v, ok := pass.TypesInfo.Uses[id].(*types.Var); ok {
			if funcScope.Contains(v.Pos()) {
				spanVars[id] = spanVar{
					vr:       v,
					stmt:     stmt,
					id:       id,
					spanType: sType,
				}
			}
		} else if v, ok := pass.TypesInfo.Defs[id].(*types.Var); ok {
			spanVars[id] = spanVar{
				vr:       v,
				stmt:     stmt,
				id:       id,
				spanType: sType,
			}
		}

		return true
	})

	if len(spanVars) == 0 {
		return
	}

	cfgs := pass.ResultOf[ctrlflow.Analyzer].(*ctrlflow.CFGs)
	var g *cfg.CFG
	var sig *types.Signature
	switch node := node.(type) {
	case *ast.FuncDecl:
		sig, _ = pass.TypesInfo.Defs[node.Name].Type().(*types.Signature)
		g = cfgs.FuncDecl(node)
	case *ast.FuncLit:
		sig, _ = pass.TypesInfo.Types[node.Type].Type.(*types.Signature)
		g = cfgs.FuncLit(node)
	}
	if sig == nil {
		return
	}

	for _, sv := range spanVars {
		if config.endCheckEnabled {
			if ret := getMissingSpanCalls(pass, g, sv, selNameEnd, func(_ *analysis.Pass, ret *ast.ReturnStmt) *ast.ReturnStmt { return ret }, nil, config.startSpanMatchers); ret != nil {
				pass.ReportRangef(sv.stmt, "%s.End is not called on all paths, possible memory leak", sv.vr.Name())
				pass.ReportRangef(ret, "return can be reached without calling %s.End", sv.vr.Name())
			}
		}

		if config.setStatusEnabled {
			if ret := getMissingSpanCalls(pass, g, sv, selNameSetStatus, getErrorReturn, config.ignoreChecksSignatures, config.startSpanMatchers); ret != nil {
				pass.ReportRangef(sv.stmt, "%s.SetStatus is not called on all paths", sv.vr.Name())
				pass.ReportRangef(ret, "return can be reached without calling %s.SetStatus", sv.vr.Name())
			}
		}

		if config.recordErrorEnabled && sv.spanType == spanOpenTelemetry {
			if ret := getMissingSpanCalls(pass, g, sv, selNameRecordError, getErrorReturn, config.ignoreChecksSignatures, config.startSpanMatchers); ret != nil {
				pass.ReportRangef(sv.stmt, "%s.RecordError is not called on all paths", sv.vr.Name())
				pass.ReportRangef(ret, "return can be reached without calling %s.RecordError", sv.vr.Name())
			}
		}
	}
}

func isSpanStart(info *types.Info, n ast.Node, startSpanMatchers []spanStartMatcher) (spanType, bool) {
	sel, ok := n.(*ast.SelectorExpr)
	if !ok {
		return spanUnset, false
	}

	fnSig := info.ObjectOf(sel.Sel).String()

	for _, matcher := range startSpanMatchers {
		if matcher.signature.MatchString(fnSig) {
			return matcher.spanType, true
		}
	}

	return 0, false
}

func isCall(n ast.Node) bool {
	_, ok := n.(*ast.CallExpr)
	return ok
}

func getID(node ast.Node) *ast.Ident {
	switch stmt := node.(type) {
	case *ast.ValueSpec:
		if len(stmt.Names) > 1 {
			return stmt.Names[1]
		} else if len(stmt.Names) == 1 {
			return stmt.Names[0]
		}
	case *ast.AssignStmt:
		if len(stmt.Lhs) > 1 {
			id, _ := stmt.Lhs[1].(*ast.Ident)
			return id
		} else if len(stmt.Lhs) == 1 {
			id, _ := stmt.Lhs[0].(*ast.Ident)
			return id
		}
	}
	return nil
}

func getMissingSpanCalls(
	pass *analysis.Pass,
	g *cfg.CFG,
	sv spanVar,
	selName string,
	checkErr func(pass *analysis.Pass, ret *ast.ReturnStmt) *ast.ReturnStmt,
	ignoreCheckSig *regexp.Regexp,
	spanStartMatchers []spanStartMatcher,
) *ast.ReturnStmt {
	memo := make(map[*cfg.Block]bool)
	blockUses := func(pass *analysis.Pass, b *cfg.Block) bool {
		res, ok := memo[b]
		if !ok {
			res = usesCall(pass, b.Nodes, sv, selName, ignoreCheckSig, spanStartMatchers, 0)
			memo[b] = res
		}
		return res
	}

	var defBlock *cfg.Block
	var rest []ast.Node
outer:
	for _, b := range g.Blocks {
		for i, n := range b.Nodes {
			if n == sv.stmt {
				defBlock = b
				rest = b.Nodes[i+1:]
				break outer
			}
		}
	}

	if usesCall(pass, rest, sv, selName, ignoreCheckSig, spanStartMatchers, 0) {
		return nil
	}

	if ret := defBlock.Return(); ret != nil {
		return checkErr(pass, ret)
	}

	seen := make(map[*cfg.Block]bool)
	var search func(blocks []*cfg.Block) *ast.ReturnStmt
	search = func(blocks []*cfg.Block) *ast.ReturnStmt {
		for _, b := range blocks {
			if seen[b] {
				continue
			}
			seen[b] = true

			if _, ok := nestedBlockTypes()[b.Kind]; !ok {
				continue
			}

			if blockUses(pass, b) {
				continue
			}

			if ret := getErrorReturn(pass, b.Return()); ret != nil {
				return ret
			}

			if ret := getErrorReturn(pass, search(b.Succs)); ret != nil {
				return ret
			}
		}
		return nil
	}

	return search(defBlock.Succs)
}

var nestedBlockTypes = sync.OnceValue(func() map[cfg.BlockKind]struct{} {
	return map[cfg.BlockKind]struct{}{
		cfg.KindBody:            {},
		cfg.KindForBody:         {},
		cfg.KindForLoop:         {},
		cfg.KindIfElse:          {},
		cfg.KindIfThen:          {},
		cfg.KindLabel:           {},
		cfg.KindRangeBody:       {},
		cfg.KindRangeLoop:       {},
		cfg.KindSelectCaseBody:  {},
		cfg.KindSelectAfterCase: {},
		cfg.KindSwitchCaseBody:  {},
		cfg.KindSwitchNextCase:  {},
	}
})

func usesCall(
	pass *analysis.Pass,
	stmts []ast.Node,
	sv spanVar,
	selName string,
	ignoreCheckSig *regexp.Regexp,
	startSpanMatchers []spanStartMatcher,
	depth int,
) bool {
	if depth > 1 {
		return false
	}

	cfgs := pass.ResultOf[ctrlflow.Analyzer].(*ctrlflow.CFGs)

	found, reAssigned := false, false
	for _, subStmt := range stmts {
		stack := []ast.Node{}
		ast.Inspect(subStmt, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncLit:
				if len(stack) > 0 {
					g := cfgs.FuncLit(n)
					if g != nil && len(g.Blocks) > 0 {
						return usesCall(pass, g.Blocks[0].Nodes, sv, selName, ignoreCheckSig, startSpanMatchers, depth+1)
					}

					return false
				}
			case *ast.CallExpr:
				if ident, ok := n.Fun.(*ast.Ident); ok {
					fnSig := pass.TypesInfo.ObjectOf(ident).String()
					if ignoreCheckSig != nil && ignoreCheckSig.MatchString(fnSig) {
						found = true
						return false
					}
				}
			case *ast.DeferStmt:
				if n.Call == nil {
					break
				}

				f, ok := n.Call.Fun.(*ast.FuncLit)
				if !ok {
					break
				}

				if g := cfgs.FuncLit(f); g != nil && len(g.Blocks) > 0 {
					if selName == selNameEnd {
						for _, b := range g.Blocks {
							if b.Return() != nil && !usesCall(
								pass,
								b.Nodes,
								sv,
								selName,
								ignoreCheckSig,
								startSpanMatchers,
								depth+1,
							) {
								return false
							}
						}

						found = true
						return false
					}

					for _, b := range g.Blocks {
						if usesCall(
							pass,
							b.Nodes,
							sv,
							selName,
							ignoreCheckSig,
							startSpanMatchers,
							depth+1,
						) {
							found = true
							return false
						}
					}
				}
			case nil:
				if len(stack) > 0 {
					stack = stack[:len(stack)-1]
					return true
				}
				return false
			}
			stack = append(stack, n)

			_, isStart := isSpanStart(pass.TypesInfo, n, startSpanMatchers)
			if isStart {
				if id := getID(stack[len(stack)-3]); id != nil && id.Obj.Decl == sv.id.Obj.Decl {
					reAssigned = true
					return false
				}
			}

			if n, ok := n.(*ast.SelectorExpr); ok {
				if n.Sel.Name == selName {
					id, ok := n.X.(*ast.Ident)
					found = ok && id.Obj != nil && id.Obj.Decl == sv.id.Obj.Decl
				}

				fnSig := pass.TypesInfo.ObjectOf(n.Sel).String()
				if ignoreCheckSig != nil && ignoreCheckSig.MatchString(fnSig) {
					found = true
				}
			}

			return !found
		})
	}

	return found && !reAssigned
}

func getErrorReturn(pass *analysis.Pass, ret *ast.ReturnStmt) *ast.ReturnStmt {
	if ret == nil {
		return nil
	}

	for _, r := range ret.Results {
		if isErrorType(pass.TypesInfo.TypeOf(r)) {
			return ret
		}

		if r, ok := r.(*ast.CallExpr); ok {
			for _, err := range errorsByArg(pass, r) {
				if err {
					return ret
				}
			}
		}
	}

	return nil
}

func errorsByArg(pass *analysis.Pass, call *ast.CallExpr) []bool {
	switch t := pass.TypesInfo.Types[call].Type.(type) {
	case *types.Named:
		return []bool{isErrorType(t)}
	case *types.Pointer:
		return []bool{isErrorType(t)}
	case *types.Tuple:
		s := make([]bool, t.Len())
		for i := 0; i < t.Len(); i++ {
			switch et := t.At(i).Type().(type) {
			case *types.Named:
				s[i] = isErrorType(et)
			case *types.Pointer:
				s[i] = isErrorType(et)
			default:
				s[i] = false
			}
		}
		return s
	}
	return []bool{false}
}

func isErrorType(t types.Type) bool {
	return types.Implements(t, errorType())
}

type golangciLog struct{}

func (golangciLog) Write(p []byte) (int, error) {
	log.Default().Print("[WARN] " + strings.TrimPrefix(string(p), "spancheck: "))
	return len(p), nil
}
