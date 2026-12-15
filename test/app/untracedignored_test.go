package app_test

import "testing"

// TestAnIgnoredFileReachesAnUntracedTestThatReadsItInAChild turns the tracer off, as a container that forbids ptrace does.
func TestAnIgnoredFileReachesAnUntracedTestThatReadsItInAChild(t *testing.T) {
	env(t)
	t.Setenv("VXTEST_SPAWNTRACE", "off")
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"go.mod":      "module example.com/m\n\ngo 1.22\n",
		".gitignore":  "*.env\n",
		"a/x.env":     "aaaa\n",
		"a/a_test.go": "package a\n\nimport (\n\t\"os/exec\"\n\t\"testing\"\n)\n\nfunc TestX(t *testing.T) {\n\tout, err := exec.Command(\"cat\", \"x.e\"+\"nv\").CombinedOutput()\n\tif err != nil || string(out) != \"aaaa\\n\" {\n\t\tt.Fatal(string(out), err)\n\t}\n}\n",
	})
	git(t, dir, "init", "-q", "-b", "main")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "base")
	args := []string{"-all", "-cache", t.TempDir(), "./..."}
	mustRun(t, dir, "first run", 0, false, args...)
	mustRun(t, dir, "second run", 0, true, args...)
	shell(t, dir, "echo bbbb >a/x.env")
	mustRun(t, dir, "after an edit of the ignored file", 1, false, args...)
}
