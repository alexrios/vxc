package app_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

var vxlintBinary = sync.OnceValues(func() (string, error) {
	dir, err := os.MkdirTemp("", "vxlint-bin")
	if err != nil {
		return "", err
	}
	exe := filepath.Join(dir, "vxlint")
	out, err := exec.Command("go", "build", "-o", exe, "github.com/versatile-sh/vxc/lint/cmd/vxlint").CombinedOutput()
	if err != nil {
		return "", &buildError{string(out)}
	}
	return exe, nil
})

type buildError struct{ out string }

func (e *buildError) Error() string { return "go build vxlint: " + e.out }

func vetFixture(t *testing.T, files map[string]string) string {
	t.Helper()
	files["go.mod"] = "module example.com/m\n\ngo 1.24\n"
	return coverRepo(t, files)
}

var vetFixtures = map[string]map[string]string{
	"clean": {
		"a/a.go":      "package a\n\nfunc A() int { return 1 }\n",
		"a/a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {\n\tif A() != 1 {\n\t\tt.Fatal()\n\t}\n}\n",
	},
	"printf": {
		"a/a.go":      "package a\n\nfunc A() int { return 1 }\n",
		"a/a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {\n\tt.Logf(\"%d\", \"not a number\")\n}\n",
	},
	"wrapper in a dependency": {
		"log/log.go":  "package log\n\nimport \"fmt\"\n\nfunc Logf(format string, args ...any) { fmt.Printf(format, args...) }\n",
		"a/a.go":      "package a\n\nimport \"example.com/m/log\"\n\nfunc A() int { log.Logf(\"%d\", \"x\"); return 1 }\n",
		"a/a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) { A() }\n",
	},
	"several analyzers": {
		"a/a.go":      "package a\n\nimport \"errors\"\n\nfunc A(x int, err error) string {\n\tvar target struct{}\n\t_ = errors.As(err, target)\n\tif x == 1 || x == 1 {\n\t\treturn string(x)\n\t}\n\treturn \"\"\n}\n",
		"a/a_test.go": "package a\n\nimport \"testing\"\n\nfunc Testfoo(t *testing.T) { A(1, nil) }\n",
	},
	"external test package": {
		"a/a.go":      "package a\n\nfunc A() int { return 1 }\n",
		"a/x_test.go": "package a_test\n\nimport (\n\t\"testing\"\n\n\t\"example.com/m/a\"\n)\n\nfunc TestX(t *testing.T) { t.Errorf(\"%s\", a.A()) }\n",
	},
}

func TestTheVxlintVetEngineGivesTheVerdictAndTextOfGoTest(t *testing.T) {
	exe, err := vxlintBinary()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("VXTEST_VXLINT", exe)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	for name, files := range vetFixtures {
		t.Run(name, func(t *testing.T) {
			dir := vetFixture(t, copyFiles(files))
			t.Setenv("GOCACHE", t.TempDir())
			cmd := exec.CommandContext(t.Context(), "go", "test", "-count=1", "./...")
			cmd.Dir = dir
			want, _ := cmd.CombinedOutput()
			wantCode := cmd.ProcessState.ExitCode()
			for _, engine := range []string{"go", "vxlint"} {
				code, out, errOut := run(t, dir, "-all", "-build", "native", "-vet-engine", engine, "-cache", t.TempDir(), "./...", "--", "-count=1")
				if code != wantCode || vetDiagnostics(out+errOut) != vetDiagnostics(string(want)) {
					t.Fatalf("-vet-engine %s: code %d, want %d\nvxtest:\n%s\ngo test:\n%s", engine, code, wantCode, out+errOut, want)
				}
			}
		})
	}
}

func copyFiles(in map[string]string) map[string]string {
	out := make(map[string]string, len(in)+1)
	for k, v := range in {
		out[k] = v
	}
	return out
}

func vetDiagnostics(s string) string {
	var keep []string
	for l := range strings.SplitSeq(s, "\n") {
		if strings.HasPrefix(l, "# ") || strings.Contains(l, ".go:") {
			keep = append(keep, l)
		}
	}
	return strings.Join(keep, "\n")
}

func TestTheVxlintVetEngineNeedsVxlintAndTheNativeBuild(t *testing.T) {
	env(t)
	t.Setenv("VXTEST_VXLINT", "")
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	if err := os.Symlink(git, filepath.Join(bin, "git")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	dir := vetFixture(t, copyFiles(vetFixtures["clean"]))
	code, _, errOut := run(t, dir, "-all", "-build", "native", "-vet-engine", "vxlint", "-cache", t.TempDir())
	if code == 0 || !strings.Contains(errOut, "needs the vxlint binary") || !strings.Contains(errOut, "go install github.com/versatile-sh/vxc/lint/cmd/vxlint@latest") {
		t.Fatalf("code %d err %q", code, errOut)
	}
	code, _, errOut = run(t, dir, "-all", "-vet-engine", "vxlint", "-cache", t.TempDir())
	if code == 0 || !strings.Contains(errOut, "needs -build native") {
		t.Fatalf("code %d err %q", code, errOut)
	}
}
