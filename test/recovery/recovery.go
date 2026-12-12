// Package recovery turns a panic in any goroutine of one app.Test call into an error the caller reads, so a host process
// that runs the engine in process does not crash with it.
package recovery

import (
	"context"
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

func capture(r any) PanicError {
	if p, ok := r.(PanicError); ok {
		return p
	}
	return PanicError{Value: r, Stack: string(debug.Stack())}
}

// Sink collects the panics of the goroutines started under one app.Test call and cancels their context on the first.
type Sink struct {
	mu     sync.Mutex
	panics []PanicError
	cancel context.CancelFunc
}

type key struct{}

// With returns a context whose Go calls report to the returned sink, and that the first panic cancels.
func With(ctx context.Context) (context.Context, *Sink) {
	ctx, cancel := context.WithCancel(ctx)
	s := &Sink{cancel: cancel}
	return context.WithValue(ctx, key{}, s), s
}

// Record adds a recovered panic to the sink of ctx; with no sink in ctx it re-raises the panic.
func Record(ctx context.Context, r any) {
	s, ok := ctx.Value(key{}).(*Sink)
	if !ok {
		panic(r)
	}
	s.Add(r)
}

// Add records a recovered panic, keeping the stack it was first recovered with.
func (s *Sink) Add(r any) {
	p := capture(r)
	s.mu.Lock()
	s.panics = append(s.panics, p)
	cancel := s.cancel
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// Report returns and clears the recorded panics as text, or "" when none panicked.
func (s *Sink) Report() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := ""
	for _, p := range s.panics {
		out += p.Error() + "\n"
	}
	s.panics = nil
	return out
}

// Go runs f in a new goroutine and records a panic of f in the sink of ctx, after f's own defers have run.
func Go(ctx context.Context, f func()) {
	go func() {
		defer Catch(ctx)
		f()
	}()
}

// Catch records the panic being raised, if any, in the sink of ctx; call it as the first deferred call of a goroutine.
func Catch(ctx context.Context) {
	if r := recover(); r != nil {
		Record(ctx, r)
	}
}

// Done records the panic being raised, if any, in the sink of ctx and only then runs f; defer it as the first deferred
// call of a goroutine and pass the call that signals the end.
func Done(ctx context.Context, f func()) {
	defer f()
	if r := recover(); r != nil {
		Record(ctx, r)
	}
}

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
	p := capture(r)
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
