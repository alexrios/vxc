package app_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func goListGC(t *testing.T) (shimDir, logPath string) {
	t.Helper()
	shimDir = t.TempDir()
	logPath = filepath.Join(shimDir, "gc.log")
	real, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\n" +
		"if [ \"$1\" = list ]; then case \"$*\" in *-export*) echo \"gc=$GOGC\" >> '" + logPath + "';; esac; fi\n" +
		"exec '" + real + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(shimDir, "go"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return shimDir, logPath
}

func TestToolChildrenRunWithAGentleGCUnlessTheUserSetOne(t *testing.T) {
	for _, c := range []struct{ name, set, want string }{{"default", "", "gc=400"}, {"user value", "100", "gc=100"}} {
		t.Run(c.name, func(t *testing.T) {
			env(t)
			shim, logPath := goListGC(t)
			t.Setenv("PATH", shim+string(os.PathListSeparator)+os.Getenv("PATH"))
			if c.set != "" {
				t.Setenv("GOGC", c.set)
			} else {
				os.Unsetenv("GOGC")
			}
			dir := coverRepo(t, map[string]string{
				"go.mod":      "module example.com/m\n\ngo 1.24\n",
				"a/a.go":      "package a\n\nfunc A() int { return 1 }\n",
				"a/a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {\n\tif A() != 1 {\n\t\tt.Fatal()\n\t}\n}\n",
			})
			if code, out, errOut := run(t, dir, "-all", "-build", "native", "-cache", t.TempDir(), "./..."); code != 0 {
				t.Fatalf("code %d out %q err %q", code, out, errOut)
			}
			raw, _ := os.ReadFile(logPath)
			if !strings.Contains(string(raw), c.want+"\n") {
				t.Fatalf("go list saw %q, want %q", string(raw), c.want)
			}
		})
	}
}
