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

func TestNoChildRunsWithAGCSettingTheUserDidNotMake(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell scripts stand in for the toolchain")
	}
	for _, c := range []struct {
		name string
		user []string
		want string
	}{{"no user GOGC", nil, "gc="}, {"user GOGC", []string{"GOGC=200"}, "gc=200"}} {
		t.Run(c.name, func(t *testing.T) {
			tools := t.TempDir()
			logs := map[string]string{}
			for _, n := range []string{"compile", "asm", "link", "go"} {
				logs[n] = logsGC(t, tools, n)
			}
			env := append([]string{"PATH=" + tools}, c.user...)
			comp := compiler{tools: tools, work: t.TempDir(), env: env}
			if err := comp.run(t.Context(), "p", "compile", nil); err != nil {
				t.Fatal(err)
			}
			if err := comp.runIn(t.Context(), comp.work, "p", "asm", nil); err != nil {
				t.Fatal(err)
			}
			if err := comp.link(t.Context(), importcfg{}, "main.a", "bin", "", "mod"); err != nil {
				t.Fatal(err)
			}
			if _, err := list(t.Context(), t.TempDir(), env, "ImportPath", nil); err != nil {
				t.Fatal(err)
			}
			for n, log := range logs {
				raw, _ := os.ReadFile(log)
				if strings.TrimSpace(string(raw)) != c.want {
					t.Errorf("%s ran with %q, want %s: a raised GOGC by default lifts the peak memory above go test", n, raw, c.want)
				}
			}
		})
	}
}
