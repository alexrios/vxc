//go:build unix

package app_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func logged(t *testing.T, tools ...string) (started func() []string) {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "log")
	for _, tool := range tools {
		real, err := exec.LookPath(tool)
		if err != nil {
			t.Fatal(err)
		}
		script := fmt.Sprintf("#!/bin/sh\necho \"%s $*\" >> %q\nexec %q \"$@\"\n", tool, log, real)
		if err := os.WriteFile(filepath.Join(dir, tool), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(filepath.ListSeparator)+os.Getenv("PATH"))
	return func() []string {
		raw, err := os.ReadFile(log)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err := errors.Join(err, os.Remove(log)); err != nil {
			t.Fatal(err)
		}
		return strings.Split(strings.TrimSpace(string(raw)), "\n")
	}
}

func toolchainThatLoses(t *testing.T, lose string) (arm func(), lost func() bool) {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "go", "env", "GOROOT", "GOTOOLDIR", "CGO_ENABLED").Output()
	if err != nil {
		t.Fatal(err)
	}
	f := strings.Fields(string(out))
	if len(f) != 3 || f[2] != "1" {
		if os.Getenv("VXC_SKIP_CGO") != "" {
			t.Skip("cgo is disabled")
		}
		t.Fatalf("cgo is disabled, set VXC_SKIP_CGO to skip: %q", f)
	}
	root, trigger := t.TempDir(), filepath.Join(t.TempDir(), "armed")
	rel, err := filepath.Rel(f[0], f[1])
	if err != nil {
		t.Fatal(err)
	}
	tools := filepath.Join(root, rel)
	link := func(from, to string, except ...string) {
		if err := os.MkdirAll(to, 0o750); err != nil {
			t.Fatal(err)
		}
		entries, err := os.ReadDir(from)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if strings.Contains(strings.Join(except, " "), e.Name()) {
				continue
			}
			if err := os.Symlink(filepath.Join(from, e.Name()), filepath.Join(to, e.Name())); err != nil {
				t.Fatal(err)
			}
		}
	}
	link(f[0], root, "pkg")
	link(filepath.Join(f[0], "pkg"), filepath.Join(root, "pkg"), "tool")
	link(f[1], tools, "compile")
	script := fmt.Sprintf("#!/bin/sh\nif [ \"$1\" != -V=full ] && rm %q 2>/dev/null; then %s; fi\nexec %q \"$@\"\n", trigger, lose, filepath.Join(f[1], "compile"))
	if err := os.WriteFile(filepath.Join(tools, "compile"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOROOT", root)
	t.Setenv("GOTOOLCHAIN", "local")
	return func() {
			if err := os.WriteFile(trigger, nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}, func() bool {
			_, err := os.Stat(trigger)
			return os.IsNotExist(err)
		}
}

func TestArchivesLostWhileARunCompilesLeaveTheResultOfTheEdit(t *testing.T) {
	env(t)
	objects, dir := t.TempDir(), t.TempDir()
	t.Setenv("VXTEST_OBJECT_CACHE", objects)
	t.Setenv("GOCACHE", t.TempDir())
	arm, lost := toolchainThatLoses(t, fmt.Sprintf("rm -f %q/std/*/*.a", objects))
	started := logged(t, "go")
	args := []string{"-build", "scheduled", "-cache", filepath.Join(t.TempDir(), "vx"), "-all", "-vet-engine", "go", "./..."}
	write(t, dir, map[string]string{
		"go.mod":      "module example.com/lost\n\ngo 1.22\n",
		"a/a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestN(t *testing.T) {\n\tif n := N(); n > 9 {\n\t\tt.Fatal(\"n is\", n)\n\t}\n}\n",
	})
	for _, step := range []struct {
		name             string
		n, exit          int
		lose, standard   bool
		shown, forbidden string
	}{
		{"first run", 1, 0, false, true, "ok  \texample.com/lost/a", "(cached)"},
		{"after an edit the archives are recalled", 2, 0, false, false, "ok  \texample.com/lost/a", "(cached)"},
		{"a breaking edit, the archives vanish", 77, 1, true, false, "n is 77", "could not import"},
		{"repaired", 3, 0, false, true, "ok  \texample.com/lost/a", "(cached)"},
		{"recalled again", 4, 0, false, false, "ok  \texample.com/lost/a", "(cached)"},
	} {
		write(t, dir, map[string]string{"a/a.go": fmt.Sprintf("package a\n\nimport \"net\"\n\nvar n = %d\n\nfunc N() int { return n + len(net.ParseIP(\"::1\")) - 16 }\n", step.n)})
		if step.lose {
			arm()
		}
		code, out, errOut := run(t, dir, args...)
		if code != step.exit || !strings.Contains(out, step.shown) || strings.Contains(out+errOut, step.forbidden) {
			t.Fatalf("%s: exit %d, want %d and %q: %q %q", step.name, code, step.exit, step.shown, out, errOut)
		}
		if step.lose && !lost() {
			t.Fatalf("%s: the compiler never ran, so nothing vanished", step.name)
		}
		if asked := strings.Contains(strings.Join(started(), "\n"), "-compiled -export -deps"); asked != step.standard {
			t.Fatalf("%s: vxtest asked go for the standard archives: %v, want %v", step.name, asked, step.standard)
		}
	}
}
