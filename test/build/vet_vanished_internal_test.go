package build

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestAFactThatVanishedBeforeTheReadIsRecomputedNotReportedAsAVetFailure(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a shell script stands in for the vet tool")
	}
	dir := t.TempDir()
	runs := filepath.Join(dir, "runs")
	tool := filepath.Join(dir, "vet")
	script := "#!/bin/sh\n" +
		"for a; do cfg=$a; done\n" +
		"out=$(grep -o '\"VetxOutput\": *\"[^\"]*\"' \"$cfg\" | cut -d'\"' -f4)\n" +
		"echo run >> '" + runs + "'\n" +
		"for f in $(grep -o '\"[^\"]*\\.vetx\"' \"$cfg\" | tr -d '\"'); do [ -f \"$f\" ] || { echo \"missing fact $f\" >&2; exit 1; }; done\n" +
		"echo facts > \"$out\"\n"
	if err := os.WriteFile(tool, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	src := t.TempDir()
	for _, f := range []string{"a.go", "b.go"} {
		if err := os.WriteFile(filepath.Join(src, f), []byte("package x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	body := "go object\n$$B\nexport\n$$\n"
	archive := "!<arch>\n" + fmt.Sprintf("%-16s%-12s%-6s%-6s%-8s%-10d`\n", "__.PKGDEF", "0", "0", "0", "644", len(body)) + body
	for _, f := range []string{"a.a", "b.a"} {
		if err := os.WriteFile(filepath.Join(src, f), []byte(archive), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	a := listed{ImportPath: "example.com/a"}
	a.Dir, a.GoFiles, a.Export = src, []string{"a.go"}, filepath.Join(src, "a.a")
	b := listed{ImportPath: "example.com/b", Imports: []string{"example.com/a"}}
	b.Dir, b.GoFiles, b.Export = src, []string{"b.go"}, filepath.Join(src, "b.a")
	v := &vetter{
		cfg: Vet{Dir: t.TempDir()}, tool: tool, id: "test", goVersion: "go1.27",
		deps: map[string]listed{a.ImportPath: a, b.ImportPath: b}, sem: make(chan struct{}, 1), facts: map[string]func() factResult{},
	}
	facts, err := v.importFacts(t.Context(), b)
	if err != nil || facts["example.com/a"].file == "" {
		t.Fatalf("facts %+v, err %v", facts, err)
	}
	gone := facts["example.com/a"].file
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}
	if _, _, err := v.vet(t.Context(), b.ImportPath, nil, false); err != nil {
		t.Fatalf("a fact evicted between the lookup and the read must be recomputed, got %v", err)
	}
	if _, err := os.Stat(gone); err != nil {
		t.Fatalf("the vanished fact was not recomputed: %v", err)
	}
	raw, _ := os.ReadFile(runs)
	if strings.Count(string(raw), "run") < 3 {
		t.Fatalf("the tool ran %d times, want the facts of a twice and the vet of b", strings.Count(string(raw), "run"))
	}
}
