package clockkill2

import "time"

func Double(n int) int { return n * 2 }

func Stamp() int64 { return time.Now().UnixNano() }
