package main

import (
	"os"
	"testing"

	"github.com/versatile-sh/vxc/kit/inittrace"
)

const initAllocsBudget = 29993

func TestMain(m *testing.M) {
	if os.Getenv(inittrace.ProbeEnv) == "1" {
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestStartupInitWorkStaysInBudget(t *testing.T) {
	w, err := inittrace.Measure(t.Context(), os.Args[0], os.Environ())
	if err != nil {
		t.Fatal(err)
	}
	if w.Allocs > initAllocsBudget {
		t.Errorf("package init made %d allocations (%d bytes), budget %d: the hosted linters register at init and each one adds to it; raise the budget only with that reason", w.Allocs, w.Bytes, initAllocsBudget)
	}
}
