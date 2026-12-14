package analyzers

import (
	"errors"
	"go/constant"
	"go/token"
	"go/types"
	"maps"
	"sync"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/buildssa"
	"golang.org/x/tools/go/ssa"

	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/issue"
	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/ssautil"
)

var errNoFound = errors.New("no found")

type bound int

const (
	lowerUnbounded bound = iota
	upperUnbounded
	unbounded
	upperBounded
	bounded
)

func newSliceBoundsAnalyzer(id string, description string) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name:     id,
		Doc:      description,
		Run:      runSliceBounds,
		Requires: []*analysis.Analyzer{buildssa.Analyzer},
	}
}

type valOffset struct {
	val    ssa.Value
	offset int
}

type sliceBoundsState struct {
	*baseAnalyzerState
	trackCache map[trackCacheKey]*trackCacheValue
	valQueue   []valOffset
}

var (
	trackValuePool = sync.Pool{
		New: func() any {
			return &trackCacheValue{
				violations: make([]ssa.Instruction, 0, 4),
				ifs:        make(map[ssa.If]*ssa.BinOp),
			}
		},
	}
	trackMapPool = sync.Pool{
		New: func() any {
			return make(map[trackCacheKey]*trackCacheValue, 32)
		},
	}
)

type trackCacheKey struct {
	node     ssa.Node
	sliceCap int
}

type trackCacheValue struct {
	violations []ssa.Instruction
	ifs        map[ssa.If]*ssa.BinOp
}

func newSliceBoundsState(pass *analysis.Pass) *sliceBoundsState {
	return &sliceBoundsState{
		baseAnalyzerState: newBaseState(pass),
		trackCache:        trackMapPool.Get().(map[trackCacheKey]*trackCacheValue),
		valQueue:          make([]valOffset, 0, 32),
	}
}

func (s *sliceBoundsState) Release() {
	if s.trackCache != nil {
		for _, res := range s.trackCache {
			if res != nil {
				res.Reset()
				trackValuePool.Put(res)
			}
		}
		clear(s.trackCache)
		trackMapPool.Put(s.trackCache)
		s.trackCache = nil
	}
	s.baseAnalyzerState.Release()
}

func (s *sliceBoundsState) acquireTrackCacheValue() *trackCacheValue {
	res := trackValuePool.Get().(*trackCacheValue)
	res.Reset()
	return res
}

func (s *sliceBoundsState) releaseTrackCacheValue(res *trackCacheValue) {
	if res != nil {
		res.Reset()
		trackValuePool.Put(res)
	}
}

func (v *trackCacheValue) Reset() {
	v.violations = v.violations[:0]
	clear(v.ifs)
}

func (s *sliceBoundsState) Reset() {
	s.baseAnalyzerState.Reset()
	for _, res := range s.trackCache {
		if res != nil {
			s.releaseTrackCacheValue(res)
		}
	}
	clear(s.trackCache)
}

func runSliceBounds(pass *analysis.Pass) (result any, err error) {
	defer func() {
		if r := recover(); r != nil {
			result = nil
			err = nil
		}
	}()

	ssaResult, err := ssautil.GetSSAResult(pass)
	if err != nil {
		return nil, err
	}

	state := newSliceBoundsState(pass)
	defer state.Release()
	issues := map[ssa.Instruction]*issue.Issue{}
	ifs := map[ssa.If]*ssa.BinOp{}
	var violations []ssa.Instruction
	for _, mcall := range ssaResult.SSA.SrcFuncs {
		state.Reset()
		for _, block := range mcall.DomPreorder() {
			for _, instr := range block.Instrs {
				switch instr := instr.(type) {
				case *ssa.Alloc:
					if sliceCap, ok := extractArrayLen(instr.Type()); ok {
						allocRefs := instr.Referrers()
						if allocRefs == nil {
							break
						}
						for _, refInstr := range *allocRefs {
							if slice, ok := refInstr.(*ssa.Slice); ok {
								if slice.Parent() != nil {
									l, h, maxIdx := getSliceBounds(slice)
									violations = violations[:0]
									if maxIdx > 0 {
										if !isThreeIndexSliceInsideBounds(l, h, maxIdx, sliceCap) {
											violations = append(violations, slice)
										}
									} else {
										if !isSliceInsideBounds(0, sliceCap, l, h) {
											violations = append(violations, slice)
										}
									}
									newCap := computeSliceNewCap(l, h, maxIdx, sliceCap)
									state.trackSliceBounds(0, newCap, slice, &violations, ifs)
									for _, s := range violations {
										switch s := s.(type) {
										case *ssa.Slice:
											issues[s] = newIssue(
												pass.Analyzer.Name,
												"slice bounds out of range",
												pass.Fset,
												s.Pos(),
												issue.Low,
												issue.High)
										case *ssa.IndexAddr:

											if s.X == instr {
												continue
											}
											issues[s] = newIssue(
												pass.Analyzer.Name,
												"slice index out of range",
												pass.Fset,
												s.Pos(),
												issue.Low,
												issue.High)
										}
									}
								}
							}
						}
					}
				case *ssa.IndexAddr:
					if instr.X == nil {
						break
					}
					switch indexInstr := instr.X.(type) {
					case *ssa.Const:
						if _, ok := indexInstr.Type().Underlying().(*types.Slice); ok {
							if indexInstr.Value == nil {
								issues[instr] = newIssue(
									pass.Analyzer.Name,
									"slice index out of range",
									pass.Fset,
									instr.Pos(),
									issue.Low,
									issue.High)

								break
							}
						}
					case *ssa.Alloc:
						if instr.Pos() > 0 {
							if arrayLen, ok := extractArrayLen(indexInstr.Type()); ok {
								indexValue, err := state.extractIntValueIndexAddr(instr, arrayLen)
								if err == nil && !isSliceIndexInsideBounds(arrayLen, indexValue) {
									issues[instr] = newIssue(
										pass.Analyzer.Name,
										"slice index out of range",
										pass.Fset,
										instr.Pos(),
										issue.Low,
										issue.High)
								}
							}
						}
					}
				}
			}
		}
	}

	for ifref, binop := range ifs {
		bound, value, err := extractBinOpBound(binop)

		var loopVar ssa.Value
		var lenOffset int
		var isLenBound bool

		if err != nil {

			if v, off, ok := extractLenBound(binop); ok {
				loopVar = v
				lenOffset = off
				isLenBound = true
				bound = upperBounded
			} else {
				continue
			}
		}

		ifBlock := ifref.Block()
		if ifBlock == nil {
			continue
		}
		for i, block := range ifBlock.Succs {
			if i == 1 {
				bound = invBound(bound)
			}
			var processBlock func(block *ssa.BasicBlock, depth int)
			processBlock = func(block *ssa.BasicBlock, depth int) {
				if depth == maxDepth {
					return
				}
				depth++
				for _, instr := range block.Instrs {
					if _, ok := issues[instr]; ok {
						switch bound {
						case lowerUnbounded:
							break
						case upperUnbounded, unbounded:
							delete(issues, instr)
						case upperBounded:
							switch tinstr := instr.(type) {
							case *ssa.Slice:
								_, _, m := getSliceBounds(tinstr)
								if !isLenBound && isSliceInsideBounds(0, value, m, value) {
									delete(issues, instr)
								}
							case *ssa.IndexAddr:
								if isLenBound {
									if idxOffset, ok := extractIndexOffset(tinstr.Index, loopVar); ok {
										if lenOffset+idxOffset-1 < 0 {
											delete(issues, instr)
										}
									}
								} else {
									if indexValue, ok := getConstantInt64(tinstr.Index); ok {
										if isSliceIndexInsideBounds(value, int(indexValue)) {
											delete(issues, instr)
										}
									}
								}
							}
						case bounded:
							switch tinstr := instr.(type) {
							case *ssa.Slice:
								_, _, m := getSliceBounds(tinstr)
								if isSliceInsideBounds(value, value, m, value) {
									delete(issues, instr)
								}
							case *ssa.IndexAddr:
								if indexValue, ok := getConstantInt64(tinstr.Index); ok {
									if int(indexValue) == value {
										delete(issues, instr)
									}
								}
							}
						}
					} else if nestedIfInstr, ok := instr.(*ssa.If); ok {

						if nestedIfBlock := nestedIfInstr.Block(); nestedIfBlock != nil {
							for _, nestedBlock := range nestedIfBlock.Succs {
								processBlock(nestedBlock, depth)
							}
						}
					}
				}
			}

			processBlock(block, 0)
		}
	}

	foundIssues := []*issue.Issue{}
	for _, v := range issues {
		foundIssues = append(foundIssues, v)
	}
	if len(foundIssues) > 0 {
		return foundIssues, nil
	}
	return nil, nil
}

func extractLenBound(binop *ssa.BinOp) (ssa.Value, int, bool) {
	if binop == nil {
		return nil, 0, false
	}

	if binop.Op != token.LSS {
		return nil, 0, false
	}

	var loopVar ssa.Value
	var lenOffset int

	loopVar = binop.X

	if _, isConst := binop.Y.(*ssa.Const); isConst {

		return nil, 0, false
	}

	if rhsBinOp, ok := binop.Y.(*ssa.BinOp); ok && (rhsBinOp.Op == token.ADD || rhsBinOp.Op == token.SUB) {
		var constVal int
		var foundConst bool

		if val, ok := getConstantInt64(rhsBinOp.Y); ok {
			constVal = int(val)
			foundConst = true
		} else if val, ok := getConstantInt64(rhsBinOp.X); ok {
			constVal = int(val)
			foundConst = true
		}

		if foundConst {
			switch rhsBinOp.Op {
			case token.ADD:

				lenOffset = constVal
			case token.SUB:
				if _, isConstOnLeft := rhsBinOp.X.(*ssa.Const); isConstOnLeft {

					foundConst = false
				} else {

					lenOffset = -constVal
				}
			}
			if foundConst {
				return loopVar, lenOffset, true
			}
		}
	}

	if lhsBinOp, ok := binop.X.(*ssa.BinOp); ok && (lhsBinOp.Op == token.ADD || lhsBinOp.Op == token.SUB) {
		var constVal int
		var varVal ssa.Value
		var found bool

		if val, ok := getConstantInt64(lhsBinOp.Y); ok {
			constVal = int(val)
			varVal = lhsBinOp.X
			found = true
		} else if val, ok := getConstantInt64(lhsBinOp.X); ok {
			constVal = int(val)
			varVal = lhsBinOp.Y
			found = true
		}

		if found {
			loopVar = varVal
			switch lhsBinOp.Op {
			case token.ADD:

				lenOffset = -constVal
			case token.SUB:

				lenOffset = constVal
			}
			return loopVar, lenOffset, true
		}
	}

	return loopVar, 0, true
}

func extractIndexOffset(indexVal ssa.Value, loopVar ssa.Value) (int, bool) {
	if indexVal == loopVar {
		return 0, true
	}

	if binOp, ok := indexVal.(*ssa.BinOp); ok {
		switch binOp.Op {
		case token.ADD:
			if binOp.X == loopVar {
				if val, ok := getConstantInt64(binOp.Y); ok {
					return int(val), true
				}
			}
			if binOp.Y == loopVar {
				if val, ok := getConstantInt64(binOp.X); ok {
					return int(val), true
				}
			}
		case token.SUB:
			if binOp.X == loopVar {
				if val, ok := getConstantInt64(binOp.Y); ok {
					return int(-val), true
				}
			}
		}
	}
	return 0, false
}

func decomposeIndex(v ssa.Value) (ssa.Value, int) {
	if binOp, ok := v.(*ssa.BinOp); ok {
		switch binOp.Op {
		case token.ADD:
			if val, ok := getConstantInt64(binOp.Y); ok {
				base, offset := decomposeIndex(binOp.X)
				return base, offset + int(val)
			}
			if val, ok := getConstantInt64(binOp.X); ok {
				base, offset := decomposeIndex(binOp.Y)
				return base, offset + int(val)
			}
		case token.SUB:
			if val, ok := getConstantInt64(binOp.Y); ok {
				base, offset := decomposeIndex(binOp.X)
				return base, offset - int(val)
			}
		}
	}
	return v, 0
}

func (s *sliceBoundsState) trackSliceBounds(depth int, sliceCap int, slice ssa.Node, violations *[]ssa.Instruction, ifs map[ssa.If]*ssa.BinOp) {
	if depth == maxDepth {
		return
	}
	depth++

	key := trackCacheKey{slice, sliceCap}
	if res, ok := s.trackCache[key]; ok {
		if res == nil {
			return
		}
		*violations = append(*violations, res.violations...)
		maps.Copy(ifs, res.ifs)
		return
	}
	s.trackCache[key] = nil

	res := s.acquireTrackCacheValue()
	localViolations := &res.violations
	localIfs := res.ifs

	if violations == nil {
		violations = &[]ssa.Instruction{}
	}
	referrers := slice.Referrers()
	if referrers != nil {
		for _, refinstr := range *referrers {
			switch refinstr := refinstr.(type) {
			case *ssa.Slice:
				s.checkAllSlicesBounds(depth, sliceCap, refinstr, localViolations, localIfs)
				switch refinstr.X.(type) {
				case *ssa.Alloc, *ssa.Parameter, *ssa.Slice:
					l, h, maxIdx := getSliceBounds(refinstr)
					newCap := computeSliceNewCap(l, h, maxIdx, sliceCap)
					s.trackSliceBounds(depth, newCap, refinstr, localViolations, localIfs)
				}
			case *ssa.IndexAddr:
				if indexValue, ok := getConstantInt64(refinstr.Index); ok && !isSliceIndexInsideBounds(sliceCap, int(indexValue)) {
					*localViolations = append(*localViolations, refinstr)
				}
				indexValue, err := s.extractIntValueIndexAddr(refinstr, sliceCap)
				if err == nil && !isSliceIndexInsideBounds(sliceCap, indexValue) {
					*localViolations = append(*localViolations, refinstr)
				}
			case *ssa.Call:
				if ifref, cond := extractSliceIfLenCondition(refinstr); ifref != nil && cond != nil {
					localIfs[*ifref] = cond
				} else {
					parPos := -1
					for pos, arg := range refinstr.Call.Args {
						if a, ok := arg.(*ssa.Slice); ok && a == slice {
							parPos = pos
						}
					}
					if fn, ok := refinstr.Call.Value.(*ssa.Function); ok {
						if len(fn.Params) > parPos && parPos > -1 {
							param := fn.Params[parPos]
							s.trackSliceBounds(depth, sliceCap, param, localViolations, localIfs)
						}
					}
				}
			}
		}
	}

	*violations = append(*violations, *localViolations...)
	maps.Copy(ifs, localIfs)
	s.trackCache[key] = res
}

func (s *sliceBoundsState) extractIntValueIndexAddr(refinstr *ssa.IndexAddr, sliceCap int) (int, error) {
	base, offset := decomposeIndex(refinstr.Index)
	var sliceIncr int

	canNormalizeToBase := func(bin *ssa.BinOp) bool {
		if bin == nil || refinstr == nil {
			return false
		}
		binBlock := bin.Block()
		idxBlock := refinstr.Block()
		if binBlock == nil || idxBlock == nil {
			return false
		}
		if binBlock != idxBlock {
			return true
		}
		binPos := -1
		idxPos := -1
		for i, ins := range binBlock.Instrs {
			if ins == bin {
				binPos = i
			}
			if ins == refinstr {
				idxPos = i
			}
			if binPos >= 0 && idxPos >= 0 {
				break
			}
		}
		if binPos < 0 || idxPos < 0 {
			return false
		}
		return binPos < idxPos
	}

	if val, ok := getConstantInt64(base); ok {
		finalIdx := int(val) + offset
		if !isSliceIndexInsideBounds(sliceCap+sliceIncr, finalIdx) {
			return finalIdx, nil
		}

		return 0, errNoFound
	}

	if p, ok := base.(*ssa.Phi); ok {
		var start int
		var hasStart bool
		var next ssa.Value
		for _, edge := range p.Edges {

			if edge == nil {
				continue
			}
			eBase, eOffset := decomposeIndex(edge)
			if val, ok := getConstantInt64(eBase); ok {
				start = int(val) + eOffset
				hasStart = true

				if !isSliceIndexInsideBounds(sliceCap+sliceIncr, start+offset) {
					return start + offset, nil
				}
			} else {
				next = edge
			}
		}

		if hasStart && next != nil {

			nBase, nOffset := decomposeIndex(next)
			var searchVals [3]ssa.Value
			searchVals[0] = p
			searchVals[1] = nBase
			numVals := 2
			if nBase != next {
				searchVals[2] = next
				numVals = 3
			}

			for _, v := range searchVals[:numVals] {
				if v == nil {
					continue
				}
				refs := v.Referrers()
				if refs == nil {
					continue
				}
				for _, r := range *refs {
					if bin, ok := r.(*ssa.BinOp); ok {

						bound, limit, err := extractBinOpBound(bin)
						if err == nil {
							incr := 0
							if bin.Op == token.LSS {
								incr = -1
							}
							maxV := limit + incr

							boundAdjust := 0
							if (v == next && base != next && canNormalizeToBase(bin)) || (v == nBase && nBase != p && base != nBase) {
								boundAdjust = -nOffset
							}

							if bound == lowerUnbounded || bound == upperBounded {
								finalMaxV := maxV + boundAdjust
								if !isSliceIndexInsideBounds(sliceCap+sliceIncr, finalMaxV+offset) {
									return finalMaxV + offset, nil
								}
							}
						} else if _, off, ok := extractLenBound(bin); ok {

							limit := sliceCap
							incr := -1
							maxV := limit + off + incr

							boundAdjust := 0
							if (v == next && base != next && canNormalizeToBase(bin)) || (v == nBase && nBase != p && base != nBase) {
								boundAdjust = -nOffset
							}
							finalMaxV := maxV + boundAdjust
							if !isSliceIndexInsideBounds(sliceCap+sliceIncr, finalMaxV+offset) {
								return finalMaxV + offset, nil
							}
						}
					}
				}
			}
		}
	}

	s.valQueue = s.valQueue[:0]
	s.valQueue = append(s.valQueue, valOffset{base, offset})
	clear(s.Visited)
	depth := 0

	head := 0
	for head < len(s.valQueue) && depth < maxDepth {
		levelSize := len(s.valQueue) - head
		for i := 0; i < levelSize; i++ {
			item := s.valQueue[head]
			head++
			if s.Visited[item.val] {
				continue
			}
			s.Visited[item.val] = true

			idxRefs := item.val.Referrers()
			if idxRefs == nil {
				continue
			}
			for _, instr := range *idxRefs {
				switch instr := instr.(type) {
				case *ssa.BinOp:
					switch instr.Op {
					case token.ADD:
						if val, ok := getConstantInt64(instr.Y); ok {
							s.valQueue = append(s.valQueue, valOffset{instr, item.offset - int(val)})
						}
					case token.SUB:
						if val, ok := getConstantInt64(instr.Y); ok {
							s.valQueue = append(s.valQueue, valOffset{instr, item.offset + int(val)})
						}
					case token.LSS, token.LEQ, token.GTR, token.GEQ:

						if _, ok := item.val.(*ssa.Phi); !ok {
							_, index, err := extractBinOpBound(instr)
							if err != nil {
								continue
							}
							incr := 0
							if instr.Op == token.LSS {
								incr = -1
							}

							if !isSliceIndexInsideBounds(sliceCap+sliceIncr, index+incr+item.offset) {
								return index + item.offset, nil
							}
						}
					}
				}
			}
		}
		depth++
	}

	return 0, errNoFound
}

func (s *sliceBoundsState) checkAllSlicesBounds(depth int, sliceCap int, slice *ssa.Slice, violations *[]ssa.Instruction, ifs map[ssa.If]*ssa.BinOp) {
	if depth == maxDepth {
		return
	}
	depth++
	if violations == nil {
		violations = &[]ssa.Instruction{}
	}
	sliceLow, sliceHigh, sliceMax := getSliceBounds(slice)
	if sliceMax > 0 {
		if !isThreeIndexSliceInsideBounds(sliceLow, sliceHigh, sliceMax, sliceCap) {
			*violations = append(*violations, slice)
		}
	} else {
		if !isSliceInsideBounds(0, sliceCap, sliceLow, sliceHigh) {
			*violations = append(*violations, slice)
		}
	}
	switch slice.X.(type) {
	case *ssa.Alloc, *ssa.Parameter, *ssa.Slice:
		l, h, maxIdx := getSliceBounds(slice)
		newCap := computeSliceNewCap(l, h, maxIdx, sliceCap)
		s.trackSliceBounds(depth, newCap, slice, violations, ifs)
	}

	references := slice.Referrers()
	if references == nil {
		return
	}
	for _, ref := range *references {
		switch r := ref.(type) {
		case *ssa.Slice:
			s.checkAllSlicesBounds(depth, sliceCap, r, violations, ifs)
			switch r.X.(type) {
			case *ssa.Alloc, *ssa.Parameter, *ssa.Slice:
				l, h, maxIdx := getSliceBounds(r)
				newCap := computeSliceNewCap(l, h, maxIdx, sliceCap)
				s.trackSliceBounds(depth, newCap, r, violations, ifs)
			}
		}
	}
}

func extractSliceIfLenCondition(call *ssa.Call) (*ssa.If, *ssa.BinOp) {
	if builtInLen, ok := call.Call.Value.(*ssa.Builtin); ok {
		if builtInLen.Name() == "len" {
			refs := []ssa.Instruction{}
			if call.Referrers() != nil {
				refs = append(refs, *call.Referrers()...)
			}
			depth := 0
			for len(refs) > 0 && depth < maxDepth {
				newrefs := []ssa.Instruction{}
				for _, ref := range refs {
					if binop, ok := ref.(*ssa.BinOp); ok {
						binoprefs := binop.Referrers()
						for _, ref := range *binoprefs {
							if ifref, ok := ref.(*ssa.If); ok {
								return ifref, binop
							}
							newrefs = append(newrefs, ref)
						}
					}
				}
				refs = newrefs
				depth++
			}

		}
	}
	return nil, nil
}

func invBound(bound bound) bound {
	switch bound {
	case lowerUnbounded:
		return upperUnbounded
	case upperUnbounded:
		return lowerUnbounded
	case upperBounded:
		return unbounded
	case unbounded:
		return upperBounded
	case bounded:
		return bounded
	default:
		return unbounded
	}
}

var errExtractBinOp = errors.New("unable to extract constant from binop")

func extractBinOpBound(binop *ssa.BinOp) (bound, int, error) {
	if binop == nil {
		return lowerUnbounded, 0, errExtractBinOp
	}
	if binop.X != nil {
		if x, ok := binop.X.(*ssa.Const); ok {
			if x.Value == nil {
				return lowerUnbounded, 0, errExtractBinOp
			}
			val, ok := constant.Int64Val(x.Value)
			if !ok {
				return lowerUnbounded, 0, errExtractBinOp
			}
			value := int(val)
			switch binop.Op {
			case token.LSS, token.LEQ:
				return upperUnbounded, value, nil
			case token.GTR, token.GEQ:
				return lowerUnbounded, value, nil
			case token.EQL:
				return bounded, value, nil
			case token.NEQ:
				return unbounded, value, nil
			}
		}
	}
	if binop.Y != nil {
		if y, ok := binop.Y.(*ssa.Const); ok {
			if y.Value == nil {
				return lowerUnbounded, 0, errExtractBinOp
			}
			val, ok := constant.Int64Val(y.Value)
			if !ok {
				return lowerUnbounded, 0, errExtractBinOp
			}
			value := int(val)
			switch binop.Op {
			case token.LSS, token.LEQ:
				return lowerUnbounded, value, nil
			case token.GTR, token.GEQ:
				return upperUnbounded, value, nil
			case token.EQL:
				return bounded, value, nil
			case token.NEQ:
				return unbounded, value, nil
			}
		}
	}
	return lowerUnbounded, 0, errExtractBinOp
}

func isSliceIndexInsideBounds(h int, index int) bool {
	return (0 <= index && index < h)
}

func extractArrayLen(t types.Type) (int, bool) {
	if ptr, ok := t.Underlying().(*types.Pointer); ok {
		t = ptr.Elem()
	}
	if arr, ok := t.Underlying().(*types.Array); ok {
		return int(arr.Len()), true
	}
	return 0, false
}
