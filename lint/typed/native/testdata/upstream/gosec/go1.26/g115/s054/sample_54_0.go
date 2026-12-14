package main

import "time"

func unixMilli() uint64 {
	return uint64(time.Now().UnixMilli())
}
