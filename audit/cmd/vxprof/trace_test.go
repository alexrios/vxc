package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/prof"
)

func TestTraceCommandWritesWindowsAsJSON(t *testing.T) {
	t.Setenv("GOWORK", "off")
	root, err := filepath.Abs(filepath.Join("..", "..", "internal", "prof", "testdata", "fixture"))
	if err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	code := runTrace(t.Context(), []string{"-C", root, "-format", "json", "-o", t.TempDir(), "./allocs"}, &out, &errb)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	var res prof.TraceResult
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("json: %v\n%s", err, out.String())
	}
	if len(res.Packages) != 1 || len(res.Packages[0].Missing) != 0 || len(res.Packages[0].Tests) == 0 {
		t.Fatalf("result = %+v", res)
	}
}

func TestTraceCommandPrettyNamesEveryTest(t *testing.T) {
	t.Setenv("GOWORK", "off")
	root, err := filepath.Abs(filepath.Join("..", "..", "internal", "prof", "testdata", "fixture"))
	if err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if code := runTrace(t.Context(), []string{"-C", root, "-o", t.TempDir(), "./allocs"}, &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	if !strings.Contains(out.String(), "TestAlloc4MiB") || !strings.Contains(out.String(), "trace.out") {
		t.Errorf("pretty output missing tests or trace file:\n%s", out.String())
	}
}

func TestTraceCommandRejectsUnknownFormat(t *testing.T) {
	var out, errb bytes.Buffer
	if code := runTrace(t.Context(), []string{"-format", "xml"}, &out, &errb); code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
}
