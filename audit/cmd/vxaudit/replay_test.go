package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestRunReplayRejectsBadFlags(t *testing.T) {
	var stderr bytes.Buffer
	if code := runReplay([]string{"-commits", "many"}, &bytes.Buffer{}, &stderr); code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
}

func TestRunReplayFailsOutsideRepositoryAndWritesNothing(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "replay.json")
	var stderr bytes.Buffer
	code := runReplay([]string{"-repo", dir, "-o", out}, &bytes.Buffer{}, &stderr)
	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("output written for a failed replay: %v", err)
	}
}
