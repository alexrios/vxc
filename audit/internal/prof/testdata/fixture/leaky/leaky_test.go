package leaky

import "testing"

func TestLeaksGoroutine(t *testing.T) {
	ch := make(chan struct{})
	go func() { <-ch }()
}

func TestRetainsMegabyte(t *testing.T) {
	Retain(1 << 20)
}

func TestClean(t *testing.T) {}
