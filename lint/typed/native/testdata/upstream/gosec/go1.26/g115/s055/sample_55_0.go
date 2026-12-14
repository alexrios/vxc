package main

import "math"

type innerStruct struct {
	u32 *uint32
}
type nestedStruct struct {
	i *innerStruct
}

func nestedPointerCheck(n nestedStruct) {
	if *n.i.u32 > math.MaxInt32 {
		panic("out of range")
	} else {
		i32 := int32(*n.i.u32)
		_ = i32
	}
}
