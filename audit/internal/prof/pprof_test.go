package prof

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestGoToolPprofAcceptsTheWrittenProfile(t *testing.T) {
	res := profileFixture(t)
	path := filepath.Join(t.TempDir(), "all.pb.gz")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := res.Merged().Encode(f); err != nil {
		t.Fatal(err)
	}
	f.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	for _, sample := range []string{"cpu", "alloc_space"} {
		cmd := exec.CommandContext(ctx, "go", "tool", "pprof", "-top", "-cum", "-nodecount=40", "-sample_index="+sample, path)
		cmd.Env = append(os.Environ(), "PPROF_TMPDIR="+t.TempDir())
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("pprof %s: %v\n%s", sample, err, out)
		}
		if !strings.Contains(string(out), "SlowRegexp") {
			t.Errorf("pprof -top %s does not list SlowRegexp:\n%s", sample, out)
		}
	}
}
