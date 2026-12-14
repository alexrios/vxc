package sync

type HashTrieMap[K comparable, V any] struct{}

var Sink []byte

//go:noinline
func (m *HashTrieMap[K, V]) Swap(n int) {
	Sink = make([]byte, n)
}

//go:noinline
func (m *HashTrieMap[K, V]) Load(n int) {
	Sink = make([]byte, n)
}
