package main

import "unsafe"

func main() {
	i := uintptr(123)
	p := unsafe.Pointer(i) //@ diag("G103: Use of unsafe calls should be audited")
	_ = p
}
