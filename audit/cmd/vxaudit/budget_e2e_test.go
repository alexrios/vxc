package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/audit/report"
)

func fixtureDir(t *testing.T, name string) string {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("..", "..", "internal", "mutate", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func loadPartial(t *testing.T, path string) report.Report {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var rep report.Report
	if err := json.Unmarshal(data, &rep); err != nil {
		t.Fatalf("report is not valid JSON: %v\n%s", err, data)
	}
	return rep
}

func TestTinyBudgetWritesAValidPartialReport(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	t.Setenv("GOWORK", "off")
	t.Chdir(fixtureDir(t, "sample"))
	out := filepath.Join(t.TempDir(), "report.json")
	var stdout, stderr bytes.Buffer
	args := []string{"-mutate", "-operators", "all", "-cache", "", "-j", "2", "-budget", "1ns", "-format", "json", "-o", out, "./..."}
	if code := run(args, &stdout, &stderr); code > 1 {
		t.Fatalf("exit = %d, stderr: %s", code, stderr.String())
	}
	rep := loadPartial(t, out)
	if !rep.Partial || rep.Mutation == nil || rep.Mutation.Budget == nil {
		t.Fatalf("report is not marked partial: %+v", rep.Mutation)
	}
	b := rep.Mutation.Budget
	if b.Planned == 0 || b.Skipped != b.Planned || b.Run != 0 || !b.Partial {
		t.Fatalf("budget = %+v", b)
	}
	if rep.Summary.MutationScore != 0 || rep.Summary.Killed != 0 {
		t.Fatalf("score must cover run mutants only: %+v", rep.Summary)
	}
}

func TestSigtermMidRunWritesAPartialReport(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the binary and a fixture module")
	}
	bin := filepath.Join(t.TempDir(), "vxaudit")
	build := exec.Command("go", "build", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	ready := filepath.Join(t.TempDir(), "ready")
	out := filepath.Join(t.TempDir(), "report.json")
	cmd := exec.Command(bin, "-mutate", "-cache", "", "-format", "json", "-o", out, "-setup", "touch "+ready+"; sleep 120", "./...")
	cmd.Dir = fixtureDir(t, "sample")
	cmd.Env = append(os.Environ(), "GOWORK=off")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(60 * time.Second)
	for {
		if _, err := os.Stat(ready); err == nil {
			break
		}
		if time.Now().After(deadline) {
			_ = cmd.Process.Kill()
			t.Fatalf("setup never started: %s", stderr.String())
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatalf("no exit after SIGTERM: %s", stderr.String())
	}
	rep := loadPartial(t, out)
	if !rep.Partial || rep.Mutation == nil || rep.Mutation.Budget == nil || !rep.Mutation.Budget.Partial {
		t.Fatalf("report is not partial: %s", stderr.String())
	}
}
