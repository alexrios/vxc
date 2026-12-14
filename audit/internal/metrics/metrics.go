// Package metrics measures one pass of a vxaudit run: wall time, CPU and peak memory of the process and its children.
package metrics

import (
	"fmt"
	"github.com/versatile-sh/vxc/audit/internal/clock"
	"time"

	"github.com/versatile-sh/vxc/audit/report"
)

type usage struct {
	cpu            time.Duration
	childCPU       time.Duration
	maxRSSKiB      int64
	childMaxRSSKiB int64
}

// Measure runs f, timed by clk, and returns its cost as a report.Pass named name, with f's count in Items.
func Measure(clk clock.Clock, name string, f func() (int, error)) (report.Pass, error) {
	before, err := readUsage()
	if err != nil {
		return report.Pass{Name: name}, fmt.Errorf("%s: read usage: %w", name, err)
	}
	start := clk.Now()
	items, runErr := f()
	wall := clk.Since(start)
	after, err := readUsage()
	if err != nil {
		return report.Pass{Name: name}, fmt.Errorf("%s: read usage: %w", name, err)
	}
	pass := report.Pass{
		Name:        name,
		WallMS:      wall.Milliseconds(),
		CPUMS:       (after.cpu - before.cpu).Milliseconds(),
		ChildCPUMS:  (after.childCPU - before.childCPU).Milliseconds(),
		MaxRSSKiB:   after.maxRSSKiB,
		ChildRSSKiB: after.childMaxRSSKiB,
		Items:       items,
	}
	if runErr != nil {
		return pass, fmt.Errorf("%s: %w", name, runErr)
	}
	return pass, nil
}
