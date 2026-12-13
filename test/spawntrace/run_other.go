//go:build !(linux && (amd64 || arm64))

package spawntrace

import "os/exec"

// Serve is a no-op where tracing is unsupported.
func Serve([]string) {}

// Run reports ErrUnsupported without running cmd.
func Run(*exec.Cmd, []string) (Trace, error) { return Trace{}, ErrUnsupported }

// RunObserved reports ErrUnsupported without running cmd.
func RunObserved(*exec.Cmd, []string, func(int)) (Trace, error) { return Trace{}, ErrUnsupported }

// RunStarted reports ErrUnsupported without running cmd.
func RunStarted(*exec.Cmd, []string, bool, func(int), func(int)) (Trace, error) {
	return Trace{}, ErrUnsupported
}

// RunExact reports ErrUnsupported without running cmd.
func RunExact(*exec.Cmd, []string, func(int)) (Trace, error) { return Trace{}, ErrUnsupported }

// Mode reports "none" where tracing is unsupported.
func Mode() string { return "none" }

// Prefer does nothing where tracing is unsupported.
func Prefer(string) {}
