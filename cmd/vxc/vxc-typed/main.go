// Command vxc-typed is the typed engine that vxc runs as a subprocess or a daemon; it is also a full vxlint.
package main

import (
	"os"
	rtdebug "runtime/debug"

	"github.com/versatile-sh/vxc/kit/debug"
	"github.com/versatile-sh/vxc/lint/app"
	"github.com/versatile-sh/vxc/lint/app/typedhost"
)

const defaultGCPercent = 250

func main() {
	if typedhost.IsUnitcheckerArgs(os.Args[1:]) {
		tuneGC()
		typedhost.RunUnitchecker(os.Args[1:])
		return
	}
	stop := debug.Begin(os.Environ(), os.Stderr)
	tuneGC()
	code := app.Tool{Host: typedhost.Host{}}.Main("vxc-typed", os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

func tuneGC() {
	if os.Getenv("GOGC") == "" {
		rtdebug.SetGCPercent(defaultGCPercent)
		_ = os.Setenv("GOGC", "250")
	}
}
