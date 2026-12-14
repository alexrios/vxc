package main

import (
	"fmt"
	"io"
	"os"
	"runtime/pprof"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/mutate"
)

func startProfiling(opts options, stderr io.Writer) (func(), error) {
	var f *os.File
	if opts.cpuProfile != "" {
		var err error
		if f, err = os.Create(opts.cpuProfile); err != nil {
			return nil, fmt.Errorf("-cpuprofile: %w", err)
		}
		if err := pprof.StartCPUProfile(f); err != nil {
			f.Close()
			return nil, fmt.Errorf("-cpuprofile: %w", err)
		}
	}
	opts.tracePhases = opts.tracePhases || os.Getenv("VXAUDIT_TRACE_PHASES") != ""
	if opts.tracePhases {
		mutate.EnableTrace(time.Now)
	}
	return func() {
		if f != nil {
			pprof.StopCPUProfile()
			f.Close()
		}
		if opts.tracePhases {
			mutate.WriteTrace(stderr)
		}
	}, nil
}
