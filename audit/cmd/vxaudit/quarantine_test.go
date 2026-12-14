package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestQuarantineAddRunRemoveCycle(t *testing.T) {
	file := filepath.Join(t.TempDir(), ".vxaudit-quarantine.json")
	var out, errOut bytes.Buffer
	add := []string{"add", "-file", file, "-package", "ex/p", "-test", "TestA", "-owner", "team", "-reason", "flaky", "-expires", "2099-01-01"}
	if code := runQuarantine(add, &out, &errOut); code != 0 {
		t.Fatalf("add exit %d: %s", code, errOut.String())
	}
	out.Reset()
	if code := runQuarantine([]string{"run", "-file", file}, &out, &errOut); code != 0 {
		t.Fatalf("run exit %d: %s", code, errOut.String())
	}
	if got := strings.TrimSpace(out.String()); got != "^(TestA)$" {
		t.Fatalf("skip pattern = %q", got)
	}
	if code := runQuarantine([]string{"remove", "-file", file, "-test", "TestA"}, &out, &errOut); code != 0 {
		t.Fatalf("remove exit %d", code)
	}
	if code := runQuarantine([]string{"remove", "-file", file, "-test", "TestA"}, &out, &errOut); code != 1 {
		t.Fatalf("second remove exit %d, want 1", code)
	}
}

func TestQuarantineRunFailsOnExpiredEntry(t *testing.T) {
	file := filepath.Join(t.TempDir(), ".vxaudit-quarantine.json")
	var out, errOut bytes.Buffer
	add := []string{"add", "-file", file, "-package", "ex/p", "-test", "TestOld", "-owner", "team", "-reason", "flaky", "-expires", "2000-01-01"}
	if code := runQuarantine(add, &out, &errOut); code != 0 {
		t.Fatalf("add exit %d: %s", code, errOut.String())
	}
	out.Reset()
	if code := runQuarantine([]string{"run", "-file", file}, &out, &errOut); code != 1 {
		t.Fatalf("run exit %d, want 1 for expired entry", code)
	}
	if out.Len() != 0 || !strings.Contains(errOut.String(), "expired 2000-01-01") {
		t.Fatalf("stdout %q, stderr %q", out.String(), errOut.String())
	}
}

func TestQuarantineAddNeedsOwnerAndReason(t *testing.T) {
	file := filepath.Join(t.TempDir(), ".vxaudit-quarantine.json")
	var out, errOut bytes.Buffer
	if code := runQuarantine([]string{"add", "-file", file, "-test", "TestA", "-expires", "2099-01-01"}, &out, &errOut); code == 0 {
		t.Fatal("add without owner and reason must fail")
	}
}

func TestQuarantineUnknownVerb(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := runQuarantine([]string{"nuke"}, &out, &errOut); code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
}
