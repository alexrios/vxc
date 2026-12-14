package diff

import (
	"math/rand"
	"time"
)

var pickForward = rand.New(rand.NewSource(time.Now().UnixNano())).Intn(2) == 0

var sink []byte

func Difference(n int) {
	if pickForward {
		sink = make([]byte, n)
		return
	}
	sink = make([]byte, n+16)
}
