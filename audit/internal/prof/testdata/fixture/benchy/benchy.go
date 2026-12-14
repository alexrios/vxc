package benchy

import (
	"os"
	"strconv"
	"time"
)

var sink []byte

var sleepFor = time.Duration(sleepMicros()) * time.Microsecond

func sleepMicros() int {
	n, _ := strconv.Atoi(os.Getenv("BENCHY_SLEEP_US"))
	return n
}

func Fast(n int) int {
	sum := 0
	for i := range n {
		sum += i
	}
	return sum
}

func Allocate(n int) {
	sink = make([]byte, n)
}

func Slow() {
	time.Sleep(sleepFor)
}
