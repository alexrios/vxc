package checker_test

import (
	"example.com/examplepkg"
)

type point struct {
	x float64
	y float64
}

type myInt int

func badNewExpressions() {
	/*! replace `*new(bool)` with `false` */
	_ = *new(bool) //@ diag("newDeref: replace `*new(bool)` with `false`") diag("commentFormatting: put a space between `//` and comment text")

	/*! replace `*new(string)` with `""` */
	_ = *new(string) //@ diag("newDeref: replace `*new(string)` with `\"\"`") diag("commentFormatting: put a space between `//` and comment text")

	/*! replace `*new(int)` with `0` */
	_ = *new(int) //@ diag("newDeref: replace `*new(int)` with `0`") diag("commentFormatting: put a space between `//` and comment text")

	/*! replace `*new(float64)` with `0.0` */
	_ = *new(float64) //@ diag("newDeref: replace `*new(float64)` with `0.0`") diag("commentFormatting: put a space between `//` and comment text")

	/*! replace `*new(int32)` with `int32(0)` */
	_ = *new(int32) //@ diag("newDeref: replace `*new(int32)` with `int32(0)`") diag("commentFormatting: put a space between `//` and comment text")

	/*! replace `*new(float32)` with `float32(0.0)` */
	_ = *new(float32) //@ diag("newDeref: replace `*new(float32)` with `float32(0.0)`") diag("commentFormatting: put a space between `//` and comment text")

	/*! replace `*new([]int)` with `[]int(nil)` */
	_ = *new([]int) //@ diag("newDeref: replace `*new([]int)` with `[]int(nil)`") diag("commentFormatting: put a space between `//` and comment text")

	/*! replace `*new(myInt)` with `myInt(0)` */
	_ = *new(myInt) //@ diag("newDeref: replace `*new(myInt)` with `myInt(0)`") diag("commentFormatting: put a space between `//` and comment text")

	/*! replace `*new(point)` with `point{}` */
	_ = *new(point) //@ diag("newDeref: replace `*new(point)` with `point{}`") diag("commentFormatting: put a space between `//` and comment text")

	/*! replace `*new([]*point)` with `[]*point(nil)` */
	_ = *new([]*point) //@ diag("newDeref: replace `*new([]*point)` with `[]*point(nil)`") diag("commentFormatting: put a space between `//` and comment text")

	/*! replace `*new((point))` with `point{}` */
	_ = *new((point)) //@ diag("newDeref: replace `*new((point))` with `point{}`") diag("commentFormatting: put a space between `//` and comment text")

	/*! replace `*new([4][2]int)` with `[4][2]int{}` */
	_ = *new([4][2]int) //@ diag("newDeref: replace `*new([4][2]int)` with `[4][2]int{}`") diag("commentFormatting: put a space between `//` and comment text")

	/*! replace `*new(map[int]int)` with `map[int]int(nil)` */
	_ = *new(map[int]int) //@ diag("newDeref: replace `*new(map[int]int)` with `map[int]int(nil)`") diag("commentFormatting: put a space between `//` and comment text")

	/*! replace `*new([]map[int][]int)` with `[]map[int][]int(nil)` */
	_ = *new([]map[int][]int) //@ diag("newDeref: replace `*new([]map[int][]int)` with `[]map[int][]int(nil)`") diag("commentFormatting: put a space between `//` and comment text")

	/*! replace `*new(*int)` with `(*int)(nil)` */
	_ = *new(*int) //@ diag("newDeref: replace `*new(*int)` with `(*int)(nil)`") diag("commentFormatting: put a space between `//` and comment text")

	/*! replace `*new(examplepkg.StructType)` with `examplepkg.StructType{}` */
	_ = *new(examplepkg.StructType) //@ diag("newDeref: replace `*new(examplepkg.StructType)` with `examplepkg.StructType{}`") diag("commentFormatting: put a space between `//` and comment text")
}

type myEface interface{}

type nonEmptyIface interface {
	Foo()
	Bar()
}

type underlyingIface nonEmptyIface

func interfaceDeref() {
	/*! replace `*new(interface{})` with `interface{}(nil)` */
	_ = *new(interface{}) //@ diag("newDeref: replace `*new(interface{})` with `interface{}(nil)`") diag("commentFormatting: put a space between `//` and comment text")

	/*! replace `*new(myEface)` with `myEface(nil)` */
	_ = *new(myEface) //@ diag("newDeref: replace `*new(myEface)` with `myEface(nil)`") diag("commentFormatting: put a space between `//` and comment text")

	/*! replace `*new(nonEmptyIface)` with `nonEmptyIface(nil)` */
	_ = *new(nonEmptyIface) //@ diag("newDeref: replace `*new(nonEmptyIface)` with `nonEmptyIface(nil)`") diag("commentFormatting: put a space between `//` and comment text")

	/*! replace `*new(underlyingIface)` with `underlyingIface(nil)` */
	_ = *new(underlyingIface) //@ diag("newDeref: replace `*new(underlyingIface)` with `underlyingIface(nil)`") diag("commentFormatting: put a space between `//` and comment text")

	/*! replace `*new(interface{})` with `interface{}(nil)` */
	_ = *new(interface{}) //@ diag("newDeref: replace `*new(interface{})` with `interface{}(nil)`") diag("commentFormatting: put a space between `//` and comment text")

	/*! replace `*new(examplepkg.InterfaceType)` with `examplepkg.InterfaceType(nil)` */
	_ = *new(examplepkg.InterfaceType) //@ diag("newDeref: replace `*new(examplepkg.InterfaceType)` with `examplepkg.InterfaceType(nil)`") diag("commentFormatting: put a space between `//` and comment text")
}
