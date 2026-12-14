package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestTUIFallsBackToPrettyWhenNotTerminal(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"tui", compareFixture("after.json")}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d; stderr: %s", code, stderr.String())
	}
	out := stdout.String()
	if !strings.HasPrefix(out, "vxaudit") {
		t.Fatalf("expected the pretty report, got: %s", out)
	}
	if strings.Contains(out, "\x1b") {
		t.Fatal("fallback output must hold no escape codes")
	}
}

func TestTUIRequiresOneReport(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"tui"}, &stdout, &stderr); code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
}
