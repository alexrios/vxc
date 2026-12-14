//go:build linux

package metrics

import (
	"fmt"
	"syscall"
	"time"
)

func readUsage() (usage, error) {
	var self, children syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &self); err != nil {
		return usage{}, fmt.Errorf("getrusage self: %w", err)
	}
	if err := syscall.Getrusage(syscall.RUSAGE_CHILDREN, &children); err != nil {
		return usage{}, fmt.Errorf("getrusage children: %w", err)
	}
	return usage{
		cpu:            timevalDuration(self.Utime) + timevalDuration(self.Stime),
		childCPU:       timevalDuration(children.Utime) + timevalDuration(children.Stime),
		maxRSSKiB:      int64(self.Maxrss),
		childMaxRSSKiB: int64(children.Maxrss),
	}, nil
}

func timevalDuration(tv syscall.Timeval) time.Duration {
	return time.Duration(tv.Sec)*time.Second + time.Duration(tv.Usec)*time.Microsecond
}
