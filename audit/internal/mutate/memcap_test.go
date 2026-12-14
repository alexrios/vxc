package mutate

import (
	"context"
	"os"
	"testing"
	"time"
)

const holdEnv = "VXAUDIT_TEST_HOLD_MEMORY"

func TestHoldMemoryHelper(t *testing.T) {
	if os.Getenv(holdEnv) == "" {
		t.Skip("helper process only")
	}
	held := make([][]byte, 0, 64)
	for range 64 {
		held = append(held, make([]byte, 1<<20))
		for i := range held[len(held)-1] {
			held[len(held)-1][i] = 1
		}
	}
	time.Sleep(time.Second)
}

func TestRunLimitedCapsResidentMemory(t *testing.T) {
	if testing.Short() {
		t.Skip("spawns a helper test process")
	}
	env := childEnv([]string{holdEnv + "=1"})
	args := []string{"-test.run=^TestHoldMemoryHelper$", "-test.count=1"}
	capped := runLimited(context.Background(), t.TempDir(), env, 30*time.Second, 16<<20, os.Args[0], args...)
	if !capped.TimedOut || capped.Failed || capped.Err != nil {
		t.Fatalf("capped run = %+v, want TimedOut only", capped)
	}
	free := runLimited(context.Background(), t.TempDir(), env, 30*time.Second, 0, os.Args[0], args...)
	if free.TimedOut || free.Failed || free.Err != nil {
		t.Fatalf("uncapped run = %+v, want a clean pass", free)
	}
}
