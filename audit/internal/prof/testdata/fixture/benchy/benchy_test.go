package benchy

import "testing"

var total int

func BenchmarkFast(b *testing.B) {
	for range b.N {
		total = Fast(100)
	}
}

func BenchmarkAllocs(b *testing.B) {
	for range b.N {
		Allocate(1024)
	}
}

func BenchmarkSlowable(b *testing.B) {
	for range b.N {
		Slow()
	}
}
