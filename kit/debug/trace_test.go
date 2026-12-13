package debug

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestTakeTraceRemovesEveryFormAndKeepsTheOtherArguments(t *testing.T) {
	for _, tc := range []struct {
		args []string
		rest []string
		path string
	}{
		{[]string{"-l", "."}, []string{"-l", "."}, ""},
		{[]string{"-trace", "t.json", "-l", "."}, []string{"-l", "."}, "t.json"},
		{[]string{"--trace=t.json", "."}, []string{"."}, "t.json"},
		{[]string{"-rules", "none", "--trace", "t.json"}, []string{"-rules", "none"}, "t.json"},
		{[]string{"-tracex", "a", "trace"}, []string{"-tracex", "a", "trace"}, ""},
	} {
		rest, path := TakeTrace(tc.args)
		if !slices.Equal(rest, tc.rest) || path != tc.path {
			t.Errorf("TakeTrace(%v) = %v, %q; want %v, %q", tc.args, rest, path, tc.rest, tc.path)
		}
	}
}

func TestTraceWritesTheSpansOfTheRunAsAReport(t *testing.T) {
	span := NewSpan("test.trace")
	path := filepath.Join(t.TempDir(), "trace.json")
	stop := Trace(path, os.Stderr)
	span.Start()()
	stop()
	if Enabled() {
		t.Fatal("recording stayed on after the trace stopped")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var r Report
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	if r.Schema != ReportSchema || !slices.ContainsFunc(r.Spans, func(s SpanRow) bool { return s.Name == "test.trace" && s.Count == 1 }) {
		t.Fatalf("report %+v", r)
	}
	if Trace("", os.Stderr) == nil {
		t.Fatal("no stop function for an empty path")
	}
}
