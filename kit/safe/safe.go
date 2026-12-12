// Package safe keeps the panic of a goroutine and raises it again in the goroutine that waits for it, so a caller that
// recovers panics sees every one of them.
package safe

import (
	"fmt"
	"runtime/debug"
	"sync"
)

// PanicError is a recovered panic value with the stack of the goroutine that raised it.
type PanicError struct {
	Value any
	Stack string
}

// Error is the panic value and its stack.
func (p PanicError) Error() string { return fmt.Sprintf("panic: %v\n%s", p.Value, p.Stack) }

// Guard keeps the first panic of the goroutines that call its Catch, for the goroutine that waits for them to Rethrow.
type Guard struct {
	mu sync.Mutex
	p  *PanicError
}

// Catch keeps the panic being raised, if any; call it as the first deferred call of a goroutine.
func (g *Guard) Catch() {
	if r := recover(); r != nil {
		g.keep(r)
	}
}

// Done keeps the panic being raised, if any, and only then runs f, so a waiter that f wakes always finds the panic;
// defer it as the first deferred call of a goroutine and pass the call that signals the end.
func (g *Guard) Done(f func()) {
	defer f()
	if r := recover(); r != nil {
		g.keep(r)
	}
}

func (g *Guard) keep(r any) {
	p, ok := r.(PanicError)
	if !ok {
		p = PanicError{Value: r, Stack: string(debug.Stack())}
	}
	g.mu.Lock()
	if g.p == nil {
		g.p = &p
	}
	g.mu.Unlock()
}

// Rethrow panics in the calling goroutine with the first kept panic, if any.
func (g *Guard) Rethrow() {
	g.mu.Lock()
	p := g.p
	g.mu.Unlock()
	if p != nil {
		panic(*p)
	}
}

// Group is a sync.WaitGroup whose Wait panics in the waiting goroutine with the first panic of its goroutines.
type Group struct {
	wg sync.WaitGroup
	Guard
}

// Spawn runs f in a new goroutine of the group.
func (g *Group) Spawn(f func()) {
	g.wg.Go(func() {
		defer g.Catch()
		f()
	})
}

// Wait waits for every goroutine of the group, then re-raises the first panic.
func (g *Group) Wait() {
	g.wg.Wait()
	g.Rethrow()
}
