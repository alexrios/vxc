package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func golangciDir(t *testing.T, golangci string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range map[string]string{"go.mod": "module m\n\ngo 1.22\n", ".golangci.yml": golangci} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

const lossy = "version: \"2\"\nlinters:\n  default: none\n  enable: [gochecknoinits, musttag]\nformatters:\n  enable: [gofmt, swaggo]\nrun:\n  issues-exit-code: 7\n"

func TestMigratePrintsTheReport(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"migrate", "-v", golangciDir(t, lossy)}, strings.NewReader(""), &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	for _, want := range []string{"Migrated (2)\n  gochecknoinits -> no-init\n  musttag -> typed: musttag", "Unsupported: keep running the original linter for these", "  run.issues-exit-code:", "migrated  gofmt", "migrated  swaggo"} {
		if !strings.Contains(errOut.String(), want) {
			t.Errorf("stderr lacks %q:\n%s", want, errOut.String())
		}
	}
	if strings.Contains(errOut.String(), "  gofmt: formatter:") || strings.Contains(errOut.String(), "  swaggo: formatter:") {
		t.Errorf("gofmt and swaggo moved to fmt: must not be listed as an unsupported lint item:\n%s", errOut.String())
	}
}

func TestMigrateNeverSaysToDeleteAGolangciConfigItDoesNotCover(t *testing.T) {
	t.Chdir(golangciDir(t, lossy))
	var out, errOut bytes.Buffer
	if code := run([]string{"migrate", "-write"}, strings.NewReader(""), &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	if strings.Contains(errOut.String(), "can be deleted") || !strings.Contains(errOut.String(), "keep .golangci.yml and run golangci-lint for what vxc.yml does not carry: run.issues-exit-code") {
		t.Fatalf("stderr:\n%s", errOut.String())
	}
	clean := golangciDir(t, "version: \"2\"\nlinters:\n  default: none\n  enable: [gochecknoinits]\nformatters:\n  enable: [gofmt]\n")
	errOut.Reset()
	if code := run([]string{"migrate", "-write", clean}, strings.NewReader(""), &out, &errOut); code != 0 || !strings.Contains(errOut.String(), ".golangci.yml can be deleted") {
		t.Fatalf("a config migrated in full can be deleted: exit %d\n%s", code, errOut.String())
	}
}

func TestMigrateStrictFailsWhenCoverageWouldBeLost(t *testing.T) {
	dir := golangciDir(t, lossy)
	var out, errOut bytes.Buffer
	if code := run([]string{"migrate", "-strict", "-write", dir}, strings.NewReader(""), &out, &errOut); code != 3 || !strings.Contains(errOut.String(), "-strict: vxc.yml would not carry run.issues-exit-code; nothing written") {
		t.Fatalf("exit %d\n%s", code, errOut.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "vxc.yml")); err == nil {
		t.Fatal("-strict must write nothing when coverage would be lost")
	}
	only := golangciDir(t, "version: \"2\"\nlinters:\n  default: none\n  enable: [gochecknoinits]\nformatters:\n  enable: [swaggo]\n")
	errOut.Reset()
	if code := run([]string{"migrate", "-strict", "-v", only}, strings.NewReader(""), &out, &errOut); code != 0 || !strings.Contains(errOut.String(), "migrated  swaggo") || strings.Contains(errOut.String(), "does not carry: swaggo") {
		t.Fatalf("strict migration should carry swaggo: exit %d\n%s", code, errOut.String())
	}
	errOut.Reset()
	if code := run([]string{"migrate", "-strict", golangciDir(t, "version: \"2\"\nlinters:\n  default: none\n  enable: [gochecknoinits]\n")}, strings.NewReader(""), &out, &errOut); code != 0 {
		t.Fatalf("-strict passes a config migrated in full: exit %d\n%s", code, errOut.String())
	}
}

func TestMigrateWritesAReadableVxcYml(t *testing.T) {
	dir := golangciDir(t, "version: \"2\"\nlinters:\n  default: none\n  enable: [gochecknoinits]\n")
	var out, errOut bytes.Buffer
	if code := run([]string{"migrate", "-write", dir}, strings.NewReader(""), &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	st, err := os.Stat(filepath.Join(dir, "vxc.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm()&0o044 != 0o044 {
		t.Fatalf("vxc.yml mode %v, want 0644 before the umask: the file is meant to be committed", st.Mode())
	}
}

func TestMigrateSaysTheFormattersNeedVxcFmtCheck(t *testing.T) {
	t.Chdir(golangciDir(t, "version: \"2\"\nformatters:\n  enable: [gofumpt, goimports]\n"))
	var out, errOut bytes.Buffer
	if code := run([]string{"migrate"}, strings.NewReader(""), &out, &errOut); code != 0 || !strings.Contains(errOut.String(), "vxc fmt -check       check formatting in CI: vxc lint does not report unformatted files") {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	errOut.Reset()
	if code := run([]string{"migrate", "-v"}, strings.NewReader(""), &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	if !strings.Contains(errOut.String(), "Formatters in the fmt: section: gofumpt, goimports. vxc lint does not report unformatted files from vxc.yml: run `vxc fmt -check` in CI") {
		t.Fatalf("stderr:\n%s", errOut.String())
	}
}

func TestMigrateWritesGofmtWhenNoFormatterIsEnabled(t *testing.T) {
	for _, golangci := range []string{
		"version: \"2\"\nlinters:\n  default: none\n  enable: [gochecknoinits]\n",
		"version: \"2\"\nlinters:\n  default: none\n  enable: [gochecknoinits]\nformatters:\n  settings:\n    gofmt:\n      simplify: false\n",
		"version: \"2\"\nformatters:\n  settings:\n    gofmt:\n      simplify: true\n      rewrite-rules:\n        - pattern: 'interface{}'\n          replacement: 'any'\n",
		"linters:\n  disable-all: true\n  enable: [gochecknoinits]\n",
	} {
		dir := golangciDir(t, golangci)
		var out, errOut bytes.Buffer
		if code := run([]string{"migrate", "-write", dir}, strings.NewReader(""), &out, &errOut); code != 0 {
			t.Fatalf("exit %d: %s", code, errOut.String())
		}
		data, err := os.ReadFile(filepath.Join(dir, "vxc.yml"))
		if err != nil || !strings.Contains(string(data), "fmt:\n") || !strings.Contains(string(data), "- gofmt") {
			t.Fatalf("%q: golangci-lint fmt runs gofmt when no formatter is enabled, so vxc.yml needs it:\n%s", golangci, data)
		}
		if !strings.Contains(string(data), "simplify: false") || strings.Contains(string(data), "rewrite-rules") {
			t.Errorf("%q: golangci-lint fmt formats with go/format alone here, without -s or the gofmt settings:\n%s", golangci, data)
		}
		if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("package m\nfunc  F( ) {}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if code := run([]string{"fmt", "-config", filepath.Join(dir, "vxc.yml"), "-check", dir}, strings.NewReader(""), &out, &errOut); code != 1 {
			t.Fatalf("%q: vxc fmt -check must report the file gofmt rewrites, as golangci-lint fmt does: exit %d: %s", golangci, code, errOut.String())
		}
	}
}

func TestMigrateCountsAnUnsupportedSettingAsNotCarried(t *testing.T) {
	dir := golangciDir(t, "version: \"2\"\nlinters:\n  default: none\n  enable: [gochecknoinits]\nformatters:\n  enable: [gofmt]\nissues:\n  fix: true\n")
	var out, errOut bytes.Buffer
	if code := run([]string{"migrate", "-write", dir}, strings.NewReader(""), &out, &errOut); code != 0 || strings.Contains(errOut.String(), "can be deleted") || !strings.Contains(errOut.String(), "does not carry: issues.fix") {
		t.Fatalf("issues.fix is not carried, so the .golangci.yml must be kept: exit %d\n%s", code, errOut.String())
	}
	errOut.Reset()
	if code := run([]string{"migrate", "-strict", dir}, strings.NewReader(""), &out, &errOut); code != 3 || !strings.Contains(errOut.String(), "would not carry issues.fix") {
		t.Fatalf("-strict: exit %d\n%s", code, errOut.String())
	}
}

func TestMigrateStrictFailsWhenAnEmptyVxfmtConfigShadowsTheOnlyFormatter(t *testing.T) {
	dir := golangciDir(t, "version: \"2\"\nlinters:\n  default: none\nformatters:\n  enable: [swaggo]\n")
	if err := os.WriteFile(filepath.Join(dir, ".vxfmt.yml"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := run([]string{"migrate", "-strict", dir}, strings.NewReader(""), &out, &errOut); code != 3 || !strings.Contains(errOut.String(), "would not carry swaggo") {
		t.Fatalf("-strict: exit %d, want 3\n%s", code, errOut.String())
	}
	errOut.Reset()
	if code := run([]string{"migrate", dir}, strings.NewReader(""), &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "keep "+filepath.Join(dir, ".golangci.yml")) {
		t.Fatalf("nothing to migrate still says to keep the config: exit %d\n%s", code, errOut.String())
	}
}

func TestMigrateNamesEverySourceItRead(t *testing.T) {
	dir := golangciDir(t, "version: \"2\"\nlinters:\n  default: none\n  enable: [gochecknoinits, musttag]\n")
	if err := os.WriteFile(filepath.Join(dir, "staticcheck.conf"), []byte("checks = [\"all\"]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	var out, errOut bytes.Buffer
	if code := run([]string{"migrate", "."}, strings.NewReader(""), &out, &errOut); code != 0 || !strings.Contains(errOut.String(), "vxc migrate · .golangci.yml (golangci-lint v2 config), staticcheck.conf\n") || !strings.Contains(errOut.String(), "keep .golangci.yml, staticcheck.conf and run") {
		t.Fatalf("the verdict must name staticcheck.conf too: exit %d\n%s", code, errOut.String())
	}
}
