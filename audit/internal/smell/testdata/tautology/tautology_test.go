package tautology

import (
	"reflect"
	"testing"

	"example.com/assert"
)

func TestSelfCompare(t *testing.T) {
	var got int = Add(1, 2)
	if got != got {
		t.Fatal("never")
	}
}

func TestSelfEqual(t *testing.T) {
	x := Add(1, 2)
	assert.Equal(t, x, x)
}

func TestSelfDeepEqual(t *testing.T) {
	a := []int{1}
	if !reflect.DeepEqual(a, a) {
		t.Error("never")
	}
}

func TestIndependent(t *testing.T) {
	got, want := Add(1, 2), 3
	assert.Equal(t, got, want)
	if got != want {
		t.Error("bad")
	}
}

func TestCalls(t *testing.T) {
	assert.Equal(t, Add(1, 2), Add(1, 2))
	if Add(1, 2) == Add(1, 2) {
		t.Log("calls may differ")
	}
}
