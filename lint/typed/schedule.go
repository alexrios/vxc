package typed

import (
	"container/heap"
	"context"
	"os"
	"sync"
)

type queue struct {
	items    []*node
	priority bool
}

func (q queue) Len() int { return len(q.items) }

func (q queue) Less(i, j int) bool {
	if q.priority && q.items[i].prio != q.items[j].prio {
		return q.items[i].prio > q.items[j].prio
	}
	return q.items[i].seq < q.items[j].seq
}

func (q queue) Swap(i, j int) { q.items[i], q.items[j] = q.items[j], q.items[i] }

func (q *queue) Push(x any) { q.items = append(q.items, x.(*node)) }

func (q *queue) Pop() any {
	n := q.items[len(q.items)-1]
	q.items = q.items[:len(q.items)-1]
	return n
}

type budget struct {
	mu          sync.Mutex
	cond        *sync.Cond
	limit, used int64
}

func newBudget(limit int64) *budget {
	if limit <= 0 {
		return nil
	}
	b := &budget{limit: limit}
	b.cond = sync.NewCond(&b.mu)
	return b
}

func (b *budget) acquire(w int64) {
	if b == nil {
		return
	}
	b.mu.Lock()
	for b.used > 0 && b.used+w > b.limit {
		b.cond.Wait()
	}
	b.used += w
	b.mu.Unlock()
}

func (b *budget) release(w int64) {
	if b == nil {
		return
	}
	b.mu.Lock()
	b.used -= w
	b.cond.Broadcast()
	b.mu.Unlock()
}

func (g *graph) priorities() {
	order := make([]*node, 0, len(g.nodes))
	left := make(map[*node]int, len(g.nodes))
	for _, n := range g.nodes {
		left[n] = len(n.dependents)
		if left[n] == 0 {
			order = append(order, n)
		}
	}
	for i := 0; i < len(order); i++ {
		n := order[i]
		longest := 0
		for _, d := range n.dependents {
			longest = max(longest, d.prio)
		}
		n.prio = 1 + n.size() + longest
		for _, d := range n.deps {
			left[d]--
			if left[d] == 0 {
				order = append(order, d)
			}
		}
	}
}

func (g *graph) schedule(ctx context.Context, workers int) {
	g.planDemand(workers)
	g.priorities()
	q := &queue{priority: g.opts.Levers.CriticalPath}
	var mu sync.Mutex
	cond := sync.NewCond(&mu)
	remaining := len(g.nodes)
	seq := 0
	push := func(n *node) {
		n.seq = seq
		seq++
		heap.Push(q, n)
	}
	for _, n := range g.nodes {
		if len(n.deps) == 0 {
			push(n)
		}
	}
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for {
				mu.Lock()
				for q.Len() == 0 && remaining > 0 {
					cond.Wait()
				}
				if remaining == 0 {
					mu.Unlock()
					return
				}
				n := heap.Pop(q).(*node)
				mu.Unlock()
				if ctx.Err() == nil {
					n.process(ctx)
				}
				n.releaseRef()
				mu.Lock()
				remaining--
				ready := 0
				for _, d := range n.dependents {
					if d.pending.Add(-1) == 0 {
						push(d)
						ready++
					}
				}
				if remaining == 0 {
					cond.Broadcast()
				}
				for range ready {
					cond.Signal()
				}
				mu.Unlock()
			}
		})
	}
	wg.Wait()
}

func (n *node) size() int {
	w := 0
	for _, f := range n.files() {
		if fi, err := os.Stat(f); err == nil {
			w += int(fi.Size())
		}
	}
	if n.mode == modeSig {
		w /= 4
	}
	return w
}
