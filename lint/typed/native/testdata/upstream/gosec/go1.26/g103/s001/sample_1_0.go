package main

import (
	"fmt"
	"unsafe"
)

func main() {
	chars := [...]byte{1, 2}
	charsPtr := &chars[0]
	str := unsafe.String(charsPtr, len(chars)) //@ diag("G103: Use of unsafe calls should be audited")
	fmt.Printf("%s\n", str)
	ptr := unsafe.StringData(str) //@ diag("G103: Use of unsafe calls should be audited")
	fmt.Printf("ptr: %p\n", ptr)
}
