// Command vxlint is the syntax-only vxc linter: it links no typed engine and runs typed analyzers in vxlint-typed.
package main

import (
	"os"

	"github.com/versatile-sh/vxc/kit/debug"
	"github.com/versatile-sh/vxc/lint/app"
)

func main() {
	args, trace := debug.TakeTrace(os.Args[1:])
	stop := debug.Begin(os.Environ(), os.Stderr)
	stopTrace := debug.Trace(trace, os.Stderr)
	code := app.Tool{}.Main("vxlint", args, os.Stdout, os.Stderr)
	stopTrace()
	stop()
	os.Exit(code)
}
