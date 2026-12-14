package mutate

import (
	"os"
	"path/filepath"
	"testing"
)

func TestKeepAccessibleUndoesAChmodOfTheWorkingDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "pkg")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	restore := keepAccessible(dir)
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	restore()
	info, err := os.Stat(dir)
	if err != nil || info.Mode().Perm() != 0o755 {
		t.Fatalf("dir mode = %v, %v", info.Mode().Perm(), err)
	}
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	keepAccessible(dir)()
	info, _ = os.Stat(dir)
	if info.Mode().Perm() != 0o755 {
		t.Fatalf("dir not healed before the next run: %v", info.Mode().Perm())
	}
}
