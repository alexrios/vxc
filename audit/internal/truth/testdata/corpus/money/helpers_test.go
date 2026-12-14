package money

import "testing"

func assertEqual[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("got %v, want %v", got, want)
	}
}

func requireCents(t *testing.T, got, want int64) {
	if got != want {
		t.Fatalf("got %d cents, want %d", got, want)
	}
}
