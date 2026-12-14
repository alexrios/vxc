package pidsize

import (
	"os"
	"testing"
)

var sink []byte

func TestSizeFollowsTheProcessID(t *testing.T) {
	sink = make([]byte, 40000+8192*(os.Getpid()%1021))
}

func TestSizeFixed(t *testing.T) {
	sink = make([]byte, 100000)
}
