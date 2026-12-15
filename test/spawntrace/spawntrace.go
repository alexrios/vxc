// Package spawntrace runs a command under a tracer that lists the files the command and every process it starts open,
// stat, read as links or execute, which a test log cannot see.
package spawntrace

import (
	"errors"

	"github.com/versatile-sh/vxc/test/recovery"
)

// OpWrite is the Op of a path the command opened for writing or renamed a file to, whether or not it read it.
const OpWrite = "write"

// Read is one file access of a traced command: Op is "open" for content (open, execute, readlink), "stat" for existence
// and metadata or OpWrite, and Path is absolute.
type Read struct {
	Op   string
	Path string
}

// Trace is what Run saw under the roots: the distinct reads, sorted, whether none could be missed and whether the
// command executed a file that gains privileges.
type Trace struct {
	Reads      []Read
	Complete   bool
	Privileged bool
}

// ErrUnsupported is returned by Run when the command did not run because tracing is unavailable here.
var ErrUnsupported = errors.New("spawntrace: tracing unavailable")

const (
	launchArg      = "spawntrace-launch"
	launchExactArg = "spawntrace-launch-exact"
)

// PanicError is returned by Run when the tracer panicked; the traced tree was killed and the trace is lost.
type PanicError struct{ Panic recovery.PanicError }

// Error names the tracer panic and its stack.
func (e *PanicError) Error() string { return "spawntrace: tracer " + e.Panic.Error() }
