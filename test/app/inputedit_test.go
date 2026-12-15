package app_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/test/spawntrace"
)

func ageFile(t *testing.T, path string) {
	t.Helper()
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
}

func mustRun(t *testing.T, dir, when string, code int, cached bool, args ...string) {
	t.Helper()
	got, out, errOut := run(t, dir, args...)
	if got != code || strings.Contains(out, "(cached)") != cached {
		t.Fatalf("%s: code %d cached %t, want %d %t\n%s%s", when, got, strings.Contains(out, "(cached)"), code, cached, out, errOut)
	}
}

func goTestCode(t *testing.T, dir string) int {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "go", "test", "-count=1", "./...")
	cmd.Dir = dir
	_ = cmd.Run()
	return cmd.ProcessState.ExitCode()
}

func shell(t *testing.T, dir, script string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "sh", "-c", script)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", script, err, out)
	}
}

const inputHead = "package a\n\nimport (\n\t\"io/fs\"\n\t\"os\"\n\t\"os/exec\"\n\t\"path/filepath\"\n\t\"testing\"\n)\n\nvar (\n\t_ = fs.ValidPath\n\t_ = exec.Command\n\t_ = filepath.Join\n)\n\nfunc age(t *testing.T, f string) int64 {\n\ti, err := os.Stat(f + \".t\" + \"xt\")\n\tif err != nil {\n\t\tt.Fatal(err)\n\t}\n\treturn i.ModTime().UnixNano()\n}\n\nfunc TestX(t *testing.T) {\n"

var inputEdits = []struct{ name, body, edit string }{
	{"a freshness check", "\tif age(t, \"data/in\") > age(t, \"out\") {\n\t\tt.Fatal(\"stale\")\n\t}\n", "echo bbbb >a/data/in.txt"},
	{"a freshness check after a touch", "\tif age(t, \"data/in\") > age(t, \"out\") {\n\t\tt.Fatal(\"stale\")\n\t}\n", "touch a/data/in.txt"},
	{"times from ReadDir", "\tes, _ := os.ReadDir(\"da\" + \"ta\")\n\tfor _, e := range es {\n\t\tif i, _ := e.Info(); i.Mode().IsRegular() && i.ModTime().UnixNano() > age(t, \"out\") {\n\t\t\tt.Fatal(\"stale\")\n\t\t}\n\t}\n", "echo bbbb >a/data/in.txt"},
	{"sizes from Readdir, which the log omits", "\td, err := os.Open(\"da\" + \"ta\")\n\tif err != nil {\n\t\tt.Fatal(err)\n\t}\n\tis, _ := d.Readdir(-1)\n\tfor _, i := range is {\n\t\tif i.Size() > 20 {\n\t\t\tt.Fatal(i.Name(), i.Size())\n\t\t}\n\t}\n", "echo 012345678901234567890123 >a/data/in.txt"},
	{"EvalSymlinks", "\tif p, err := filepath.EvalSymlinks(\"data/li\" + \"nk\"); err != nil || p != \"data/in.txt\" {\n\t\tt.Fatal(p, err)\n\t}\n", "ln -sfn same.txt a/data/link"},
	{"Lstat", "\tif i, err := os.Lstat(\"data/li\" + \"nk\"); err != nil || i.Mode().IsRegular() {\n\t\tt.Fatal(i, err)\n\t}\n", "rm a/data/link; cp -p a/data/in.txt a/data/link"},
	{"permissions", "\tif i, err := os.Stat(\"data/in.t\" + \"xt\"); err != nil || i.Mode().Perm()&0o044 == 0 {\n\t\tt.Fatal(i, err)\n\t}\n", "chmod 600 a/data/in.txt"},
	{"git in a child", "\tout, err := exec.Command(\"git\", \"status\", \"--porcelain\", \"--\", \"data/in\"+\".txt\").CombinedOutput()\n\tif err != nil || len(out) > 0 {\n\t\tt.Fatalf(\"%v %s\", err, out)\n\t}\n", "echo bbbb >a/data/in.txt"},
}

func TestAnEditReachesATestThatReadsNoChangedContent(t *testing.T) {
	for _, c := range inputEdits {
		t.Run(c.name, func(t *testing.T) {
			env(t)
			if _, err := spawntrace.Run(exec.Command("true"), nil); strings.Contains(c.body, "exec.Command(") && (testing.Short() || errors.Is(err, spawntrace.ErrUnsupported)) {
				t.Skip("ptrace unavailable here")
			}
			dir := t.TempDir()
			write(t, dir, map[string]string{"go.mod": "module example.com/m\n\ngo 1.22\n", "a/a_test.go": inputHead + c.body + "}\n", "a/data/in.txt": "aaaa\n", "a/data/same.txt": "aaaa\n", "a/out.txt": "from aaaa\n"})
			shell(t, dir, "chmod 644 a/data/in.txt; ln -s in.txt a/data/link; touch -h -d '2 hours ago' go.mod a/*.go a/data/*; touch -d '1 hour ago' a/out.txt")
			git(t, dir, "init", "-q", "-b", "main")
			git(t, dir, "add", ".")
			git(t, dir, "commit", "-q", "-m", "base")
			args := []string{"-all", "-cache", t.TempDir(), "./..."}
			mustRun(t, dir, "first run", 0, false, args...)
			mustRun(t, dir, "second run", 0, true, args...)
			shell(t, dir, c.edit)
			if code := goTestCode(t, dir); code != 1 {
				t.Fatalf("go test -count=1 exits %d after the edit: the fixture proves nothing", code)
			}
			mustRun(t, dir, "after the edit", 1, false, args...)
		})
	}
}

// TestAPassIsNotStoredUnderAnEditMadeWhileTheTestRan uses a test that reads its input and then waits for the edit.
func TestAPassIsNotStoredUnderAnEditMadeWhileTheTestRan(t *testing.T) {
	for name, edit := range map[string]string{"written": "echo 'bad!' >a/data.txt", "removed": "rm a/data.txt", "renamed away": "mv a/data.txt a/other.txt"} {
		t.Run(name, func(t *testing.T) {
			env(t)
			dir, signal := t.TempDir(), t.TempDir()
			write(t, dir, map[string]string{
				"go.mod":      "module example.com/m\n\ngo 1.22\n",
				"a/data.txt":  "good\n",
				"a/a_test.go": "package a\n\nimport (\n\t\"os\"\n\t\"testing\"\n\t\"time\"\n)\n\nfunc TestInput(t *testing.T) {\n\tb, err := os.ReadFile(\"data\" + \".txt\")\n\tif err != nil {\n\t\tt.Fatal(err)\n\t}\n\tdir := os.Getenv(\"TMPDIR\")\n\t_ = os.WriteFile(dir+\"/read\", nil, 0o600)\n\tfor i := 0; i < 3000; i++ {\n\t\tif _, err := os.Stat(dir + \"/go\"); err == nil {\n\t\t\tbreak\n\t\t}\n\t\ttime.Sleep(10 * time.Millisecond)\n\t}\n\tif string(b) != \"good\\n\" {\n\t\tt.Fatal(string(b))\n\t}\n}\n",
			})
			ageFile(t, filepath.Join(dir, "a", "data.txt"))
			t.Setenv("TMPDIR", signal)
			args := []string{"-all", "-cache", t.TempDir(), "./..."}
			edited := make(chan error, 1)
			go func() {
				for {
					if _, err := os.Stat(filepath.Join(signal, "read")); err == nil {
						break
					}
					time.Sleep(5 * time.Millisecond)
				}
				cmd := exec.Command("sh", "-c", edit)
				cmd.Dir = dir
				edited <- errors.Join(cmd.Run(), os.WriteFile(filepath.Join(signal, "go"), nil, 0o600))
			}()
			mustRun(t, dir, "the run during which the input changes", 0, false, args...)
			if err := <-edited; err != nil {
				t.Fatal(err)
			}
			mustRun(t, dir, "the run after it", 1, false, args...)
		})
	}
}

// TestAScratchFileInThePackageDirectoryKeepsTheResult is cobra's case: the test makes a file beside itself and removes it.
func TestAScratchFileInThePackageDirectoryKeepsTheResult(t *testing.T) {
	env(t)
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"go.mod":      "module example.com/m\n\ngo 1.22\n",
		"a/a_test.go": "package a\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestScratch(t *testing.T) {\n\tif err := os.Mkdir(\"scratch\", 0o700); err != nil {\n\t\tt.Fatal(err)\n\t}\n\tif err := os.WriteFile(\"scratch/f\", nil, 0o600); err != nil {\n\t\tt.Fatal(err)\n\t}\n\tif err := os.RemoveAll(\"scratch\"); err != nil {\n\t\tt.Fatal(err)\n\t}\n}\n",
	})
	args := []string{"-all", "-cache", t.TempDir(), "./..."}
	mustRun(t, dir, "first run", 0, false, args...)
	mustRun(t, dir, "second run", 0, true, args...)
}

// TestAnOutputTheTestLeavesBehindKeepsTheResult is the case of prometheus, whose agent leaves one more WAL segment each run.
func TestAnOutputTheTestLeavesBehindKeepsTheResult(t *testing.T) {
	env(t)
	if _, err := spawntrace.Run(exec.Command("true"), nil); testing.Short() || errors.Is(err, spawntrace.ErrUnsupported) {
		t.Skip("ptrace unavailable here")
	}
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"go.mod":      "module example.com/m\n\ngo 1.22\n",
		"a/a_test.go": "package a\n\nimport (\n\t\"os/exec\"\n\t\"testing\"\n)\n\nfunc TestWal(t *testing.T) {\n\tif out, err := exec.Command(\"sh\", \"-c\", \"mkdir -p data/wal && echo x >>data/wal/log && cat data/wal/log && ! grep -q bad data/wal/log\").CombinedOutput(); err != nil {\n\t\tt.Fatal(err, string(out))\n\t}\n}\n",
	})
	args := []string{"-all", "-cache", t.TempDir(), "./..."}
	mustRun(t, dir, "first run", 0, false, args...)
	mustRun(t, dir, "second run", 0, true, args...)
	shell(t, dir, "echo bad >>a/data/wal/log")
	mustRun(t, dir, "after an edit of that file by someone else", 1, false, args...)
}

// TestAFileAddedWhileAnotherPackageStillRunsIsAnEdit adds it after a has passed and before b ends, when vxtest stores the
// result of a once more because the scratch files of b may be gone.
func TestAFileAddedWhileAnotherPackageStillRunsIsAnEdit(t *testing.T) {
	env(t)
	const wait = "func wait(name string) {\n\tfor i := 0; i < 3000; i++ {\n\t\tif _, err := os.Stat(os.Getenv(\"TMPDIR\") + name); err == nil {\n\t\t\treturn\n\t\t}\n\t\ttime.Sleep(10 * time.Millisecond)\n\t}\n}\n\n"
	const head = "\n\nimport (\n\t\"os\"\n\t\"testing\"\n\t\"time\"\n)\n\n" + wait
	dir, signal := t.TempDir(), t.TempDir()
	write(t, dir, map[string]string{
		"go.mod":          "module example.com/m\n\ngo 1.22\n",
		"a/data/good.txt": "x\n",
		"a/a_test.go":     "package a" + head + "func TestList(t *testing.T) {\n\twait(\"/b\")\n\tes, err := os.ReadDir(\"da\" + \"ta\")\n\tif err != nil || len(es) != 1 {\n\t\tt.Fatal(es, err)\n\t}\n\t_ = os.WriteFile(os.Getenv(\"TMPDIR\")+\"/a\", nil, 0o600)\n}\n",
		"b/b_test.go":     "package b" + head + "func TestSlow(t *testing.T) {\n\t_ = os.WriteFile(os.Getenv(\"TMPDIR\")+\"/b\", nil, 0o600)\n\twait(\"/go\")\n}\n",
	})
	t.Setenv("TMPDIR", signal)
	args := []string{"-all", "-cache", t.TempDir(), "-procs", "2", "./..."}
	edited := make(chan error, 1)
	go func() {
		for {
			if _, err := os.Stat(filepath.Join(signal, "a")); err == nil {
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
		time.Sleep(time.Second)
		err := os.WriteFile(filepath.Join(dir, "a", "data", "bad.txt"), nil, 0o600)
		edited <- errors.Join(err, os.WriteFile(filepath.Join(signal, "go"), nil, 0o600))
	}()
	mustRun(t, dir, "the run during which the file is added", 0, false, args...)
	if err := <-edited; err != nil {
		t.Fatal(err)
	}
	if code, out, errOut := run(t, dir, args...); code != 1 {
		t.Fatalf("the run after it: code %d, want 1\n%s%s", code, out, errOut)
	}
}
