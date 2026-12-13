// Command vxfmt is the vxc formatter: gofmt, gofumpt, goimports and gci in one pass. Usage: vxfmt [flags] [path ...].
package main

import (
	"errors"
	"fmt"
	"os"
	"runtime/debug"

	"github.com/versatile-sh/vxc/fmt/app"
	"github.com/versatile-sh/vxc/fmt/lsp"
	"github.com/versatile-sh/vxc/fmt/migrate"
	vxdebug "github.com/versatile-sh/vxc/kit/debug"
	"github.com/versatile-sh/vxc/kit/memory"
)

func main() {
	args, trace := vxdebug.TakeTrace(os.Args[1:])
	stop := vxdebug.Begin(os.Environ(), os.Stderr)
	stopTrace := vxdebug.Trace(trace, os.Stderr)
	code := run(args)
	stopTrace()
	stop()
	os.Exit(code)
}

func run(args []string) int {
	if len(args) == 1 && (args[0] == "-version" || args[0] == "--version") {
		fmt.Println("vxfmt", moduleVersion())
		return 0
	}
	if _, err := memory.Apply(os.Getenv, memory.Config{}, app.DefaultMemory); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	err := app.Main(args, os.Stdin, os.Stdout, os.Stderr, os.Getenv)
	switch {
	case err == nil:
	case errors.Is(err, app.ErrChanged), errors.Is(err, migrate.ErrNothing), errors.Is(err, lsp.ErrExitWithoutShutdown):
		return 1
	case errors.Is(err, app.ErrFatal):
		return 3
	case errors.Is(err, app.ErrFailed):
		return 2
	default:
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	return 0
}

func moduleVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "(devel)"
}
