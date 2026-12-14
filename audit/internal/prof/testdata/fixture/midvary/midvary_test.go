package midvary

import (
	"os"
	"testing"
)

var size = 1 << 10

func init() {
	mark := os.Getenv("VXFIX_MARK")
	if mark == "" || os.Getenv("VXPROF_STABLE") == "" {
		return
	}
	first, err := os.OpenFile(mark, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		size = 1 << 16
		return
	}
	first.Close()
}

var sink [][]byte

func fill(n int) {
	sink = sink[:0]
	for range n {
		sink = append(sink, make([]byte, 48))
	}
}

func TestMidSizeDependsOnProcess(t *testing.T) {
	fill(40000)
	sink = append(sink, make([]byte, size))
}

func TestMidFixed(t *testing.T) {
	fill(40000)
}
