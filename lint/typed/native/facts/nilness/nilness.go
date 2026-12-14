// Package nilness is staticcheck's nilness facts (v0.8.2) as vxc code on vxc's IR: the nilness of each return value
// of a function, exported by package as one page of facts and answered by object.
package nilness

import (
	"fmt"
	"go/constant"
	"go/token"
	"go/types"
	"reflect"
	"slices"
	"strings"
	"sync"

	"github.com/versatile-sh/vxc/tools/staticcheck/go/types/typeutil"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/objectpath"

	"github.com/versatile-sh/vxc/lint/typed/native/internal/check"
	"github.com/versatile-sh/vxc/lint/typed/native/ir"
	"github.com/versatile-sh/vxc/lint/typed/native/ir/buildir"
)

// ValueNilness is the nilness of one value: Outer of the value itself, Inner of the value an interface holds.
type ValueNilness struct {
	Inner Nilness
	Outer Nilness
}

// Func is the nilness of the return values of one function a page names by object path.
type Func struct {
	Path, Name string
	Rets       []ValueNilness
}

// Page is the fact a package exports when one of its functions returns values of known nilness.
type Page struct{ Funcs []Func }

// AFact marks Page as a fact.
func (*Page) AFact() {}

// Analyzer computes the nilness of the return values of the functions of a package and results in the Lookup that
// answers it for any function.
var Analyzer = &analysis.Analyzer{
	Name:       "vxc_nilness",
	Doc:        "Annotates return values with their nilness",
	Run:        run,
	Requires:   []*analysis.Analyzer{buildir.Analyzer},
	FactTypes:  []analysis.Fact{(*Page)(nil)},
	ResultType: reflect.TypeFor[*Lookup](),
}

type page struct {
	all   []Func
	named map[string][]Func
}

// Lookup answers the nilness of the return values of a function: one of the package, or one a page names.
type Lookup struct {
	pass  *analysis.Pass
	own   map[types.Object][]ValueNilness
	mu    sync.Mutex
	pages map[*types.Package]*page
}

func (l *Lookup) page(pkg *types.Package) *page {
	l.mu.Lock()
	defer l.mu.Unlock()
	p, ok := l.pages[pkg]
	if ok {
		return p
	}
	p = &page{named: map[string][]Func{}}
	var fact Page
	if l.pass.ImportPackageFact(pkg, &fact) {
		p.all = fact.Funcs
		for _, f := range fact.Funcs {
			p.named[f.Name] = append(p.named[f.Name], f)
		}
	}
	l.pages[pkg] = p
	return p
}

func (l *Lookup) fact(obj types.Object) ([]ValueNilness, bool) {
	if obj.Pkg() == l.pass.Pkg {
		rets, ok := l.own[obj]
		return rets, ok
	}
	if obj.Pkg() == nil {
		return nil, false
	}
	p := l.page(obj.Pkg())
	for _, f := range check.Pick(p.named[obj.Name()], p.all) {
		if found, err := objectpath.Object(obj.Pkg(), objectpath.Path(f.Path)); err == nil && found == obj {
			return f.Rets, true
		}
	}
	return nil, false
}

// Objects returns the nilness of every function a package has a fact for, resolved there; the oracle compares it
// with the facts of upstream.
func (l *Lookup) Objects(pkg *types.Package) map[types.Object][]ValueNilness {
	if pkg == l.pass.Pkg {
		return l.own
	}
	out := map[types.Object][]ValueNilness{}
	for _, f := range l.page(pkg).all {
		if found, err := objectpath.Object(pkg, objectpath.Path(f.Path)); err == nil {
			out[found] = f.Rets
		}
	}
	return out
}

// Nilness returns nilness information for return value ret of fn.
func (l *Lookup) Nilness(fn *types.Func, ret int) ValueNilness {
	typ := fn.Type().(*types.Signature).Results().At(ret).Type()
	if !typeutil.MaybePointerLike(typ) {
		return ValueNilness{Outer: NeverNil}
	}
	rets, ok := l.fact(fn)
	if !ok || len(rets) == 0 {
		return ValueNilness{Inner: MaybeNil, Outer: MaybeNil}
	}
	return normalize(rets[ret], typ)
}

func normalize(v ValueNilness, typ types.Type) ValueNilness {
	if v.Inner == 0 || !types.IsInterface(typ) {
		v.Inner = MaybeNil
	}
	if v.Outer == 0 {
		v.Outer = MaybeNil
	}
	return v
}

func isTypeParam(t types.Type) bool {
	_, ok := t.(*types.TypeParam)
	return ok
}

func run(pass *analysis.Pass) (any, error) {
	seen := map[*ir.Function]struct{}{}
	l := &Lookup{pass: pass, own: map[types.Object][]ValueNilness{}, pages: map[*types.Package]*page{}}
	irpkg := pass.ResultOf[buildir.Analyzer].(*buildir.IR)
	for _, fn := range irpkg.SrcFuncs {
		impl(pass, l, irpkg.Pkg, fn, seen)
	}
	enc := new(objectpath.Encoder)
	var fact Page
	for obj, rets := range l.own {
		if path, err := enc.For(obj); err == nil {
			fact.Funcs = append(fact.Funcs, Func{string(path), obj.Name(), rets})
		}
	}
	if len(fact.Funcs) > 0 {
		slices.SortFunc(fact.Funcs, func(a, b Func) int { return strings.Compare(a.Path, b.Path) })
		pass.ExportPackageFact(&fact)
	}
	return l, nil
}

// Nilness is what is known about a value being nil.
type Nilness uint8

// IsGlobal reports whether the nilness comes from a global variable.
func (n Nilness) IsGlobal() bool {
	return n == AlwaysNilGlobal || n == MaybeNilGlobal
}

// The nilness a value may have: never nil, always nil, nil only through a global variable, maybe nil, and always nil
// from a global variable.
const (
	NeverNil Nilness = iota + 1
	AlwaysNil
	MaybeNilGlobal
	MaybeNil
	AlwaysNilGlobal
)

// String names the nilness.
func (n Nilness) String() string {
	switch n {
	case 0:
		return "NoNilness"
	case NeverNil:
		return "NeverNil"
	case AlwaysNil:
		return "AlwaysNil"
	case AlwaysNilGlobal:
		return "AlwaysNilGlobal"
	case MaybeNilGlobal:
		return "MaybeNilGlobal"
	case MaybeNil:
		return "MaybeNil"
	default:
		return "InvalidNilness"
	}
}

type state struct {
	cloned bool
	m      vector
	shared []*chunk
	n      numbering
}

func (s *state) get(v ir.Value) ValueNilness {
	if !typeutil.MaybePointerLike(v.Type()) {
		return ValueNilness{Outer: NeverNil}
	}
	num := s.n.number(v)
	if num < s.m.size {
		return s.m.at(num)
	}

	switch v.(type) {
	case *ir.Parameter:
		return ValueNilness{Inner: MaybeNil, Outer: MaybeNil}
	case *ir.Builtin:
		return ValueNilness{Outer: NeverNil}
	case *ir.FreeVar:
		return ValueNilness{Inner: MaybeNil, Outer: MaybeNil}
	case *ir.Function:
		return ValueNilness{Outer: NeverNil}
	case *ir.Global:
		return ValueNilness{Outer: NeverNil}
	}

	return lattice{}.Ident()
}

func (s *state) put(num int, value ValueNilness) {
	if num < s.m.size && s.m.at(num) == value {
		return
	}
	if !s.cloned {
		s.cloned = true
		s.shared = s.m.pages
		s.m.pages = slices.Clone(s.shared)
	}
	i := num / chunkSize
	if i >= len(s.m.pages) {
		s.m.pages = append(s.m.pages, make([]*chunk, i+1-len(s.m.pages))...)
	}
	p := s.m.pages[i]
	if p == nil {
		p = new(chunk)
	} else if i < len(s.shared) && p == s.shared[i] {
		dup := *p
		p = &dup
	}
	p[num%chunkSize] = value
	s.m.pages[i] = p
	s.m.size = max(s.m.size, num+1)
}

func (s *state) set(key ir.Value, value ValueNilness) {
	if value != (ValueNilness{}) && typeutil.MaybePointerLike(key.Type()) {
		s.put(s.n.number(key), value)
	}
}

func (s *state) setInner(key ir.Value, value Nilness) {
	if value == 0 || !typeutil.MaybePointerLike(key.Type()) {
		return
	}
	v := s.get(key)
	v.Inner = value
	s.put(s.n.number(key), v)
}

func (s *state) setOuter(key ir.Value, value Nilness) {
	if value == 0 || !typeutil.MaybePointerLike(key.Type()) {
		return
	}
	v := s.get(key)
	v.Outer = value
	s.put(s.n.number(key), v)
}

func defaultNilnessForSignature(pass *analysis.Pass, typ *types.Signature) []ValueNilness {
	n := typ.Results().Len()
	if n == 0 {
		return nil
	}
	out := make([]ValueNilness, n)
	for i := range n {
		out[i] = defaultNilness(pass, typ.Results().At(i).Type())
	}
	return out
}

func defaultNilness(pass *analysis.Pass, typ types.Type) ValueNilness {
	if typeutil.MaybePointerLike(typ) {
		return ValueNilness{MaybeNil, MaybeNil}
	} else {
		return ValueNilness{NeverNil, NeverNil}
	}
}

func impl(pass *analysis.Pass, l *Lookup, irpkg *ir.Package, fn *ir.Function, seenFns map[*ir.Function]struct{}) []ValueNilness {
	goto start
bailout:
	return defaultNilnessForSignature(pass, fn.Signature)

start:
	if fn.Signature.Results().Len() == 0 {
		return nil
	}
	if fn.Object() == nil {
		goto bailout
	}
	if rets, ok := l.fact(fn.Object()); ok {
		return rets
	}
	if fn.Pkg != irpkg {
		goto bailout
	}
	if fn.Blocks == nil {
		goto bailout
	}
	if _, ok := seenFns[fn]; ok {
		goto bailout
	}

	seenFns[fn] = struct{}{}

	anyPointers := false
	for ret := range fn.Signature.Results().Variables() {
		if typeutil.MaybePointerLike(ret.Type()) {
			anyPointers = true
			break
		}
	}

	if !anyPointers {
		goto bailout
	}

	n := numbering{}
	fl := &flow{pass: pass, l: l, irpkg: irpkg, seen: seenFns}
	processBlock := fl.block

	processPhis := func(b *ir.BasicBlock, i int, s state) state {
		for _, instr := range b.Instrs {
			if instr, ok := instr.(*ir.Phi); ok {
				s.set(instr, s.get(instr.Edges[i]))
			} else {
				break
			}
		}
		return s
	}

	entrys := state{cloned: true, n: n}
	for _, param := range fn.Params {
		if typeutil.MaybePointerLike(param.Type()) {
			entrys.set(param, ValueNilness{Inner: MaybeNil, Outer: MaybeNil})
		}
	}
	if strings.HasPrefix(fn.Synthetic, "bound method wrapper") {
		for _, fvar := range fn.FreeVars {
			entrys.set(fvar, ValueNilness{Outer: MaybeNil})
		}
	} else {
		for _, fvar := range fn.FreeVars {
			entrys.set(fvar, ValueNilness{Outer: NeverNil})
		}
	}
	var ops []*ir.Value
	for _, b := range fn.Blocks {
		for _, instr := range b.Instrs {
			ops = instr.Operands(ops[:0])
			for _, pop := range ops {
				if op, ok := (*pop).(*ir.Const); ok {
					if op.IsNil() {
						entrys.set(op, ValueNilness{Inner: AlwaysNil, Outer: AlwaysNil})
					} else if typeutil.MaybePointerLike(op.Type()) {
						entrys.set(op, ValueNilness{Inner: MaybeNil, Outer: MaybeNil})
					} else {
						entrys.set(op, ValueNilness{Inner: NeverNil, Outer: NeverNil})
					}
				}
			}
		}
	}
	res := forward(
		fn,
		map[int]vector{0: entrys.m},
		func(fromID, toID int, in vector) vector {
			from := fn.Blocks[fromID]
			to := fn.Blocks[toID]
			s := state{n: n, m: in}
			s = processBlock(from, to, s)
			i := slices.Index(to.Preds, from)
			s = processPhis(to, i, s)
			return s.m
		},
	)

	retNilness := make([]ValueNilness, fn.Signature.Results().Len())
	for b := range fn.Returns() {
		ret := b.Control().(*ir.Return)
		s := state{n: n, m: res.In(b.Index)}
		s = processBlock(b, nil, s)
		for i, res := range ret.Results {
			retNilness[i] = lattice{}.Merge(retNilness[i], s.get(res))
		}
	}

	interesting := false
	for i := range retNilness {
		typ := fn.Signature.Results().At(i).Type()
		if !typeutil.MaybePointerLike(typ) {
			retNilness[i] = ValueNilness{NeverNil, NeverNil}
			continue
		}
		retNilness[i] = normalize(retNilness[i], typ)
		if retNilness[i] != (ValueNilness{MaybeNil, MaybeNil}) {
			interesting = true
		}
	}

	if interesting {
		l.own[fn.Object()] = retNilness
	}

	return retNilness
}

type flow struct {
	pass  *analysis.Pass
	l     *Lookup
	irpkg *ir.Package
	seen  map[*ir.Function]struct{}
}

func (f *flow) returnValue(s *state, v ir.Value, call *ir.Call, idx int) {
	typ := call.Common().Signature().Results().At(idx).Type()
	if !typeutil.MaybePointerLike(typ) {
		s.setOuter(v, NeverNil)
		return
	}
	if callee, ok := call.Call.Value.(*ir.Builtin); ok {
		switch callee.Name() {
		case "append":
			switch an := s.get(call.Call.Args[0]).Outer; an {
			case MaybeNil, MaybeNilGlobal, NeverNil:
				s.setOuter(v, an)
			case AlwaysNil:
				s.setOuter(v, MaybeNil)
			case AlwaysNilGlobal:
				s.setOuter(v, MaybeNilGlobal)
			}
		case "UnsafeSlice":
			s.set(v, s.get(call.Call.Args[0]))
		case "UnsafeStringData":
			s.setOuter(v, MaybeNil)
		case "UnsafeSliceData":
			s.set(v, s.get(call.Call.Args[0]))
		case "UnsafeAdd":
			s.setOuter(v, MaybeNil)
		case "ssa:deferstack":
			s.setOuter(v, NeverNil)
		case "ssa:wrapnilchk":
			s.setOuter(v, NeverNil)
		case "recover":
			s.setOuter(v, MaybeNil)
		default:
			panic(fmt.Sprintf("internal error: unhandled builtin %s", callee.Name()))
		}
		return
	}
	callee := call.Common().StaticCallee()
	if callee == nil {
		s.set(v, ValueNilness{MaybeNil, MaybeNil})
		return
	}
	calleeNilness := impl(f.pass, f.l, f.irpkg, callee, f.seen)
	if len(calleeNilness) > idx {
		s.set(v, normalize(calleeNilness[idx], typ))
	} else {
		s.set(v, ValueNilness{MaybeNil, MaybeNil})
	}
}

func (f *flow) block(from, to *ir.BasicBlock, s state) state {
	for _, instr := range from.Instrs {
		f.instr(&s, from, to, instr)
	}
	return s
}

func slice(s *state, v *ir.Slice) {
	if typeutil.All(v.X.Type(), typeutil.IsType[*types.Array]) {
		s.setOuter(v, NeverNil)
		return
	}
	checkBound := func(v ir.Value) bool {
		if v == nil {
			return false
		}
		if k, ok := v.(*ir.Const); ok {
			kv, ok := constant.Int64Val(k.Value)
			return !ok || kv != 0
		}
		return false
	}
	if checkBound(v.Low) || checkBound(v.High) || checkBound(v.Max) {
		s.setOuter(v, NeverNil)
		s.setOuter(v.X, NeverNil)
	} else {
		s.set(v, s.get(v.X))
	}
}

func branch(s *state, from, to *ir.BasicBlock, v *ir.If) {
	cond := v.Cond
	binop, ok := cond.(*ir.BinOp)
	if !ok {
		return
	}
	isNil := func(v ir.Value) bool {
		k, ok := v.(*ir.Const)
		if !ok {
			return false
		}
		return k.IsNil()
	}
	var target ir.Value
	if isNil(binop.X) {
		target = binop.Y
	} else if isNil(binop.Y) {
		target = binop.X
	} else {
		return
	}
	op := binop.Op
	if to != from.Succs[0] {
		switch op {
		case token.EQL:
			op = token.NEQ
		case token.NEQ:
			op = token.EQL
		default:
			panic(fmt.Sprintf("internal error: unhandled token %v", op))
		}
	}
	switch op {
	case token.EQL:
		if s.get(target).Outer.IsGlobal() {
			s.setOuter(target, AlwaysNilGlobal)
		} else {
			s.setOuter(target, AlwaysNil)
		}
	case token.NEQ:
		s.setOuter(target, NeverNil)
	default:
		panic(fmt.Sprintf("internal error: unhandled token %v", op))
	}
}

func (f *flow) extract(s *state, v *ir.Extract) {
	switch tuple := v.Tuple.(type) {
	case *ir.TypeAssert:
		if v.Index == 0 {
			s.set(v, ValueNilness{MaybeNil, MaybeNil})
		}
	case *ir.Call:
		f.returnValue(s, v, tuple, v.Index)
	case *ir.TypeSwitch:
		if v.Index == 0 {
			return
		}
		idx := v.Index - 1
		if idx >= len(tuple.Conds) {
			hasNil := slices.ContainsFunc(tuple.Conds, func(typ types.Type) bool {
				if typ, ok := typ.(*types.Basic); ok && typ.Kind() == types.UntypedNil {
					return true
				}
				return false
			})
			if hasNil {
				s.setOuter(tuple.Tag, NeverNil)
			} else {
				s.setOuter(tuple.Tag, MaybeNil)
			}
			s.setOuter(v, s.get(tuple.Tag).Inner)
		} else {
			s.setOuter(tuple.Tag, NeverNil)
			typ := tuple.Conds[idx]
			if types.IsInterface(typ) && !isTypeParam(typ) {
				s.setInner(v, s.get(tuple.Tag).Inner)
				s.setOuter(v, NeverNil)
			} else {
				s.setOuter(v, s.get(tuple.Tag).Inner)
			}
		}
	default:
		s.set(v, ValueNilness{MaybeNil, MaybeNil})
	}
}

func conversion(s *state, instr ir.Instruction) bool {
	switch v := instr.(type) {
	case *ir.Convert:
		s.set(v, s.get(v.X))
	case *ir.SliceToArrayPointer:
		allNonZero := typeutil.All(v.Type(), func(term *types.Term) bool {
			ptr := term.Type().Underlying().(*types.Pointer).Elem()
			return typeutil.All(ptr, func(innerTerm *types.Term) bool {
				return innerTerm.Type().Underlying().(*types.Array).Len() != 0
			})
		})
		if allNonZero {
			s.setOuter(v, NeverNil)
			s.setOuter(v.X, NeverNil)
		} else {
			s.set(v, s.get(v.X))
		}
	case *ir.SliceToArray:
		allNonZero := typeutil.All(v.Type(), func(term *types.Term) bool {
			return term.Type().Underlying().(*types.Array).Len() != 0
		})
		if allNonZero {
			s.setOuter(v.X, NeverNil)
		}
	case *ir.ChangeType:
		s.set(v, s.get(v.X))
	case *ir.MultiConvert:
		s.set(v, s.get(v.X))
	case *ir.MakeInterface:
		s.set(v, ValueNilness{
			Inner: s.get(v.X).Outer,
			Outer: NeverNil,
		})
	case *ir.ChangeInterface:
		s.set(v, s.get(v.X))
	case *ir.TypeAssert:
		if !v.CommaOk {
			s.setOuter(v.X, NeverNil)
			if types.IsInterface(v.Type()) && !isTypeParam(v.Type()) {
				s.setOuter(v, NeverNil)
				s.setInner(v, s.get(v.X).Inner)
			} else {
				s.setOuter(v, s.get(v.X).Inner)
			}
		}
	default:
		return false
	}
	return true
}

func (f *flow) instr(s *state, from, to *ir.BasicBlock, instr ir.Instruction) {
	if conversion(s, instr) {
		return
	}
	switch v := instr.(type) {
	case *ir.Slice:
		slice(s, v)
	case *ir.If:
		branch(s, from, to, v)
	case *ir.Load:
		if _, ok := v.X.(*ir.Global); ok {
			s.set(v, ValueNilness{MaybeNilGlobal, MaybeNilGlobal})
		} else {
			s.set(v, ValueNilness{MaybeNil, MaybeNil})
		}
		s.setOuter(v.X, NeverNil)
	case *ir.FieldAddr:
		s.setOuter(v.X, NeverNil)
		s.setOuter(v, NeverNil)
	case *ir.IndexAddr:
		s.setOuter(v.X, NeverNil)
		s.setOuter(v, NeverNil)
	case *ir.Alloc, *ir.MakeMap, *ir.MakeSlice, *ir.MakeClosure, *ir.MakeChan:
		s.setOuter(v.(ir.Value), NeverNil)
	case *ir.MapUpdate:
		s.setOuter(v.Map, NeverNil)
	case *ir.Store:
		s.setOuter(v.Addr, NeverNil)
	case ir.CallInstruction:
		if !v.Common().IsInvoke() {
			s.setOuter(v.Common().Value, NeverNil)
		}
		_, ok := v.(*ir.Call)
		if !ok {
			return
		}
		if v.Common().Signature().Results().Len() != 1 {
			return
		}
		f.returnValue(s, v.(ir.Value), v.(*ir.Call), 0)
	case *ir.Send:
		s.setOuter(v.Chan, NeverNil)
	case *ir.Recv:
		s.setOuter(v.Chan, NeverNil)
		s.set(v, ValueNilness{MaybeNil, MaybeNil})
	case *ir.TypeSwitch:
	case *ir.MapLookup:
		if s.get(v.X).Outer == AlwaysNil {
			s.set(v, ValueNilness{AlwaysNil, AlwaysNil})
		} else if s.get(v.X).Outer == AlwaysNilGlobal {
			s.set(v, ValueNilness{AlwaysNilGlobal, AlwaysNilGlobal})
		} else {
			s.set(v, ValueNilness{MaybeNil, MaybeNil})
		}
	case *ir.Field:
		s.set(v.X, ValueNilness{NeverNil, NeverNil})
		s.set(v, ValueNilness{MaybeNil, MaybeNil})
	case *ir.Index:
		s.set(v.X, ValueNilness{NeverNil, NeverNil})
		s.set(v, ValueNilness{MaybeNil, MaybeNil})
	case *ir.Extract:
		f.extract(s, v)
	case *ir.Select:
		if v.Blocking && len(v.States) == 1 {
			s.setOuter(v.States[0].Chan, NeverNil)
		}
	case *ir.Jump, *ir.BlankStore, *ir.Phi,
		*ir.Panic, *ir.Return, *ir.RunDefers, *ir.Unreachable, *ir.ConstantSwitch,
		*ir.UnOp, *ir.BinOp, *ir.CompositeValue, *ir.Range, *ir.Next:
	default:
		posn := f.pass.Fset.PositionFor(v.Pos(), false)
		panic(fmt.Sprintf("internal error: unhandled type %T at %s", v, posn))
	}
}

type lattice struct{}

func (l lattice) Equals(a, b ValueNilness) bool {
	return a == b
}

func (l lattice) Ident() ValueNilness {
	return ValueNilness{}
}

var latticeMerge = [6][6]Nilness{
	0: {
		0:               0,
		NeverNil:        NeverNil,
		AlwaysNil:       AlwaysNil,
		AlwaysNilGlobal: AlwaysNilGlobal,
		MaybeNilGlobal:  MaybeNilGlobal,
		MaybeNil:        MaybeNil,
	},
	NeverNil: {
		0:               NeverNil,
		NeverNil:        NeverNil,
		AlwaysNil:       MaybeNil,
		AlwaysNilGlobal: MaybeNilGlobal,
		MaybeNilGlobal:  MaybeNilGlobal,
		MaybeNil:        MaybeNil,
	},
	AlwaysNil: {
		0:               AlwaysNil,
		NeverNil:        MaybeNil,
		AlwaysNil:       AlwaysNil,
		AlwaysNilGlobal: AlwaysNil,
		MaybeNilGlobal:  MaybeNil,
		MaybeNil:        MaybeNil,
	},
	AlwaysNilGlobal: {
		0:               AlwaysNilGlobal,
		NeverNil:        MaybeNilGlobal,
		AlwaysNil:       AlwaysNil,
		AlwaysNilGlobal: AlwaysNilGlobal,
		MaybeNilGlobal:  MaybeNilGlobal,
		MaybeNil:        MaybeNil,
	},
	MaybeNilGlobal: {
		0:               MaybeNilGlobal,
		NeverNil:        MaybeNilGlobal,
		AlwaysNil:       MaybeNil,
		AlwaysNilGlobal: MaybeNilGlobal,
		MaybeNilGlobal:  MaybeNilGlobal,
		MaybeNil:        MaybeNil,
	},
	MaybeNil: {
		0:               MaybeNil,
		NeverNil:        MaybeNil,
		AlwaysNil:       MaybeNil,
		AlwaysNilGlobal: MaybeNil,
		MaybeNilGlobal:  MaybeNil,
		MaybeNil:        MaybeNil,
	},
}

func (l lattice) Merge(a, b ValueNilness) ValueNilness {
	o := latticeMerge[a.Outer][b.Outer]
	i := latticeMerge[a.Inner][b.Inner]

	if i != AlwaysNil && i != AlwaysNilGlobal {
		if a.Outer == AlwaysNil || a.Outer == AlwaysNilGlobal {
			i = b.Inner
		} else if b.Outer == AlwaysNil || b.Outer == AlwaysNilGlobal {
			i = a.Inner
		}
	}
	return ValueNilness{
		Inner: i,
		Outer: o,
	}
}

type numbering map[ir.Value]int

func (n numbering) number(v ir.Value) int {
	i, ok := n[v]
	if !ok {
		i = len(n)
		n[v] = i
	}
	return i
}
