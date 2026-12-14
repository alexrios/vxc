package typed_test

import (
	"bytes"
	"debug/buildinfo"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/lint/coverage"
)

func inlineFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "go.mod"), "module example.com/m\n\ngo 1.13\n")
	writeFile(t, filepath.Join(dir, "a.go"), "package m\n\nimport \"io/ioutil\"\n\nfunc Read() ([]byte, error) { return ioutil.ReadFile(\"x\") }\n")
	writeFile(t, filepath.Join(dir, "b.go"), "//go:build go1.22\n\npackage m\n\nimport \"io/ioutil\"\n\nfunc Tagged() ([]byte, error) { return ioutil.ReadFile(\"y\") }\n")
	return dir
}

func vxlintRefusals(t *testing.T, dir string) []string {
	t.Helper()
	var got []string
	for _, f := range lint(t, dir, nil, nil, "v1", "inline").findings {
		got = append(got, f[strings.Index(f, "cannot"):])
	}
	slices.Sort(got)
	return got
}

func toolchainGoVersion(dir string) (string, error) {
	cmd := exec.Command("go", "env", "GOVERSION")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("go env GOVERSION: %w", err)
	}
	for part := range strings.FieldsSeq(string(out)) {
		if strings.HasPrefix(part, "go1.") {
			return part, nil
		}
	}
	return "", fmt.Errorf("go env GOVERSION = %q, not a release", out)
}

func TestInlineRefusesAStdlibCallIntoAFileOlderThanTheStdlib(t *testing.T) {
	dir := inlineFixture(t)
	stdlib, err := toolchainGoVersion(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"cannot inline call to ioutil.ReadFile (declared using " + stdlib + ") into a file using go1.13",
		"cannot inline call to ioutil.ReadFile (declared using " + stdlib + ") into a file using go1.22",
	}
	if got := vxlintRefusals(t, dir); !slices.Equal(got, want) {
		t.Fatalf("findings = %q, want golangci-lint 2.15.0's refusals, the standard library at the Go of the toolchain and each file at its own version: %q", got, want)
	}
}

func TestInlineAgreesWithAGolangciLintBuiltWithTheSameToolchain(t *testing.T) {
	inv, err := coverage.Load()
	if err != nil {
		t.Fatal(err)
	}
	bin, err := exec.LookPath("golangci-lint")
	if err != nil || testing.Short() {
		t.Skip("golangci-lint is not installed")
	}
	out, err := exec.Command(bin, "--version").Output()
	if err != nil || !strings.Contains(string(out), strings.TrimPrefix(inv.Peer, "golangci-lint ")) {
		if os.Getenv("VX_SKIP_PEER_VERSION") != "" {
			t.Skipf("the golangci-lint on PATH is not %s", inv.Peer)
		}
		t.Fatalf("the golangci-lint on PATH is not %s: run through mise, or set VX_SKIP_PEER_VERSION=1", inv.Peer)
	}
	info, err := buildinfo.ReadFile(bin)
	if err != nil {
		t.Fatal(err)
	}
	dir := inlineFixture(t)
	t.Setenv("GOTOOLCHAIN", info.GoVersion)
	t.Setenv("GOFLAGS", "")
	t.Setenv("GOLANGCI_LINT_CACHE", filepath.Join(t.TempDir(), "golangci"))
	if v, err := toolchainGoVersion(dir); err != nil || v != info.GoVersion {
		if os.Getenv("VX_SKIP_PEER_VERSION") != "" {
			t.Skipf("toolchain %s, the one that built %s, is not available: %q, %v", info.GoVersion, inv.Peer, v, err)
		}
		t.Fatalf("toolchain %s, the one that built %s, is not available: %q, %v; set VX_SKIP_PEER_VERSION=1 to skip", info.GoVersion, inv.Peer, v, err)
	}
	writeFile(t, filepath.Join(dir, ".golangci.yml"), "version: \"2\"\nlinters:\n  default: none\n  enable: [govet]\n  settings:\n    govet:\n      disable-all: true\n      enable: [inline]\n")
	cmd := exec.Command(bin, "run", "--allow-parallel-runners", "--output.json.path=stdout", "--output.text.path=", "--show-stats=false", "./...")
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	report, err := cmd.Output()
	if len(report) == 0 {
		t.Fatalf("golangci-lint run: %v: %s", err, stderr.String())
	}
	var parsed struct{ Issues []struct{ Text string } }
	if err := json.Unmarshal(report, &parsed); err != nil {
		t.Fatalf("golangci-lint report %q: %v", report, err)
	}
	var want []string
	for _, i := range parsed.Issues {
		if k := strings.Index(i.Text, "cannot"); k >= 0 {
			want = append(want, i.Text[k:])
		}
	}
	slices.Sort(want)
	if len(want) == 0 {
		t.Fatalf("golangci-lint built with %s reported no inline refusal: %s", info.GoVersion, report)
	}
	if got := vxlintRefusals(t, dir); !slices.Equal(got, want) {
		t.Fatalf("vxlint under toolchain %s = %q, golangci-lint 2.15.0 built with %s = %q", info.GoVersion, got, info.GoVersion, want)
	}
}
