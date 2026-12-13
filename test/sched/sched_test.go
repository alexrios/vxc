package sched_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/versatile-sh/vxc/test/sched"
)

type log struct {
	mu    sync.Mutex
	order []string
}

func (l *log) task(id string, cost float64, weight int, deps ...string) sched.Task {
	return sched.Task{ID: id, Deps: deps, Cost: cost, Weight: weight, Run: func(context.Context) error {
		l.mu.Lock()
		l.order = append(l.order, id)
		l.mu.Unlock()
		time.Sleep(time.Duration(cost * float64(time.Second)))
		return nil
	}}
}

func TestATaskStartsOnlyAfterEveryDependencyFinished(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var l log
		errs, err := sched.Run(t.Context(), []sched.Task{l.task("c", 1, 1, "a", "b"), l.task("a", 1, 1), l.task("b", 2, 1)}, 4)
		if err != nil || errs != nil {
			t.Fatal(err, errs)
		}
		if l.order[2] != "c" {
			t.Fatalf("order %v: c ran before its dependencies", l.order)
		}
	})
}

func TestTheLongestRemainingPathStartsFirstWhenBudgetIsShort(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var l log
		tasks := []sched.Task{l.task("short", 1, 1), l.task("lead", 1, 1), l.task("tail", 5, 1, "lead")}
		if _, err := sched.Run(t.Context(), tasks, 1); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(l.order[:2], []string{"lead", "tail"}) || l.order[2] != "short" {
			t.Fatalf("order %v: the task with the longest path behind it must start first", l.order)
		}
	})
}

func TestRunningWeightNeverExceedsTheBudget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var weight, peak atomic.Int64
		var tasks []sched.Task
		for _, id := range []string{"a", "b", "c", "d", "e"} {
			tasks = append(tasks, sched.Task{ID: id, Weight: 2, Cost: 1, Run: func(context.Context) error {
				now := weight.Add(2)
				for p := peak.Load(); now > p && !peak.CompareAndSwap(p, now); p = peak.Load() {
				}
				time.Sleep(time.Second)
				weight.Add(-2)
				return nil
			}})
		}
		if _, err := sched.Run(t.Context(), tasks, 4); err != nil {
			t.Fatal(err)
		}
		if peak.Load() != 4 {
			t.Fatalf("peak weight %d, want exactly the budget of 4", peak.Load())
		}
	})
}

func TestAFailureSkipsItsDependentsAndLeavesIndependentTasksRunning(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		boom := errors.New("boom")
		var ran atomic.Bool
		tasks := []sched.Task{
			{ID: "bad", Run: func(context.Context) error { return boom }},
			{ID: "after", Deps: []string{"bad"}, Run: func(context.Context) error { t.Error("a dependent of a failed task ran"); return nil }},
			{ID: "deeper", Deps: []string{"after"}, Run: func(context.Context) error { t.Error("a transitive dependent ran"); return nil }},
			{ID: "free", Run: func(context.Context) error { ran.Store(true); return nil }},
		}
		errs, err := sched.Run(t.Context(), tasks, 2)
		if err == nil || !errors.Is(errs["bad"], boom) || !errors.Is(errs["after"], sched.ErrDependency) || !errors.Is(errs["deeper"], sched.ErrDependency) || !ran.Load() || errs["free"] != nil {
			t.Fatalf("errs %v, independent ran %v", errs, ran.Load())
		}
	})
}

func TestACycleAnUnknownDependencyAndADuplicateAreRejectedBeforeAnythingRuns(t *testing.T) {
	run := func(context.Context) error { t.Error("a task ran"); return nil }
	for name, tasks := range map[string][]sched.Task{
		"cycle":     {{ID: "a", Deps: []string{"b"}, Run: run}, {ID: "b", Deps: []string{"a"}, Run: run}},
		"unknown":   {{ID: "a", Deps: []string{"x"}, Run: run}},
		"duplicate": {{ID: "a", Run: run}, {ID: "a", Run: run}},
	} {
		if _, err := sched.Run(t.Context(), tasks, 2); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestCancellingStopsStartingTasksAndReportsTheCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		var started atomic.Int64
		first := sched.Task{ID: "first", Run: func(context.Context) error { started.Add(1); cancel(); return nil }}
		next := sched.Task{ID: "next", Deps: []string{"first"}, Run: func(context.Context) error { started.Add(1); return nil }}
		_, err := sched.Run(ctx, []sched.Task{first, next}, 1)
		if !errors.Is(err, context.Canceled) || started.Load() != 1 {
			t.Fatalf("err %v, started %d", err, started.Load())
		}
	})
}
