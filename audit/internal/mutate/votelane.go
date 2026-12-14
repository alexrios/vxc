package mutate

import (
	"os/exec"
	"runtime"
	"sync"
)

func pipeline(jobs, n int, build func(k int) (artifact string, inline bool), vote func(k int)) {
	pipelineLanes(jobs, n, 1, nil, build, vote)
}

type voteGate struct {
	mu      sync.Mutex
	cond    *sync.Cond
	active  int
	allowed func() int
}

func newVoteGate(allowed func() int) *voteGate {
	g := &voteGate{allowed: allowed}
	g.cond = sync.NewCond(&g.mu)
	return g
}

func (g *voteGate) acquire() {
	g.mu.Lock()
	for g.active >= max(1, g.allowed()) {
		g.cond.Wait()
	}
	g.active++
	g.mu.Unlock()
}

func (g *voteGate) release() {
	g.mu.Lock()
	g.active--
	g.mu.Unlock()
	g.cond.Broadcast()
}

func pipelineLanes(jobs, n, lanes int, allowed func() int, build func(k int) (artifact string, inline bool), vote func(k int)) {
	if allowed == nil {
		allowed = func() int { return 1 }
	}
	gate := newVoteGate(allowed)
	gated := func(k int) {
		gate.acquire()
		defer gate.release()
		vote(k)
	}
	if jobs <= 1 {
		for k := range n {
			if artifact, _ := build(k); artifact != "" {
				vote(k)
			}
		}
		return
	}
	ready := make(chan int, n)
	var voters sync.WaitGroup
	for range max(lanes, voteLanes) {
		voters.Go(func() {
			for k := range ready {
				gated(k)
			}
		})
	}
	idle := make(chan struct{}, 2*jobs)
	var waiting sync.WaitGroup
	parallel(jobs-voteLanes, n, func(k int) {
		artifact, inline := build(k)
		switch {
		case artifact == "":
		case inline:
			idle <- struct{}{}
			waiting.Go(func() {
				defer func() { <-idle }()
				vote(k)
			})
		default:
			ready <- k
		}
	})
	close(ready)
	voters.Wait()
	waiting.Wait()
}

const voteLanes = 1

func lowPriority(name string, args []string) (string, []string) {
	if _, err := exec.LookPath("nice"); err != nil || runtime.GOOS == "windows" {
		return name, args
	}
	return "nice", append([]string{"-n", "19", name}, args...)
}
