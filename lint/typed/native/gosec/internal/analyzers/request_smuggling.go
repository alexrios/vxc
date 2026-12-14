package analyzers

import (
	"go/constant"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/buildssa"
	"golang.org/x/tools/go/ssa"

	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/issue"
	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/ssautil"
)

const (
	msgConflictingHeaders = "Setting both Transfer-Encoding and Content-Length headers may enable request smuggling attacks"
)

func newRequestSmugglingAnalyzer(id string, description string) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name:     id,
		Doc:      description,
		Run:      runRequestSmugglingAnalysis,
		Requires: []*analysis.Analyzer{buildssa.Analyzer},
	}
}

func runRequestSmugglingAnalysis(pass *analysis.Pass) (any, error) {
	ssaResult, err := ssautil.GetSSAResult(pass)
	if err != nil {
		return nil, err
	}

	if len(ssaResult.SSA.SrcFuncs) == 0 {
		return nil, nil
	}

	state := newRequestSmugglingState(pass, ssaResult.SSA.SrcFuncs)
	defer state.Release()

	var issues []*issue.Issue

	traverseSSA(ssaResult.SSA.SrcFuncs, func(b *ssa.BasicBlock, instr ssa.Instruction) {

		state.trackHeaderOperation(instr)
	})

	headerIssues := state.detectHeaderConflicts()
	issues = append(issues, headerIssues...)

	if len(issues) > 0 {
		return issues, nil
	}
	return nil, nil
}

type requestSmugglingState struct {
	*baseAnalyzerState
	ssaFuncs []*ssa.Function

	headerOps map[ssa.Value]*headerTracker
}

type headerTracker struct {
	hasTransferEncoding bool
	hasContentLength    bool
	tePos               token.Pos
	clPos               token.Pos
}

func newRequestSmugglingState(pass *analysis.Pass, funcs []*ssa.Function) *requestSmugglingState {
	return &requestSmugglingState{
		baseAnalyzerState: newBaseState(pass),
		ssaFuncs:          funcs,
		headerOps:         make(map[ssa.Value]*headerTracker),
	}
}

func (s *requestSmugglingState) Release() {
	s.headerOps = nil
	s.baseAnalyzerState.Release()
}

func (s *requestSmugglingState) trackHeaderOperation(instr ssa.Instruction) {
	call, ok := instr.(*ssa.Call)
	if !ok {
		return
	}

	callee := call.Call.StaticCallee()
	if callee == nil || callee.Name() != "Set" {
		return
	}

	if !s.isHTTPHeaderSet(call) {
		return
	}

	if len(call.Call.Args) < 3 {
		return
	}

	headerKey := s.extractStringConstant(call.Call.Args[1])
	if headerKey == "" {
		return
	}

	writer := s.findResponseWriter(call)
	if writer == nil {
		return
	}

	if _, exists := s.headerOps[writer]; !exists {
		s.headerOps[writer] = &headerTracker{}
	}

	tracker := s.headerOps[writer]

	normalizedKey := strings.ToLower(headerKey)
	switch normalizedKey {
	case "transfer-encoding":
		tracker.hasTransferEncoding = true
		tracker.tePos = call.Pos()
	case "content-length":
		tracker.hasContentLength = true
		tracker.clPos = call.Pos()
	}
}

func (s *requestSmugglingState) isHTTPHeaderSet(call *ssa.Call) bool {
	callee := call.Call.StaticCallee()
	if callee == nil {
		return false
	}

	if callee.Signature == nil {
		return false
	}

	recv := callee.Signature.Recv()
	if recv == nil {
		return false
	}

	recvType := recv.Type()
	if recvType == nil {
		return false
	}

	namedType, ok := recvType.(*types.Named)
	if !ok {
		return false
	}

	obj := namedType.Obj()
	if obj == nil || obj.Name() != "Header" {
		return false
	}

	pkg := obj.Pkg()
	return pkg != nil && pkg.Path() == "net/http"
}

func (s *requestSmugglingState) extractStringConstant(val ssa.Value) string {
	if constVal, ok := val.(*ssa.Const); ok {
		if constVal.Value != nil && constVal.Value.Kind() == constant.String {
			return constant.StringVal(constVal.Value)
		}
	}
	return ""
}

func (s *requestSmugglingState) findResponseWriter(headerSetCall *ssa.Call) ssa.Value {

	if len(headerSetCall.Call.Args) == 0 {
		return nil
	}

	receiver := headerSetCall.Call.Args[0]

	for depth := 0; depth < 5; depth++ {
		switch v := receiver.(type) {
		case *ssa.Call:

			if s.isHeaderMethodCall(v) {

				if v.Call.IsInvoke() {
					return v.Call.Value
				}

				if len(v.Call.Args) > 0 {
					return v.Call.Args[0]
				}
				return nil
			}

			if len(v.Call.Args) > 0 {
				receiver = v.Call.Args[0]
			} else {
				return nil
			}

		case *ssa.Phi:

			if len(v.Edges) > 0 {
				receiver = v.Edges[0]
			} else {
				return nil
			}

		case *ssa.Parameter, *ssa.UnOp, *ssa.FieldAddr:

			return receiver

		default:
			return nil
		}
	}

	return nil
}

func (s *requestSmugglingState) isHeaderMethodCall(call *ssa.Call) bool {

	callee := call.Call.StaticCallee()
	if callee != nil {
		return callee.Name() == "Header"
	}

	if call.Call.IsInvoke() && call.Call.Method != nil {
		return call.Call.Method.Name() == "Header"
	}

	return false
}

func (s *requestSmugglingState) detectHeaderConflicts() []*issue.Issue {
	var issues []*issue.Issue

	for _, tracker := range s.headerOps {
		if tracker.hasTransferEncoding && tracker.hasContentLength {

			pos := tracker.clPos
			if tracker.tePos > tracker.clPos {
				pos = tracker.tePos
			}

			issue := newIssue(
				s.Pass.Analyzer.Name,
				msgConflictingHeaders,
				s.Pass.Fset,
				pos,
				issue.High,
				issue.High,
			)
			issues = append(issues, issue)
		}
	}

	return issues
}
