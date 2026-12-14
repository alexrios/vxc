package mutate

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/report"
)

func TestPinKeepsRegressionTestOfFixCommit(t *testing.T) {
	t.Setenv("GOWORK", "off")
	dir := fixtureRepo(t)
	pkgs, err := golist.Load(context.Background(), dir, []string{"./..."})
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	pinned := pruneFixture(t, dir, pkgs, 1000)
	if removedNames(pinned)["TestRegression"] {
		t.Fatalf("TestRegression removed with pinning: %+v", pinned.Removed)
	}
	if len(pinned.Pinned) != 1 || pinned.Pinned[0].Name != "TestRegression" || pinned.Pinned[0].Subject != "fix: off by one" {
		t.Fatalf("Pinned = %+v, want TestRegression from the fix commit", pinned.Pinned)
	}
	unpinned := pruneFixture(t, dir, pkgs, 0)
	if !removedNames(unpinned)["TestRegression"] {
		t.Fatalf("TestRegression kept without pinning: %+v", unpinned.Removed)
	}
	if len(unpinned.Pinned) != 0 {
		t.Fatalf("Pinned without pinning = %+v, want none", unpinned.Pinned)
	}
}

func pruneFixture(t *testing.T, dir string, pkgs []golist.Package, pin int) *report.Prune {
	t.Helper()
	out, err := Run(context.Background(), Options{
		Root:       dir,
		Jobs:       2,
		Prune:      true,
		PinHistory: pin,
		Operators:  "extreme",
		Log:        io.Discard,
	}, pkgs)
	if err != nil {
		t.Fatalf("Run with pin %d: %v", pin, err)
	}
	if out.Prune == nil || !out.Prune.Proven {
		t.Fatalf("prune with pin %d not proven: %+v", pin, out.Prune)
	}
	return out.Prune
}

func removedNames(pr *report.Prune) map[string]bool {
	names := map[string]bool{}
	for _, r := range pr.Removed {
		names[r.Name] = true
	}
	return names
}

func fixtureRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	gitRun(t, dir, "init", "-q")
	writeFixture(t, dir, "go.mod", "module example.com/fx\n\ngo 1.22\n")
	writeFixture(t, dir, "fx.go", "package fx\n\nfunc Next(x int) int { return x + 1 }\n")
	gitRun(t, dir, "add", ".")
	gitCommit(t, dir, "init")
	writeFixture(t, dir, "fx_test.go", testFile("TestAFirst"))
	gitRun(t, dir, "add", ".")
	gitCommit(t, dir, "test: cover Next")
	writeFixture(t, dir, "fx.go", "package fx\n\n// Next returns x plus one.\nfunc Next(x int) int { return x + 1 }\n")
	writeFixture(t, dir, "fx_test.go", testFile("TestAFirst", "TestRegression"))
	gitRun(t, dir, "add", ".")
	gitCommit(t, dir, "fix: off by one")
	return dir
}

func testFile(names ...string) string {
	out := "package fx\n\nimport \"testing\"\n"
	for _, n := range names {
		out += "\nfunc " + n + "(t *testing.T) {\n\tif Next(1) != 2 {\n\t\tt.Fatal(\"Next(1)\")\n\t}\n}\n"
	}
	return out
}

func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	full := append([]string{"-C", dir}, args...)
	if out, err := exec.Command("git", full...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

func gitCommit(t *testing.T, dir, subject string) {
	t.Helper()
	gitRun(t, dir, "-c", "user.name=fixture", "-c", "user.email=fixture@example.invalid", "-c", "commit.gpgsign=false", "commit", "-q", "-m", subject)
}

func writeFixture(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}
