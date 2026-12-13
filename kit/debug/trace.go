package debug

import (
	"fmt"
	"io"
	"strings"
)

// TakeTrace removes -trace FILE, -trace=FILE and their double-dash forms from args and returns what is left and the path, empty when absent.
func TakeTrace(args []string) (rest []string, path string) {
	for i := 0; i < len(args); i++ {
		name, value, joined := strings.Cut(strings.TrimLeft(args[i], "-"), "=")
		if args[i] == "" || args[i][0] != '-' || name != "trace" {
			rest = append(rest, args[i])
			continue
		}
		switch {
		case joined:
			path = value
		case i+1 < len(args):
			i++
			path = args[i]
		}
	}
	return rest, path
}

// Trace records spans and counters until the returned function runs, which writes them as a report.json document (ReportSchema) to path; an empty path records nothing.
func Trace(path string, w io.Writer) (stop func()) {
	if path == "" {
		return noop
	}
	owned := !on.Load()
	if owned {
		reset()
		began = now()
		on.Store(true)
	}
	return func() {
		r := snapshot()
		if owned {
			on.Store(false)
		}
		if err := writeJSON(path, r); err != nil {
			fmt.Fprintf(w, "vxc debug: trace: %v\n", err)
		}
	}
}
