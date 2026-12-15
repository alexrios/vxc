package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNoVetWorkerIsStartedForKeptBinaries(t *testing.T) {
	for mode, want := range map[string]int{"go": 1, "native": 1, "scheduled": 0} {
		t.Run("build-"+mode, func(t *testing.T) {
			started := filepath.Join(t.TempDir(), "started")
			exe := vxlintOf(t, "one", "echo x >>"+started+"; "+cleanReply)
			dir := vetFixture(t, copyFiles(vetFixtures["clean"]))
			freshVxtestCaches(t)
			t.Setenv("VXTEST_VET_ENGINE", "")
			t.Setenv("VXTEST_VXLINT", exe)
			args := []string{"-all", "-build", mode, "-cache", t.TempDir(), "--", "-count=1"}
			workers := func() int {
				raw, err := os.ReadFile(started)
				if err != nil && !os.IsNotExist(err) {
					t.Fatal(err)
				}
				return strings.Count(string(raw), "x")
			}
			for i := range 3 {
				if code, out, errOut := run(t, dir, args...); code != 0 {
					t.Fatalf("run %d: code %d\n%s%s", i+1, code, out, errOut)
				}
				if got := workers(); got != want {
					t.Fatalf("after run %d vxtest had started %d vet workers, want %d: the binary is kept, so nothing is vetted", i+1, got, want)
				}
			}
		})
	}
}
