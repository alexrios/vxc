package mutate

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"github.com/versatile-sh/vxc/audit/internal/clock"
	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/internal/hostenv"
	"github.com/versatile-sh/vxc/audit/internal/procgroup"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

var spawnHook func(name string, args []string)

type cmdResult struct {
	Out       []byte
	Wall      time.Duration
	CPU       time.Duration
	RSS       int64
	Failed    bool
	TimedOut  bool
	Contended bool
	Capped    bool
	StackKill bool
	Rescued   bool
	Err       error
}

var stackFallback sync.Map

func envHas(env []string, kv string) bool {
	for _, e := range env {
		if e == kv {
			return true
		}
	}
	return false
}

func withDefaultStack(env []string) []string {
	return append(append([]string(nil), env...), engine.StackEnv+"=0")
}

func runCommand(ctx context.Context, dir string, env []string, timeout time.Duration, name string, args ...string) cmdResult {
	return runLimited(ctx, dir, env, timeout, 0, name, args...)
}

func runLimited(ctx context.Context, dir string, env []string, timeout time.Duration, limit int64, name string, args ...string) cmdResult {
	return runWith(ctx, false, false, dir, env, timeout, limit, name, args...)
}

func runBinary(ctx context.Context, dir string, env []string, timeout time.Duration, binary string, args ...string) cmdResult {
	return runBinaryLimited(ctx, dir, env, timeout, 0, binary, args...)
}

func runBinaryLimited(ctx context.Context, dir string, env []string, timeout time.Duration, limit int64, binary string, args ...string) cmdResult {
	return runWith(ctx, true, false, dir, env, timeout, limit, binary, args...)
}

func runStackBoundBinary(ctx context.Context, dir string, env []string, timeout time.Duration, limit int64, binary string, args ...string) cmdResult {
	return runWith(ctx, true, true, dir, env, timeout, limit, binary, args...)
}

func runWith(ctx context.Context, boxed, stackBound bool, dir string, env []string, timeout time.Duration, limit int64, name string, args ...string) cmdResult {
	if _, ok := stackFallback.Load(dir); ok {
		env = withDefaultStack(env)
	}
	res := runLimitedOnce(ctx, boxed, dir, env, timeout, limit, name, args...)
	if boxed && res.Failed && !envHas(env, engine.StackEnv+"=0") && bytes.Contains(res.Out, []byte(engine.StackOverflowMarker)) {
		if envHas(env, engine.MutantEnv+"=0") {
			stackFallback.Store(dir, struct{}{})
			res = runLimitedOnce(ctx, boxed, dir, withDefaultStack(env), timeout, limit, name, args...)
		} else if stackBound {
			res = confirmStackKill(ctx, boxed, dir, env, timeout, limit, name, args, res)
		}
	}
	for attempt := 1; attempt < sandboxAttempts && res.Err != nil && strings.HasPrefix(res.Err.Error(), "sandbox: ") && ctx.Err() == nil; attempt++ {
		res = runLimitedOnce(ctx, boxed, dir, env, timeout, limit, name, args...)
	}
	if res.Capped && !stackBound && limit < stackOverflowResident {
		again := runLimitedOnce(ctx, boxed, dir, env, timeout, stackOverflowResident, name, args...)
		if again.Failed && !again.TimedOut && bytes.Contains(again.Out, []byte("goroutine stack exceeds")) {
			return again
		}
	}
	return res
}

const stackOverflowResident = 2 << 30

func confirmStackKill(ctx context.Context, boxed bool, dir string, env []string, timeout time.Duration, limit int64, name string, args []string, killed cmdResult) cmdResult {
	again := runLimitedOnce(ctx, boxed, dir, withDefaultStack(env), timeout, limit, name, args...)
	switch {
	case again.Err != nil:
		return killed
	case again.Capped, again.Failed && bytes.Contains(again.Out, []byte("goroutine stack exceeds")):
		killed.StackKill = true
		return killed
	case !again.Failed && !again.TimedOut:
		again.Rescued = true
	}
	return again
}

func runLimitedOnce(ctx context.Context, boxed bool, dir string, env []string, timeout time.Duration, limit int64, name string, args ...string) cmdResult {
	rctx, cancel := context.WithCancel(ctx)
	defer cancel()
	clk := clock.From(ctx)
	if spawnHook != nil {
		spawnHook(name, args)
	}
	execArgs := args
	if boxed {
		execArgs = foldTestFlags(args)
	}
	cmd := exec.CommandContext(rctx, name, execArgs...)
	cmd.Dir = dir
	cmd.Env = append(hostenv.From(ctx).List(), env...)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	procgroup.Isolate(cmd)
	sb := sandboxOf(ctx)
	box := sb != nil && boxed && sb.mode == modeOverlay
	switch {
	case box:
		cleanup, err := wrapSandbox(cmd, dir)
		defer cleanup()
		if err != nil {
			return cmdResult{Err: fmt.Errorf("sandbox: %w", err)}
		}
		defer keepAccessible(dir)()
	case sb != nil && boxed:
		l, laneDir, err := sb.acquire(dir)
		if err != nil {
			return cmdResult{Err: fmt.Errorf("sandbox: %w", err)}
		}
		defer sb.release(l)
		cmd.Dir = laneDir
	default:
		defer keepAccessible(dir)()
	}
	fl := enterFlight()
	start := clk.Now()
	err := cmd.Start()
	if err == nil && timeout > 0 {
		timer := time.AfterFunc(timeout, cancel)
		defer timer.Stop()
	}
	var watch *residentWatch
	if err == nil {
		watch = startResidentWatch(cmd.Process.Pid, limit)
		err = cmd.Wait()
	}
	capped := watch != nil && watch.finish()
	res := cmdResult{Out: buf.Bytes(), Wall: clk.Since(start), RSS: peakResident(cmd.ProcessState), Contended: fl.leave()}
	if cmd.ProcessState != nil {
		res.CPU = cmd.ProcessState.UserTime() + cmd.ProcessState.SystemTime()
	}
	recordProcess(dir, name, args, env, start, cmd.ProcessState)
	var exit *exec.ExitError
	switch {
	case err == nil:
	case ctx.Err() != nil:
		res.Err = ctx.Err()
	case rctx.Err() != nil:
		res.TimedOut = true
	case capped:
		res.TimedOut = true
		res.Capped = true
	case errors.As(err, &exit):
		res.Failed = true
		if box && exit.ExitCode() == sandboxExit && bytes.Contains(res.Out, []byte("vxaudit-sandbox:")) {
			res.Failed = false
			res.Err = fmt.Errorf("sandbox: %s", bytes.TrimSpace(res.Out))
		}
	default:
		res.Err = err
	}
	return res
}

const (
	starveMinWall = 100 * time.Millisecond
	starveRatio   = 4
)

func (r cmdResult) starved() bool {
	return r.CPU > 0 && r.Wall >= starveMinWall && r.CPU*starveRatio < r.Wall
}

type flight struct{ contended bool }

var (
	flightMu sync.Mutex
	flights  = map[*flight]struct{}{}
)

func enterFlight() *flight {
	flightMu.Lock()
	defer flightMu.Unlock()
	f := &flight{contended: len(flights) > 0}
	for other := range flights {
		other.contended = true
	}
	flights[f] = struct{}{}
	return f
}

func (f *flight) leave() bool {
	flightMu.Lock()
	defer flightMu.Unlock()
	delete(flights, f)
	return f.contended
}

func childEnv(extra []string, more ...string) []string {
	env := append([]string(nil), extra...)
	return append(env, more...)
}

func parallel(jobs, n int, fn func(i int)) {
	jobs = min(max(jobs, 1), max(n, 1))
	idx := make(chan int)
	var wg sync.WaitGroup
	for range jobs {
		wg.Go(func() {
			for i := range idx {
				fn(i)
			}
		})
	}
	for i := range n {
		idx <- i
	}
	close(idx)
	wg.Wait()
}

func ms(d time.Duration) int64 {
	return d.Milliseconds()
}

const sandboxAttempts = 3

var healthyModes sync.Map

func keepAccessible(dir string) func() {
	if dir == "" {
		return func() {}
	}
	info, err := os.Stat(dir)
	if err != nil {
		return func() {}
	}
	mode := info.Mode().Perm()
	if mode&0o700 == 0o700 {
		healthyModes.LoadOrStore(dir, mode)
	} else if known, ok := healthyModes.Load(dir); ok {
		_ = os.Chmod(dir, known.(os.FileMode))
	} else {
		_ = os.Chmod(dir, mode|0o700)
	}
	return func() {
		if known, ok := healthyModes.Load(dir); ok {
			_ = os.Chmod(dir, known.(os.FileMode))
		}
	}
}

var valueTestFlags = map[string]bool{
	"-test.run": true, "-test.skip": true, "-test.list": true, "-test.coverprofile": true, "-test.timeout": true,
	"-test.count": true, "-test.cpu": true, "-test.bench": true, "-test.benchtime": true, "-test.parallel": true,
}

func foldTestFlags(args []string) []string {
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		if valueTestFlags[args[i]] && i+1 < len(args) {
			out = append(out, args[i]+"="+args[i+1])
			i++
			continue
		}
		out = append(out, args[i])
	}
	return out
}
