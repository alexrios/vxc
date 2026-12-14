package dupl

import (
	"math"
	"sort"
)

const infinity = math.MaxInt32

type pos int32

type stree struct {
	data     []*node
	root     *state
	auxState *state

	s          *state
	start, end pos
}

func newSTree() *stree {
	t := new(stree)
	t.data = make([]*node, 0, 50)
	t.root = newState(t)
	t.auxState = newState(t)
	t.root.linkState = t.auxState
	t.s = t.root
	return t
}

func (t *stree) update(data ...*node) {
	t.data = append(t.data, data...)
	for range data {
		t.extend()
		t.s, t.start = t.canonize(t.s, t.start, t.end)
		t.end++
	}
}

func (t *stree) extend() {
	oldr := t.root
	s := t.s
	start, end := t.start, t.end
	var r *state
	for {
		var endPoint bool
		r, endPoint = t.testAndSplit(s, start, end-1)
		if endPoint {
			break
		}
		r.fork(end)
		if oldr != t.root {
			oldr.linkState = r
		}
		oldr = r
		s, start = t.canonize(s.linkState, start, end-1)
	}
	if oldr != t.root {
		oldr.linkState = r
	}
	t.s = s
	t.start = start
}

func (t *stree) testAndSplit(s *state, start, end pos) (*state, bool) {
	c := t.data[t.end]
	if start <= end {
		tr := s.findTran(t.data[start])
		splitPoint := tr.start + end - start + 1
		if t.data[splitPoint].Typ == c.Typ {
			return s, true
		}
		newSt := newState(s.tree)
		newSt.addTran(splitPoint, tr.end, tr.state)
		tr.end = splitPoint - 1
		tr.state = newSt
		return newSt, false
	}
	if s == t.auxState || s.findTran(c) != nil {
		return s, true
	}
	return s, false
}

func (t *stree) canonize(s *state, start, end pos) (*state, pos) {
	if s == t.auxState {
		s, start = t.root, start+1
	}
	if start > end {
		return s, start
	}

	var tr *tran
	for {
		if start <= end {
			tr = s.findTran(t.data[start])
			if tr == nil {
				panic("dupl: no transition for a suffix tree position")
			}
		}
		if tr.end-tr.start > end-start {
			break
		}
		start += tr.end - tr.start + 1
		s = tr.state
	}
	if s == nil {
		panic("dupl: no suffix link resolution")
	}
	return s, start
}

type state struct {
	tree      *stree
	trans     []*tran
	linkState *state
}

func newState(t *stree) *state {
	return &state{tree: t, trans: make([]*tran, 0)}
}

func (s *state) addTran(start, end pos, r *state) {
	s.trans = append(s.trans, &tran{start, end, r})
}

func (s *state) fork(i pos) *state {
	r := newState(s.tree)
	s.addTran(i, infinity, r)
	return r
}

func (s *state) findTran(c *node) *tran {
	for _, tr := range s.trans {
		if s.tree.data[tr.start].Typ == c.Typ {
			return tr
		}
	}
	return nil
}

type tran struct {
	start, end pos
	state      *state
}

func (t *tran) len() int {
	return int(t.end - t.start + 1)
}

type match struct {
	ps  []pos
	len pos
}

type posList struct {
	positions []pos
}

type contextList struct {
	lists map[int]*posList
}

func (c *contextList) getAll() []pos {
	keys := make([]int, 0, len(c.lists))
	for k := range c.lists {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	var ps []pos
	for _, k := range keys {
		ps = append(ps, c.lists[k].positions...)
	}
	return ps
}

func (c *contextList) appendAll(c2 *contextList) {
	for lc, pl := range c2.lists {
		if existing, ok := c.lists[lc]; ok {
			existing.positions = append(existing.positions, pl.positions...)
		} else {
			c.lists[lc] = pl
		}
	}
}

func (t *stree) findDuplOver(threshold int) []match {
	var out []match
	walkTrans(&tran{0, 0, t.root}, 0, threshold, &out)
	return out
}

func walkTrans(parent *tran, length, threshold int, out *[]match) *contextList {
	s := parent.state
	if length < threshold {
		for _, tr := range s.trans {
			walkTrans(tr, length+tr.len(), threshold, out)
		}
		return nil
	}
	cl := &contextList{lists: make(map[int]*posList)}

	if len(s.trans) == 0 {
		start := parent.end + 1 - pos(length)
		ctx := 0
		if start > 0 {
			ctx = s.tree.data[start-1].Typ
		}
		cl.lists[ctx] = &posList{positions: []pos{start}}
		return cl
	}

	for _, tr := range s.trans {
		ln := length + tr.len()
		cl2 := walkTrans(tr, ln, threshold, out)
		if ln >= threshold {
			cl.appendAll(cl2)
		}
	}
	if length >= threshold && len(cl.lists) > 1 {
		*out = append(*out, match{cl.getAll(), pos(length)})
	}
	return cl
}
