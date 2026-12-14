package testdata

import "fmt"

const téstGlobalConst = 0 //@ diag(re`identifier "téstGlobalConst" contain non-ASCII character: U\+00E9 'é'`)

var téstGlobalVar int //@ diag(re`identifier "téstGlobalVar" contain non-ASCII character: U\+00E9 'é'`)

func _() {
	const téstConst = 0 //@ diag(re`identifier "téstConst" contain non-ASCII character: U\+00E9 'é'`)

	var téstVar int //@ diag(re`identifier "téstVar" contain non-ASCII character: U\+00E9 'é'`)
	téstVar = 0
	fmt.Println(téstVar)

	var ch chan int
	téstVar2, _ := <-ch //@ diag(re`identifier "téstVar2" contain non-ASCII character: U\+00E9 'é'`)
	fmt.Println(téstVar2)
}

func _(téstParam int)     {}         //@ diag(re`identifier "téstParam" contain non-ASCII character: U\+00E9 'é'`)
func _() (téstResult int) { return } //@ diag(re`identifier "téstResult" contain non-ASCII character: U\+00E9 'é'`)

type _ interface {
	m1(téstParam int)     //@ diag(re`identifier "téstParam" contain non-ASCII character: U\+00E9 'é'`)
	m2() (téstResult int) //@ diag(re`identifier "téstResult" contain non-ASCII character: U\+00E9 'é'`)
}

type Recv struct{}

func (téstRecv Recv) _() {} //@ diag(re`identifier "téstRecv" contain non-ASCII character: U\+00E9 'é'`)
