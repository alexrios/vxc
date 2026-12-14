package analyzers

import (
	"fmt"
	"go/constant"
	"go/token"
	"slices"
	"strings"
	"sync"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/buildssa"
	"golang.org/x/tools/go/ssa"

	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/issue"
	"github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/ssautil"
)

const defaultIssueDescription = "Use of hardcoded IV/nonce for encryption"

var tracked = sync.OnceValue(func() map[string][]int {
	return map[string][]int{
		"(crypto/cipher.AEAD).Seal":     {4, 1},
		"crypto/cipher.NewCBCEncrypter": {2, 1},
		"crypto/cipher.NewCFBEncrypter": {2, 1},
		"crypto/cipher.NewCTREncrypter": {2, 1},
		"crypto/cipher.NewCTR":          {2, 1},
		"crypto/cipher.NewOFB":          {2, 1},
		"crypto/cipher.NewCFB":          {2, 1},
		"crypto/cipher.NewCBC":          {2, 1},
	}
})

var dynamicFuncs = sync.OnceValue(func() map[string]bool {
	return map[string]bool{
		"crypto/rand.Read": true,
		"io.ReadFull":      true,
	}
})

var dynamicPkgs = sync.OnceValue(func() map[string]bool {
	return map[string]bool{
		"crypto/rand": true,
		"io":          true,
	}
})

var cipherPkgPrefixes = sync.OnceValue(func() []string {
	return []string{
		"crypto/cipher",
		"crypto/aes",
	}
})

const (
	statusVisiting = 1 << 0
	statusHard     = 1 << 1
	statusDyn      = 1 << 2
)

func newHardCodedNonce(id string, description string) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name:     id,
		Doc:      description,
		Run:      runHardCodedNonce,
		Requires: []*analysis.Analyzer{buildssa.Analyzer},
	}
}

func runHardCodedNonce(pass *analysis.Pass) (any, error) {
	ssaResult, err := ssautil.GetSSAResult(pass)
	if err != nil {
		return nil, err
	}

	state := newAnalysisState(pass, ssaResult.SSA.SrcFuncs)
	defer state.Release()

	args := state.getInitialArgs(tracked())
	var issues []*issue.Issue
	for _, argInfo := range args {
		state.Reset()
		i, err := state.raiseIssue(argInfo.val, "", argInfo.instr)
		if err != nil {
			return issues, fmt.Errorf("raising issue error: %w", err)
		}
		issues = append(issues, i...)
	}
	return issues, nil
}

type analysisState struct {
	*baseAnalyzerState
	ssaFuncs   []*ssa.Function
	usageCache map[ssa.Value]uint8
	callerMap  map[string][]*ssa.Call
}

var (
	usageCachePool = sync.Pool{
		New: func() any {
			return make(map[ssa.Value]uint8, 64)
		},
	}
	callerMapPool = sync.Pool{
		New: func() any {
			return make(map[string][]*ssa.Call, 32)
		},
	}
)

type ssaValueAndInstr struct {
	val   ssa.Value
	instr ssa.Instruction
}

func newAnalysisState(pass *analysis.Pass, funcs []*ssa.Function) *analysisState {
	s := &analysisState{
		baseAnalyzerState: newBaseState(pass),
		ssaFuncs:          funcs,
		usageCache:        usageCachePool.Get().(map[ssa.Value]uint8),
		callerMap:         callerMapPool.Get().(map[string][]*ssa.Call),
	}
	buildCallerMap(funcs, s.callerMap)
	return s
}

func (s *analysisState) Release() {
	if s.usageCache != nil {
		clear(s.usageCache)
		usageCachePool.Put(s.usageCache)
		s.usageCache = nil
	}
	if s.callerMap != nil {
		clear(s.callerMap)
		callerMapPool.Put(s.callerMap)
		s.callerMap = nil
	}
	s.baseAnalyzerState.Release()
}

func isAEADOpenCall(c *ssa.Call) bool {
	if c.Call.IsInvoke() && c.Call.Method != nil {
		name := c.Call.Method.FullName()

		return strings.Contains(name, "AEAD") && strings.HasSuffix(name, "Open")
	}
	return false
}

func (s *analysisState) getInitialArgs(tracked map[string][]int) []ssaValueAndInstr {
	var result []ssaValueAndInstr
	traverseSSA(s.ssaFuncs, func(b *ssa.BasicBlock, i ssa.Instruction) {
		if c, ok := i.(*ssa.Call); ok {
			if c.Call.IsInvoke() {

				if isAEADOpenCall(c) {
					return
				}
				name := c.Call.Method.FullName()
				if info, ok := tracked[name]; ok {
					if len(c.Call.Args) == info[0] {
						result = append(result, ssaValueAndInstr{
							val:   c.Call.Args[info[1]],
							instr: c,
						})
					}
				}
				return
			}

			clear(s.ClosureCache)
			var funcs []*ssa.Function
			s.ResolveFuncs(c.Call.Value, &funcs)
			for _, fn := range funcs {
				name := fn.String()
				if info, ok := tracked[name]; ok {
					if len(c.Call.Args) == info[0] {
						result = append(result, ssaValueAndInstr{
							val:   c.Call.Args[info[1]],
							instr: c,
						})
						break
					}
					continue
				}

				name = fn.Name()
				if fn.Pkg != nil && fn.Pkg.Pkg != nil {
					name = fn.Pkg.Pkg.Path() + "." + name
				}
				if info, ok := tracked[name]; ok {
					if len(c.Call.Args) == info[0] {
						result = append(result, ssaValueAndInstr{
							val:   c.Call.Args[info[1]],
							instr: c,
						})
						break
					}
				}
			}
		}
	})
	return result
}

func (s *analysisState) raiseIssue(val ssa.Value, issueDescription string, fromInstr ssa.Instruction) ([]*issue.Issue, error) {
	if s.Visited[val] {
		return nil, nil
	}
	s.Visited[val] = true

	res := s.analyzeUsage(val)
	foundDyn := res&statusDyn != 0

	if foundDyn {
		if s.allTaintedEventsCovered(val, fromInstr) {
			return nil, nil
		}
	}

	if issueDescription == "" {
		issueDescription = defaultIssueDescription
	}

	var allIssues []*issue.Issue
	switch v := val.(type) {
	case *ssa.Slice:
		if s.isHardcoded(v.X) {
			issueDescription += " by passing hardcoded slice/array"
		}
		return s.raiseIssue(v.X, issueDescription, fromInstr)
	case *ssa.UnOp:
		if v.Op == token.MUL {
			if s.isHardcoded(v.X) {
				issueDescription += " by passing pointer which points to hardcoded variable"
			}
			return s.raiseIssue(v.X, issueDescription, fromInstr)
		}
	case *ssa.Convert:
		if v.Type().String() == "[]byte" && v.X.Type().String() == "string" {
			if s.isHardcoded(v.X) {
				issueDescription += " by passing converted string"
			}
		}
		return s.raiseIssue(v.X, issueDescription, fromInstr)
	case *ssa.Const:
		issueDescription += " by passing hardcoded constant"
		allIssues = append(allIssues, newIssue(s.Pass.Analyzer.Name, issueDescription, s.Pass.Fset, fromInstr.Pos(), issue.High, issue.High))
	case *ssa.Global:
		issueDescription += " by passing hardcoded global"
		allIssues = append(allIssues, newIssue(s.Pass.Analyzer.Name, issueDescription, s.Pass.Fset, fromInstr.Pos(), issue.High, issue.High))
	case *ssa.Alloc:
		switch v.Comment {
		case "slicelit":
			issueDescription += " by passing hardcoded slice literal"
			allIssues = append(allIssues, newIssue(s.Pass.Analyzer.Name, issueDescription, s.Pass.Fset, fromInstr.Pos(), issue.High, issue.High))
		case "makeslice":
			res := s.analyzeUsage(v)
			foundHard := res&statusHard != 0
			if foundHard {
				if s.allTaintedEventsCovered(v, fromInstr) {
					return nil, nil
				}
				issueDescription += " by passing a buffer from make modified with hardcoded values"
				allIssues = append(allIssues, newIssue(s.Pass.Analyzer.Name, issueDescription, s.Pass.Fset, fromInstr.Pos(), issue.High, issue.High))
			} else {
				if s.allTaintedEventsCovered(v, fromInstr) {
					return nil, nil
				}
				issueDescription += " by passing a zeroed buffer from make"
				allIssues = append(allIssues, newIssue(s.Pass.Analyzer.Name, issueDescription, s.Pass.Fset, fromInstr.Pos(), issue.High, issue.High))
			}
		default:

			if refs := v.Referrers(); refs != nil {
				for _, ref := range *refs {
					if store, ok := ref.(*ssa.Store); ok && store.Addr == v {
						issues, err := s.raiseIssue(store.Val, issueDescription, fromInstr)
						if err != nil {
							return nil, err
						}
						allIssues = append(allIssues, issues...)
					}
				}
			}
		}
	case *ssa.MakeSlice:
		res := s.analyzeUsage(v)
		foundDyn := res&statusDyn != 0
		foundHard := res&statusHard != 0
		if foundHard {
			issueDescription += " by passing a buffer from make modified with hardcoded values"
			allIssues = append(allIssues, newIssue(s.Pass.Analyzer.Name, issueDescription, s.Pass.Fset, fromInstr.Pos(), issue.High, issue.High))
		} else if !foundDyn {
			issueDescription += " by passing a zeroed buffer from make"
			allIssues = append(allIssues, newIssue(s.Pass.Analyzer.Name, issueDescription, s.Pass.Fset, fromInstr.Pos(), issue.High, issue.High))
		}
	case *ssa.Call:
		if s.isHardcoded(v) {
			issueDescription += " by passing a value from function which returns hardcoded value"
			allIssues = append(allIssues, newIssue(s.Pass.Analyzer.Name, issueDescription, s.Pass.Fset, fromInstr.Pos(), issue.High, issue.High))
		}
	case *ssa.Parameter:
		if v.Parent() != nil {
			parentName := v.Parent().String()
			paramIdx := -1
			for i, p := range v.Parent().Params {
				if p == v {
					paramIdx = i
					break
				}
			}
			if paramIdx != -1 {
				numParams := len(v.Parent().Params)
				issueDescription += " by passing a parameter to a function and"
				if callers, ok := s.callerMap[parentName]; ok {
					for _, c := range callers {
						if len(c.Call.Args) == numParams {
							issues, err := s.raiseIssue(c.Call.Args[paramIdx], issueDescription, c)
							if err != nil {
								return nil, err
							}
							allIssues = append(allIssues, issues...)
						}
					}
				}
			}
		}
	}
	return allIssues, nil
}

func (s *analysisState) isHardcoded(val ssa.Value) bool {
	if s.Depth > maxDepth {
		return false
	}
	s.Depth++
	defer func() { s.Depth-- }()

	switch v := val.(type) {
	case *ssa.Const, *ssa.Global:
		return true
	case *ssa.Convert:
		return s.isHardcoded(v.X)
	case *ssa.Slice:
		return s.isHardcoded(v.X)
	case *ssa.UnOp:
		if v.Op == token.MUL {
			return s.isHardcoded(v.X)
		}
	case *ssa.Alloc:
		return v.Comment == "slicelit"
	case *ssa.MakeSlice:
		res := s.analyzeUsage(v)
		foundDyn := res&statusDyn != 0
		foundHard := res&statusHard != 0
		return foundHard || !foundDyn
	case *ssa.Call:
		if fn, ok := v.Call.Value.(*ssa.Function); ok {

			if s.FuncMap[fn] {
				return false
			}
			s.FuncMap[fn] = true
			defer delete(s.FuncMap, fn)
			return s.isFuncReturnsHardcoded(fn)
		}
	case *ssa.Parameter:
		if v.Parent() != nil {

			if s.FuncMap[v.Parent()] {
				return false
			}
			s.FuncMap[v.Parent()] = true
			defer delete(s.FuncMap, v.Parent())

			name := v.Parent().Name()
			if v.Parent().Pkg != nil && v.Parent().Pkg.Pkg != nil {
				name = v.Parent().Pkg.Pkg.Path() + "." + name
			}
			if calls, ok := s.callerMap[name]; ok {
				for _, call := range calls {
					for i, param := range v.Parent().Params {
						if param == v && i < len(call.Call.Args) {
							if s.isHardcoded(call.Call.Args[i]) {
								return true
							}
						}
					}
				}
			}
		}
	}
	return false
}

func (s *analysisState) isFuncReturnsHardcoded(fn *ssa.Function) bool {
	for _, block := range fn.Blocks {
		for _, instr := range block.Instrs {
			if ret, ok := instr.(*ssa.Return); ok {
				if slices.ContainsFunc(ret.Results, s.isHardcoded) {
					return true
				}
			}
		}
	}
	return false
}

func (s *analysisState) analyzeUsage(val ssa.Value) uint8 {
	if val == nil {
		return 0
	}
	if s.Depth > maxDepth {
		return statusDyn
	}
	if res, ok := s.usageCache[val]; ok {
		return res
	}
	s.usageCache[val] = statusVisiting

	s.Depth++
	defer func() { s.Depth-- }()

	var res uint8
	switch v := val.(type) {
	case *ssa.Const, *ssa.Global:
		res |= statusHard
	case *ssa.Alloc:
		if v.Comment == "slicelit" {
			res |= statusHard
		}
	case *ssa.Convert:
		res |= s.analyzeUsage(v.X)
	case *ssa.Slice:
		res |= s.analyzeUsage(v.X)
	case *ssa.UnOp:
		if v.Op == token.MUL {
			res |= s.analyzeUsage(v.X)
		}
	case *ssa.Call:
		if s.isHardcoded(v) {
			res |= statusHard
		}
	case *ssa.Parameter:
		if s.isHardcoded(v) {
			res |= statusHard
		}
	}

	if refs := val.Referrers(); refs != nil {
		for _, ref := range *refs {
			res |= s.analyzeReferrer(ref, val)
			if (res&statusDyn != 0) && (res&statusHard != 0) {
				finalRes := res & (^uint8(statusVisiting))
				s.usageCache[val] = finalRes
				return finalRes
			}
		}
	}

	if sl, ok := val.(*ssa.Slice); ok && (res&statusDyn == 0) {
		if sourceRefs := sl.X.Referrers(); sourceRefs != nil {
			for _, sr := range *sourceRefs {
				if other, ok := sr.(*ssa.Slice); ok && other != sl {
					if isSubSlice(sl, other) {
						otherRes := s.analyzeUsage(other)
						if (otherRes&(^uint8(statusVisiting)))&statusDyn != 0 {
							res |= statusDyn
							break
						}
					}
				}
			}
		}
	}

	finalRes := res & (^uint8(statusVisiting))
	s.usageCache[val] = finalRes
	return finalRes
}

func (s *analysisState) analyzeReferrer(ref ssa.Instruction, val ssa.Value) uint8 {
	var res uint8
	switch r := ref.(type) {
	case *ssa.Call:
		isDynamic := false
		isCipher := false
		callValue := r.Call.Value

		if fn, ok := callValue.(*ssa.Function); ok && fn.Pkg != nil && fn.Pkg.Pkg != nil {
			path := fn.Pkg.Pkg.Path()
			funcName := path + "." + fn.Name()
			if dynamicFuncs()[funcName] {
				isDynamic = true
			} else {
				for _, prefix := range cipherPkgPrefixes() {
					if strings.HasPrefix(path, prefix) {
						isCipher = true
						break
					}
				}
			}
		} else if r.Call.IsInvoke() && r.Call.Method != nil && r.Call.Method.Pkg() != nil {

			path := r.Call.Method.Pkg().Path()
			if dynamicPkgs()[path] {
				isDynamic = true
			} else {
				for _, prefix := range cipherPkgPrefixes() {
					if strings.HasPrefix(path, prefix) {
						isCipher = true
						break
					}
				}
			}
		} else {

			callStr := callValue.String()
			for k := range dynamicFuncs() {
				if strings.Contains(callStr, k) {
					isDynamic = true
					break
				}
			}
			if !isDynamic {
				for _, prefix := range cipherPkgPrefixes() {
					if strings.Contains(callStr, prefix) {
						isCipher = true
						break
					}
				}
			}
		}

		if isDynamic {
			return res | statusDyn
		}
		if isCipher {
			return res
		}

		clear(s.ClosureCache)
		var funcs []*ssa.Function
		s.ResolveFuncs(callValue, &funcs)
		if len(funcs) == 0 {

			return statusDyn
		}
		for _, fn := range funcs {
			for i, arg := range r.Call.Args {
				if arg == val && i < len(fn.Params) {
					res |= s.analyzeUsage(fn.Params[i])
				}
			}
		}
		return res

	case *ssa.Slice:
		if refs := r.Referrers(); refs != nil {
			for _, ref := range *refs {
				res |= s.analyzeReferrer(ref, r)
			}
		}
		if !isFullSlice(r, s.Analyzer.BufferedLen(r.X)) {
			res &= ^uint8(statusDyn)
		}
	case *ssa.IndexAddr, *ssa.Index, *ssa.Lookup:
		if vVal, ok := r.(ssa.Value); ok {
			rRes := s.analyzeUsage(vVal)
			res |= (rRes & statusHard)
		}
	case *ssa.UnOp:
		if r.Op == token.MUL {
			res |= s.analyzeUsage(r)
		}
	case *ssa.Convert:
		res |= s.analyzeUsage(r)
	case *ssa.Store:
		if r.Addr == val {
			valRes := s.analyzeUsage(r.Val)
			res |= (valRes & statusHard)
			res |= (valRes & statusDyn)
		}
	}
	return res
}

func (s *analysisState) allTaintedEventsCovered(val ssa.Value, usage ssa.Instruction) bool {

	var actions []rangeAction

	v := val
	for {
		s.collectTaintedEvents(v, usage, &actions)
		s.collectCoveredRanges(v, usage, &actions)

		if unop, ok := v.(*ssa.UnOp); ok && unop.Op == token.MUL {
			v = unop.X
		} else if sl, ok := v.(*ssa.Slice); ok {
			v = sl.X
		} else if conv, ok := v.(*ssa.Convert); ok {
			v = conv.X
		} else if idx, ok := v.(*ssa.IndexAddr); ok {
			v = idx.X
		} else if alloc, ok := v.(*ssa.Alloc); ok {

			found := false
			if refs := alloc.Referrers(); refs != nil {
				for _, ref := range *refs {
					if st, ok := ref.(*ssa.Store); ok && st.Addr == alloc {
						v = st.Val
						found = true
						break
					}
				}
			}
			if !found {
				break
			}
		} else {
			break
		}
	}

	var bufLen int64
	if alloc, ok := v.(*ssa.Alloc); ok {
		bufLen = s.Analyzer.BufferedLen(alloc)
		if alloc.Comment == "slicelit" || alloc.Comment == "makeslice" {
			actions = append(actions, rangeAction{
				Instr:  alloc,
				Range:  byteRange{0, bufLen},
				IsSafe: false,
			})
		}
	} else if mk, ok := v.(*ssa.MakeSlice); ok {
		if l, ok := getConstantInt64(mk.Len); ok && l > 0 {
			bufLen = l
			actions = append(actions, rangeAction{
				Instr:  mk,
				Range:  byteRange{0, bufLen},
				IsSafe: false,
			})
		}
	} else if conv, ok := val.(*ssa.Convert); ok {
		if c, ok := conv.X.(*ssa.Const); ok && c.Value.Kind() == constant.String {
			bufLen = int64(len(constant.StringVal(c.Value)))
		}
	} else {
		if bufRange, ok := s.resolveAbsoluteRange(v); ok {
			bufLen = bufRange.High
		}
	}

	if bufLen <= 0 {
		return false
	}

	slices.SortFunc(actions, func(a, b rangeAction) int {
		if s.Analyzer.Precedes(a.Instr, b.Instr) {
			return -1
		}
		if a.Instr == b.Instr {
			return 0
		}
		return 1
	})

	var safeRanges []byteRange
	var scratchRanges []byteRange
	for i := 0; i < len(actions); {
		if actions[i].IsSafe {

			j := i
			for j < len(actions) && actions[j].IsSafe {
				safeRanges = append(safeRanges, actions[j].Range)
				j++
			}
			mergedSafe := mergeRanges(safeRanges)
			safeRanges = mergedSafe
			i = j
		} else {

			subtractRange(safeRanges, actions[i].Range, &scratchRanges)
			safeRanges, scratchRanges = scratchRanges, safeRanges
			i++
		}
	}

	targetRange, ok := s.resolveAbsoluteRange(val)
	if !ok {
		return false
	}

	for _, r := range safeRanges {
		if r.Low <= targetRange.Low && r.High >= targetRange.High {
			return true
		}
	}
	return false
}

func (s *analysisState) collectTaintedEvents(val ssa.Value, usage ssa.Instruction, actions *[]rangeAction) {
	refs := val.Referrers()
	if refs == nil {
		return
	}

	for _, ref := range *refs {
		isHard := s.analyzeReferrer(ref, val)&statusHard != 0
		if isHard {
			if s.Analyzer.Precedes(ref, usage) {

				if store, ok := ref.(*ssa.Store); ok && store.Addr == val {

					if absRange, ok := s.resolveAbsoluteRange(store.Addr); ok {
						*actions = append(*actions, rangeAction{
							Instr:  ref,
							Range:  absRange,
							IsSafe: false,
						})
					}
				}
			}
		}

		if store, ok := ref.(*ssa.Store); ok && store.Addr == val {
			s.collectTaintedEvents(store.Val, usage, actions)
		}

		if v, ok := ref.(ssa.Value); ok {
			switch r := ref.(type) {
			case *ssa.Slice, *ssa.IndexAddr:
				s.collectTaintedEvents(v, usage, actions)
			case *ssa.UnOp:
				if r.Op == token.MUL {
					s.collectTaintedEvents(v, usage, actions)
				}
			}
		}
	}
}

func (s *analysisState) collectCoveredRanges(val ssa.Value, usage ssa.Instruction, actions *[]rangeAction) {
	refs := val.Referrers()
	if refs == nil {
		return
	}

	for _, ref := range *refs {
		if s.isFullDynamicRead(ref, val) {
			if s.Analyzer.Precedes(ref, usage) {
				if absRange, ok := s.resolveAbsoluteRange(val); ok {
					*actions = append(*actions, rangeAction{
						Instr:  ref,
						Range:  absRange,
						IsSafe: true,
					})
				}
			}
		}

		if store, ok := ref.(*ssa.Store); ok && store.Addr == val {
			s.collectCoveredRanges(store.Val, usage, actions)
		}

		if v, ok := ref.(ssa.Value); ok {
			switch r := ref.(type) {
			case *ssa.Slice, *ssa.IndexAddr:
				s.collectCoveredRanges(v, usage, actions)
			case *ssa.UnOp:
				if r.Op == token.MUL {
					s.collectCoveredRanges(v, usage, actions)
				}
			}
		}
	}
}

func (s *analysisState) isFullDynamicRead(ref ssa.Instruction, val ssa.Value) bool {
	call, ok := ref.(*ssa.Call)
	if !ok {
		return false
	}
	callValue := call.Call.Value

	isDynamic := false
	if fn, ok := callValue.(*ssa.Function); ok && fn.Pkg != nil && fn.Pkg.Pkg != nil {
		if dynamicFuncs()[fn.Pkg.Pkg.Path()+"."+fn.Name()] {
			isDynamic = true
		}
	} else if call.Call.IsInvoke() && call.Call.Method != nil && call.Call.Method.Pkg() != nil {
		if dynamicPkgs()[call.Call.Method.Pkg().Path()] {
			isDynamic = true
		}
	}

	if isDynamic {

		return slices.Contains(call.Call.Args, val)
	}

	clear(s.ClosureCache)
	var funcs []*ssa.Function
	s.ResolveFuncs(callValue, &funcs)
	if len(funcs) == 0 {
		return true
	}
	for _, fn := range funcs {
		for i, arg := range call.Call.Args {
			if arg == val && i < len(fn.Params) {
				status := s.analyzeUsage(fn.Params[i])
				if (status&statusDyn != 0) && (status&statusHard == 0) {
					return true
				}
			}
		}
	}

	return false
}

func (s *analysisState) resolveAbsoluteRange(val ssa.Value) (byteRange, bool) {
	return s.Analyzer.ResolveByteRange(val)
}
