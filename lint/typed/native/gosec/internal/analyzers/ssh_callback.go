package analyzers

import (
	"go/types"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/buildssa"
	"golang.org/x/tools/go/ssa"

	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/issue"
	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/ssautil"
)

const defaultSSHCallbackIssueDescription = "Stateful misuse of ssh.PublicKeyCallback leading to auth bypass"

func newSSHCallbackAnalyzer(id string, description string) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name:     id,
		Doc:      description,
		Run:      runSSHCallbackAnalysis,
		Requires: []*analysis.Analyzer{buildssa.Analyzer},
	}
}

type callbackInfo struct {
	makeClosure *ssa.MakeClosure
	closure     *ssa.Function
	storeInstr  ssa.Instruction
}

func runSSHCallbackAnalysis(pass *analysis.Pass) (any, error) {
	ssaResult, err := ssautil.GetSSAResult(pass)
	if err != nil {
		return nil, err
	}

	state := newSSHCallbackState(pass, ssaResult.SSA.SrcFuncs)
	defer state.Release()

	callbacks := state.findCallbackAssignments()

	if len(callbacks) == 0 {

		return nil, nil
	}

	var issues []*issue.Issue
	for _, cb := range callbacks {

		state.Reset()
		if issue := state.analyzeCallback(cb); issue != nil {
			issues = append(issues, issue)
		}
	}

	if len(issues) > 0 {
		return issues, nil
	}
	return nil, nil
}

type sshCallbackState struct {
	*baseAnalyzerState
	ssaFuncs []*ssa.Function
}

func newSSHCallbackState(pass *analysis.Pass, funcs []*ssa.Function) *sshCallbackState {
	return &sshCallbackState{
		baseAnalyzerState: newBaseState(pass),
		ssaFuncs:          funcs,
	}
}

func (s *sshCallbackState) findCallbackAssignments() []callbackInfo {
	var callbacks []callbackInfo

	if len(s.ssaFuncs) == 0 {
		return callbacks
	}

	traverseSSA(s.ssaFuncs, func(b *ssa.BasicBlock, instr ssa.Instruction) {

		store, ok := instr.(*ssa.Store)
		if !ok {
			return
		}

		fieldAddr, ok := store.Addr.(*ssa.FieldAddr)
		if !ok {
			return
		}

		xType := fieldAddr.X.Type()
		if xType == nil {
			return
		}

		underlyingType := xType
		if ptrType, ok := xType.(*types.Pointer); ok {
			underlyingType = ptrType.Elem()
		}

		namedType, ok := underlyingType.(*types.Named)
		if !ok {
			return
		}

		obj := namedType.Obj()
		if obj == nil {
			return
		}

		if obj.Name() != "ServerConfig" {
			return
		}

		structType, ok := namedType.Underlying().(*types.Struct)
		if !ok || fieldAddr.Field >= structType.NumFields() {
			return
		}

		field := structType.Field(fieldAddr.Field)
		if field.Name() != "PublicKeyCallback" {
			return
		}

		var closureFn *ssa.Function
		var makeClosure *ssa.MakeClosure

		switch val := store.Val.(type) {
		case *ssa.MakeClosure:

			makeClosure = val
			if fn, ok := val.Fn.(*ssa.Function); ok {
				closureFn = fn
			}
		case *ssa.Function:

			if val.Parent() != nil {

				closureFn = val
			}
		case *ssa.MakeInterface:

			if mc, ok := val.X.(*ssa.MakeClosure); ok {
				makeClosure = mc
				if fn, ok := mc.Fn.(*ssa.Function); ok {
					closureFn = fn
				}
			}
		}

		if closureFn == nil {
			return
		}

		callbacks = append(callbacks, callbackInfo{
			makeClosure: makeClosure,
			closure:     closureFn,
			storeInstr:  store,
		})
	})

	return callbacks
}

func (s *sshCallbackState) analyzeCallback(cb callbackInfo) *issue.Issue {
	if cb.closure == nil || cb.closure.Blocks == nil {
		return nil
	}

	if !s.hasWritesToCapturedVars(cb.closure, cb.makeClosure) {
		return nil
	}

	return newIssue(
		s.Pass.Analyzer.Name,
		defaultSSHCallbackIssueDescription,
		s.Pass.Fset,
		cb.storeInstr.Pos(),
		issue.High,
		issue.High,
	)
}

func (s *sshCallbackState) hasWritesToCapturedVars(closure *ssa.Function, mkClosure *ssa.MakeClosure) bool {

	freeVarSet := make(map[*ssa.FreeVar]ssa.Value)

	if mkClosure != nil {
		for i, fv := range closure.FreeVars {
			if i < len(mkClosure.Bindings) {
				freeVarSet[fv] = mkClosure.Bindings[i]
			}
		}
	} else {

		for _, fv := range closure.FreeVars {
			freeVarSet[fv] = nil
		}
	}

	for _, block := range closure.Blocks {
		for _, instr := range block.Instrs {
			if s.isWriteToCapturedVar(instr, freeVarSet) {
				return true
			}
		}
	}

	return false
}

func (s *sshCallbackState) isWriteToCapturedVar(instr ssa.Instruction, freeVarSet map[*ssa.FreeVar]ssa.Value) bool {
	switch inst := instr.(type) {
	case *ssa.Store:

		return s.isStoreToCapturedVar(inst, freeVarSet)

	case *ssa.MapUpdate:

		if fv, ok := inst.Map.(*ssa.FreeVar); ok {
			if _, captured := freeVarSet[fv]; captured {
				return true
			}
		}

		return s.isValueFromCapturedVar(inst.Map, freeVarSet, 0)

	case *ssa.Send:

		if fv, ok := inst.Chan.(*ssa.FreeVar); ok {
			if _, captured := freeVarSet[fv]; captured {
				return true
			}
		}
		return s.isValueFromCapturedVar(inst.Chan, freeVarSet, 0)
	}

	return false
}

func (s *sshCallbackState) isStoreToCapturedVar(store *ssa.Store, freeVarSet map[*ssa.FreeVar]ssa.Value) bool {

	if fv, ok := store.Addr.(*ssa.FreeVar); ok {
		if _, captured := freeVarSet[fv]; captured {
			return true
		}
	}

	if _, ok := store.Addr.(*ssa.Global); ok {
		return true
	}

	if unOp, ok := store.Addr.(*ssa.UnOp); ok {
		if fv, ok := unOp.X.(*ssa.FreeVar); ok {
			if _, captured := freeVarSet[fv]; captured {
				return true
			}
		}

		if _, ok := unOp.X.(*ssa.Global); ok {
			return true
		}
	}

	if fieldAddr, ok := store.Addr.(*ssa.FieldAddr); ok {
		if fv, ok := fieldAddr.X.(*ssa.FreeVar); ok {
			if _, captured := freeVarSet[fv]; captured {
				return true
			}
		}

		if unOp, ok := fieldAddr.X.(*ssa.UnOp); ok {
			if fv, ok := unOp.X.(*ssa.FreeVar); ok {
				if _, captured := freeVarSet[fv]; captured {
					return true
				}
			}
		}

		return s.isValueFromCapturedVar(fieldAddr.X, freeVarSet, 0)
	}

	if indexAddr, ok := store.Addr.(*ssa.IndexAddr); ok {
		if fv, ok := indexAddr.X.(*ssa.FreeVar); ok {
			if _, captured := freeVarSet[fv]; captured {
				return true
			}
		}
		return s.isValueFromCapturedVar(indexAddr.X, freeVarSet, 0)
	}

	return false
}

func (s *sshCallbackState) isValueFromCapturedVar(val ssa.Value, freeVarSet map[*ssa.FreeVar]ssa.Value, depth int) bool {

	if depth > 5 {
		return false
	}

	if s.Visited[val] {
		return false
	}
	s.Visited[val] = true

	switch v := val.(type) {
	case *ssa.FreeVar:
		_, captured := freeVarSet[v]
		return captured

	case *ssa.UnOp:

		return s.isValueFromCapturedVar(v.X, freeVarSet, depth+1)

	case *ssa.FieldAddr:

		return s.isValueFromCapturedVar(v.X, freeVarSet, depth+1)

	case *ssa.IndexAddr:

		return s.isValueFromCapturedVar(v.X, freeVarSet, depth+1)

	case *ssa.Phi:

		for _, edge := range v.Edges {
			if s.isValueFromCapturedVar(edge, freeVarSet, depth+1) {
				return true
			}
		}
	}

	return false
}
