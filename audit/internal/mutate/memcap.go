package mutate

import (
	"sync/atomic"
	"time"
)

const (
	residentPoll  = 20 * time.Millisecond
	residentMulti = 3
	residentFloor = 256 << 20
)

type residentWatch struct {
	stop   chan struct{}
	done   chan struct{}
	capped atomic.Bool
}

func startResidentWatch(pid int, limit int64) *residentWatch {
	w := &residentWatch{stop: make(chan struct{}), done: make(chan struct{})}
	if limit <= 0 {
		close(w.done)
		return w
	}
	go w.run(pid, limit)
	return w
}

func (w *residentWatch) run(pid int, limit int64) {
	defer close(w.done)
	ticker := time.NewTicker(residentPoll)
	defer ticker.Stop()
	for {
		select {
		case <-w.stop:
			return
		case <-ticker.C:
			if residentBytes(pid) > limit {
				w.capped.Store(true)
				killGroup(pid)
				return
			}
		}
	}
}

func (w *residentWatch) finish() bool {
	close(w.stop)
	<-w.done
	return w.capped.Load()
}

func (p *pkgRun) residentLimit() int64 {
	if p.opts.MemoryLimit > 0 {
		return p.opts.MemoryLimit
	}
	return max(residentFloor, residentMulti*p.baseRSS)
}
