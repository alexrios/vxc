package hashtrie

import (
	"testing"

	"fixture/hashtrie/internal/sync"
)

func TestInsertsIntoTheTrie(t *testing.T) {
	var m sync.HashTrieMap[int, int]
	m.Swap(1 << 10)
}

func TestOnlyReadsTheTrie(t *testing.T) {
	var m sync.HashTrieMap[int, int]
	m.Load(1 << 10)
}

func TestPlain(t *testing.T) {
	s := make([]byte, 100)
	_ = s
}
