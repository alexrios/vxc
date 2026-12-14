package migrate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func migrateForbidigo(t *testing.T, version, forbid string) error {
	t.Helper()
	dir := t.TempDir()
	cfg := "version: \"" + version + "\"\nlinters:\n  enable: [forbidigo]\n  settings:\n    forbidigo:\n      forbid:\n" + forbid
	if version == "2" {
		cfg = strings.Replace(cfg, "  enable:", "  default: none\n  enable:", 1)
	}
	if err := os.WriteFile(filepath.Join(dir, ".golangci.yml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module m\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _, err := Golangci(dir, dir)
	return err
}

func TestForbidigoBareStringIsRefusedInV2(t *testing.T) {
	err := migrateForbidigo(t, "2", "        - pattern: '^a$'\n        - '^print.*$'\n")
	want := "'linters.settings.forbidigo.forbid[1]' expected a map, got 'string'"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("error %v, want %q", err, want)
	}
}

func TestForbidigoMapIsAcceptedInV2(t *testing.T) {
	if err := migrateForbidigo(t, "2", "        - pattern: '^print.*$'\n          msg: no\n"); err != nil {
		t.Fatal(err)
	}
}

func TestForbidigoV2ShapeUnderVersion1IsRefusedAsGolangciLintRunRefusesIt(t *testing.T) {
	err := migrateForbidigo(t, "1", "        - '^print.*$'\n")
	want := "'linters.settings.forbidigo.forbid[0]' expected a map, got 'string'"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("error %v, want %q", err, want)
	}
}

func TestForbidigoBareStringIsAcceptedInV1(t *testing.T) {
	dir := t.TempDir()
	cfg := "linters:\n  disable-all: true\n  enable: [forbidigo]\nlinters-settings:\n  forbidigo:\n    forbid:\n      - '^print.*$'\n"
	if err := os.WriteFile(filepath.Join(dir, ".golangci.yml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module m\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Golangci(dir, dir); err != nil {
		t.Fatal(err)
	}
}

func TestForbidigoV2DefaultsAnOmittedPatternToEmpty(t *testing.T) {
	_, cfg := migrated(t, "version: \"2\"\nlinters:\n  default: none\n  enable: [forbidigo]\n  settings:\n    forbidigo:\n      forbid: [{}, {msg: banned}]\n")
	entries := cfg.TypedOpts["forbidigo"]["forbid"].([]any)
	if len(entries) != 2 || entries[0].(map[string]any)["pattern"] != "" || entries[1].(map[string]any)["pattern"] != "" || entries[1].(map[string]any)["msg"] != "banned" {
		t.Fatalf("forbid = %#v", entries)
	}
}
