package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSelectRequiresSince(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := runSelect([]string{"-map", "map.json"}, &stdout, &stderr)
	if code != 2 || !strings.Contains(stderr.String(), "-since is required") {
		t.Fatalf("code %d, stderr %q", code, stderr.String())
	}
}

func TestSelectReportsMissingMap(t *testing.T) {
	var stdout, stderr bytes.Buffer
	missing := filepath.Join(t.TempDir(), "missing.json")
	code := runSelect([]string{"-map", missing, "-since", "HEAD"}, &stdout, &stderr)
	if code != 1 || !strings.Contains(stderr.String(), "read map") {
		t.Fatalf("code %d, stderr %q", code, stderr.String())
	}
}

func TestSelectObserveNeedsHistory(t *testing.T) {
	var out, errb bytes.Buffer
	if code := runSelect([]string{"-observe", "x.json"}, &out, &errb); code != 2 || !strings.Contains(errb.String(), "-history") {
		t.Fatalf("code %d, stderr %q", code, errb.String())
	}
}

func TestSelectObserveGatesOnlyNonQuarantinedFailures(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	writeSelectFile(t, "go.mod", "module example.com/h\n\ngo 1.22\n")
	writeSelectFile(t, "h.go", "package h\n")
	writeSelectFile(t, "h_test.go", "package h\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n")
	pass := `{"Action":"pass","Package":"example.com/h","Test":"TestA","Elapsed":0.1}` + "\n"
	fail := `{"Action":"fail","Package":"example.com/h","Test":"TestA","Elapsed":0.1}` + "\n" + `{"Action":"fail","Package":"example.com/h"}` + "\n"
	writeSelectFile(t, "pass.json", pass)
	writeSelectFile(t, "fail.json", fail)
	var out, errb bytes.Buffer
	if code := runSelect([]string{"-observe", "pass.json", "-history", "hist.json"}, &out, &errb); code != 0 {
		t.Fatalf("pass run code %d: %s", code, errb.String())
	}
	errb.Reset()
	if code := runSelect([]string{"-observe", "fail.json", "-history", "hist.json"}, &out, &errb); code != 0 || !strings.Contains(errb.String(), "QUARANTINED") {
		t.Fatalf("flaky failure code %d: %s", code, errb.String())
	}
	writeSelectFile(t, "bad.json", `{"Action":"fail","Package":"example.com/h","Test":"TestB"}`+"\n"+`{"Action":"fail","Package":"example.com/h"}`+"\n")
	errb.Reset()
	if code := runSelect([]string{"-observe", "bad.json", "-history", "hist.json"}, &out, &errb); code != 1 || !strings.Contains(errb.String(), "TestB") {
		t.Fatalf("real failure code %d: %s", code, errb.String())
	}
}

func writeSelectFile(t *testing.T, name, content string) {
	t.Helper()
	if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
