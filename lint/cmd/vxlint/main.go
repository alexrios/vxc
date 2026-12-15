// Command vxlint is the vxc linter with the typed engine linked in: vxlint [flags] [dir].
package main

import (
	"os"

	fmtapp "github.com/versatile-sh/vxc/fmt/app"
	"github.com/versatile-sh/vxc/kit/debug"
	"github.com/versatile-sh/vxc/lint/app"
	"github.com/versatile-sh/vxc/lint/app/typedhost"
	"github.com/versatile-sh/vxc/lint/typed/native/revive"
)

func main() {
	args, trace := debug.TakeTrace(os.Args[1:])
	stop := debug.Begin(os.Environ(), os.Stderr)
	stopTrace := debug.Trace(trace, os.Stderr)
	code := tool().Main("vxlint", args, os.Stdout, os.Stderr)
	stopTrace()
	stop()
	os.Exit(code)
}

func tool() app.Tool {
	return app.Tool{
		Host:           typedhost.Host{},
		ReviveSettings: revive.SettingsFromFile,
		Format:         fmtapp.Check,
		FormatMany:     fmtapp.CheckMany,
		FormatFix:      formatFix,
		Reproduced:     fmtapp.Reproduced,
	}
}

func formatFix(root, config string, names []string, generated string, diffOnly bool) ([]string, []byte, error) {
	res, err := fmtapp.FormatFix(root, config, names, generated, diffOnly)
	return res.Changed, res.Diff, err
}
