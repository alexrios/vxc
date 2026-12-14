package optionparity

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPlaceholderHidesTheRecordersWorkFolder(t *testing.T) {
	t.Parallel()
	real := filepath.Join(t.TempDir(), "m")
	if err := os.Mkdir(real, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	out := "error: " + link + "/_rules/bad.go:8\nerror: " + real + "/_rules/bad.go:8\n"
	if got, want := placeholder(out, link), "error: <dir>/_rules/bad.go:8\nerror: <dir>/_rules/bad.go:8\n"; got != want {
		t.Fatalf("placeholder(%q) = %q, want %q", out, got, want)
	}
}
