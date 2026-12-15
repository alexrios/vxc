// Command vxc runs every vxc tool from one binary: vxc lint|fix|fmt|test [args]. Each tool also ships as its own binary.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"syscall"

	fmtapp "github.com/versatile-sh/vxc/fmt/app"
	"github.com/versatile-sh/vxc/fmt/lsp"
	fmtmigrate "github.com/versatile-sh/vxc/fmt/migrate"
	vxdebug "github.com/versatile-sh/vxc/kit/debug"
	"github.com/versatile-sh/vxc/kit/debug/bundle"
	"github.com/versatile-sh/vxc/kit/memory"
	lintapp "github.com/versatile-sh/vxc/lint/app"
	testapp "github.com/versatile-sh/vxc/test/app"
	"github.com/versatile-sh/vxc/test/spawntrace"
)

const usage = `vxc runs the vxc tools from one binary.

Usage:
  vxc lint [flags] [dir]           the linter (vxlint)
  vxc fix [flags] [packages]       apply Go 1.27 cmd/fix analyzers
  vxc fmt [flags] [path ...]       the formatter (vxfmt)
  vxc test [flags] [packages]      go test on the packages a change can affect (vxtest)
  vxc test stats [flags]           vxtest's run statistics
  vxc migrate [flags] [dir]        write one vxc.yml from .vxlint.yml, .vxfmt.yml or .golangci.yml
  vxc debug diff <before> <after>  compare two VXC_DEBUG bundles
  vxc debug replay <bundle>        run again what a bundle records and compare
  vxc version                      the version of vxc
  vxc help                         this text

Each command takes the flags of its tool: vxc lint -h, vxc fix -h, vxc fmt -h, vxc test -h.
`

func main() {
	spawntrace.Serve(os.Args)
	args, trace := os.Args[1:], ""
	if len(args) > 0 && (args[0] == "lint" || args[0] == "fix" || args[0] == "fmt") {
		rest, path := vxdebug.TakeTrace(args[1:])
		args, trace = append([]string{args[0]}, rest...), path
	}
	stop := vxdebug.Begin(os.Environ(), os.Stderr)
	stopTrace := vxdebug.Trace(trace, os.Stderr)
	code := run(args, os.Stdin, os.Stdout, os.Stderr)
	stopTrace()
	stop()
	os.Exit(code)
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	rest := args[1:]
	switch args[0] {
	case "lint":
		return lint(rest, stdout, stderr)
	case "fix":
		return fix(rest, stdout, stderr)
	case "fmt":
		return format(rest, stdin, stdout, stderr)
	case "test":
		return test(rest, stdout, stderr)
	case "migrate":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return migrateSuite(ctx, rest, stdout, stderr)
	case "debug":
		return debugBundle(rest, stdout, stderr)
	case "cacheprog":
		return testapp.CacheProg(rest, stdin, stdout, stderr)
	case "version", "-version", "--version":
		fmt.Fprintln(stdout, "vxc", version())
		return 0
	case "help", "-h", "-help", "--help":
		fmt.Fprint(stdout, usage)
		return 0
	default:
		fmt.Fprintf(stderr, "vxc: unknown command %q\n\n%s", args[0], usage)
		return 2
	}
}

func lint(args []string, stdout, stderr io.Writer) int {
	return lintapp.Tool{Engine: "vxc-typed", Install: "go install vxc.versatile.sh/cmd/vxc/vxc-typed@latest", Format: fmtapp.Check, FormatMany: fmtapp.CheckMany, FormatFix: formatFix, FormatFixFiles: formatFixFiles, Reproduced: fmtapp.Reproduced}.Main("vxc lint", args, stdout, stderr)
}

func formatFix(root, config string, names []string, generated string, diffOnly bool) ([]string, []byte, error) {
	res, err := fmtapp.FormatFix(root, config, names, generated, diffOnly)
	return res.Changed, res.Diff, err
}

func formatFixFiles(root, config string, names, files []string, generated string, diffOnly bool) ([]string, []byte, error) {
	res, err := fmtapp.FormatFixFiles(root, config, names, files, generated, diffOnly)
	return res.Changed, res.Diff, err
}

func fix(args []string, stdout, stderr io.Writer) int {
	return lintapp.Tool{Engine: "vxc-typed", Install: "go install vxc.versatile.sh/cmd/vxc/vxc-typed@latest"}.MainFix("vxc fix", args, stdout, stderr)
}

func format(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if _, err := memory.Apply(os.Getenv, memory.Config{}, fmtapp.DefaultMemory); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	err := fmtapp.Main(args, stdin, stdout, stderr, os.Getenv)
	switch {
	case err == nil:
		return 0
	case errors.Is(err, fmtapp.ErrChanged), errors.Is(err, fmtmigrate.ErrNothing), errors.Is(err, lsp.ErrExitWithoutShutdown):
		return 1
	case errors.Is(err, fmtapp.ErrFailed):
		return 2
	default:
		fmt.Fprintln(stderr, err)
		return 2
	}
}

func test(args []string, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(stderr, "vxc test:", err)
		return 2
	}
	if len(args) > 0 && args[0] == "stats" {
		return testapp.StatsCmd(ctx, dir, args[1:], stdout, stderr)
	}
	return testapp.Test(ctx, dir, args, stdout, stderr)
}

const debugUsage = `usage: vxc debug diff <before-bundle> <after-bundle>
       vxc debug replay [-o dir] <bundle>
`

func debugBundle(args []string, stdout, stderr io.Writer) int {
	var code int
	var err error
	switch {
	case len(args) == 3 && args[0] == "diff":
		err = diffBundles(args[1], args[2], stdout)
	case len(args) >= 2 && args[0] == "replay":
		code, err = replayBundle(args[1:], stdout, stderr)
	default:
		fmt.Fprint(stderr, debugUsage)
		return 2
	}
	if err != nil {
		fmt.Fprintln(stderr, "vxc debug:", err)
		return 2
	}
	return code
}

func diffBundles(before, after string, w io.Writer) error {
	a, err := bundle.Load(before)
	if err != nil {
		return err
	}
	b, err := bundle.Load(after)
	if err != nil {
		return err
	}
	return bundle.Diff(w, a, b)
}

func replayBundle(args []string, stdout, stderr io.Writer) (int, error) {
	fs := flag.NewFlagSet("vxc debug replay", flag.ContinueOnError)
	fs.SetOutput(stderr)
	out := fs.String("o", "", "directory of the new bundle (default: <bundle>-replay)")
	if err := fs.Parse(args); err != nil || fs.NArg() != 1 {
		fmt.Fprint(stderr, debugUsage)
		return 2, nil
	}
	recorded, err := bundle.Load(fs.Arg(0))
	if err != nil {
		return 0, err
	}
	if *out == "" {
		*out = filepath.Clean(fs.Arg(0)) + "-replay"
	}
	if *out, err = filepath.Abs(*out); err != nil {
		return 0, err
	}
	exe, err := os.Executable()
	if err != nil {
		return 0, err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	code, err := bundle.Replay(ctx, recorded, exe, *out, os.Environ(), stdout, stderr)
	if err != nil {
		return 0, err
	}
	replayed, err := bundle.Load(*out)
	if err != nil {
		return 0, err
	}
	fmt.Fprintf(stderr, "vxc debug replay: exit %d; recorded run against the replay, bundle %s\n", code, *out)
	return code, bundle.Diff(stderr, recorded, replayed)
}

func version() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "(devel)"
}
