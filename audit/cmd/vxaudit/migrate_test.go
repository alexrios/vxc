package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func migrateRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	mk := "mutate:\n\tgremlins unleash --tags x --threshold-efficacy 80 ./pkg\n"
	if err := os.WriteFile(filepath.Join(dir, "Makefile"), []byte(mk), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestMigrateDryRunPrintsJSONCI(t *testing.T) {
	dir := migrateRepo(t)
	var out, errOut bytes.Buffer
	args := []string{"migrate", "-dry-run", "-ci", "-json", "-home", t.TempDir(), dir}
	if code := run(args, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	var res struct {
		Gaps []struct{ Peer, Setting, Reason string }
		CI   []struct{ After string }
	}
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out.String())
	}
	if len(res.CI) != 1 || !strings.HasPrefix(res.CI[0].After, "\tvxaudit -mutate") {
		t.Fatalf("result = %+v", res)
	}
	got, err := os.ReadFile(filepath.Join(dir, "Makefile"))
	if err != nil || !strings.Contains(string(got), "gremlins unleash") {
		t.Fatalf("dry run changed the Makefile: %s %v", got, err)
	}
}

func TestMigrateRewritesCILineAndRejectsBadFlags(t *testing.T) {
	dir := migrateRepo(t)
	var out, errOut bytes.Buffer
	if code := run([]string{"migrate", "-ci", "-from", "gremlins", "-home", t.TempDir(), dir}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	got, err := os.ReadFile(filepath.Join(dir, "Makefile"))
	if err != nil || strings.Contains(string(got), "gremlins") || !strings.Contains(string(got), "-fail-under 0.8") {
		t.Fatalf("Makefile = %s %v", got, err)
	}
	if code := run([]string{"migrate", "-from", "nope", dir}, &out, &errOut); code != 2 {
		t.Fatalf("bad -from exit %d", code)
	}
}
