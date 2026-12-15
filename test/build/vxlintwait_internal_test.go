package build

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type lateReader struct {
	io.Reader
	over string
	once sync.Once
}

func (r *lateReader) Read(b []byte) (int, error) {
	r.once.Do(func() {
		ended := func() bool { _, err := os.Stat(r.over); return err == nil }
		closed := func() bool { _, err := r.Reader.(*os.File).Stat(); return err != nil }
		for end := time.Now().Add(10 * time.Second); !ended() && time.Now().Before(end); time.Sleep(time.Millisecond) {
		}
		for end := time.Now().Add(500 * time.Millisecond); !closed() && time.Now().Before(end); time.Sleep(time.Millisecond) {
		}
	})
	return r.Reader.Read(b)
}

func TestTheAnswerOfAWorkerThatEndsAtOnceIsReadHoweverLate(t *testing.T) {
	for name, c := range map[string]struct {
		answer  string
		finding bool
	}{"clean": {`{"Outcome":{}}`, false}, "findings": {cannedFindings, true}} {
		t.Run(name, func(t *testing.T) {
			over := filepath.Join(t.TempDir(), "over")
			was := workerOutput
			workerOutput = func(out io.Reader) io.Reader { return &lateReader{Reader: out, over: over} }
			exe, _ := fakeWorker(t, "read -r request\necho '"+c.answer+"'\n: >'"+over+"'")
			run := startVxlint(t.Context(), exe, t.TempDir(), nil, []string{"ex/a"}, []string{"atomic", "printf"})
			t.Cleanup(func() { <-run.done; workerOutput = was })
			b, p := fixtureBatch(t, run)
			if err := b.vxlintVet(p); err != nil {
				if ve, ok := asVetError(err); !ok || !c.finding || !strings.Contains(ve.Output, "first") {
					t.Fatalf("the answer was lost: %v", err)
				}
			} else if c.finding {
				t.Fatal("the findings were lost and the package passes")
			}
		})
	}
}

func TestADeadWorkerIsWaitedForThoughItsChildKeepsThePipeOpen(t *testing.T) {
	old := workerSilence
	workerSilence = 300 * time.Millisecond
	t.Cleanup(func() { workerSilence = old })
	pids := filepath.Join(t.TempDir(), "pids")
	exe, _ := fakeWorker(t, "sleep 60 2>/dev/null &\necho $$ $! >'"+pids+"'\nkill -9 $$")
	b, p := fixtureBatch(t, startVxlint(t.Context(), exe, t.TempDir(), nil, []string{"ex/a"}, []string{"printf"}))
	err := b.vxlintVet(p)
	raw, rerr := os.ReadFile(pids)
	if f := strings.Fields(string(raw)); rerr == nil && len(f) == 2 {
		t.Cleanup(func() { _ = exec.Command("kill", "-9", f[1]).Run() })
		if err == nil {
			t.Fatal("a worker that never answered passes")
		}
		for end := time.Now().Add(10 * time.Second); exec.Command("kill", "-0", f[0]).Run() == nil; time.Sleep(10 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatal("the dead worker was never waited for")
			}
		}
		return
	}
	t.Fatalf("pids %q, %v", raw, rerr)
}
