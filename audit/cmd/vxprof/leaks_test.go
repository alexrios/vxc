package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/prof"
)

func TestLeaksCommandFlagsTheLeakyTestOnly(t *testing.T) {
	var out, errb bytes.Buffer
	code := runLeaks(context.Background(), []string{"-C", fixture(t), "./leaky"}, &out, &errb)
	if code != 1 {
		t.Fatalf("exit %d, want 1 on a leak: %s", code, errb.String())
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 13 {
		t.Fatalf("lines = %d, want 13:\n%s", len(lines), out.String())
	}
	for _, line := range lines {
		switch {
		case strings.Contains(line, "TestLeaksGoroutine"):
			if !strings.HasPrefix(line, "LEAK") || !strings.Contains(line, "goroutines 1") || !strings.Contains(line, "created at ") {
				t.Errorf("leaky line = %q", line)
			}
		case strings.Contains(line, "TestRetainsMegabyte"):
			if !strings.HasPrefix(line, "RETN") || !strings.Contains(line, "goroutines 0") {
				t.Errorf("retain line = %q", line)
			}
		case strings.Contains(line, "TestTable/case_1"):
			if !strings.HasPrefix(line, "LEAK") || !strings.Contains(line, "goroutines 1") {
				t.Errorf("subtest line = %q", line)
			}
		case strings.Contains(line, "TestTable/case_3"):
			if !strings.HasPrefix(line, "RETN") || !strings.Contains(line, "retained 1024 KiB") {
				t.Errorf("retaining subtest line = %q", line)
			}
		case strings.Contains(line, "TestTable/case_"):
			if !strings.HasPrefix(line, "ok") {
				t.Errorf("sibling line = %q", line)
			}
		case strings.Contains(line, "TestClean"):
			if !strings.HasPrefix(line, "ok") {
				t.Errorf("clean line = %q", line)
			}
		}
	}
}

func TestWriteLeaksMarksParallelAsApprox(t *testing.T) {
	var out bytes.Buffer
	writeLeaks(&out, []prof.Leak{{Package: "p", Name: "TestP", Approx: true}})
	if got := out.String(); !strings.Contains(got, "approx (parallel)") || !strings.HasPrefix(got, "ok") {
		t.Errorf("writeLeaks = %q", got)
	}
}

func TestLeaksExitIsZeroWhenNothingIsFlagged(t *testing.T) {
	if got := leaksExit([]prof.Leak{{Name: "TestA"}, {Name: "TestB"}}); got != 0 {
		t.Errorf("leaksExit clean = %d, want 0", got)
	}
	if got := leaksExit([]prof.Leak{{Name: "TestA"}, {Name: "TestB", Flagged: true}}); got != 1 {
		t.Errorf("leaksExit leaky = %d, want 1", got)
	}
}

func TestLeaksExitIsZeroForRetainedHeapOnly(t *testing.T) {
	ls := []prof.Leak{{Name: "TestHeap", RetainedBytes: 448 << 10, Retained: true}}
	if got := leaksExit(ls); got != 0 {
		t.Errorf("leaksExit retained only = %d, want 0", got)
	}
	var out strings.Builder
	writeLeaks(&out, ls)
	if !strings.HasPrefix(out.String(), "RETN") {
		t.Errorf("writeLeaks = %q, want RETN category", out.String())
	}
}
