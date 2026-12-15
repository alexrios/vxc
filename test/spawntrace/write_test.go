//go:build linux && (amd64 || arm64)

package spawntrace

import (
	"os/exec"
	"testing"
)

func TestAFileTheCommandWritesIsListedAsWritten(t *testing.T) {
	dir := fixture(t)
	for name, run := range map[string]func(*testing.T, string, *exec.Cmd) (Trace, error){"filtered": traced, "exact": tracedExact} {
		tr, err := run(t, dir, exec.Command("sh", "-c", "echo x >made.txt; echo y <>both.txt; mv made.txt moved.txt; cat a.txt >/dev/null"))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, want := range []Read{{OpWrite, dir + "/made.txt"}, {OpWrite, dir + "/both.txt"}, {"open", dir + "/both.txt"}, {OpWrite, dir + "/moved.txt"}, {"open", dir + "/a.txt"}} {
			if !has(tr, want.Op, want.Path) {
				t.Errorf("%s: no %v in %v", name, want, tr.Reads)
			}
		}
		for _, not := range []Read{{"open", dir + "/made.txt"}, {OpWrite, dir + "/a.txt"}} {
			if has(tr, not.Op, not.Path) {
				t.Errorf("%s: %v was not done", name, not)
			}
		}
	}
}
