package main

import (
	"fmt"
	"unsafe"
)

func main() {
	chars := [...]byte{1, 2}
	charsPtr := &chars[0]
	slice := unsafe.Slice(charsPtr, len(chars)) //@ diag("G103: Use of unsafe calls should be audited")
	fmt.Printf("%v\n", slice)
	ptr := unsafe.SliceData(slice) //@ diag("G103: Use of unsafe calls should be audited")
	fmt.Printf("ptr: %p\n", ptr)
}
