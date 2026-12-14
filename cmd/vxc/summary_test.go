package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	installedGolangci = func(context.Context) string { return "" }
	os.Exit(m.Run())
}

func withInstalledGolangci(t *testing.T, version string) {
	t.Helper()
	prev := installedGolangci
	installedGolangci = func(context.Context) string { return version }
	t.Cleanup(func() { installedGolangci = prev })
}

func TestMigrateSummarySaysWhichGolangciLintItMatches(t *testing.T) {
	const clean = "version: \"2\"\nlinters:\n  default: none\n  enable: [gochecknoinits]\nformatters:\n  enable: [gofmt]\n"
	for _, c := range []struct{ installed, want, not string }{
		{"", "Parity   vxc reports what golangci-lint 2.15.0 reports.\nLint", "Installed"},
		{"2.15.0", "         Installed: golangci-lint 2.15.0, the same.\n", "not 2.15.0"},
		{"2.12.2", "         Installed: golangci-lint 2.12.2, not 2.15.0. Its findings differ from 2.15.0's,\n         so comparing vxc against it shows differences that are not vxc's.\n", "the same"},
	} {
		withInstalledGolangci(t, c.installed)
		var out, errOut bytes.Buffer
		if code := run([]string{"migrate", golangciDir(t, clean)}, strings.NewReader(""), &out, &errOut); code != 0 {
			t.Fatalf("exit %d: %s", code, errOut.String())
		}
		if !strings.Contains(errOut.String(), c.want) || strings.Contains(errOut.String(), c.not) {
			t.Errorf("installed %q: stderr lacks %q or holds %q:\n%s", c.installed, c.want, c.not, errOut.String())
		}
	}
}

func TestMigrateSummaryIsShortAndPointsToTheDetail(t *testing.T) {
	t.Chdir(golangciDir(t, lossy))
	var out, errOut bytes.Buffer
	if code := run([]string{"migrate"}, strings.NewReader(""), &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	want := `vxc migrate · .golangci.yml (golangci-lint v2 config)

Parity   vxc reports what golangci-lint 2.15.0 reports.
Lint     2 linters carried, 1 not carried
Format   gofmt, swaggo carried
Missing  run.issues-exit-code: keep golangci-lint for these

Next
  vxc migrate -write   write vxc.yml
  vxc lint             run it
  vxc fmt -check       check formatting in CI: vxc lint does not report unformatted files

keep .golangci.yml and run golangci-lint for what vxc.yml does not carry: run.issues-exit-code (vxc migrate -strict fails on this)
Per linter and setting: vxc migrate -v
`
	if errOut.String() != want {
		t.Fatalf("got\n%s\nwant\n%s", errOut.String(), want)
	}
	if !strings.Contains(out.String(), "lint:\n") {
		t.Fatalf("piped, vxc migrate still prints vxc.yml on stdout: %q", out.String())
	}
}

func TestMigrateSummaryOfAnotherDirectoryNamesItInEveryCommandAndPath(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "sub")
	if err := os.MkdirAll(sub, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, ".golangci.yml"), []byte("version: \"2\"\nlinters:\n  default: none\n  enable: [gochecknoinits]\nformatters:\n  enable: [gofmt]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	var out, errOut bytes.Buffer
	if code := run([]string{"migrate", "sub"}, strings.NewReader(""), &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	for _, want := range []string{
		"vxc migrate · sub/.golangci.yml (golangci-lint v2 config)\n",
		"  vxc migrate -write sub ",
		"  cd sub && vxc lint ",
		"sub/.golangci.yml can be deleted",
	} {
		if !strings.Contains(errOut.String(), want) {
			t.Errorf("stderr lacks %q:\n%s", want, errOut.String())
		}
	}
}

func TestMigrateOnATerminalPrintsNoVxcYmlAndOffersLess(t *testing.T) {
	prev := isTerminal
	isTerminal = func(io.Writer) bool { return true }
	t.Cleanup(func() { isTerminal = prev })
	t.Chdir(golangciDir(t, "version: \"2\"\nlinters:\n  default: none\n  enable: [gochecknoinits]\n"))
	var out, errOut bytes.Buffer
	if code := run([]string{"migrate"}, strings.NewReader(""), &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	if out.Len() != 0 || !strings.Contains(errOut.String(), "  vxc migrate | less   read it first\n") {
		t.Fatalf("stdout %q, stderr:\n%s", out.String(), errOut.String())
	}
}

func TestIsTerminalIsFalseForTheNullDevice(t *testing.T) {
	f, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Skip(err)
	}
	defer f.Close()
	if isTerminal(f) {
		t.Fatal("the null device is a character device, not a terminal")
	}
}

func TestMigrateLeavesOutAGolangciLintThatDoesNotAnswer(t *testing.T) {
	prev := installedGolangci
	installedGolangci = func(ctx context.Context) string {
		<-ctx.Done()
		return ""
	}
	t.Cleanup(func() { installedGolangci = prev })
	start := time.Now()
	var out, errOut bytes.Buffer
	if code := run([]string{"migrate", golangciDir(t, "version: \"2\"\nlinters:\n  default: none\n  enable: [gochecknoinits]\n")}, strings.NewReader(""), &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	if d := time.Since(start); d > golangciProbe+2*time.Second || strings.Contains(errOut.String(), "Installed") {
		t.Fatalf("took %v; stderr:\n%s", d, errOut.String())
	}
}

func TestShellQuoteLeavesPlainPathsAlone(t *testing.T) {
	for in, want := range map[string]string{"sub": "sub", "../a/b": "../a/b", "my dir": "'my dir'", "it's": `'it'\''s'`} {
		if got := shellQuote(in); got != want {
			t.Errorf("shellQuote(%q) = %q, want %q", in, got, want)
		}
	}
}
