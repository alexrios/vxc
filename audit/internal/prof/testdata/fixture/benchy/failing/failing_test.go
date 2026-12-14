package failing

import "testing"

func BenchmarkBoom(b *testing.B) {
	b.Fatal("boom")
}
