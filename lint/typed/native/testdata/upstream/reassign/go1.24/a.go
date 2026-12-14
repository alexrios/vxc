package a

import (
	"io"
	"os"
	. "strconv"
)

var ErrLocal = io.EOF

var counter int

func foo() {
	io.EOF = nil           //@ diag("reassigning variable EOF in other package io")
	io.ErrShortWrite = nil //@ diag("reassigning variable ErrShortWrite in other package io")
	os.ErrNotExist = nil   //@ diag("reassigning variable ErrNotExist in other package os")
	io.Discard = nil
	ErrLocal = nil
	ErrSyntax = nil //@ diag("reassigning variable ErrSyntax from other package strconv")
	counter = 1
	io.EOF, counter = nil, 2 //@ diag("reassigning variable EOF in other package io")
}

func bar() {
	_ = os.ErrExist
	ErrRange = io.ErrNoProgress //@ diag("reassigning variable ErrRange from other package strconv")
}
