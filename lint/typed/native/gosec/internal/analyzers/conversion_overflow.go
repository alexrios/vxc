package analyzers

import (
	"fmt"
	"go/types"
	"math"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/buildssa"
	"golang.org/x/tools/go/ssa"

	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/issue"
	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/ssautil"
)

func newConversionOverflowAnalyzer(id string, description string) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name:     id,
		Doc:      description,
		Run:      runConversionOverflow,
		Requires: []*analysis.Analyzer{buildssa.Analyzer},
	}
}

type conversionPair struct {
	src types.BasicKind
	dst types.BasicKind
}

type overflowState struct {
	*baseAnalyzerState
	msgCache map[conversionPair]string
}

func newOverflowState(pass *analysis.Pass) *overflowState {
	return &overflowState{
		baseAnalyzerState: newBaseState(pass),
		msgCache:          make(map[conversionPair]string),
	}
}

func runConversionOverflow(pass *analysis.Pass) (any, error) {
	ssaResult, err := ssautil.GetSSAResult(pass)
	if err != nil {
		return nil, fmt.Errorf("building ssa representation: %w", err)
	}

	state := newOverflowState(pass)
	defer state.Release()
	issues := []*issue.Issue{}
	for _, mcall := range ssaResult.SSA.SrcFuncs {
		state.Reset()
		for _, block := range mcall.DomPreorder() {
			for _, instr := range block.Instrs {
				switch instr := instr.(type) {
				case *ssa.Convert:
					srcInfo, err := getIntTypeInfo(instr.X.Type())
					if err != nil {
						continue
					}
					dstInfo, err := getIntTypeInfo(instr.Type())
					if err != nil {
						continue
					}

					if isSameWidthPlatformConversion(instr.X.Type(), instr.Type()) {
						continue
					}

					if hasOverflow(srcInfo, dstInfo) {
						if state.isSafeConversion(instr, dstInfo) {
							continue
						}

						srcBasic, _ := instr.X.Type().Underlying().(*types.Basic)
						dstBasic, _ := instr.Type().Underlying().(*types.Basic)

						if srcBasic == nil || dstBasic == nil {
							continue
						}

						pair := conversionPair{
							src: srcBasic.Kind(),
							dst: dstBasic.Kind(),
						}
						msg, ok := state.msgCache[pair]
						if !ok {
							msg = fmt.Sprintf("integer overflow conversion %s -> %s", srcBasic.Name(), dstBasic.Name())
							state.msgCache[pair] = msg
						}

						issues = append(issues, newIssue(pass.Analyzer.Name,
							msg,
							pass.Fset,
							instr.Pos(),
							issue.High,
							issue.Medium,
						))
					}
				}
			}
		}
	}

	if len(issues) > 0 {
		return issues, nil
	}
	return nil, nil
}

func (s *overflowState) isSafeConversion(instr *ssa.Convert, dstInt intTypeInfo) bool {

	if constVal, ok := instr.X.(*ssa.Const); ok {
		if isConstantInTypeRange(constVal, dstInt) {
			return true
		}
	}

	if s.hasRangeCheck(instr.X, dstInt, instr.Block()) {
		return true
	}
	return false
}

func hasOverflow(srcInfo, dstInfo intTypeInfo) bool {
	return srcInfo.Min < dstInfo.Min || srcInfo.Max > dstInfo.Max
}

func isSameWidthPlatformConversion(src, dst types.Type) bool {
	srcBasic, _ := src.Underlying().(*types.Basic)
	dstBasic, _ := dst.Underlying().(*types.Basic)
	if srcBasic == nil || dstBasic == nil {
		return false
	}
	return isPlatformWordType(srcBasic.Kind()) &&
		isPlatformWordType(dstBasic.Kind())
}

func isPlatformWordType(k types.BasicKind) bool {
	switch k {
	case types.Int, types.Uint, types.Uintptr:
		return true
	}
	return false
}

func (s *overflowState) hasRangeCheck(v ssa.Value, dstInt intTypeInfo, block *ssa.BasicBlock) bool {

	clear(s.Visited)

	res := s.Analyzer.ResolveRange(v, block)
	defer s.Analyzer.releaseResult(res)

	if explicitValsInRange(res.explicitPositiveVals, res.explicitNegativeVals, dstInt) {
		return true
	}

	if len(block.Preds) > 1 {
		allPredsSafe := true
		for _, pred := range block.Preds {
			if !s.isSafeFromPredecessor(v, dstInt, pred, block) {
				allPredsSafe = false
				break
			}
		}
		if allPredsSafe {
			return true
		}
	}

	isDefinitiveSafe := res.minValueSet && res.maxValueSet

	if !res.isRangeCheck && !isDefinitiveSafe {
		return false
	}

	return s.validateRangeLimits(v, res, dstInt)
}

func (s *overflowState) validateRangeLimits(v ssa.Value, res *rangeResult, dstInt intTypeInfo) bool {
	minValue, minValueSet, maxValue, maxValueSet := res.minValue, res.minValueSet, res.maxValue, res.maxValueSet
	isSrcUnsigned := isUint(v)

	if !isSrcUnsigned {
		if minValueSet && maxValueSet && toInt64(minValue) > toInt64(maxValue) {
			return true
		}
	}
	if isSrcUnsigned && minValueSet && maxValueSet && minValue > maxValue {
		return true
	}

	srcInt, err := getIntTypeInfo(v.Type())
	if err != nil {
		return false
	}

	if dstInt.Signed {
		if isSrcUnsigned {
			return maxValueSet && maxValue <= dstInt.Max
		}
		minSafe := true
		if srcInt.Min < dstInt.Min {
			minSafe = minValueSet && toInt64(minValue) >= dstInt.Min
		}
		maxSafe := true
		if srcInt.Max > dstInt.Max {
			maxSafe = maxValueSet && toInt64(maxValue) <= toInt64(dstInt.Max)
		}
		return minSafe && maxSafe
	}
	if isSrcUnsigned {
		return maxValueSet && maxValue <= dstInt.Max
	}
	minSafe := true
	if srcInt.Min < 0 {
		minBound := int64(0)
		if res.isRangeCheck && maxValueSet && toInt64(maxValue) > signedMaxForUnsignedSize(dstInt.Size) {
			minBound = signedMinForUnsignedSize(dstInt.Size)
		}
		minSafe = minValueSet && toInt64(minValue) >= minBound
	}
	maxSafe := true
	if srcInt.Max > dstInt.Max {
		maxSafe = maxValueSet && maxValue <= dstInt.Max
	}
	return minSafe && maxSafe
}

func signedMinForUnsignedSize(size int) int64 {
	if size >= 64 {
		return math.MinInt64
	}
	return -(int64(1) << (size - 1))
}

func signedMaxForUnsignedSize(size int) int64 {
	if size >= 64 {
		return math.MaxInt64
	}
	return (int64(1) << (size - 1)) - 1
}

func (s *overflowState) isSafeFromPredecessor(v ssa.Value, dstInt intTypeInfo, pred *ssa.BasicBlock, targetBlock *ssa.BasicBlock) bool {
	edgeValue := v
	if phi, ok := v.(*ssa.Phi); ok && phi.Block() == targetBlock {
		for i, p := range targetBlock.Preds {
			if p == pred && i < len(phi.Edges) {
				edgeValue = phi.Edges[i]
				break
			}
		}
	}

	if len(pred.Instrs) > 0 {
		if vIf, ok := pred.Instrs[len(pred.Instrs)-1].(*ssa.If); ok {
			for i, succ := range pred.Succs {
				if succ == targetBlock {
					result := s.Analyzer.getResultRangeForIfEdge(vIf, i == 0, edgeValue)
					defer s.Analyzer.releaseResult(result)
					if s.isSafeIfEdgeResult(edgeValue, dstInt, result) {
						return true
					}
				}
			}
		}
	}

	if len(pred.Preds) == 1 {
		parent := pred.Preds[0]
		if len(parent.Instrs) > 0 {
			if vIf, ok := parent.Instrs[len(parent.Instrs)-1].(*ssa.If); ok {
				for i, succ := range parent.Succs {
					if succ == pred {
						result := s.Analyzer.getResultRangeForIfEdge(vIf, i == 0, edgeValue)
						defer s.Analyzer.releaseResult(result)
						if s.isSafeIfEdgeResult(edgeValue, dstInt, result) {
							return true
						}
					}
				}
			}
		}
	}

	return false
}

func (s *overflowState) isSafeIfEdgeResult(v ssa.Value, dstInt intTypeInfo, result *rangeResult) bool {
	if !result.isRangeCheck {
		return false
	}

	isSrcUnsigned := isUint(v)
	if dstInt.Signed {
		if isSrcUnsigned {
			return result.maxValueSet && result.maxValue <= dstInt.Max
		}
		return (result.minValueSet && toInt64(result.minValue) >= dstInt.Min) && (result.maxValueSet && toInt64(result.maxValue) <= toInt64(dstInt.Max))
	}

	if isSrcUnsigned {
		return result.maxValueSet && result.maxValue <= dstInt.Max
	}

	return (result.minValueSet && toInt64(result.minValue) >= 0) && (result.maxValueSet && result.maxValue <= dstInt.Max)
}
