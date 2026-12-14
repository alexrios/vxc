package warmpool

import (
	"sync"
	"testing"
)

var (
	pool  = sync.Pool{New: func() any { return make([]byte, 4096) }}
	table map[int][]byte
	sink  []byte
)

func TestLazyTable(t *testing.T) {
	if table == nil {
		table = map[int][]byte{}
		for i := range 64 {
			table[i] = make([]byte, 512)
		}
	}
	sink = make([]byte, 1000)
}

func TestPooled(t *testing.T) {
	b := pool.Get().([]byte)
	sink = append(b[:0], 1)
	pool.Put(b)
	sink = make([]byte, 2000)
}
