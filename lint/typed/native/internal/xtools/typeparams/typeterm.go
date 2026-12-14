// Code generated from golang.org/x/tools@v0.52.0/internal/typeparams/typeterm.go; DO NOT EDIT.

// Copyright 2021 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package typeparams

import "go/types"

type term struct {
	tilde bool
	typ   types.Type
}

func (x *term) String() string {
	switch {
	case x == nil:
		return "∅"
	case x.typ == nil:
		return "𝓤"
	case x.tilde:
		return "~" + x.typ.String()
	default:
		return x.typ.String()
	}
}

func (x *term) equal(y *term) bool {

	switch {
	case x == nil || y == nil:
		return x == y
	case x.typ == nil || y.typ == nil:
		return x.typ == y.typ
	}

	return x.tilde == y.tilde && types.Identical(x.typ, y.typ)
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

func (x *term) includes(t types.Type) bool {

	switch {
	case x == nil:
		return false
	case x.typ == nil:
		return true
	}

	u := t
	if x.tilde {
		u = under(u)
	}
	return types.Identical(x.typ, u)
}

func (x *term) subsetOf(y *term) bool {

	switch {
	case x == nil:
		return true
	case y == nil:
		return false
	case y.typ == nil:
		return true
	case x.typ == nil:
		return false
	}

	if x.disjoint(y) {
		return false
	}

	return !x.tilde || y.tilde
}

func (x *term) disjoint(y *term) bool {
	if debug && (x.typ == nil || y.typ == nil) {
		panic("invalid argument(s)")
	}
	ux := x.typ
	if y.tilde {
		ux = under(ux)
	}
	uy := y.typ
	if x.tilde {
		uy = under(uy)
	}
	return !types.Identical(ux, uy)
}
