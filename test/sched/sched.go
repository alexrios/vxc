// Package sched runs a graph of build tasks as soon as their dependencies finish, longest remaining path first, within a CPU budget.
package sched

import (
	"container/heap"
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/versatile-sh/vxc/test/recovery"
)

// Task is one unit of work: it starts once every task in Deps has succeeded and Weight budget slots are free.
type Task struct {
	ID     string
	Deps   []string
	Cost   float64
	Weight int
	Run    func(ctx context.Context) error
}

// ErrDependency marks a task that never ran because a task it depends on failed or was skipped.
var ErrDependency = errors.New("a dependency did not finish")

// Run executes tasks within budget slots and returns each failed or skipped task's error by ID; the error is non-nil when any is.
// A failure does not stop independent tasks; cancelling ctx stops starting new ones.
func Run(ctx context.Context, tasks []Task, budget int) (map[string]error, error) {
	if budget < 1 {
		return nil, fmt.Errorf("sched: budget %d", budget)
	}
	byID := make(map[string]*node, len(tasks))
	for i := range tasks {
		if _, dup := byID[tasks[i].ID]; dup {
			return nil, fmt.Errorf("sched: task %q listed twice", tasks[i].ID)
		}
		if tasks[i].Weight < 1 {
			tasks[i].Weight = 1
		}
		if tasks[i].Weight > budget {
			tasks[i].Weight = budget
		}
		byID[tasks[i].ID] = &node{task: tasks[i]}
	}
	for _, n := range byID {
		for _, d := range n.task.Deps {
			dep, ok := byID[d]
			if !ok {
				return nil, fmt.Errorf("sched: task %q depends on unknown %q", n.task.ID, d)
			}
			dep.users = append(dep.users, n)
			n.waiting++
		}
	}
	if err := weigh(byID); err != nil {
		return nil, err
	}
	s := &state{budget: budget, errs: map[string]error{}, remaining: len(byID)}
	s.cond = sync.NewCond(&s.mu)
	for _, n := range byID {
		if n.waiting == 0 {
			heap.Push(&s.ready, n)
		}
	}
	s.loop(ctx)
	if err := ctx.Err(); err != nil {
		return s.errs, err
	}
	if len(s.errs) > 0 {
		return s.errs, fmt.Errorf("sched: %d of %d tasks failed or were skipped", len(s.errs), len(tasks))
	}
	return nil, nil
}

type node struct {
	task    Task
	users   []*node
	waiting int
	path    float64
	skipped bool
}

func weigh(all map[string]*node) error {
	state := map[*node]int{}
	var visit func(n *node) error
	visit = func(n *node) error {
		switch state[n] {
		case 1:
			return fmt.Errorf("sched: dependency cycle through %q", n.task.ID)
		case 2:
			return nil
		}
		state[n] = 1
		longest := 0.0
		for _, u := range n.users {
			if err := visit(u); err != nil {
				return err
			}
			longest = max(longest, u.path)
		}
		n.path = n.task.Cost + longest
		state[n] = 2
		return nil
	}
	for _, n := range all {
		if err := visit(n); err != nil {
			return err
		}
	}
	return nil
}

type state struct {
	mu        sync.Mutex
	cond      *sync.Cond
	ready     queue
	budget    int
	running   int
	remaining int
	errs      map[string]error
	wg        sync.WaitGroup
}

func (s *state) loop(ctx context.Context) {
	stop := context.AfterFunc(ctx, func() {
		s.mu.Lock()
		s.cond.Broadcast()
		s.mu.Unlock()
	})
	defer stop()
	s.mu.Lock()
	for s.remaining > 0 {
		if ctx.Err() != nil {
			s.cancelled(ctx.Err())
			break
		}
		if s.ready.Len() > 0 && s.ready[0].task.Weight <= s.budget {
			n := heap.Pop(&s.ready).(*node)
			s.budget -= n.task.Weight
			s.running++
			s.wg.Go(func() {
				defer recovery.Catch(ctx)
				s.exec(ctx, n)
			})
			continue
		}
		s.cond.Wait()
	}
	s.mu.Unlock()
	s.wg.Wait()
}

func (s *state) exec(ctx context.Context, n *node) {
	err := run(ctx, n)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.budget += n.task.Weight
	s.running--
	s.finish(n, err)
	s.cond.Broadcast()
}

func run(ctx context.Context, n *node) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("sched: task %q panicked: %v", n.task.ID, r)
		}
	}()
	return n.task.Run(ctx)
}

func (s *state) finish(n *node, err error) {
	s.remaining--
	if err != nil {
		s.errs[n.task.ID] = err
		s.skip(n)
		return
	}
	for _, u := range n.users {
		if u.waiting--; u.waiting == 0 && !u.skipped {
			heap.Push(&s.ready, u)
		}
	}
}

func (s *state) skip(n *node) {
	for _, u := range n.users {
		if !u.skipped {
			u.skipped = true
			s.remaining--
			s.errs[u.task.ID] = fmt.Errorf("%w: %s", ErrDependency, n.task.ID)
			s.skip(u)
		}
	}
}

func (s *state) cancelled(err error) {
	for s.ready.Len() > 0 {
		n := heap.Pop(&s.ready).(*node)
		s.remaining--
		s.errs[n.task.ID] = err
		s.skip(n)
	}
	for s.running > 0 {
		s.cond.Wait()
	}
	s.remaining = 0
}

type queue []*node

func (q queue) Len() int { return len(q) }

func (q queue) Less(i, j int) bool {
	if q[i].path != q[j].path {
		return q[i].path > q[j].path
	}
	return q[i].task.ID < q[j].task.ID
}

func (q queue) Swap(i, j int) {
	q[i], q[j] = q[j], q[i]
}

func (q *queue) Push(x any) {
	*q = append(*q, x.(*node))
}

func (q *queue) Pop() any {
	old := *q
	n := old[len(old)-1]
	*q = old[:len(old)-1]
	return n
}
