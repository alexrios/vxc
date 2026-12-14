package main

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	osexec "os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/prof"
)

func copyTree(t *testing.T, src string) string {
	t.Helper()
	dst := t.TempDir()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return dst
}

func pgoExec(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := runPGO(context.Background(), args, &out, &errb)
	return code, out.String(), errb.String()
}

func commitTree(t *testing.T, root string) {
	t.Helper()
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}, {"-c", "user.email=t@example.com", "-c", "user.name=t", "commit", "-qm", "fixture"}} {
		cmd := osexec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
}

func TestPGOVerifyBuildsWithTheProfileWithoutWriting(t *testing.T) {
	root := copyTree(t, fixture(t))
	code, out, errs := pgoExec(t, "-C", root, "-main", "pgomain", "-run", "HotPath", "-verify", "./pgomain")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	if !strings.Contains(out, "size: 0 -> ") || !strings.Contains(out, "top 10 functions") {
		t.Errorf("profile not reported: out = %q", out)
	}
	if !strings.Contains(out, "binary: ") {
		t.Errorf("-verify did not build with the profile: out = %q", out)
	}
	if _, err := os.Stat(filepath.Join(root, "pgomain", "default.pgo")); !os.IsNotExist(err) {
		t.Errorf("default.pgo written without -write: %v", err)
	}
}

func TestPGODefaultPrintsDiffAndLeavesNoFile(t *testing.T) {
	root := copyTree(t, fixture(t))
	code, out, errs := pgoExec(t, "-C", root, "-main", "pgomain", "./pgomain")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	if !strings.Contains(out, "size: 0 -> ") || !strings.Contains(out, "top 10 functions") {
		t.Errorf("out = %q", out)
	}
	if _, err := os.Stat(filepath.Join(root, "pgomain", "default.pgo")); !os.IsNotExist(err) {
		t.Errorf("default.pgo written without -write: %v", err)
	}
}

func TestPGORejectsFilterMatchingNoTest(t *testing.T) {
	root := copyTree(t, fixture(t))
	if code, _, _ := pgoExec(t, "-C", root, "-main", "pgomain", "-run", "NoSuchTest", "./pgomain"); code != 2 {
		t.Errorf("exit %d, want 2", code)
	}
}

func TestPGOWriteRefusesWithoutAMeasuredGain(t *testing.T) {
	root := copyTree(t, fixture(t))
	test := filepath.Join(root, "pgomain", "main_test.go")
	data, err := os.ReadFile(test)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(test, data[:strings.Index(string(data), "func BenchmarkHotPath")], 0o644); err != nil {
		t.Fatal(err)
	}
	commitTree(t, root)
	code, _, errs := pgoExec(t, "-C", root, "-main", "pgomain", "-write", "./pgomain")
	if code == 0 || !strings.Contains(errs, "refusing to write default.pgo") {
		t.Fatalf("exit %d, stderr %q, want a refusal", code, errs)
	}
	if _, err := os.Stat(filepath.Join(root, "pgomain", "default.pgo")); !os.IsNotExist(err) {
		t.Errorf("default.pgo written despite the refusal: %v", err)
	}
}

func TestPGOOutputWritesTheProfileWithoutTheBenchmarkGate(t *testing.T) {
	root := copyTree(t, fixture(t))
	out := filepath.Join(t.TempDir(), "merged.pgo")
	code, stdout, errs := pgoExec(t, "-C", root, "-main", "pgomain", "-o", out, "./pgomain")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	info, err := os.Stat(out)
	if err != nil || info.Size() == 0 {
		t.Fatalf("profile not written to -o: %v", err)
	}
	if !strings.Contains(stdout, "wrote "+out) {
		t.Errorf("stdout = %q", stdout)
	}
	if _, err := os.Stat(filepath.Join(root, "pgomain", "default.pgo")); !os.IsNotExist(err) {
		t.Errorf("-o must not install default.pgo: %v", err)
	}
}

func injectPairs(t *testing.T, pairs []prof.BenchPair) {
	t.Helper()
	runPairedBenchmarks = func(context.Context, prof.BenchOptions) ([]prof.BenchPair, []prof.BenchResult, error) {
		return pairs, nil, nil
	}
	t.Cleanup(func() { runPairedBenchmarks = prof.RunPairedBenchmarks })
}

func benchPair(id string, n int, head func(i int, base float64) float64) prof.BenchPair {
	p := prof.BenchPair{ID: id}
	for i := range n {
		base := 1000 + float64(i%5)
		p.BaseNs = append(p.BaseNs, base)
		p.HeadNs = append(p.HeadNs, head(i, base))
		p.BaseAllocs, p.HeadAllocs = append(p.BaseAllocs, 1), append(p.HeadAllocs, 1)
		p.BaseBytes, p.HeadBytes = append(p.BaseBytes, 8), append(p.HeadBytes, 8)
	}
	return p
}

func pgoWriteWith(t *testing.T, pairs []prof.BenchPair) (int, string, string, string) {
	t.Helper()
	injectPairs(t, pairs)
	root := copyTree(t, fixture(t))
	commitTree(t, root)
	code, out, errs := pgoExec(t, "-C", root, "-main", "pgomain", "-run", "HotPath", "-write", "./pgomain")
	return code, out, errs, filepath.Join(root, "pgomain", "default.pgo")
}

func TestPGOWriteAcceptsASignificantMeasuredGain(t *testing.T) {
	code, out, errs, target := pgoWriteWith(t, []prof.BenchPair{benchPair("BenchmarkHotPath", 30, func(i int, base float64) float64 { return base * 0.8 })})
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	if !strings.Contains(out, "1 significantly faster") {
		t.Errorf("out = %q", out)
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("default.pgo not written after an accepted gate: %v", err)
	}
}

func TestPGOWriteRefusesWhenOnlyNoiseNoSignificantChange(t *testing.T) {
	noisy := func(i int, base float64) float64 {
		if i%2 == 0 {
			return base * 1.3
		}
		return base * 0.7
	}
	code, _, errs, target := pgoWriteWith(t, []prof.BenchPair{benchPair("BenchmarkHotPath", 30, noisy)})
	if code == 0 || !strings.Contains(errs, "no benchmark is significantly faster") {
		t.Fatalf("exit %d, stderr %q, want a refusal for no measured gain", code, errs)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Errorf("default.pgo written despite the refusal: %v", err)
	}
}

func TestPGOWriteRefusesWhenTheGeomeanOfAllBenchmarksIsSignificantlySlower(t *testing.T) {
	pairs := []prof.BenchPair{benchPair("BenchmarkHotPath", 30, func(i int, base float64) float64 { return base * 0.97 })}
	for k := range 7 {
		pairs = append(pairs, benchPair("BenchmarkCold"+strconv.Itoa(k), 30, func(i int, base float64) float64 { return base * (1.2 + 0.05*float64(k)) }))
	}
	code, out, errs, target := pgoWriteWith(t, pairs)
	if code == 0 || !strings.Contains(errs, "significantly slower overall") {
		t.Fatalf("exit %d, stderr %q, out %q, want a refusal for the overall slowdown", code, errs, out)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Errorf("default.pgo written despite the refusal: %v", err)
	}
}
