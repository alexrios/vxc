package app_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func logGoCalls(t *testing.T) string {
	t.Helper()
	real, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	shim := t.TempDir()
	logPath := filepath.Join(shim, "go.log")
	script := "#!/bin/sh\necho \"$1 gc=$GOGC lim=$GOMEMLIMIT\" >> '" + logPath + "'\nexec '" + real + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(shim, "go"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", shim+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	return logPath
}

func readGoCalls(t *testing.T, logPath string) []string {
	t.Helper()
	raw, err := os.ReadFile(logPath)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(logPath); err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(raw)), "\n")
}

func withoutEnvCalls(calls []string) []string {
	return slices.DeleteFunc(slices.Clone(calls), func(c string) bool { return strings.HasPrefix(c, "env ") })
}

func onlyTestBuild(t *testing.T, calls []string) {
	t.Helper()
	if len(calls) != 1 || calls[0] != "test gc= lim=" {
		t.Fatalf("go ran as %q, want one go test -c that leaves GOGC and GOMEMLIMIT alone", calls)
	}
}

func TestWarmGoBuildRunStartsOnlyOneGoCommand(t *testing.T) {
	logPath := logGoCalls(t)
	t.Setenv("GOGC", "")
	_ = os.Unsetenv("GOGC")
	_ = os.Unsetenv("GOMEMLIMIT")
	dir := coverRepo(t, coverModule)
	args := []string{"-all", "-build", "go", "-vet", "off", "-cache", t.TempDir(), "./...", "--", "-count=1"}
	if code, out, errOut := run(t, dir, args...); code != 0 {
		t.Fatalf("first run: code %d out %q err %q", code, out, errOut)
	}
	onlyTestBuild(t, withoutEnvCalls(readGoCalls(t, logPath)))
	t.Setenv("VXTEST_BINARY_CACHE", t.TempDir())
	if code, out, errOut := run(t, dir, args...); code != 0 {
		t.Fatalf("second run: code %d out %q err %q", code, out, errOut)
	}
	onlyTestBuild(t, readGoCalls(t, logPath))
}

func TestKeptBinariesStartNoGoBuild(t *testing.T) {
	logPath := logGoCalls(t)
	dir := coverRepo(t, coverModule)
	args := []string{"-all", "-build", "go", "-vet", "off", "-cache", t.TempDir(), "./...", "--", "-count=1"}
	if code, out, errOut := run(t, dir, args...); code != 0 {
		t.Fatalf("first run: code %d out %q err %q", code, out, errOut)
	}
	readGoCalls(t, logPath)
	if code, out, errOut := run(t, dir, args...); code != 0 {
		t.Fatalf("second run: code %d out %q err %q", code, out, errOut)
	}
	if got := readGoCalls(t, logPath); len(got) > 0 {
		t.Fatalf("a run with every test binary kept started go %q, want none", got)
	}
}
