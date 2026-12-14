package main

import (
	"errors"
	"io"
	"os"

	"github.com/versatile-sh/vxc/audit/internal/tui"
	"github.com/versatile-sh/vxc/audit/report"
)

func runTUI(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		return fail(stderr, errors.New("tui: want one report.json"))
	}
	rep, err := report.Load(args[0])
	if err != nil {
		return fail(stderr, err)
	}
	if !tui.IsTerminal(os.Stdin, stdout) {
		if err := report.WritePretty(stdout, rep, false); err != nil {
			return fail(stderr, err)
		}
		return 0
	}
	if err := tui.Run(rep, os.Stdin, stdout); err != nil {
		return fail(stderr, err)
	}
	return 0
}
