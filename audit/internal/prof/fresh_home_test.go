package prof

import (
	"os"
	"testing"
)

func TestEveryFreshHomeIsRemovedAfterTheRun(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	if _, err := ProfileTests(t.Context(), Options{Root: fixtureRoot(t), Patterns: []string{"./allocs"}, Jobs: 1, Runs: 2}); err != nil {
		t.Fatal(err)
	}
	left, err := os.ReadDir(tmp)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range left {
		t.Errorf("left behind in the temp dir: %s", e.Name())
	}
}
