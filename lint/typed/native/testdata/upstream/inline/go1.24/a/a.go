package a

import "example.com/a/internal"

// Functions.

func f() {
	One() //@ diag(re`Call of a.One should be inlined`)

	new(T).Two() //@ diag(re`Call of \(a.T\).Two should be inlined`)
}

type T struct{}

//go:fix inline
func One() int { return one } // want One:`goFixInline a.One`

const one = 1

//go:fix inline
func (T) Two() int { return 2 } // want Two:`goFixInline \(a.T\).Two`

// Constants.

const Uno = 1

//go:fix inline
const In1 = Uno

const (
	no1 = one

	//go:fix inline
	In2 = one
)

//go:fix inline
const (
	in3  = one
	in4  = one
	bad1 = 1 //@ diag(re`invalid //go:fix inline directive: const value is not the name of another constant`)
)

//go:fix inline
const in5,
	in6,
	bad2 = one, one,
	one + 1 //@ diag(re`invalid //go:fix inline directive: const value is not the name of another constant`)

// Make sure we don't crash on iota consts, but still process the whole decl.
//
//go:fix inline
const (
	a = iota //@ diag(re`invalid //go:fix inline directive: const value is iota`)
	b
	in7 = one
)

func _() {
	x := In1 //@ diag(re`Constant In1 should be inlined`)
	x = In2  //@ diag(re`Constant In2 should be inlined`)
	x = in3  //@ diag(re`Constant in3 should be inlined`)
	x = in4  //@ diag(re`Constant in4 should be inlined`)
	x = in5  //@ diag(re`Constant in5 should be inlined`)
	x = in6  //@ diag(re`Constant in6 should be inlined`)
	x = in7  //@ diag(re`Constant in7 should be inlined`)
	x = no1
	_ = x

	in1 := 1 // don't inline lvalues
	_ = in1
}

const (
	x = 1
	//go:fix inline
	in8 = x
)

//go:fix inline
const D = internal.D

func shadow() {
	var x int // shadows x at package scope

	//go:fix inline
	const a = iota //@ diag(re`invalid //go:fix inline directive: const value is iota`)

	const iota = 2
	// Below this point, iota is an ordinary constant.

	//go:fix inline
	const b = iota

	x = a // a is defined with the predeclared iota, so it cannot be inlined
	x = b //@ diag(re`Constant b should be inlined`)

	// Don't offer to inline in8, because the result, "x", would mean something different
	// in this scope than it does in the scope where in8 is defined.
	x = in8

	_ = x
}

// Type aliases

//go:fix inline
type A = T

var _ A //@ diag(re`Type alias A should be inlined`)

//go:fix inline
type AA = A //@ diag(re`Type alias A should be inlined`)

var _ AA //@ diag(re`Type alias AA should be inlined`)

//go:fix inline
type (
	B = []T
	C = map[*string][]error
)

var _ B //@ diag(re`Type alias B should be inlined`)
var _ C //@ diag(re`Type alias C should be inlined`)

//go:fix inline
type E = map[[Uno]string][]*T //@ diag(re`invalid //go:fix inline directive: array types not supported`)

var _ E // nothing should happen here

// literal array lengths are OK
//
//go:fix inline
type EL = map[[2]string][]*T

var _ EL //@ diag(re`Type alias EL should be inlined`)

//go:fix inline
type F = map[internal.T]T

var _ F //@ diag(re`Type alias F should be inlined`)

//go:fix inline
type G = []chan *internal.T

var _ G //@ diag(re`Type alias G should be inlined`)

// local shadowing
func _() {
	type string = int
	const T = 1

	var _ B // nope: B's RHS contains T, which is shadowed
	var _ C // nope: C's RHS contains string, which is shadowed
}

// local inlining
func _[P any]() {
	const a = 1
	//go:fix inline
	const b = a

	x := b //@ diag(re`Constant b should be inlined`)

	//go:fix inline
	type u = []P

	var y u //@ diag(re`Type alias u should be inlined`)

	_ = x
	_ = y
}

// generic type aliases

//go:fix inline
type (
	Mapset[T comparable] = map[T]bool
	Pair[X, Y any]       = struct {
		X X
		Y Y
	}
)

var _ Mapset[int] //@ diag(re`Type alias Mapset\[int\] should be inlined`)

var _ Pair[T, string] //@ diag(re`Type alias Pair\[T, string\] should be inlined`)

func _[V any]() {
	//go:fix inline
	type M[K comparable] = map[K]V

	var _ M[int] //@ diag(re`Type alias M\[int\] should be inlined`)
}
