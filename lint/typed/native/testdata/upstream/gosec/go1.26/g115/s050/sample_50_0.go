package main

func binaryTruncation(a int) uint16 {
	return uint16(a & 0xffff)
}
