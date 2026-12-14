package breaking_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTypedTier(t *testing.T) {
	cache := filepath.Join(t.TempDir(), "cache")
	typed := func(names string, extra ...string) []string {
		return append([]string{"-rules", "none", "-typed", names, "-cache-dir", cache}, append(extra, ".")...)
	}
	printfBug := "package m\n\nimport \"fmt\"\n\nfunc F() { fmt.Printf(\"%d\\n\", \"x\") }\n"
	table(t, []scenario{
		{name: "a finding exits 1", files: map[string]string{"m.go": printfBug}, args: typed("printf"), exit: 1, stdout: []string{"m.go:5:24: printf: fmt.Printf format %d has arg \"x\" of wrong type string"}},
		{name: "the same finding without the cache", files: map[string]string{"m.go": printfBug}, args: typed("printf", "-no-cache"), exit: 1, stdout: []string{"m.go:5:24: printf: fmt.Printf format %d"}},
		{name: "a type error is a typecheck finding", files: map[string]string{"m.go": "package m\n\nfunc F() int { return \"x\" }\n"}, args: typed("all"), exit: 1, stdout: []string{"m.go:3:23: cannot use \"x\""}},
		{name: "a syntax error is a typecheck finding", files: map[string]string{"m.go": "package m\n\nfunc F( {\n"}, args: typed("all"), exit: 1, stdout: []string{"m.go:3:9"}},
		{name: "a missing module is a clean error", files: map[string]string{"m.go": "package m\n\nimport _ \"example.com/missing/pkg\"\n"}, args: typed("all"), env: []string{"GOFLAGS=-mod=mod", "GOPROXY=off"}, exit: 1, stdout: []string{"example.com/missing/pkg"}},
		{name: "an import cycle is a clean error", files: map[string]string{"a/a.go": "package a\n\nimport _ \"example.com/m/b\"\n", "b/b.go": "package b\n\nimport _ \"example.com/m/a\"\n"}, args: typed("all"), exit: 1, stdout: []string{"import cycle"}},
		{name: "a cgo package is checked through the cgo preprocessor", files: map[string]string{"c.go": "package m\n\nimport \"C\"\n\nimport \"fmt\"\n\nfunc G() { fmt.Printf(\"%s\\n\", C.int(1)) }\n", "m.go": printfBug}, args: typed("printf"), env: []string{"CGO_ENABLED=1"}, exit: 1, stdout: []string{"m.go:5:24: printf: fmt.Printf format %d", "c.go:7:"}},
		{name: "a cgo package without a C compiler is a clean error", files: map[string]string{"c.go": "package m\n\nimport \"C\"\n\nvar _ = C.int(0)\n", "m.go": printfBug}, args: typed("printf"), env: []string{"CGO_ENABLED=1", "CC=/nonexistent/cc"}, exit: 2, stderr: []string{"cgo"}},
		{name: "cgo off drops the cgo file", files: map[string]string{"c.go": "package m\n\nimport \"C\"\n\nvar _ = C.int(0)\n", "m.go": printfBug}, args: typed("printf"), env: []string{"CGO_ENABLED=0"}, exit: 1, stdout: []string{"m.go:5:24: printf: fmt.Printf format %d"}},
		{name: "an unknown analyzer is refused", files: map[string]string{"m.go": printfBug}, args: typed("nope"), exit: 2, stderr: []string{"unknown typed analyzer \"nope\""}},
		{name: "an unknown lever is refused", files: map[string]string{"m.go": printfBug}, args: typed("printf", "-typed-off", "nope"), exit: 2, stderr: []string{"unknown lever \"nope\""}},
		{name: "a ported check reports", files: map[string]string{"m.go": "package m\n\nimport \"fmt\"\n\nfunc F() { fmt.Print(fmt.Sprintf(\"%d\", 1)) }\n"}, args: typed("S1038"), exit: 1, stdout: []string{"m.go:5:12: S1038: should use fmt.Printf instead of fmt.Print(fmt.Sprintf(...))"}},
		{name: "the hosted check switch is refused", files: map[string]string{"m.go": printfBug}, args: typed("printf", "-typed-off", "native:printf"), exit: 2, stderr: []string{`unknown lever "native:printf"`}},
		{name: "the hosted engine switch is refused", files: map[string]string{"m.go": printfBug}, args: typed("printf", "-typed-off", "native"), exit: 2, stderr: []string{`unknown lever "native"`}},
		{name: "an unwritable cache warns and still reports", files: map[string]string{"m.go": printfBug}, args: []string{"-rules", "none", "-typed", "printf", "-cache-dir", "/proc/vxlint-cache", "."}, exit: 1, stdout: []string{"m.go:5:24"}, stderr: []string{"warning: the typed cache is not written"}},
		{name: "an unreachable remote cache warns and still reports", files: map[string]string{"m.go": printfBug}, args: typed("printf", "-remote-cache", "http://127.0.0.1:1/vxc"), exit: 1, stdout: []string{"m.go:5:24"}, stderr: []string{"warning: the remote cache is off for this run"}},
		{name: "an unknown remote scheme is refused", files: map[string]string{"m.go": printfBug}, args: typed("printf", "-remote-cache", "ftp://host/x"), exit: 2, stderr: []string{"unknown scheme"}},
		{name: "nolint:govet silences a govet analyzer", files: map[string]string{"m.go": "package m\n\nimport \"fmt\"\n\nfunc F() { fmt.Printf(\"%d\\n\", \"x\") } //nolint:govet\n"}, args: typed("printf"), exit: 0},
		{name: "-ignore-nolint reports what nolint silences", files: map[string]string{"m.go": "package m\n\nimport \"fmt\"\n\nfunc F() { fmt.Printf(\"%d\\n\", \"x\") } //nolint:govet\n"}, args: typed("printf", "-ignore-nolint"), exit: 1, stdout: []string{"m.go:5:24: printf: fmt.Printf format %d"}},
		{name: "nolint:staticcheck silences an SA check", files: map[string]string{"m.go": "package m\n\nimport \"time\"\n\nfunc F() { time.Sleep(1) } //nolint:staticcheck\n"}, args: typed("staticcheck"), exit: 0},
		{name: "the typed list of the config file runs", files: map[string]string{"m.go": printfBug, ".vxlint.yml": "typed: [printf]\nrules:\n  doc-comment: off\n  forbid-call: off\n"}, args: []string{"-cache-dir", cache, "."}, exit: 1, stdout: []string{"m.go:5:24: printf: fmt.Printf format %d"}},
	})
}

func TestTypedCacheEntriesAreReusedAcrossCheckouts(t *testing.T) {
	cache := filepath.Join(t.TempDir(), "cache")
	files := map[string]string{"go.mod": goMod, "m.go": "package m\n\nimport \"fmt\"\n\nfunc F() { fmt.Printf(\"%d\\n\", \"x\") }\n"}
	for i := range 2 {
		r := run(t, materialize(t, files), nil, "-rules", "none", "-typed", "printf", "-cache-dir", cache, ".")
		noCrash(t, r)
		if r.exit != 1 {
			t.Fatalf("run %d: exit %d, stderr %s", i, r.exit, r.stderr)
		}
	}
	entries, err := os.ReadDir(cache)
	if err != nil || len(entries) == 0 {
		t.Fatalf("cache dir %s: %v, %d entries", cache, err, len(entries))
	}
}

func TestTypedDaemonGivesTheFindingsOfAProcessRun(t *testing.T) {
	env := []string{"XDG_CACHE_HOME=" + t.TempDir()}
	dir := materialize(t, map[string]string{"go.mod": goMod, "m.go": "package m\n\nimport \"fmt\"\n\nfunc F() { fmt.Printf(\"%d\\n\", \"x\") }\n"})
	t.Cleanup(func() { run(t, dir, env, "daemon", "-stop") })
	args := []string{"-rules", "none", "-typed", "printf", "."}
	direct := run(t, dir, env, args...)
	for i := range 2 {
		r := run(t, dir, env, append([]string{"-daemon"}, args...)...)
		noCrash(t, r)
		if r.exit != 1 || r.stdout != direct.stdout || strings.Contains(r.stderr, "no vxlint daemon") {
			t.Fatalf("daemon run %d: exit %d, stdout %q (direct %q), stderr %s", i, r.exit, r.stdout, direct.stdout, r.stderr)
		}
	}
}
