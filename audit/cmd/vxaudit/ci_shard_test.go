package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/runhistory"
	"github.com/versatile-sh/vxc/audit/report"
)

func shardFixture(t *testing.T) string {
	t.Helper()
	dir := ciFixture(t)
	files := map[string]string{
		"b/b.go":      "package b\n\nfunc One() int { return 1 }\n",
		"b/b_test.go": "package b\n\nimport \"testing\"\n\nfunc TestOne(t *testing.T) {\n\tif One() != 1 {\n\t\tt.Fatal(\"one\")\n\t}\n}\n\nfunc TestBroken(t *testing.T) {\n\tt.Fatal(\"broken\")\n}\n",
		"c/c.go":      "package c\n\nfunc Two() int { return 2 }\n",
		"c/c_test.go": "package c\n\nimport \"testing\"\n\nfunc TestTwo(t *testing.T) {\n\tif Two() != 2 {\n\t\tt.Fatal(\"two\")\n\t}\n}\n",
	}
	for name, body := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func ciReportOf(t *testing.T, args ...string) *report.Report {
	t.Helper()
	out := filepath.Join(t.TempDir(), "r.json")
	var stdout, stderr bytes.Buffer
	base := []string{"ci", "-base", "HEAD", "-full", "-retries", "0", "-mutate=false", "-vet=false", "-cache", filepath.Join(t.TempDir(), "state"), "-emit", "json=" + out}
	run(append(base, args...), &stdout, &stderr)
	rep, err := report.Load(out)
	if err != nil {
		t.Fatalf("%v\nstderr:\n%s", err, stderr.String())
	}
	return rep
}

func outcomes(r *report.Report) []string {
	var out []string
	for _, p := range r.Run.Packages {
		for _, tc := range p.Tests {
			out = append(out, p.Path+"."+tc.Name+"="+tc.Status)
		}
	}
	slices.Sort(out)
	return out
}

func findingKeys(r *report.Report) []string {
	var out []string
	for _, f := range r.Findings {
		out = append(out, f.Rule+" "+f.Test+" "+f.Message)
	}
	slices.Sort(out)
	return out
}

func TestCIShardsMergeToExactlyTheUnshardedRun(t *testing.T) {
	dir := shardFixture(t)
	t.Chdir(dir)
	hist := runhistory.New()
	hist.Add("example.com/fx/a", "TestAdd", "h", 1, 0, 900)
	hist.Add("example.com/fx/b", "TestOne", "h", 1, 0, 100)
	histPath := filepath.Join(t.TempDir(), "history.json")
	if err := runhistory.Save(histPath, hist); err != nil {
		t.Fatal(err)
	}
	full := ciReportOf(t)
	for _, count := range []int{2, 3} {
		var paths []string
		for i := 1; i <= count; i++ {
			rep := ciReportOf(t, "-shard", strconv.Itoa(i)+"/"+strconv.Itoa(count), "-shard-history", histPath)
			p := filepath.Join(t.TempDir(), "s.json")
			data, _ := json.Marshal(rep)
			if err := os.WriteFile(p, data, 0o644); err != nil {
				t.Fatal(err)
			}
			paths = append(paths, p)
		}
		merged, err := mergeFiles(mergeOptions{inputs: paths})
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(outcomes(merged), outcomes(full)) {
			t.Errorf("%d shards: outcomes %v, want %v", count, outcomes(merged), outcomes(full))
		}
		if !slices.Equal(findingKeys(merged), findingKeys(full)) {
			t.Errorf("%d shards: findings %v, want %v", count, findingKeys(merged), findingKeys(full))
		}
		if merged.Shard != nil {
			t.Errorf("%d shards: merged report still carries a shard marker", count)
		}
	}
	if len(outcomes(full)) != 4 {
		t.Fatalf("fixture ran %v, want 4 tests", outcomes(full))
	}
}

func TestCIShardsSplitTheMutantsOfTheChangedPackages(t *testing.T) {
	dir := ciFixture(t)
	for name, body := range map[string]string{
		"b/b.go":      "package b\n\nfunc One() int { return 1 }\n",
		"b/b_test.go": "package b\n\nimport \"testing\"\n\nfunc TestOne(t *testing.T) {\n\tif One() != 1 {\n\t\tt.Fatal(\"one\")\n\t}\n}\n",
	} {
		if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"add", "-A"}, {"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "more"}} {
		if out, err := execGit(t, dir, args...); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
	}
	for name, body := range map[string]string{
		"a/a.go": "package a\n\nfunc Add(x, y int) int { return y + x }\n",
		"b/b.go": "package b\n\nfunc One() int { return 2 - 1 }\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	mutants := func(r *report.Report) []string {
		var out []string
		if r.Mutation != nil {
			for _, m := range r.Mutation.Mutants {
				out = append(out, m.Package+" "+m.File+":"+strconv.Itoa(m.Line)+" "+m.Operator+" "+string(m.Status))
			}
		}
		slices.Sort(out)
		return out
	}
	full := ciMutReport(t)
	var paths []string
	for i := 1; i <= 2; i++ {
		rep := ciMutReport(t, "-shard", strconv.Itoa(i)+"/2")
		p := filepath.Join(t.TempDir(), "s.json")
		data, _ := json.Marshal(rep)
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, p)
	}
	merged, err := mergeFiles(mergeOptions{inputs: paths})
	if err != nil {
		t.Fatal(err)
	}
	if len(mutants(full)) == 0 {
		t.Fatal("unsharded run produced no mutants")
	}
	if !slices.Equal(mutants(merged), mutants(full)) {
		t.Errorf("merged mutants %v, want %v", mutants(merged), mutants(full))
	}
}

func ciMutReport(t *testing.T, extra ...string) *report.Report {
	t.Helper()
	out := filepath.Join(t.TempDir(), "r.json")
	var stdout, stderr bytes.Buffer
	args := append([]string{"ci", "-base", "HEAD", "-retries", "0", "-vet=false", "-fast=false", "-cache", filepath.Join(t.TempDir(), "state"), "-emit", "json=" + out}, extra...)
	run(args, &stdout, &stderr)
	rep, err := report.Load(out)
	if err != nil {
		t.Fatalf("%v\nstderr:\n%s", err, stderr.String())
	}
	return rep
}

func execGit(t *testing.T, dir string, args ...string) ([]byte, error) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	return cmd.CombinedOutput()
}

func writeJSON(t *testing.T, rep *report.Report) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "s.json")
	data, _ := json.Marshal(rep)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestMergedShardsFailLikeTheUnshardedRunWhenATestFails(t *testing.T) {
	dir := shardFixture(t)
	t.Chdir(dir)
	var paths []string
	for i := 1; i <= 2; i++ {
		paths = append(paths, writeJSON(t, ciReportOf(t, "-shard", strconv.Itoa(i)+"/2")))
	}
	var stdout, stderr bytes.Buffer
	if code := run(append([]string{"merge", "-format", "json"}, paths...), &stdout, &stderr); code != 1 {
		t.Fatalf("exit %d, want 1 for a failing test\nstderr:\n%s", code, stderr.String())
	}
	if !bytes.Contains(stderr.Bytes(), []byte("1 tests failed")) {
		t.Errorf("gate reasons lack the failed test:\n%s", stderr.String())
	}
}

func TestMergedShardsApplyFailUnderLikeTheUnshardedRun(t *testing.T) {
	dir := ciFixture(t)
	weak := "package a\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tAdd(1, 2)\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "a", "a_test.go"), []byte(weak), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := execGit(t, dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-qam", "weak"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if err := os.WriteFile(filepath.Join(dir, "a", "a.go"), []byte("package a\n\nfunc Add(x, y int) int { return y + x }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	var stdout, stderr bytes.Buffer
	plain := run([]string{"ci", "-base", "HEAD", "-retries", "0", "-vet=false", "-fast=false", "-fail-under", "1", "-cache", filepath.Join(t.TempDir(), "state"), "-format", "json"}, &stdout, &stderr)
	var paths []string
	for i := 1; i <= 2; i++ {
		paths = append(paths, writeJSON(t, ciMutReport(t, "-shard", strconv.Itoa(i)+"/2")))
	}
	stdout.Reset()
	merged := run(append([]string{"merge", "-fail-under", "1", "-format", "json"}, paths...), &stdout, &stderr)
	if plain != 1 || merged != plain {
		t.Fatalf("unsharded exit %d, merged exit %d, want both 1\nstderr:\n%s", plain, merged, stderr.String())
	}
}

func TestMergeRecordsTheTestTimesForTheNextShardSplit(t *testing.T) {
	dir := shardFixture(t)
	t.Chdir(dir)
	var paths []string
	for i := 1; i <= 2; i++ {
		paths = append(paths, writeJSON(t, ciReportOf(t, "-shard", strconv.Itoa(i)+"/2")))
	}
	hist := filepath.Join(t.TempDir(), "history.json")
	var stdout, stderr bytes.Buffer
	run(append([]string{"merge", "-history", hist, "-format", "json"}, paths...), &stdout, &stderr)
	store, err := runhistory.Load(hist)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"example.com/fx/a#TestAdd", "example.com/fx/b#TestOne", "example.com/fx/b#TestBroken", "example.com/fx/c#TestTwo"} {
		if store.Tests[key] == nil {
			t.Errorf("history lacks %s: %v", key, len(store.Tests))
		}
	}
}
