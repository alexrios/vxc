package main

import (
	"context"
)

type Foo struct {
	Cancel func()
}

func NewFoo() Foo {
	_, cancel := context.WithCancel(context.Background())
	foo := Foo{Cancel: cancel}
	return foo
}

func main() {
	foo := NewFoo()
	foo.Cancel()
}
