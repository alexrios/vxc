package diff_test

import (
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/kit/diff"
)

func TestUnifiedReturnsNilForIdenticalInputs(t *testing.T) {
	data := []byte("package p\nvar x = 1\n")
	if got := diff.Unified("a.go", data, "a.go", data); got != nil {
		t.Fatalf("Unified = %q, want nil", got)
	}
}

func TestUnifiedFormatsHunksAndMissingNewline(t *testing.T) {
	oldData := []byte("package p\nvar a = 1\nvar b = 2\n")
	newData := []byte("package p\nvar a = 1\nvar b = 3")
	got := string(diff.Unified("a/p.go", oldData, "b/p.go", newData))
	want := strings.Join([]string{
		"diff a/p.go b/p.go",
		"--- a/p.go",
		"+++ b/p.go",
		"@@ -1,3 +1,3 @@",
		" package p",
		" var a = 1",
		"-var b = 2",
		"+var b = 3",
		`\ No newline at end of file`,
		"",
	}, "\n")
	if got != want {
		t.Fatalf("Unified mismatch:\ngot:\n%s\nwant:\n%s", got, want)
	}
	changes, err := diff.Parse(strings.NewReader(got))
	if err != nil {
		t.Fatalf("Parse(Unified): %v", err)
	}
	if !changes.Has("p.go", 3) || changes.Has("p.go", 2) {
		t.Fatalf("parsed changes = %v, want only line 3", changes)
	}
}

func TestUnifiedSplitsDistantHunks(t *testing.T) {
	oldLines := []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12"}
	newLines := []string{"1x", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12x"}
	oldData := []byte(strings.Join(oldLines, "\n") + "\n")
	newData := []byte(strings.Join(newLines, "\n") + "\n")
	got := string(diff.Unified("old", oldData, "new", newData))
	if count := strings.Count(got, "@@ "); count != 2 {
		t.Fatalf("got %d hunks, want 2:\n%s", count, got)
	}
}
