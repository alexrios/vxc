package taint

import (
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/callgraph"
	"golang.org/x/tools/go/callgraph/cha"
	"golang.org/x/tools/go/ssa"
)

const maxTaintDepth = 50

const maxCallerEdges = 32

func isContextType(t types.Type) bool {

	for {
		ptr, ok := t.(*types.Pointer)
		if !ok {
			break
		}
		t = ptr.Elem()
	}
	named, ok := t.(*types.Named)
	if !ok {
		return false
	}
	obj := named.Obj()
	return obj != nil && obj.Pkg() != nil && obj.Pkg().Path() == "context" && obj.Name() == "Context"
}

// Source is a type, or a function when IsFunc is set, whose values are tainted.
// Source is a type, or a function when IsFunc is set, whose values are tainted.
type Source struct {
	Package string

	Name string

	Pointer bool

	IsFunc bool
}

// Sink is a function or method whose CheckArgs arguments must not be tainted.
// Sink is a function or method whose CheckArgs arguments must not be tainted.
type Sink struct {
	Package string

	Receiver string

	Method string

	Pointer bool

	CheckArgs []int

	ArgTypeGuards map[int]string
}

func resolveOriginalType(v ssa.Value) types.Type {
	switch val := v.(type) {
	case *ssa.ChangeInterface:

		return resolveOriginalType(val.X)
	case *ssa.MakeInterface:

		return val.X.Type()
	}
	return v.Type()
}

func guardsSatisfied(args []ssa.Value, sink Sink, prog *ssa.Program) bool {
	if len(sink.ArgTypeGuards) == 0 {
		return true
	}
	if prog == nil {
		return true
	}
	for argIdx, requiredTypePath := range sink.ArgTypeGuards {
		if argIdx >= len(args) {
			return false
		}

		argType := resolveOriginalType(args[argIdx])
		required := lookupNamedType(requiredTypePath, prog)
		if required == nil {

			return false
		}
		iface, isIface := required.Underlying().(*types.Interface)
		if isIface {

			if !types.Implements(argType, iface) &&
				!types.Implements(types.NewPointer(argType), iface) {
				return false
			}
		} else {

			if !types.Identical(argType, required) &&
				!types.Identical(argType, types.NewPointer(required)) {
				return false
			}
		}
	}
	return true
}

func lookupNamedType(typePath string, prog *ssa.Program) types.Type {
	lastDot := strings.LastIndex(typePath, ".")
	if lastDot < 0 {
		return nil
	}
	pkgPath := typePath[:lastDot]
	typeName := typePath[lastDot+1:]

	for _, pkg := range prog.AllPackages() {
		if pkg.Pkg == nil || pkg.Pkg.Path() != pkgPath {
			continue
		}
		member := pkg.Pkg.Scope().Lookup(typeName)
		if member == nil {
			continue
		}
		if tn, ok := member.(*types.TypeName); ok {
			return tn.Type()
		}
	}
	return nil
}

// Sanitizer is a function or method whose result is no longer tainted.
// Sanitizer is a function or method whose result is no longer tainted.
type Sanitizer struct {
	Package string

	Receiver string

	Method string

	Pointer bool
}

type result struct {
	Source Source

	Sink Sink

	SinkPos token.Pos

	Path []*ssa.Function
}

// Config is the sources, sinks and sanitizers of a taint rule.
// Config is the sources, sinks and sanitizers of a taint rule.
type Config struct {
	Sources []Source

	Sinks []Sink

	Sanitizers []Sanitizer
}

type paramKey struct {
	fn       *ssa.Function
	paramIdx int
}

type analyzer struct {
	config          *Config
	sources         map[string]Source
	funcSrcs        map[string]Source
	sinks           map[string]Sink
	sanitizers      map[string]struct{}
	callGraph       *callgraph.Graph
	loadGraph       func() *callgraph.Graph
	prog            *ssa.Program
	paramTaintCache map[paramKey]bool
}

func (a *analyzer) SetCallGraph(cg *callgraph.Graph) {
	a.callGraph = cg
}

func (a *analyzer) graph() *callgraph.Graph {
	if a.callGraph == nil && a.loadGraph != nil {
		a.callGraph = a.loadGraph()
		a.loadGraph = nil
	}
	if a.callGraph == nil && a.prog != nil {
		a.callGraph = cha.CallGraph(a.prog)
	}
	return a.callGraph
}

// New returns the taint analyzer of config.
func New(config *Config) *analyzer {
	a := &analyzer{
		config:     config,
		sources:    make(map[string]Source),
		funcSrcs:   make(map[string]Source),
		sinks:      make(map[string]Sink),
		sanitizers: make(map[string]struct{}),
	}

	for _, src := range config.Sources {
		key := formatSourceKey(src)
		a.sources[key] = src
		if src.IsFunc {
			a.funcSrcs[key] = src
		}
	}

	for _, sink := range config.Sinks {
		key := formatSinkKey(sink)
		a.sinks[key] = sink
	}

	for _, san := range config.Sanitizers {
		key := formatSanitizerKey(san)
		a.sanitizers[key] = struct{}{}
	}

	return a
}

func formatSourceKey(src Source) string {
	key := src.Package + "." + src.Name
	if src.Pointer {
		key = "*" + key
	}
	return key
}

func formatSinkKey(sink Sink) string {
	if sink.Receiver == "" {
		return sink.Package + "." + sink.Method
	}
	recv := sink.Package + "." + sink.Receiver
	if sink.Pointer {
		recv = "*" + recv
	}
	return "(" + recv + ")." + sink.Method
}

func formatSanitizerKey(san Sanitizer) string {
	if san.Receiver == "" {
		return san.Package + "." + san.Method
	}
	recv := san.Package + "." + san.Receiver
	if san.Pointer {
		recv = "*" + recv
	}
	return "(" + recv + ")." + san.Method
}

func (a *analyzer) Analyze(prog *ssa.Program, srcFuncs []*ssa.Function) []result {
	if len(srcFuncs) == 0 {
		return nil
	}

	a.prog = prog

	a.paramTaintCache = make(map[paramKey]bool)

	var results []result

	for _, fn := range srcFuncs {
		results = append(results, a.analyzeFunctionSinks(fn)...)
	}

	a.paramTaintCache = nil

	return results
}

func (a *analyzer) analyzeFunctionSinks(fn *ssa.Function) []result {
	if fn == nil || fn.Blocks == nil {
		return nil
	}

	var results []result

	for _, block := range fn.Blocks {
		for _, instr := range block.Instrs {
			call, ok := instr.(*ssa.Call)
			if !ok {
				continue
			}

			sink, isSink := a.isSinkCall(call)
			if !isSink {
				continue
			}

			if !guardsSatisfied(call.Call.Args, sink, a.prog) {
				continue
			}

			var argsToCheck []ssa.Value

			if len(sink.CheckArgs) > 0 {

				for _, idx := range sink.CheckArgs {
					if idx < len(call.Call.Args) {
						argsToCheck = append(argsToCheck, call.Call.Args[idx])
					}
				}
			} else {

				argsToCheck = call.Call.Args
			}

			for _, arg := range argsToCheck {
				if a.isTainted(arg, fn, make(map[ssa.Value]bool), 0) {
					results = append(results, result{
						Sink:    sink,
						SinkPos: call.Pos(),
						Path:    a.buildPath(fn),
					})
					break
				}
			}
		}
	}

	return results
}

func (a *analyzer) isSinkCall(call *ssa.Call) (Sink, bool) {

	var pkg, receiverName, methodName string
	var isPointer bool

	if call.Call.IsInvoke() {

		if call.Call.Value != nil {
			recvType := call.Call.Value.Type()
			methodName = call.Call.Method.Name()

			if named, ok := recvType.(*types.Named); ok {
				receiverName = named.Obj().Name()
				if pkgObj := named.Obj(); pkgObj != nil && pkgObj.Pkg() != nil {
					pkg = pkgObj.Pkg().Path()
				}
			}

			for _, sink := range a.sinks {
				if sink.Package == pkg && sink.Receiver == receiverName && sink.Method == methodName {
					return sink, true
				}
			}
		}
	}

	callee := call.Call.StaticCallee()
	if callee != nil {
		if callee.Pkg != nil && callee.Pkg.Pkg != nil {
			pkg = callee.Pkg.Pkg.Path()
		}
		methodName = callee.Name()

		if recv := callee.Signature.Recv(); recv != nil {
			recvType := recv.Type()
			if named, ok := recvType.(*types.Named); ok {
				receiverName = named.Obj().Name()
			}
			if ptr, ok := recvType.(*types.Pointer); ok {
				isPointer = true
				if named, ok := ptr.Elem().(*types.Named); ok {
					receiverName = named.Obj().Name()
				}
			}
		}
	}

	for _, sink := range a.sinks {

		if sink.Package != pkg {
			continue
		}

		if sink.Receiver != "" {
			if sink.Receiver == receiverName && sink.Method == methodName && sink.Pointer == isPointer {
				return sink, true
			}
		} else {

			if sink.Method == methodName && receiverName == "" {
				return sink, true
			}
		}
	}

	return Sink{}, false
}

func (a *analyzer) isSanitizerCall(call *ssa.Call) bool {
	if len(a.sanitizers) == 0 {
		return false
	}

	callee := call.Call.StaticCallee()
	if callee == nil {
		return false
	}

	var pkg, receiverName, methodName string
	var isPointer bool

	if callee.Pkg != nil && callee.Pkg.Pkg != nil {
		pkg = callee.Pkg.Pkg.Path()
	}
	methodName = callee.Name()

	if recv := callee.Signature.Recv(); recv != nil {
		recvType := recv.Type()
		if named, ok := recvType.(*types.Named); ok {
			receiverName = named.Obj().Name()
		}
		if ptr, ok := recvType.(*types.Pointer); ok {
			isPointer = true
			if named, ok := ptr.Elem().(*types.Named); ok {
				receiverName = named.Obj().Name()
			}
		}
	}

	key := formatSanitizerKey(Sanitizer{
		Package:  pkg,
		Receiver: receiverName,
		Method:   methodName,
		Pointer:  isPointer,
	})
	_, found := a.sanitizers[key]
	return found
}

func (a *analyzer) isTainted(v ssa.Value, fn *ssa.Function, visited map[ssa.Value]bool, depth int) bool {
	if v == nil {
		return false
	}

	if depth > maxTaintDepth {
		return false
	}

	if visited[v] {
		return false
	}
	visited[v] = true

	if _, ok := v.(*ssa.Const); ok {
		return false
	}

	switch val := v.(type) {
	case *ssa.Parameter:

		return a.isParameterTainted(val, fn, visited, depth+1)

	case *ssa.Call:

		if a.isSanitizerCall(val) {
			return false
		}

		if a.isSourceFuncCall(val) {
			return true
		}

		if val.Call.IsInvoke() {

			if val.Call.Value != nil && a.isTainted(val.Call.Value, fn, visited, depth+1) {
				return true
			}

			for _, arg := range val.Call.Args {
				if isContextType(arg.Type()) {
					continue
				}
				if a.isTainted(arg, fn, visited, depth+1) {
					return true
				}
			}
		} else if callee := val.Call.StaticCallee(); callee != nil && callee.Signature.Recv() != nil {

			if len(val.Call.Args) > 0 && a.isTainted(val.Call.Args[0], fn, visited, depth+1) {
				return true
			}

			if len(callee.Blocks) > 0 {
				if a.doTaintedArgsFlowToReturn(val, callee, fn, visited, depth+1) {
					return true
				}
			} else if len(val.Call.Args) > 1 {

				for _, arg := range val.Call.Args[1:] {
					if isContextType(arg.Type()) {
						continue
					}
					if a.isTainted(arg, fn, visited, depth+1) {
						return true
					}
				}
			}
		}

		if callee := val.Call.StaticCallee(); callee != nil {
			if callee.Signature.Recv() == nil {
				if len(callee.Blocks) > 0 {

					if a.doTaintedArgsFlowToReturn(val, callee, fn, visited, depth+1) {
						return true
					}
				} else {

					for _, arg := range val.Call.Args {
						if isContextType(arg.Type()) {
							continue
						}
						if a.isTainted(arg, fn, visited, depth+1) {
							return true
						}
					}
				}
			}
		}

		if _, ok := val.Call.Value.(*ssa.Builtin); ok {
			for _, arg := range val.Call.Args {
				if a.isTainted(arg, fn, visited, depth+1) {
					return true
				}
			}
		}

	case *ssa.FieldAddr:

		return a.isFieldAccessTainted(val, fn, visited, depth+1)

	case *ssa.IndexAddr:

		return a.isTainted(val.X, fn, visited, depth+1)

	case *ssa.UnOp:

		return a.isTainted(val.X, fn, visited, depth+1)

	case *ssa.BinOp:

		return a.isTainted(val.X, fn, visited, depth+1) || a.isTainted(val.Y, fn, visited, depth+1)

	case *ssa.Phi:

		for _, edge := range val.Edges {
			if a.isTainted(edge, fn, visited, depth+1) {
				return true
			}
		}

	case *ssa.Extract:

		return a.isTainted(val.Tuple, fn, visited, depth+1)

	case *ssa.TypeAssert:

		return a.isTainted(val.X, fn, visited, depth+1)

	case *ssa.MakeInterface:

		return a.isTainted(val.X, fn, visited, depth+1)

	case *ssa.Slice:

		return a.isTainted(val.X, fn, visited, depth+1)

	case *ssa.Convert:

		return a.isTainted(val.X, fn, visited, depth+1)

	case *ssa.ChangeType:

		return a.isTainted(val.X, fn, visited, depth+1)

	case *ssa.Alloc:

		for _, ref := range *val.Referrers() {

			if store, ok := ref.(*ssa.Store); ok {
				if a.isTainted(store.Val, fn, visited, depth+1) {
					return true
				}
			}

			if indexAddr, ok := ref.(*ssa.IndexAddr); ok {
				if indexRefs := indexAddr.Referrers(); indexRefs != nil {
					for _, indexRef := range *indexRefs {
						if store, ok := indexRef.(*ssa.Store); ok {
							if a.isTainted(store.Val, fn, visited, depth+1) {
								return true
							}
						}
					}
				}
			}
		}

	case *ssa.Lookup:

		return a.isTainted(val.X, fn, visited, depth+1)

	case *ssa.MakeSlice:

		if refs := val.Referrers(); refs != nil {
			for _, ref := range *refs {
				if store, ok := ref.(*ssa.Store); ok {
					if a.isTainted(store.Val, fn, visited, depth+1) {
						return true
					}
				}
				if call, ok := ref.(*ssa.Call); ok {
					for _, arg := range call.Call.Args {
						if arg == val {
							continue
						}
						if a.isTainted(arg, fn, visited, depth+1) {
							return true
						}
					}
				}
			}
		}
		return false

	case *ssa.MakeMap, *ssa.MakeChan:

		return false

	case *ssa.Const:

		return false

	case *ssa.Global:

		if val.Pkg != nil && val.Pkg.Pkg != nil {
			globalKey := val.Pkg.Pkg.Path() + "." + val.Name()
			if _, ok := a.sources[globalKey]; ok {
				return true
			}
		}
		return false

	case *ssa.FreeVar:

		return a.isFreeVarTainted(val, fn, visited, depth+1)

	default:

		return false
	}

	return false
}

func (a *analyzer) isSourceType(t types.Type) bool {
	if t == nil {
		return false
	}

	typeStr := t.String()

	if _, ok := a.sources[typeStr]; ok {
		return true
	}

	if named, ok := t.(*types.Named); ok {
		obj := named.Obj()
		if obj != nil && obj.Pkg() != nil {
			key := obj.Pkg().Path() + "." + obj.Name()
			if _, ok := a.sources[key]; ok {
				return true
			}

			if _, ok := a.sources["*"+key]; ok {
				return true
			}
		}
	}

	if ptr, ok := t.(*types.Pointer); ok {
		return a.isSourceType(ptr.Elem())
	}

	return false
}

func mayHaveExternalCallers(fn *ssa.Function) bool {
	if fn.Signature == nil {
		return false
	}

	if fn.Signature.Recv() != nil {
		return false
	}

	if fn.Parent() != nil {
		return false
	}

	return token.IsExported(fn.Name())
}

func (a *analyzer) isSourceFuncCall(call *ssa.Call) bool {
	callee := call.Call.StaticCallee()
	if callee == nil {
		return false
	}

	if callee.Pkg != nil && callee.Pkg.Pkg != nil {
		pkg := callee.Pkg.Pkg.Path()
		funcKey := pkg + "." + callee.Name()
		if src, ok := a.sources[funcKey]; ok && src.IsFunc {
			return true
		}
	}

	return false
}

func (a *analyzer) isParameterTainted(param *ssa.Parameter, fn *ssa.Function, visited map[ssa.Value]bool, depth int) bool {

	if depth > maxTaintDepth {
		return false
	}

	paramIdx := -1
	for i, p := range fn.Params {
		if p == param {
			paramIdx = i
			break
		}
	}

	if paramIdx >= 0 && a.paramTaintCache != nil {
		key := paramKey{fn: fn, paramIdx: paramIdx}
		if a.paramTaintCache[key] {
			return true
		}
	}

	if a.graph() == nil {

		if a.isSourceType(param.Type()) {
			if paramIdx >= 0 && a.paramTaintCache != nil {
				a.paramTaintCache[paramKey{fn: fn, paramIdx: paramIdx}] = true
			}
			return true
		}
		return false
	}

	node := a.callGraph.Nodes[fn]

	if a.isSourceType(param.Type()) {
		isEntryPoint := (node == nil || len(node.In) == 0)
		if isEntryPoint || mayHaveExternalCallers(fn) {
			if paramIdx >= 0 && a.paramTaintCache != nil {
				a.paramTaintCache[paramKey{fn: fn, paramIdx: paramIdx}] = true
			}
			return true
		}

	}

	if node == nil {
		return false
	}

	if paramIdx < 0 {
		return false
	}

	adjustedIdx := paramIdx
	if fn.Signature.Recv() != nil {

		adjustedIdx = paramIdx
	}

	edgesChecked := 0
	for _, inEdge := range node.In {
		if edgesChecked >= maxCallerEdges {
			break
		}

		site := inEdge.Site
		if site == nil {
			continue
		}

		callArgs := site.Common().Args

		if adjustedIdx < len(callArgs) {
			edgesChecked++
			if a.isTainted(callArgs[adjustedIdx], inEdge.Caller.Func, visited, depth+1) {
				if a.paramTaintCache != nil {
					a.paramTaintCache[paramKey{fn: fn, paramIdx: paramIdx}] = true
				}
				return true
			}
		}
	}

	return false
}

func (a *analyzer) isFreeVarTainted(fv *ssa.FreeVar, fn *ssa.Function, visited map[ssa.Value]bool, depth int) bool {
	if depth > maxTaintDepth {
		return false
	}

	parent := fn.Parent()
	if parent == nil {
		return false
	}

	for _, block := range parent.Blocks {
		for _, instr := range block.Instrs {
			mc, ok := instr.(*ssa.MakeClosure)
			if !ok {
				continue
			}

			if mc.Fn != fn {
				continue
			}

			for i, binding := range mc.Bindings {
				if i < len(fn.FreeVars) && fn.FreeVars[i] == fv {
					return a.isTainted(binding, parent, visited, depth+1)
				}
			}
		}
	}

	return false
}

func (a *analyzer) isFieldAccessTainted(fa *ssa.FieldAddr, fn *ssa.Function, visited map[ssa.Value]bool, depth int) bool {
	if depth > maxTaintDepth {
		return false
	}

	if a.isSourceType(fa.X.Type()) {
		if _, ok := fa.X.(*ssa.Parameter); ok {
			return true
		}

		if a.isTainted(fa.X, fn, visited, depth) {
			return true
		}
		return false
	}

	if call, ok := fa.X.(*ssa.Call); ok {
		if callee := call.Call.StaticCallee(); callee != nil && callee.Blocks != nil {
			return a.isFieldTaintedViaCall(call, fa.Field, callee, fn, visited, depth)
		}

		return a.isTainted(fa.X, fn, visited, depth)
	}

	if extract, ok := fa.X.(*ssa.Extract); ok {
		if call, ok := extract.Tuple.(*ssa.Call); ok {
			if callee := call.Call.StaticCallee(); callee != nil && callee.Blocks != nil {
				return a.isFieldTaintedViaCall(call, fa.Field, callee, fn, visited, depth)
			}
		}

		return a.isTainted(fa.X, fn, visited, depth)
	}

	if alloc, ok := fa.X.(*ssa.Alloc); ok {
		return a.isFieldOfAllocTainted(alloc, fa.Field, fn, visited, depth)
	}

	if unop, ok := fa.X.(*ssa.UnOp); ok {
		return a.isFieldAccessOnPointerTainted(unop, fa.Field, fn, visited, depth)
	}

	if phi, ok := fa.X.(*ssa.Phi); ok {
		for _, edge := range phi.Edges {
			if a.isFieldTaintedOnValue(edge, fa.Field, fn, visited, depth+1) {
				return true
			}
		}
		return false
	}

	if innerFA, ok := fa.X.(*ssa.FieldAddr); ok {
		return a.isFieldAccessTainted(innerFA, fn, visited, depth)
	}

	return a.isTainted(fa.X, fn, visited, depth)
}

func (a *analyzer) isFieldTaintedOnValue(v ssa.Value, fieldIdx int, fn *ssa.Function, visited map[ssa.Value]bool, depth int) bool {
	if v == nil || depth > maxTaintDepth {
		return false
	}

	switch val := v.(type) {
	case *ssa.Call:
		if callee := val.Call.StaticCallee(); callee != nil && callee.Blocks != nil {
			return a.isFieldTaintedViaCall(val, fieldIdx, callee, fn, visited, depth)
		}
		return a.isTainted(v, fn, visited, depth)
	case *ssa.Extract:
		if call, ok := val.Tuple.(*ssa.Call); ok {
			if callee := call.Call.StaticCallee(); callee != nil && callee.Blocks != nil {
				return a.isFieldTaintedViaCall(call, fieldIdx, callee, fn, visited, depth)
			}
		}
		return a.isTainted(v, fn, visited, depth)
	case *ssa.Alloc:
		return a.isFieldOfAllocTainted(val, fieldIdx, fn, visited, depth)
	case *ssa.Phi:
		if visited[v] {
			return false
		}
		visited[v] = true
		for _, edge := range val.Edges {
			if a.isFieldTaintedOnValue(edge, fieldIdx, fn, visited, depth+1) {
				return true
			}
		}
		return false
	default:
		return a.isTainted(v, fn, visited, depth)
	}
}

func (a *analyzer) isFieldOfAllocTainted(alloc *ssa.Alloc, fieldIdx int, fn *ssa.Function, visited map[ssa.Value]bool, depth int) bool {
	if alloc.Referrers() == nil {
		return false
	}
	for _, ref := range *alloc.Referrers() {
		fa, ok := ref.(*ssa.FieldAddr)
		if !ok || fa.Field != fieldIdx {
			continue
		}

		if fa.Referrers() == nil {
			continue
		}
		for _, faRef := range *fa.Referrers() {
			store, ok := faRef.(*ssa.Store)
			if !ok || store.Addr != fa {
				continue
			}
			if a.isTainted(store.Val, fn, visited, depth+1) {
				return true
			}
		}
	}
	return false
}

func (a *analyzer) isFieldAccessOnPointerTainted(unop *ssa.UnOp, fieldIdx int, fn *ssa.Function, visited map[ssa.Value]bool, depth int) bool {

	return a.isFieldTaintedOnValue(unop.X, fieldIdx, fn, visited, depth)
}

func (a *analyzer) isFieldTaintedViaCall(call *ssa.Call, fieldIdx int, callee *ssa.Function, callerFn *ssa.Function, visited map[ssa.Value]bool, depth int) bool {
	if depth > maxTaintDepth || callee == nil {
		return false
	}

	if visited[call] {
		return false
	}
	visited[call] = true

	if callee.Blocks == nil {
		for _, arg := range call.Call.Args {
			if a.isTainted(arg, callerFn, visited, depth) {
				return true
			}
		}
		return false
	}

	for _, block := range callee.Blocks {
		for _, instr := range block.Instrs {
			ret, ok := instr.(*ssa.Return)
			if !ok {
				continue
			}

			for _, retVal := range ret.Results {
				alloc := traceToAlloc(retVal)
				if alloc == nil {
					continue
				}

				if a.isFieldOfAllocTaintedInCallee(alloc, fieldIdx, callee, call, callerFn, visited, depth+1) {
					return true
				}
			}
		}
	}

	return false
}

func (a *analyzer) isFieldOfAllocTaintedInCallee(alloc *ssa.Alloc, fieldIdx int, callee *ssa.Function, call *ssa.Call, callerFn *ssa.Function, visited map[ssa.Value]bool, depth int) bool {
	if alloc.Referrers() == nil || depth > maxTaintDepth {
		return false
	}

	if visited[alloc] {
		return false
	}
	visited[alloc] = true
	for _, ref := range *alloc.Referrers() {
		fa, ok := ref.(*ssa.FieldAddr)
		if !ok || fa.Field != fieldIdx {
			continue
		}
		if fa.Referrers() == nil {
			continue
		}
		for _, faRef := range *fa.Referrers() {
			store, ok := faRef.(*ssa.Store)
			if !ok || store.Addr != fa {
				continue
			}

			if a.isCalleValueTainted(store.Val, callee, call, callerFn, visited, depth+1) {
				return true
			}
		}
	}
	return false
}

func (a *analyzer) isCalleValueTainted(v ssa.Value, callee *ssa.Function, call *ssa.Call, callerFn *ssa.Function, visited map[ssa.Value]bool, depth int) bool {
	if v == nil || depth > maxTaintDepth {
		return false
	}

	if visited[v] {
		return false
	}
	visited[v] = true

	if param, ok := v.(*ssa.Parameter); ok {
		for i, p := range callee.Params {
			if p == param && i < len(call.Call.Args) {
				return a.isTainted(call.Call.Args[i], callerFn, visited, depth)
			}
		}
		return false
	}

	if _, ok := v.(*ssa.Const); ok {
		return false
	}

	if innerCall, ok := v.(*ssa.Call); ok {

		if a.isSanitizerCall(innerCall) {
			return false
		}
		if a.isSourceFuncCall(innerCall) {
			return true
		}
		for _, arg := range innerCall.Call.Args {
			if a.isCalleValueTainted(arg, callee, call, callerFn, visited, depth+1) {
				return true
			}
		}
		return false
	}

	if extract, ok := v.(*ssa.Extract); ok {
		return a.isCalleValueTainted(extract.Tuple, callee, call, callerFn, visited, depth+1)
	}

	if phi, ok := v.(*ssa.Phi); ok {
		for _, edge := range phi.Edges {
			if a.isCalleValueTainted(edge, callee, call, callerFn, visited, depth+1) {
				return true
			}
		}
		return false
	}

	if binop, ok := v.(*ssa.BinOp); ok {
		return a.isCalleValueTainted(binop.X, callee, call, callerFn, visited, depth+1) ||
			a.isCalleValueTainted(binop.Y, callee, call, callerFn, visited, depth+1)
	}

	if conv, ok := v.(*ssa.Convert); ok {
		return a.isCalleValueTainted(conv.X, callee, call, callerFn, visited, depth+1)
	}
	if ct, ok := v.(*ssa.ChangeType); ok {
		return a.isCalleValueTainted(ct.X, callee, call, callerFn, visited, depth+1)
	}

	if fa, ok := v.(*ssa.FieldAddr); ok {
		return a.isCalleValueTainted(fa.X, callee, call, callerFn, visited, depth+1)
	}

	if unop, ok := v.(*ssa.UnOp); ok {
		return a.isCalleValueTainted(unop.X, callee, call, callerFn, visited, depth+1)
	}

	return a.isTainted(v, callee, visited, depth)
}

func (a *analyzer) doTaintedArgsFlowToReturn(call *ssa.Call, callee *ssa.Function, callerFn *ssa.Function, visited map[ssa.Value]bool, depth int) bool {
	if depth > maxTaintDepth {
		return false
	}

	var taintedArgIndices []int
	for i, arg := range call.Call.Args {
		if isContextType(arg.Type()) {
			continue
		}
		if a.isTainted(arg, callerFn, visited, depth) {
			taintedArgIndices = append(taintedArgIndices, i)
		}
	}
	if len(taintedArgIndices) == 0 {
		return false
	}

	taintedParams := make(map[*ssa.Parameter]bool)
	for _, idx := range taintedArgIndices {
		if idx < len(callee.Params) {
			taintedParams[callee.Params[idx]] = true
		}
	}

	for _, block := range callee.Blocks {
		for _, instr := range block.Instrs {
			ret, ok := instr.(*ssa.Return)
			if !ok {
				continue
			}
			for _, retVal := range ret.Results {
				if a.valueReachableFromParams(retVal, taintedParams, make(map[ssa.Value]bool), 0) {
					return true
				}
			}
		}
	}

	return false
}

func (a *analyzer) valueReachableFromParams(v ssa.Value, taintedParams map[*ssa.Parameter]bool, visited map[ssa.Value]bool, depth int) bool {
	if v == nil || depth > 30 || visited[v] {
		return false
	}
	visited[v] = true

	switch val := v.(type) {
	case *ssa.Parameter:
		return taintedParams[val]
	case *ssa.Const:
		return false
	case *ssa.Global:
		return false
	case *ssa.Alloc:

		if val.Referrers() == nil {
			return false
		}
		for _, ref := range *val.Referrers() {
			if store, ok := ref.(*ssa.Store); ok && store.Addr == val {
				if a.valueReachableFromParams(store.Val, taintedParams, visited, depth+1) {
					return true
				}
			}

			if fa, ok := ref.(*ssa.FieldAddr); ok {
				if fa.Referrers() != nil {
					for _, faRef := range *fa.Referrers() {
						if store, ok := faRef.(*ssa.Store); ok && store.Addr == fa {
							if a.valueReachableFromParams(store.Val, taintedParams, visited, depth+1) {
								return true
							}
						}
					}
				}
			}
		}
		return false
	case *ssa.Call:

		for _, arg := range val.Call.Args {
			if a.valueReachableFromParams(arg, taintedParams, visited, depth+1) {
				return true
			}
		}
		if val.Call.Value != nil {
			if a.valueReachableFromParams(val.Call.Value, taintedParams, visited, depth+1) {
				return true
			}
		}
		return false
	case *ssa.Phi:
		for _, edge := range val.Edges {
			if a.valueReachableFromParams(edge, taintedParams, visited, depth+1) {
				return true
			}
		}
		return false
	case *ssa.UnOp:
		return a.valueReachableFromParams(val.X, taintedParams, visited, depth+1)
	case *ssa.BinOp:
		return a.valueReachableFromParams(val.X, taintedParams, visited, depth+1) ||
			a.valueReachableFromParams(val.Y, taintedParams, visited, depth+1)
	case *ssa.Convert:
		return a.valueReachableFromParams(val.X, taintedParams, visited, depth+1)
	case *ssa.ChangeType:
		return a.valueReachableFromParams(val.X, taintedParams, visited, depth+1)
	case *ssa.MakeInterface:
		return a.valueReachableFromParams(val.X, taintedParams, visited, depth+1)
	case *ssa.TypeAssert:
		return a.valueReachableFromParams(val.X, taintedParams, visited, depth+1)
	case *ssa.Slice:
		return a.valueReachableFromParams(val.X, taintedParams, visited, depth+1)
	case *ssa.FieldAddr:
		return a.valueReachableFromParams(val.X, taintedParams, visited, depth+1)
	case *ssa.IndexAddr:
		return a.valueReachableFromParams(val.X, taintedParams, visited, depth+1)
	case *ssa.Extract:
		return a.valueReachableFromParams(val.Tuple, taintedParams, visited, depth+1)
	case *ssa.FreeVar:
		return false
	case *ssa.Lookup:
		return a.valueReachableFromParams(val.X, taintedParams, visited, depth+1)
	default:
		return false
	}
}

func traceToAlloc(v ssa.Value) *ssa.Alloc {
	seen := make(map[ssa.Value]bool)
	return traceToAllocImpl(v, seen)
}

func traceToAllocImpl(v ssa.Value, seen map[ssa.Value]bool) *ssa.Alloc {
	if v == nil || seen[v] {
		return nil
	}
	seen[v] = true

	switch val := v.(type) {
	case *ssa.Alloc:
		return val
	case *ssa.Phi:
		for _, e := range val.Edges {
			if a := traceToAllocImpl(e, seen); a != nil {
				return a
			}
		}
		return nil
	case *ssa.MakeInterface:
		return traceToAllocImpl(val.X, seen)
	case *ssa.ChangeType:
		return traceToAllocImpl(val.X, seen)
	case *ssa.Convert:
		return traceToAllocImpl(val.X, seen)
	case *ssa.UnOp:
		return traceToAllocImpl(val.X, seen)
	default:
		return nil
	}
}

func (a *analyzer) buildPath(fn *ssa.Function) []*ssa.Function {
	if a.graph() == nil {
		return []*ssa.Function{fn}
	}

	path := []*ssa.Function{fn}

	node := a.callGraph.Nodes[fn]
	if node == nil {
		return path
	}

	visited := make(map[*ssa.Function]bool)
	current := node

	for current != nil && len(current.In) > 0 {
		if visited[current.Func] {
			break
		}
		visited[current.Func] = true

		caller := current.In[0].Caller
		if caller == nil || caller.Func == nil {
			break
		}

		path = append([]*ssa.Function{caller.Func}, path...)
		current = caller
	}

	return path
}
