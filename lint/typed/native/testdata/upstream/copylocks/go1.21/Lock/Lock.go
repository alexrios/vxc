package pkg

import "sync"

type guarded struct {
	mu sync.Mutex
	n  int
}

func byValue(g guarded) int { //@ diag(`passes lock by value`)
	return g.n
}

func byPointer(g *guarded) int {
	return g.n
}

func copies(g *guarded) {
	h := *g //@ diag(`assignment copies lock value to h`)
	_ = h   //@ diag(`assignment copies lock value to _`)
}

func ranges(gs []guarded) {
	for _, g := range gs { //@ diag(`range var g copies lock`)
		_ = g.n
	}
}

func passes(g *guarded) {
	byValue(*g) //@ diag(`call of byValue copies lock value`)
}

func wait(wg sync.WaitGroup) { //@ diag(`wait passes lock by value`)
	wg.Wait()
}
