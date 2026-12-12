// Package proc keeps the processes vxc starts from outliving it: on Linux the kernel kills them when vxc dies, on every unix
// each runs in its own process group, and an interrupted, cancelled or timed-out run kills each with all its descendants.
package proc

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"sync"
	"syscall"
)

var (
	mu       sync.Mutex
	live     = map[*os.Process]struct{}{}
	cleanups = map[*func()]struct{}{}
	once     sync.Once
)

// Start starts cmd tied to this process, registered before Reap can see a signal, and returns the function that releases it.
// A Cancel set together with a WaitDelay is the caller's graceful stop and is left as given.
func Start(cmd *exec.Cmd) (release func(), err error) {
	tie(cmd)
	if cmd.Cancel != nil && cmd.WaitDelay == 0 {
		cmd.Cancel = func() error { return Kill(cmd) }
	}
	mu.Lock()
	err = cmd.Start()
	if err != nil {
		mu.Unlock()
		return nil, err
	}
	p := cmd.Process
	live[p] = struct{}{}
	mu.Unlock()
	return func() {
		mu.Lock()
		delete(live, p)
		mu.Unlock()
	}, nil
}

// Kill kills the started cmd with all its descendants.
func Kill(cmd *exec.Cmd) error {
	killDescendants(cmd.Process.Pid)
	return cmd.Process.Kill()
}

// KillAll kills every started process that has not been released, each with all its descendants.
func KillAll() {
	mu.Lock()
	procs := make([]*os.Process, 0, len(live))
	for p := range live {
		procs = append(procs, p)
	}
	mu.Unlock()
	for _, p := range procs {
		killDescendants(p.Pid)
		_ = p.Kill()
	}
}

// Output is cmd.Output with Start's guarantees.
func Output(cmd *exec.Cmd) ([]byte, error) {
	var out, stderr bytes.Buffer
	cmd.Stdout = &out
	capture := cmd.Stderr == nil
	if capture {
		cmd.Stderr = &stderr
	}
	err := Run(cmd)
	if ee, ok := errors.AsType[*exec.ExitError](err); ok && capture {
		ee.Stderr = stderr.Bytes()
	}
	return out.Bytes(), err
}

// CombinedOutput is cmd.CombinedOutput with Start's guarantees.
func CombinedOutput(cmd *exec.Cmd) ([]byte, error) {
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := Run(cmd)
	return out.Bytes(), err
}

// Run is cmd.Run with Start's guarantees.
func Run(cmd *exec.Cmd) error {
	release, err := Start(cmd)
	if err != nil {
		return err
	}
	defer release()
	return cmd.Wait()
}

// OnSignal runs fn when Reap catches a signal, before this process dies by it, and returns the function that cancels it.
func OnSignal(fn func()) (cancel func()) {
	p := &fn
	mu.Lock()
	cleanups[p] = struct{}{}
	mu.Unlock()
	return func() {
		mu.Lock()
		delete(cleanups, p)
		mu.Unlock()
	}
}

// Reap makes SIGINT and SIGTERM, unless ignored, kill every started process with its descendants, run the OnSignal functions, and then
// end this process by that signal, as it ended without the handler.
func Reap() {
	once.Do(func() {
		var caught []os.Signal
		for _, sig := range []os.Signal{os.Interrupt, syscall.SIGTERM} {
			if !signal.Ignored(sig) {
				caught = append(caught, sig)
			}
		}
		if len(caught) == 0 {
			return
		}
		ch := make(chan os.Signal, 1)
		signal.Notify(ch, caught...)
		var sig os.Signal
		go func() {
			defer recoverAndRaise(caught, &sig)
			sig = <-ch
			mu.Lock()
			fns := make([]func(), 0, len(cleanups))
			for f := range cleanups {
				fns = append(fns, *f)
			}
			mu.Unlock()
			KillAll()
			for _, f := range fns {
				f()
			}
		}()
	})
}

func recoverAndRaise(caught []os.Signal, sig *os.Signal) {
	_ = recover()
	signal.Reset(caught...)
	raise(*sig)
	select {}
}
