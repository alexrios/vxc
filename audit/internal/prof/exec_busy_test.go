package prof

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestExecRetriesWhileTheBinaryIsOpenForWriting(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "busy.test")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nexit 0\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	w, err := os.OpenFile(bin, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(60*time.Millisecond, func() { _ = w.Close() })
	res, err := Exec(t.Context(), RunSpec{Binary: bin, Dir: dir, Run: "^Test", Count: 1})
	if err != nil || !res.Passed {
		t.Fatalf("exec err %v passed %v output %q", err, res.Passed, res.Output)
	}
}
