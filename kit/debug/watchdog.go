package debug

import (
	"fmt"
	"io"
	"runtime/pprof"
	"strings"
	"time"
)

func progress() int64 {
	mu.Lock()
	defer mu.Unlock()
	var n int64
	for _, c := range counters {
		n += c.sum.Load()
	}
	for _, s := range spans {
		n += s.count.Load() + s.open.Load()
	}
	return n
}

func openSpans() string {
	mu.Lock()
	defer mu.Unlock()
	var open []string
	for _, s := range spans {
		if n := s.open.Load(); n > 0 {
			open = append(open, fmt.Sprintf("%s x%d", s.name, n))
		}
	}
	return strings.Join(open, ", ")
}

func recoverQuiet(f func()) {
	defer f()
	_ = recover()
}

func startWatchdog(stall time.Duration, w io.Writer, ticks <-chan time.Time, clock func() time.Time) func() {
	done, finished := make(chan struct{}), make(chan struct{})
	go func() {
		defer recoverQuiet(func() { close(finished) })
		last, quiet := progress(), clock()
		for {
			select {
			case <-done:
				return
			case <-ticks:
			}
			if p := progress(); p != last {
				last, quiet = p, clock()
				continue
			}
			if clock().Sub(quiet) < stall {
				continue
			}
			quiet = clock()
			phase := openSpans()
			if phase == "" {
				phase = "none open"
			}
			fmt.Fprintf(w, "vxc debug: no progress for %s; open spans: %s\n", stall, phase)
			_ = pprof.Lookup("goroutine").WriteTo(w, 2)
		}
	}()
	return func() {
		close(done)
		<-finished
	}
}
