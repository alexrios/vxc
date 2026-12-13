package main

import (
	"os"
	"testing"

	"github.com/versatile-sh/vxc/kit/inittrace"
)

const initAllocsBudget = 26200

func TestMain(m *testing.M) {
	if os.Getenv(inittrace.ProbeEnv) == "1" {
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestWorkerStartupInitWorkStaysInBudget(t *testing.T) {
	w, err := inittrace.Measure(t.Context(), os.Args[0], os.Environ())
	if err != nil {
		t.Fatal(err)
	}
	if w.Allocs > initAllocsBudget {
		t.Errorf("package init of the typed worker made %d allocations (%d bytes), budget %d: every linked analyzer pays at init, so keep tables and docs lazy", w.Allocs, w.Bytes, initAllocsBudget)
	}
}
