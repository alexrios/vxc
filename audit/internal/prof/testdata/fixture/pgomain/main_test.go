package main

import "testing"

func TestHotPath(t *testing.T) {
	for range 10 {
		if hotLoop(200_000) == 0 {
			t.Fatal("hot path returned zero")
		}
	}
}

func TestColdPath(t *testing.T) {
	if coldLoop(2_000) == 0 {
		t.Fatal("cold path returned zero")
	}
}

func BenchmarkHotPath(b *testing.B) {
	for range b.N {
		hotLoop(20_000)
	}
}

func BenchmarkColdPath(b *testing.B) {
	for range b.N {
		coldLoop(20_000)
	}
}
