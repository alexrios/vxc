package copylocks

import (
	"fmt"
	"go/types"
)

const maxTermCount = 100

type term struct {
	tilde bool
	typ   types.Type
}

type termlist []*term

var allTermlist = termlist{new(term)}

func (x *term) disjoint(y *term) bool {
	ux := x.typ
	if y.tilde {
		ux = ux.Underlying()
	}
	uy := y.typ
	if x.tilde {
		uy = uy.Underlying()
	}
	return !types.Identical(ux, uy)
}

func (x *term) union(y *term) (_, _ *term) {
	switch {
	case x == nil && y == nil:
		return nil, nil
	case x == nil:
		return y, nil
	case y == nil:
		return x, nil
	case x.typ == nil:
		return x, nil
	case y.typ == nil:
		return y, nil
	}
	if x.disjoint(y) {
		return x, y
	}
	if x.tilde || !y.tilde {
		return x, nil
	}
	return y, nil
}

func (x *term) intersect(y *term) *term {
	switch {
	case x == nil || y == nil:
		return nil
	case x.typ == nil:
		return y
	case y.typ == nil:
		return x
	}
	if x.disjoint(y) {
		return nil
	}
	if !x.tilde || y.tilde {
		return x
	}
	return y
}

func (xl termlist) isEmpty() bool {
	for _, x := range xl {
		if x != nil {
			return false
		}
	}
	return true
}

func (xl termlist) isAll() bool {
	for _, x := range xl {
		if x != nil && x.typ == nil {
			return true
		}
	}
	return false
}

func (xl termlist) norm() termlist {
	used := make([]bool, len(xl))
	var rl termlist
	for i, xi := range xl {
		if xi == nil || used[i] {
			continue
		}
		for j := i + 1; j < len(xl); j++ {
			xj := xl[j]
			if xj == nil || used[j] {
				continue
			}
			if u1, u2 := xi.union(xj); u2 == nil {
				if u1.typ == nil {
					return allTermlist
				}
				xi = u1
				used[j] = true
			}
		}
		rl = append(rl, xi)
	}
	return rl
}

func (xl termlist) union(yl termlist) termlist {
	return append(xl, yl...).norm()
}

func (xl termlist) intersect(yl termlist) termlist {
	if xl.isEmpty() || yl.isEmpty() {
		return nil
	}
	var rl termlist
	for _, x := range xl {
		for _, y := range yl {
			if r := x.intersect(y); r != nil {
				rl = append(rl, r)
			}
		}
	}
	return rl.norm()
}

func computeTermSet(t types.Type, seen map[types.Type]*termSet, depth int) (*termSet, error) {
	if tset, ok := seen[t]; ok {
		if !tset.complete {
			return nil, fmt.Errorf("cycle detected in the declaration of %s", t)
		}
		return tset, nil
	}
	const maxDepth = 64
	if depth > maxDepth {
		return nil, fmt.Errorf("type set too deep")
	}
	tset := new(termSet)
	defer func() { tset.complete = true }()
	seen[t] = tset

	switch u := t.Underlying().(type) {
	case *types.Interface:
		tset.terms = allTermlist
		for i := range u.NumEmbeddeds() {
			embedded := u.EmbeddedType(i)
			if _, ok := embedded.Underlying().(*types.TypeParam); ok {
				return nil, fmt.Errorf("invalid embedded type %T", embedded)
			}
			tset2, err := computeTermSet(embedded, seen, depth+1)
			if err != nil {
				return nil, err
			}
			tset.terms = tset.terms.intersect(tset2.terms)
		}
	case *types.Union:
		tset.terms = nil
		for i := range u.Len() {
			tm := u.Term(i)
			var terms termlist
			switch tm.Type().Underlying().(type) {
			case *types.Interface:
				tset2, err := computeTermSet(tm.Type(), seen, depth+1)
				if err != nil {
					return nil, err
				}
				terms = tset2.terms
			case *types.TypeParam, *types.Union:
				return nil, fmt.Errorf("invalid union term %T", tm)
			default:
				if tm.Type() == types.Typ[types.Invalid] {
					continue
				}
				terms = termlist{{tm.Tilde(), tm.Type()}}
			}
			tset.terms = tset.terms.union(terms)
			if len(tset.terms) > maxTermCount {
				return nil, fmt.Errorf("exceeded max term count %d", maxTermCount)
			}
		}
	default:
		if u != types.Typ[types.Invalid] {
			tset.terms = termlist{{false, t}}
		}
	}
	return tset, nil
}

type termSet struct {
	complete bool
	terms    termlist
}
