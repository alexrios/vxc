package safe_test

import (
	"sync"
	"testing"

	"github.com/versatile-sh/vxc/kit/safe"
)

func TestAGroupRaisesTheFirstPanicOfItsGoroutinesInTheWaiter(t *testing.T) {
	var g safe.Group
	g.Spawn(func() { panic("in a group") })
	g.Spawn(func() {})
	defer func() {
		p, ok := recover().(safe.PanicError)
		if !ok || p.Value != "in a group" || p.Stack == "" {
			t.Fatalf("recovered %+v, want the group's panic with its stack", p)
		}
	}()
	g.Wait()
	t.Fatal("Wait returned after a goroutine panicked")
}

func TestDoneKeepsThePanicBeforeItSignalsTheWaiter(t *testing.T) {
	for range 200 {
		var g safe.Guard
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer g.Done(wg.Done)
			panic("before the signal")
		}()
		wg.Wait()
		func() {
			defer func() {
				if p, ok := recover().(safe.PanicError); !ok || p.Value != "before the signal" {
					t.Fatalf("recovered %+v, want the panic the goroutine raised before it signalled", p)
				}
			}()
			g.Rethrow()
			t.Fatal("the waiter woke before the panic was kept")
		}()
	}
}

func TestDoneRunsItsFunctionWhenTheGoroutineDoesNotPanic(t *testing.T) {
	var g safe.Guard
	ran := false
	func() { defer g.Done(func() { ran = true }) }()
	g.Rethrow()
	if !ran {
		t.Fatal("Done did not run its function")
	}
}
