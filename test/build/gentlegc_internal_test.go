package build

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func logsGC(t *testing.T, dir, name string) string {
	t.Helper()
	log := filepath.Join(dir, name+".log")
	script := "#!/bin/sh\necho \"gc=$GOGC\" >> '" + log + "'\n"
	if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return log
}

func TestCompileAndAsmRunWithAGentleGCButTheLinkDoesNot(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell scripts stand in for the toolchain")
	}
	for _, c := range []struct {
		name string
		env  []string
		want string
	}{{"no user GOGC", []string{"PATH=" + os.Getenv("PATH")}, "400"}, {"user GOGC", []string{"PATH=" + os.Getenv("PATH"), "GOGC=100"}, "100"}} {
		t.Run(c.name, func(t *testing.T) {
			tools := t.TempDir()
			logs := map[string]string{}
			for _, n := range []string{"compile", "asm", "link"} {
				logs[n] = logsGC(t, tools, n)
			}
			comp := compiler{tools: tools, work: t.TempDir(), env: c.env}
			if err := comp.run(t.Context(), "p", "compile", nil); err != nil {
				t.Fatal(err)
			}
			if err := comp.runIn(t.Context(), comp.work, "p", "asm", nil); err != nil {
				t.Fatal(err)
			}
			if err := comp.link(t.Context(), importcfg{}, "main.a", "bin", "", "mod"); err != nil {
				t.Fatal(err)
			}
			for _, n := range []string{"compile", "asm"} {
				raw, _ := os.ReadFile(logs[n])
				if strings.TrimSpace(string(raw)) != "gc="+c.want {
					t.Errorf("%s ran with %q, want gc=%s", n, raw, c.want)
				}
			}
			raw, _ := os.ReadFile(logs["link"])
			want := "gc="
			if c.want == "100" {
				want = "gc=100"
			}
			if strings.TrimSpace(string(raw)) != want {
				t.Errorf("link ran with %q, want %s: GOGC=400 must never reach the link", raw, want)
			}
		})
	}
}
