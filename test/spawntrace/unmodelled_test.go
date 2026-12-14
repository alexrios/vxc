//go:build linux && (amd64 || arm64)

package spawntrace

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"testing"
)

func TestAStatfsOfAFileIsAReadOfIt(t *testing.T) {
	dir := fixture(t)
	for name, run := range map[string]func(*testing.T, string, *exec.Cmd) (Trace, error){"filtered": traced, "exact": tracedExact} {
		tr, err := run(t, dir, exec.Command("sh", "-c", "stat -f a.txt >/dev/null"))
		if err != nil || !tr.Complete || !has(tr, "stat", dir+"/a.txt") {
			t.Errorf("%s: err %v complete %v reads %v", name, err, tr.Complete, tr.Reads)
		}
	}
}

func TestAStatOfAnInheritedDescriptorIsAReadOfItsFile(t *testing.T) {
	dir := fixture(t)
	for name, run := range map[string]func(*testing.T, string, *exec.Cmd) (Trace, error){"filtered": traced, "exact": tracedExact} {
		if err := inheritedStat(t, dir, run); err != "" {
			t.Errorf("%s: %s", name, err)
		}
	}
}

func TestAStatOfAnInheritedDescriptorStaysCompleteWhileTheMachineIsBusy(t *testing.T) {
	dir := fixture(t)
	stop := make(chan struct{})
	defer close(stop)
	for range 2 * runtime.NumCPU() {
		go func() {
			for {
				select {
				case <-stop:
					return
				default:
				}
			}
		}()
	}
	for i := range 150 {
		if err := inheritedStat(t, dir, tracedExact); err != "" {
			t.Fatalf("run %d: %s", i, err)
		}
	}
}

func inheritedStat(t *testing.T, dir string, run func(*testing.T, string, *exec.Cmd) (Trace, error)) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(dir + "/a.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(), emptyEnv+"=1")
	cmd.Stdin = f
	tr, err := run(t, dir, cmd)
	if err != nil || !tr.Complete || !has(tr, "stat", dir+"/a.txt") {
		return fmt.Sprintf("err %v complete %v reads %v", err, tr.Complete, tr.Reads)
	}
	return ""
}

func TestACallTheTracerCannotFollowMakesTheTraceIncomplete(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for name, run := range map[string]func(*testing.T, string, *exec.Cmd) (Trace, error){"filtered": traced, "exact": tracedExact} {
		cmd := exec.Command(exe)
		cmd.Env = append(os.Environ(), uringEnv+"=1")
		tr, err := run(t, fixture(t), cmd)
		if err != nil || tr.Complete {
			t.Errorf("%s: err %v complete %v: an io_uring setup must make the trace incomplete", name, err, tr.Complete)
		}
	}
}

func TestExactModeTreatsASyscallItDoesNotKnowAsIncomplete(t *testing.T) {
	dir := fixture(t)
	tr, err := tracedExact(t, dir, exec.Command("sh", "-c", "mkdir made"))
	if err != nil || tr.Complete {
		t.Fatalf("err %v complete %v: a call outside the table and the list of harmless ones must make the trace incomplete", err, tr.Complete)
	}
}
