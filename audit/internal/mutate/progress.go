package mutate

import (
	"context"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
	"time"
)

type progress struct {
	mu      sync.Mutex
	w       io.Writer
	now     func() time.Time
	start   time.Time
	phase   string
	unit    string
	planned atomic.Int64
	done    atomic.Int64
	total   atomic.Int64
}

func newProgress(opts Options) *progress {
	if opts.Progress == nil {
		return nil
	}
	return &progress{w: opts.Progress, now: opts.Clock.Now, start: opts.Clock.Now()}
}

func (p *progress) enter(phase, unit string, total int) {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.phase, p.unit = phase, unit
	p.done.Store(0)
	p.total.Store(int64(total))
	p.mu.Unlock()
	p.emit()
}

func (p *progress) raise(n int) {
	if p != nil {
		p.total.Add(int64(n))
	}
}

func (p *progress) step() {
	if p != nil {
		p.done.Add(1)
	}
}

func (p *progress) plan(n int) {
	if p != nil {
		p.planned.Add(int64(n))
	}
}

func (p *progress) note(format string, args ...any) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	fmt.Fprintf(p.w, "vxaudit: progress: %s\n", fmt.Sprintf(format, args...))
}

func (p *progress) emit() {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	elapsed := p.now().Sub(p.start).Round(time.Second)
	done := p.done.Load()
	fmt.Fprintf(p.w, "vxaudit: progress: %s %d/%d %s, %d mutants planned, %s elapsed\n", p.phase, done, max(p.total.Load(), done), p.unit, p.planned.Load(), elapsed)
}

func (p *progress) ticker(ctx context.Context, every time.Duration) func() {
	if p == nil || every <= 0 {
		return func() {}
	}
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				p.emit()
			case <-stop:
				return
			case <-ctx.Done():
				return
			}
		}
	})
	var once sync.Once
	return func() {
		once.Do(func() { close(stop) })
		wg.Wait()
	}
}
