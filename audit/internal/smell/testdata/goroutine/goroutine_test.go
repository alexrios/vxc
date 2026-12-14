package goroutine

import "testing"

func TestSubtestGoroutine(t *testing.T) {
	t.Run("a", func(t *testing.T) {
		go func() {
			t.Fatal("from goroutine")
		}()
	})
}

func TestTopGoroutine(t *testing.T) {
	go func() {
		t.Skip("later")
	}()
}

func TestSafe(t *testing.T) {
	go func() {
		t.Error("ok")
	}()
	t.Fatal("main goroutine")
}

func TestSubtestInsideGoroutine(t *testing.T) {
	go func() {
		t.Run("b", func(t *testing.T) {
			t.Fatal("subtest goroutine")
		})
	}()
}
