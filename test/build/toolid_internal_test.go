package build

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fakeTool(t *testing.T, dir, version string) (tool, log string) {
	t.Helper()
	log = filepath.Join(dir, "runs")
	tool = filepath.Join(dir, "compile")
	script := "#!/bin/sh\necho run >> '" + log + "'\necho 'compile version " + version + "'\n"
	if err := os.WriteFile(tool, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return tool, log
}

func runs(t *testing.T, log string) int {
	t.Helper()
	raw, _ := os.ReadFile(log)
	return strings.Count(string(raw), "run")
}

func TestAToolIDIsCachedUntilTheToolOrItsBuildEnvironmentChanges(t *testing.T) {
	dir := t.TempDir()
	cache := filepath.Join(dir, "toolid")
	tool, log := fakeTool(t, dir, "go1.99")
	env := []string{"PATH=" + os.Getenv("PATH"), "GOEXPERIMENT="}
	ask := func(env []string) string {
		out, err := cachedToolID(t.Context(), cache, tool, env)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(out))
	}
	if got := ask(env); got != "compile version go1.99" || runs(t, log) != 1 {
		t.Fatalf("first ask: %q after %d runs", got, runs(t, log))
	}
	if got := ask(env); got != "compile version go1.99" || runs(t, log) != 1 {
		t.Fatalf("second ask must come from the cache: %q after %d runs", got, runs(t, log))
	}
	ask([]string{"PATH=" + os.Getenv("PATH"), "GOEXPERIMENT=arenas"})
	if runs(t, log) != 2 {
		t.Fatalf("another GOEXPERIMENT must ask the tool again: %d runs", runs(t, log))
	}
	if err := os.Chtimes(tool, time.Now().Add(time.Hour), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	ask(env)
	if runs(t, log) != 3 {
		t.Fatalf("a tool with another modification time must be asked again: %d runs", runs(t, log))
	}
	tool, log = fakeTool(t, dir, "go1.100 with a longer name")
	if got := ask(env); got != "compile version go1.100 with a longer name" || runs(t, log) != 4 {
		t.Fatalf("a tool of another size must be asked again: %q after %d runs", got, runs(t, log))
	}
}

func TestAToolIDWithoutACacheDirectoryIsAskedEveryTime(t *testing.T) {
	dir := t.TempDir()
	tool, log := fakeTool(t, dir, "go1.99")
	for range 2 {
		if _, err := cachedToolID(t.Context(), "", tool, os.Environ()); err != nil {
			t.Fatal(err)
		}
	}
	if runs(t, log) != 2 {
		t.Fatalf("runs = %d, want 2", runs(t, log))
	}
}
