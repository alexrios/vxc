package inittrace

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestParseSumsEveryInitLine(t *testing.T) {
	trace := "init internal/bytealg @0.008 ms, 0 ms clock, 0 bytes, 0 allocs\n" +
		"init example.com/a @1.5 ms, 0.25 ms clock, 45056 bytes, 1536 allocs\n" +
		"init internal/godebug @0.2 ms, 0.01 ms clock, 7000 bytes, 117 allocs\n" +
		"some other output\n" +
		"init example.com/b @1.7 ms, 0.01 ms clock, 64 bytes, 2 allocs\n"
	got, err := Parse([]byte(trace))
	if err != nil || got != (Work{Allocs: 1538, Bytes: 45120}) {
		t.Fatalf("Parse = %+v, %v", got, err)
	}
}

func buildProgram(t *testing.T, imports, decls string) string {
	t.Helper()
	dir := t.TempDir()
	src := "package main\n\nimport (\n" + imports + ")\n\n" + decls + "\nfunc main() {}\n"
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module probe\n\ngo 1.22\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, "probe")
	cmd := exec.CommandContext(t.Context(), "go", "build", "-o", exe, ".")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return exe
}

func TestMeasureSeesARegressionLargerThanTheMargin(t *testing.T) {
	base := buildProgram(t, "\t_ \"fmt\"\n", "")
	regexp := buildProgram(t, "\t\"regexp\"\n", "var _ = regexp.MustCompile(`^(a|b)+[0-9]{2,}x?$`)\n")
	http := buildProgram(t, "\t_ \"net/http\"\n", "")
	b, err := Measure(t.Context(), base, os.Environ())
	if err != nil {
		t.Fatal(err)
	}
	for name, exe := range map[string]string{"a global regexp": regexp, "an import of net/http": http} {
		w, err := Measure(t.Context(), exe, os.Environ())
		if err != nil {
			t.Fatal(err)
		}
		if w.Allocs <= b.Allocs+Margin {
			t.Errorf("%s: %d allocations against %d for the base: a budget of base plus %d would not fail", name, w.Allocs, b.Allocs, Margin)
		}
	}
}

func TestMeasureIsStableAcrossRepeatedCalls(t *testing.T) {
	exe := buildProgram(t, "\t_ \"go/types\"\n", "")
	first, err := Measure(t.Context(), exe, os.Environ())
	if err != nil {
		t.Fatal(err)
	}
	for range 20 {
		w, err := Measure(t.Context(), exe, os.Environ())
		if err != nil {
			t.Fatal(err)
		}
		if w != first {
			t.Fatalf("Measure moved from %+v to %+v between calls", first, w)
		}
	}
}

func TestLessPrefersFewerAllocationsThenFewerBytes(t *testing.T) {
	cases := []struct {
		name string
		a, b Work
		want bool
	}{
		{"fewer allocations", Work{Allocs: 175, Bytes: 23368}, Work{Allocs: 176, Bytes: 23352}, true},
		{"more allocations", Work{Allocs: 177, Bytes: 1}, Work{Allocs: 176, Bytes: 23352}, false},
		{"equal allocations, fewer bytes", Work{Allocs: 176, Bytes: 23352}, Work{Allocs: 176, Bytes: 23368}, true},
		{"equal allocations, more bytes", Work{Allocs: 176, Bytes: 23368}, Work{Allocs: 176, Bytes: 23352}, false},
		{"equal", Work{Allocs: 176, Bytes: 23352}, Work{Allocs: 176, Bytes: 23352}, false},
	}
	for _, c := range cases {
		if got := Less(c.a, c.b); got != c.want {
			t.Errorf("%s: Less(%+v, %+v) = %v, want %v", c.name, c.a, c.b, got, c.want)
		}
	}
}
