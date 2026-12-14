package main

import "strconv"

func parseVariants(s string) {
	v8, _ := strconv.ParseInt(s, 10, 8)
	_ = int8(v8)

	v64, _ := strconv.ParseInt(s, 10, 64)
	_ = int64(v64)

	u32, _ := strconv.ParseUint(s, 10, 32)
	_ = uint32(u32)

	u64, _ := strconv.ParseUint(s, 10, 64)
	_ = uint64(u64)
}
