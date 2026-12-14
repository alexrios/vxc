package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func ciPanicFixture(t *testing.T) string {
	t.Helper()
	dir := ciFixture(t)
	test := "package a\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestMain(m *testing.M) {\n\tif _, err := os.Stat(\"seen\"); err != nil {\n\t\tos.WriteFile(\"seen\", nil, 0o644)\n\t\tpanic(\"first attempt\")\n\t}\n\tos.Exit(m.Run())\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "a", "once_test.go"), []byte(test), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestCIReportsAPanicOnceAsFlakyWithItsCause(t *testing.T) {
	dir := ciPanicFixture(t)
	t.Chdir(dir)
	var stdout, stderr bytes.Buffer
	code := run([]string{"ci", "-base", "HEAD", "-full", "-fast=false", "-cache", filepath.Join(t.TempDir(), "state"), "-mutate=false", "-format", "json"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d, want a pass that reports the flaky package\nstdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{`"flaky_cause": "panic"`, `"VXA401"`, `"flaky-package"`} {
		if !strings.Contains(out, want) {
			t.Errorf("report lacks %s:\n%s", want, out)
		}
	}
}

func TestCIFastPathDecisionComesFromFastJSON(t *testing.T) {
	cases := []struct {
		name string
		fast string
		want bool
	}{
		{"saving below the pipeline cost", `{"full_ms":1000,"plan_ms":300,"build_overhead_ms":300,"skipped_fraction":0.9}`, true},
		{"saving above the pipeline cost", `{"full_ms":10000,"plan_ms":300,"build_overhead_ms":300,"skipped_fraction":0.9}`, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := ciFixture(t)
			t.Chdir(dir)
			if err := os.WriteFile(filepath.Join(dir, "a", "a.go"), []byte("package a\n\nfunc Add(x, y int) int { return y + x }\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			state := filepath.Join(t.TempDir(), "state")
			if err := os.MkdirAll(state, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(state, "fast.json"), []byte(c.fast), 0o644); err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			if code := run([]string{"ci", "-base", "HEAD", "-cache", state, "-mutate=false", "-format", "json"}, &stdout, &stderr); code != 0 {
				t.Fatalf("exit %d\n%s", code, stderr.String())
			}
			if got := strings.Contains(stdout.String(), "does not exceed 2x the pipeline cost"); got != c.want {
				t.Fatalf("fast = %v, want %v\n%s", got, c.want, stdout.String())
			}
		})
	}
}

type commentServer struct {
	mu       sync.Mutex
	comments []map[string]any
	posts    int
	patches  int
}

func (s *commentServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch r.Method {
	case http.MethodGet:
		_ = json.NewEncoder(w).Encode(s.comments)
	case http.MethodPost, http.MethodPatch:
		body, _ := io.ReadAll(r.Body)
		var in map[string]any
		_ = json.Unmarshal(body, &in)
		if r.Method == http.MethodPost {
			s.posts++
			s.comments = append(s.comments, map[string]any{"id": 9, "body": in["body"]})
		} else {
			s.patches++
			s.comments[0]["body"] = in["body"]
		}
		_ = json.NewEncoder(w).Encode(s.comments[0])
	}
}

func TestCICommentTwiceLeavesOneIdenticalComment(t *testing.T) {
	srv := &commentServer{}
	ts := httptest.NewServer(srv)
	defer ts.Close()
	t.Setenv("GITHUB_TOKEN", "tok")
	report := filepath.Join(t.TempDir(), "report.md")
	if err := os.WriteFile(report, []byte("## vxaudit ci\n\n1 tests in 1 packages, 0 failed, 1 flaky\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var bodies []string
	for range 2 {
		var stdout, stderr bytes.Buffer
		if code := run([]string{"ci-comment", "-repo", "o/r", "-pr", "5", "-file", report, "-api", ts.URL}, &stdout, &stderr); code != 0 {
			t.Fatalf("exit %d\n%s", code, stderr.String())
		}
		bodies = append(bodies, srv.comments[0]["body"].(string))
	}
	if len(srv.comments) != 1 || srv.posts != 1 || srv.patches != 1 {
		t.Fatalf("comments=%d posts=%d patches=%d, want 1, 1, 1", len(srv.comments), srv.posts, srv.patches)
	}
	if bodies[0] != bodies[1] || !strings.HasPrefix(bodies[1], "<!-- vxaudit-ci -->") {
		t.Fatalf("bodies differ or lack the marker:\n%q\n%q", bodies[0], bodies[1])
	}
}
