package ci

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
)

const (
	runnerGoTest = "gotest"
	runnerVxtest = "vxtest"
	vxtestUsage  = 2
)

type runnerChoice struct {
	name   string
	bin    string
	cache  string
	reason string
}

func chooseRunner(opts Options) runnerChoice {
	if opts.VxtestBin == "off" {
		return runnerChoice{name: runnerGoTest, reason: "vxtest disabled"}
	}
	cache := opts.VxtestCache
	if cache == "" {
		cache = opts.Host.Get("VXTEST_CACHE")
	}
	if cache == "" && opts.CacheDir != "" {
		cache = filepath.Join(opts.CacheDir, "vxtest")
	}
	if cache == "" {
		return runnerChoice{name: runnerGoTest, reason: "no vxtest cache directory"}
	}
	bin := opts.VxtestBin
	if bin == "" {
		var err error
		bin, err = exec.LookPath("vxtest")
		if err != nil {
			return runnerChoice{name: runnerGoTest, reason: "vxtest binary not found"}
		}
	} else if _, err := os.Stat(bin); err != nil {
		return runnerChoice{name: runnerGoTest, reason: "vxtest binary " + bin + " not found"}
	}
	state := "cold"
	if entries, err := os.ReadDir(cache); err == nil && len(entries) > 0 {
		state = "warm"
	}
	return runnerChoice{name: runnerVxtest, bin: bin, cache: cache, reason: state + " vxtest cache " + cache}
}

func vxtestJSON(ctx context.Context, opts Options, c runnerChoice, paths []string) (goTestOutcome, int) {
	args := []string{"-cache", c.cache, "-all"}
	args = append(args, paths...)
	args = append(args, "--", "-json", "-timeout=10m")
	if opts.NoVet {
		args = append(args, "-vet=off")
	}
	cmd := commandContext(ctx, opts, c.bin, args...)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	err := cmd.Run()
	code := 0
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		code = exit.ExitCode()
	} else if err != nil {
		code = vxtestUsage
	}
	out := goTestOutcome{pkgs: parseGoTest(buf.Bytes())}
	out.cpu = cpuOf(cmd)
	return out, code
}

func cpuOf(cmd *exec.Cmd) int64 {
	if cmd.ProcessState == nil {
		return 0
	}
	if ru, ok := cmd.ProcessState.SysUsage().(*syscall.Rusage); ok {
		return (time.Duration(ru.Utime.Nano()) + time.Duration(ru.Stime.Nano())).Milliseconds()
	}
	return 0
}

func wholeTest(ctx context.Context, opts Options, paths []string) (goTestOutcome, string, string) {
	c := chooseRunner(opts)
	if c.name != runnerVxtest {
		return goTestJSON(ctx, opts, paths, nil), runnerGoTest, c.reason
	}
	_ = os.MkdirAll(c.cache, 0o755)
	out, code := vxtestJSON(ctx, opts, c, paths)
	if code == vxtestUsage || (code != 0 && len(out.pkgs) == 0) {
		return goTestJSON(ctx, opts, paths, nil), runnerGoTest, sprintf("vxtest exited %d without a usable report, fell back to go test once", code)
	}
	return withSetupChecks(ctx, opts, out), runnerVxtest, c.reason
}

func withSetupChecks(ctx context.Context, opts Options, out goTestOutcome) goTestOutcome {
	var bare []string
	for path, p := range out.pkgs {
		if p.noTestFiles {
			bare = append(bare, path)
		}
	}
	if len(bare) == 0 {
		return out
	}
	sort.Strings(bare)
	for path, msg := range checkedSetupFailures(ctx, opts, bare) {
		p, ok := out.pkgs[path]
		if !ok {
			continue
		}
		p.Failed, p.BuildErr, p.Output, p.noTestFiles = true, msg, msg, false
	}
	return out
}

const listTemplate = "{{.ImportPath}}\x1f{{with .Error}}{{.Err}}{{end}}\x1f{{range .DepsErrors}}{{.Err}}; {{end}}\x1f{{range .Deps}}{{.}},{{end}}\x1e"

func setupFailures(ctx context.Context, opts Options, paths []string) map[string]string {
	found, _ := setupFailuresWithDeps(ctx, opts, paths)
	return found
}

func setupFailuresWithDeps(ctx context.Context, opts Options, paths []string) (map[string]string, map[string][]string) {
	found := map[string]string{}
	var loaded []string
	deps := map[string][]string{}
	list := commandContext(ctx, opts, "go", append([]string{"list", "-e", "-f", listTemplate}, paths...)...)
	var listed bytes.Buffer
	list.Stdout = &listed
	_ = list.Run()
	for _, rec := range strings.Split(listed.String(), "\x1e") {
		fields := strings.Split(strings.TrimSpace(rec), "\x1f")
		if len(fields) != 4 || fields[0] == "" {
			continue
		}
		if msg := strings.TrimSpace(fields[1] + " " + fields[2]); msg != "" {
			found[fields[0]] = "[setup failed] " + msg
		} else {
			loaded = append(loaded, fields[0])
		}
		deps[fields[0]] = strings.Split(fields[3], ",")
	}
	if len(loaded) == 0 {
		return found, deps
	}
	build := commandContext(ctx, opts, "go", append([]string{"build", "-o", os.DevNull}, loaded...)...)
	var built bytes.Buffer
	build.Stderr = &built
	if build.Run() == nil {
		return found, deps
	}
	failing := map[string]*strings.Builder{}
	var current *strings.Builder
	for _, line := range strings.Split(built.String(), "\n") {
		if rest, ok := strings.CutPrefix(line, "# "); ok {
			path, _, _ := strings.Cut(rest, " ")
			current = &strings.Builder{}
			failing[path] = current
		}
		if current != nil {
			current.WriteString(line + "\n")
		}
	}
	if len(failing) == 0 {
		for _, path := range loaded {
			found[path] = "[build failed] " + strings.TrimSpace(built.String())
		}
		return found, deps
	}
	for _, path := range loaded {
		var msg strings.Builder
		for _, d := range append([]string{path}, deps[path]...) {
			if b, ok := failing[d]; ok {
				msg.WriteString(b.String())
			}
		}
		if msg.Len() > 0 {
			found[path] = "[build failed] " + strings.TrimSpace(msg.String())
		}
	}
	return found, deps
}
