//go:build linux && (amd64 || arm64)

package spawntrace

import (
	"os"
	"os/exec"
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
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := fixture(t)
	for name, run := range map[string]func(*testing.T, string, *exec.Cmd) (Trace, error){"filtered": traced, "exact": tracedExact} {
		f, err := os.Open(dir + "/a.txt")
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(exe)
		cmd.Env = append(os.Environ(), emptyEnv+"=1")
		cmd.Stdin = f
		tr, err := run(t, dir, cmd)
		f.Close()
		if err != nil || !tr.Complete || !has(tr, "stat", dir+"/a.txt") {
			t.Errorf("%s: err %v complete %v reads %v", name, err, tr.Complete, tr.Reads)
		}
	}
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
