package ir

import (
	"fmt"
	"os"
	"slices"
)

const debugLifting = false

type domFrontier BlockMap[[]*BasicBlock]

func (df domFrontier) add(u, v *BasicBlock) {
	df[u.Index] = append(df[u.Index], v)
}

func (df domFrontier) build(fn *Function) {
	for _, b := range fn.Blocks {
		if len(b.Preds) >= 2 {
			for _, p := range b.Preds {
				runner := p
				for runner != b.dom.idom {
					df.add(runner, b)
					runner = runner.dom.idom
				}
			}
		}
	}
}

func buildDomFrontier(fn *Function) domFrontier {
	df := make(domFrontier, len(fn.Blocks))
	df.build(fn)
	return df
}

func removeInstr(refs []Instruction, instr Instruction) []Instruction {
	s := refs
	i := -1
	for j := range s {
		if instr == s[j] {
			i = j
			break
		}
	}
	if i == -1 {
		return s
	}
	for j := i + 1; j < len(s); j++ {
		if v := s[j]; v != instr {
			s[i] = v
			i++
		}
	}
	clear(s[i:])
	return s[:i]
}

func clearInstrs(instrs []Instruction) {
	for i := range instrs {
		instrs[i] = nil
	}
}

func numberNodesPerBlock(f *Function) {
	for _, b := range f.Blocks {
		var base ID
		for _, instr := range b.Instrs {
			if instr == nil {
				continue
			}
			instr.setID(base)
			base++
		}
	}
}

func lift(fn *Function) bool {
	var df domFrontier
	var newPhis BlockMap[[]newPhi]

	usesDefer := false
	deferstackAlloc, deferstackCall := deferstackPreamble(fn)
	eliminateDeferStack := deferstackAlloc != nil && !deferstackAlloc.Heap

	numAllocs := 0

	instructions := make(BlockMap[liftInstructions], len(fn.Blocks))

	numberNodesPerBlock(fn)

	heads := make(BlockMap[int], len(fn.Blocks))
	for i := range heads {
		heads[i] = -1
	}
	for _, b := range fn.Blocks {
		for i, instr := range b.Instrs {
			if _, ok := instr.(*Phi); !ok {
				heads[b.Index] = i
				break
			}
		}
	}

	for _, b := range fn.Blocks {
		b.gaps = 0
		b.rundefers = 0

		for _, instr := range b.Instrs {
			switch instr := instr.(type) {
			case *Alloc:
				if !liftable(instr, instructions, heads) {
					instr.index = -1
					continue
				}

				if numAllocs == 0 {
					df = buildDomFrontier(fn)
					newPhis = make(BlockMap[[]newPhi], len(fn.Blocks))

					if debugLifting {
						title := false
						for i, blocks := range df {
							if blocks != nil {
								if !title {
									fmt.Fprintf(os.Stderr, "Dominance frontier of %s:\n", fn)
									title = true
								}
								fmt.Fprintf(os.Stderr, "\t%s: %s\n", fn.Blocks[i], blocks)
							}
						}
					}
				}
				instr.index = numAllocs
				numAllocs++
			case *Defer:
				usesDefer = true
				if eliminateDeferStack {
					if instr.DeferStack != nil {
						if refs := instr.DeferStack.Referrers(); refs != nil {
							*refs = removeInstr(*refs, instr)
						}
						instr.DeferStack = nil
					}
				}
			case *RunDefers:
				b.rundefers++
			}
		}
	}

	if numAllocs > 0 {
		for _, b := range fn.Blocks {
			work := instructions[b.Index]
			for _, rename := range work.renameAllocs {
				for _, in := range b.Instrs[rename.startingAt:] {
					replace(in, rename.from, rename.to)
				}
			}
		}

		for _, b := range fn.Blocks {
			work := instructions[b.Index]
			if len(work.insertInstructions) != 0 {
				newInstrs := make([]Instruction, 0, len(fn.Blocks)+len(work.insertInstructions)*3)
				for _, instr := range b.Instrs {
					if add, ok := work.insertInstructions[instr]; ok {
						newInstrs = append(newInstrs, add...)
					}
					newInstrs = append(newInstrs, instr)
				}
				b.Instrs = newInstrs
			}
		}

		for _, b := range fn.Blocks {
			for _, instr := range b.Instrs {
				if instr, ok := instr.(*Alloc); ok && instr.index >= 0 {
					liftAlloc(df, instr, newPhis)
				}
			}
		}

		renaming := make([]Value, numAllocs)

		rename(fn.Blocks[0], renaming, newPhis)

		simplifyPhis(newPhis)

		markLiveNodes(fn.Blocks, newPhis)

		if eliminateDeferStack {
			b := deferstackCall.block
			for i, instr := range b.Instrs {
				if instr == deferstackCall {
					b.Instrs[i] = nil
					b.gaps++
					break
				}
			}
		}
	}

	for _, b := range fn.Blocks {
		var head []Instruction
		if numAllocs > 0 {
			nps := newPhis[b.Index]
			head = make([]Instruction, 0, len(nps))
			for _, np := range nps {
				if np.phi.live {
					head = append(head, np.phi)
				} else {
					for _, edge := range np.phi.Edges {
						if refs := edge.Referrers(); refs != nil {
							*refs = removeInstr(*refs, np.phi)
						}
					}
					np.phi.block = nil
				}
			}
		}

		rundefersToKill := b.rundefers
		if usesDefer {
			rundefersToKill = 0
		}

		j := len(head)
		if j+b.gaps+rundefersToKill == 0 {
			continue
		}

		ns := len(b.Instrs) + j - b.gaps - rundefersToKill
		if ns <= cap(b.Instrs) {

			dst := b.Instrs[:cap(b.Instrs)]
			i := len(dst) - 1
			for n := len(b.Instrs) - 1; n >= 0; n-- {
				instr := dst[n]
				if instr == nil {
					continue
				}
				if !usesDefer {
					if _, ok := instr.(*RunDefers); ok {
						continue
					}
				}
				dst[i] = instr
				i--
			}
			off := i + 1 - len(head)
			clearInstrs(dst[:off])
			dst = dst[off:]
			copy(dst, head)
			b.Instrs = dst
		} else {
			dst := make([]Instruction, ns)
			copy(dst, head)

			for _, instr := range b.Instrs {
				if instr == nil {
					continue
				}
				if !usesDefer {
					if _, ok := instr.(*RunDefers); ok {
						continue
					}
				}
				dst[j] = instr
				j++
			}
			b.Instrs = dst
		}
	}

	j := 0
	for _, l := range fn.Locals {
		if l.index < 0 {
			fn.Locals[j] = l
			j++
		}
	}
	for i := j; i < len(fn.Locals); i++ {
		fn.Locals[i] = nil
	}
	fn.Locals = fn.Locals[:j]

	return numAllocs > 0
}

func hasDirectReferrer(instr Instruction) bool {
	for _, instr := range *instr.Referrers() {
		if _, ok := instr.(*Phi); !ok {
			return true
		}
	}
	return false
}

func markLiveNodes(blocks []*BasicBlock, newPhis BlockMap[[]newPhi]) {

	for _, npList := range newPhis {
		for _, np := range npList {
			phi := np.phi
			if !phi.live && hasDirectReferrer(phi) {
				markLivePhi(phi)
			}
		}
	}
	for _, b := range blocks {
		for _, phi := range b.phis() {
			markLivePhi(phi.(*Phi))
		}
	}
}

func markLivePhi(phi *Phi) {
	phi.live = true
	for _, rand := range phi.Edges {
		if rand, ok := rand.(*Phi); ok {
			if !rand.live {
				markLivePhi(rand)
			}
		}
	}
}

func simplifyPhis(newPhis BlockMap[[]newPhi]) {
	for changed := true; changed; {
		changed = false
		for _, npList := range newPhis {
			for _, np := range npList {
				if np.phi.live {
					continue
				}
				if r, ok := isUselessPhi(np.phi); ok {
					replaceAll(np.phi, r)
					np.phi.live = true
					changed = true
				}
			}
		}
	}
}

// BlockSet is a set of basic blocks, indexed by block number.
type BlockSet struct {
	idx    int
	values []bool
	count  int
}

// NewBlockSet returns an empty set for blocks numbered below size.
func NewBlockSet(size int) *BlockSet {
	return &BlockSet{values: make([]bool, size)}
}

// Set copies s2 into s.
func (s *BlockSet) Set(s2 *BlockSet) {
	copy(s.values, s2.values)
	s.count = 0
	for _, v := range s.values {
		if v {
			s.count++
		}
	}
}

// Num returns the number of blocks in s.
func (s *BlockSet) Num() int {
	return s.count
}

// Has reports whether b is in s.
func (s *BlockSet) Has(b *BasicBlock) bool {
	if b.Index >= len(s.values) {
		return false
	}
	return s.values[b.Index]
}

// Add adds b to the set and reports whether the set changed.
func (s *BlockSet) Add(b *BasicBlock) bool {
	if s.values[b.Index] {
		return false
	}
	s.count++
	s.values[b.Index] = true
	s.idx = b.Index

	return true
}

// Clear empties s.
func (s *BlockSet) Clear() {
	for j := range s.values {
		s.values[j] = false
	}
	s.count = 0
}

// Take removes an arbitrary element from s and returns its index, or -1 when s is empty.
func (s *BlockSet) Take() int {
	for i := s.idx; i < len(s.values); i++ {
		if s.values[i] {
			s.values[i] = false
			s.idx = i
			s.count--
			return i
		}
	}

	for i := 0; i < s.idx; i++ {
		if s.values[i] {
			s.values[i] = false
			s.idx = i
			s.count--
			return i
		}
	}

	return -1
}

type newPhi struct {
	phi   *Phi
	alloc *Alloc
}

type liftInstructions struct {
	insertInstructions map[Instruction][]Instruction
	renameAllocs       []struct {
		from       *Alloc
		to         *Alloc
		startingAt int
	}
}

func (w *liftInstructions) insertBefore(before Instruction, instrs ...Instruction) {
	if w.insertInstructions == nil {
		w.insertInstructions = map[Instruction][]Instruction{}
	}
	w.insertInstructions[before] = append(w.insertInstructions[before], instrs...)
}

type liftableBlockDesc struct {
	isUnliftable     bool
	hasLiftableLoad  bool
	hasLiftableOther bool
	storeInPreds     bool

	lastLiftable    int
	firstUnliftable int
}

func liftable(alloc *Alloc, instructions BlockMap[liftInstructions], heads BlockMap[int]) bool {
	fn := alloc.block.parent

	if fn.Recover != nil {
		if slices.Contains(fn.results, alloc) {
			return false
		}
	}

	if ok, trivial := liftableTrivially(alloc); trivial {
		return ok
	}

	blocks := fn.liftableBlockMap
	if len(blocks) != len(fn.Blocks) {
		blocks = make(BlockMap[liftableBlockDesc], len(fn.Blocks))
		fn.liftableBlockMap = blocks
	} else {
		clear(blocks)
	}
	for _, b := range fn.Blocks {
		blocks[b.Index].lastLiftable = -1
		blocks[b.Index].firstUnliftable = len(b.Instrs) + 1
	}

	for _, instr := range alloc.referrers {

		desc := &blocks[instr.Block().Index]
		hasUnliftable := false
		inHead := false
		switch instr := instr.(type) {
		case *Store:
			if instr.Val == alloc {
				hasUnliftable = true
			}
		case *Load:
		case *debugRef:
		case *Phi:
			inHead = true
			hasUnliftable = true
		default:
			hasUnliftable = true
		}

		if hasUnliftable {
			desc.isUnliftable = true
			if int(instr.ID()) < desc.firstUnliftable {
				desc.firstUnliftable = int(instr.ID())
			}
			if inHead {
				desc.storeInPreds = true
				desc.firstUnliftable = 0
			}
		}
	}

	for _, instr := range alloc.referrers {

		desc := &blocks[instr.Block().Index]
		if int(instr.ID()) >= desc.firstUnliftable {
			continue
		}
		hasLiftable := false
		switch instr := instr.(type) {
		case *Store:
			if instr.Val != alloc {
				desc.hasLiftableOther = true
				hasLiftable = true
			}
		case *Load:
			desc.hasLiftableLoad = true
			hasLiftable = true
		case *debugRef:
			desc.hasLiftableOther = true
		}
		if hasLiftable {
			if int(instr.ID()) > desc.lastLiftable {
				desc.lastLiftable = int(instr.ID())
			}
		}
	}

	for i := range blocks {
		if blocks[i].lastLiftable == -1 && !blocks[i].storeInPreds {
			first := heads[i]
			blocks[i].firstUnliftable = first
		} else {
			blocks[i].firstUnliftable = blocks[i].lastLiftable + 1
		}
	}

	seen := make(BlockMap[bool], len(fn.Blocks))
	var dfs func(b *BasicBlock)
	dfs = func(b *BasicBlock) {
		if seen[b.Index] {
			return
		}
		seen[b.Index] = true
		desc := &blocks[b.Index]
		desc.hasLiftableLoad = false
		desc.hasLiftableOther = false
		desc.isUnliftable = true
		desc.firstUnliftable = 0
		desc.storeInPreds = true
		for _, succ := range b.Succs {
			dfs(succ)
		}
	}
	for _, b := range fn.Blocks {
		if blocks[b.Index].isUnliftable {
			for _, succ := range b.Succs {
				dfs(succ)
			}
		}
	}

	hasLiftableLoad := false
	hasLiftableOther := false
	hasUnliftable := false
	for _, b := range fn.Blocks {
		desc := &blocks[b.Index]
		hasLiftableLoad = hasLiftableLoad || desc.hasLiftableLoad
		hasLiftableOther = hasLiftableOther || desc.hasLiftableOther
		if desc.isUnliftable {
			hasUnliftable = true
		}
	}
	if !hasLiftableLoad && !hasLiftableOther {
		return false
	} else if !hasUnliftable {
		return true
	} else if !hasLiftableLoad {
		return false
	}

	newAlloc := &Alloc{Heap: true}
	newAlloc.setBlock(alloc.block)
	newAlloc.setType(alloc.typ)
	newAlloc.setSource(alloc.source)
	newAlloc.index = -1
	newAlloc.comment = "split alloc"

	{
		instructions[alloc.block.Index].insertBefore(alloc, newAlloc)
	}

	predHasStore := make(BlockMap[bool], len(fn.Blocks))
	for _, b := range fn.Blocks {
		desc := &blocks[b.Index]
		bWork := &instructions[b.Index]

		if desc.isUnliftable {
			bWork.renameAllocs = append(bWork.renameAllocs, struct {
				from       *Alloc
				to         *Alloc
				startingAt int
			}{
				alloc, newAlloc, desc.firstUnliftable,
			})
		}

		if !desc.isUnliftable {
			continue
		}

		propagate := func(in *BasicBlock, before Instruction) {
			load := &Load{
				X: alloc,
			}
			store := &Store{
				Addr: newAlloc,
				Val:  load,
			}
			load.setType(deref(alloc.typ))
			load.setBlock(in)
			load.comment = "split alloc"
			store.setBlock(in)
			updateOperandReferrers(load)
			updateOperandReferrers(store)
			store.comment = "split alloc"

			instructions[in.Index].insertBefore(before, load, store)
		}

		if desc.storeInPreds {
			for _, pred := range b.Preds {
				if blocks[pred.Index].isUnliftable {
					continue
				}

				if !alloc.block.Dominates(pred) {

					continue
				}

				if predHasStore[pred.Index] {
					continue
				}

				predHasStore[pred.Index] = true

				before := pred.Instrs[len(pred.Instrs)-1]
				propagate(pred, before)
			}
		} else {
			before := b.Instrs[desc.firstUnliftable]
			propagate(b, before)
		}
	}

	return true
}

func liftableTrivially(alloc *Alloc) (ok, trivial bool) {
	for _, instr := range alloc.referrers {
		switch instr := instr.(type) {
		case *Store:
			if instr.Val == alloc {
				return false, false
			}
			ok = true
		case *Load, *debugRef:
			ok = true
		default:
			return false, false
		}
	}
	return ok, true
}

func liftAlloc(df domFrontier, alloc *Alloc, newPhis BlockMap[[]newPhi]) {
	fn := alloc.Parent()

	defblocks := fn.blockset(0)
	Aphi := fn.blockset(2)
	W := fn.blockset(3)

	for _, instr := range *alloc.Referrers() {
		switch instr := instr.(type) {
		case *Store:
			defblocks.Add(instr.Block())
		}
	}
	defblocks.Add(alloc.Block())

	if debugLifting {
		fmt.Fprintln(os.Stderr, "\tlifting ", alloc, alloc.Name())
	}

	for change := true; change; {
		change = false
		{
			W.Set(defblocks)

			for i := W.Take(); i != -1; i = W.Take() {
				n := fn.Blocks[i]
				for _, y := range df[n.Index] {
					if Aphi.Add(y) {
						if len(*alloc.Referrers()) == 0 {
							continue
						}
						live := false
						for _, ref := range *alloc.Referrers() {
							if _, ok := ref.(*Load); ok {
								if y.Reaches(ref.Block()) {
									live = true
									break
								}
							}
						}
						if !live {
							continue
						}

						phi := &Phi{
							Edges: make([]Value, len(y.Preds)),
						}
						phi.comment = alloc.comment
						phi.source = alloc.source
						phi.setType(deref(alloc.Type()))
						phi.block = y
						if debugLifting {
							fmt.Fprintf(os.Stderr, "\tplace %s = %s at block %s\n", phi.Name(), phi, y)
						}
						newPhis[y.Index] = append(newPhis[y.Index], newPhi{phi, alloc})

						change = true
						if defblocks.Add(y) {
							W.Add(y)
						}
					}
				}
			}
		}
	}
}

func resolveLiftedLoad(v Value) Value {
	if load, ok := v.(*Load); ok && load.block == nil {
		load.X = resolveLiftedLoad(load.X)
		return load.X
	}
	return v
}

func replaceAll(x, y Value) {
	var rands []*Value
	pxrefs := x.Referrers()
	pyrefs := y.Referrers()
	for _, instr := range *pxrefs {
		switch instr := instr.(type) {
		case *CompositeValue:
			if load, ok := x.(*Load); ok {
				load.block = nil
				load.X = y
				break
			}
			for i, rand := range instr.Values {
				if rand == x {
					instr.Values[i] = y
				}
			}
		default:
			rands = instr.Operands(rands[:0])
			for _, rand := range rands {
				if *rand != nil {
					if *rand == x {
						*rand = y
					}
				}
			}
		}
		if pyrefs != nil {
			*pyrefs = append(*pyrefs, instr)
		}
	}
	*pxrefs = nil
}

func replace(instr Instruction, x, y Value) {
	args := instr.Operands(nil)
	matched := false
	for _, arg := range args {
		if *arg == x {
			*arg = y
			matched = true
		}
	}
	if matched {
		yrefs := y.Referrers()
		if yrefs != nil {
			*yrefs = append(*yrefs, instr)
		}

		xrefs := x.Referrers()
		if xrefs != nil {
			*xrefs = removeInstr(*xrefs, instr)
		}
	}
}

func renamed(fn *Function, renaming []Value, alloc *Alloc) Value {
	v := renaming[alloc.index]
	if v == nil {
		v = zeroConst(deref(alloc.Type()), alloc.source)
		renaming[alloc.index] = v
	}
	return v
}

func rename(ub *BasicBlock, incoming []Value, newPhis BlockMap[[]newPhi]) {
	type worklistEntry struct {
		u        *BasicBlock
		renaming []Value
	}

	worklist := []worklistEntry{{ub, incoming}}
	var freelist [][]Value

	for len(worklist) > 0 {
		entry := worklist[len(worklist)-1]
		worklist = worklist[:len(worklist)-1]
		u, renaming := entry.u, entry.renaming

		for _, np := range newPhis[u.Index] {
			phi := np.phi
			alloc := np.alloc
			renaming[alloc.index] = phi
		}

		for i, instr := range u.Instrs {
			switch instr := instr.(type) {
			case *Alloc:
				if instr.index >= 0 {
					renaming[instr.index] = nil
					if debugLifting {
						fmt.Fprintf(os.Stderr, "\tkill alloc %s\n", instr)
					}
					instr.referrers = nil
					u.Instrs[i] = nil
					u.gaps++
				}

			case *Store:
				if alloc, ok := instr.Addr.(*Alloc); ok && alloc.index >= 0 {
					renaming[alloc.index] = instr.Val
					if debugLifting {
						fmt.Fprintf(os.Stderr, "\tkill store %s; new value: %s\n",
							instr, instr.Val.Name())
					}
					if refs := instr.Val.Referrers(); refs != nil {
						*refs = removeInstr(*refs, instr)
					}
					u.Instrs[i] = nil
					u.gaps++
				}

			case *Load:
				if alloc, ok := instr.X.(*Alloc); ok && alloc.index >= 0 {
					newval := renamed(u.Parent(), renaming, alloc)
					if debugLifting {
						fmt.Fprintf(os.Stderr, "\tupdate load %s = %s with %s\n",
							instr.Name(), instr, newval)
					}
					replaceAll(instr, newval)
					u.Instrs[i] = nil
					u.gaps++
				}

			case *CompositeValue:
				for i, v := range instr.Values {
					instr.Values[i] = resolveLiftedLoad(v)
				}

			case *debugRef:
				if x, ok := instr.X.(*Alloc); ok && x.index >= 0 {
					if instr.IsAddr {
						instr.X = renamed(u.Parent(), renaming, x)
						instr.IsAddr = false

						if refs := instr.X.Referrers(); refs != nil {
							*refs = append(*refs, instr)
						}
					} else {
						instr.X = nil

						u.Instrs[i] = nil
						u.gaps++
					}
				}
			}
		}

		for _, v := range u.Succs {
			phis := newPhis[v.Index]
			if len(phis) == 0 {
				continue
			}
			i := v.predIndex(u)
			for _, np := range phis {
				phi := np.phi
				alloc := np.alloc
				newval := renamed(u.Parent(), renaming, alloc)
				if debugLifting {
					fmt.Fprintf(os.Stderr, "\tsetphi %s edge %s -> %s (#%d) (alloc=%s) := %s\n",
						phi.Name(), u, v, i, alloc.Name(), newval.Name())
				}
				phi.Edges[i] = newval
				if prefs := newval.Referrers(); prefs != nil {
					*prefs = append(*prefs, phi)
				}
			}
		}

		for _, v := range slices.Backward(u.dom.children) {
			var r []Value
			if len(freelist) == 0 {
				r = make([]Value, len(renaming))
			} else {
				r = freelist[len(freelist)-1]
				freelist = freelist[:len(freelist)-1]
			}
			copy(r, renaming)
			worklist = append(worklist, worklistEntry{v, r})
		}
		freelist = append(freelist, renaming)
	}
}

func simplifyConstantCompositeValues(fn *Function) bool {
	changed := false

	for _, b := range fn.Blocks {
		n := 0
		for _, instr := range b.Instrs {
			replaced := false

			if cv, ok := instr.(*CompositeValue); ok {
				ac := &AggregateConst{}
				ac.typ = cv.typ
				replaced = true
				for _, v := range cv.Values {
					if c, ok := v.(Constant); ok {
						ac.Values = append(ac.Values, c)
					} else {
						replaced = false
						break
					}
				}
				if replaced {
					replaceAll(cv, ac)
					killInstruction(cv)
				}

			}

			if replaced {
				changed = true
			} else {
				b.Instrs[n] = instr
				n++
			}
		}

		clearInstrs(b.Instrs[n:])
		b.Instrs = b.Instrs[:n]
	}

	return changed
}

func updateOperandReferrers(instr Instruction) {
	for _, op := range instr.Operands(nil) {
		refs := (*op).Referrers()
		if refs != nil {
			*refs = append(*refs, instr)
		}
	}
}

func deferstackPreamble(fn *Function) (*Alloc, *Call) {
	if alloc, _ := fn.vars[fn.deferstack].(*Alloc); alloc != nil {
		for _, ref := range *alloc.Referrers() {
			if ref, _ := ref.(*Store); ref != nil && ref.Addr == alloc {
				if call, _ := ref.Val.(*Call); call != nil {
					return alloc, call
				}
			}
		}
	}
	return nil, nil
}
