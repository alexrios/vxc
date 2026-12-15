package typedhost_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/lint/app/typedhost"
)

func TestIsUnitcheckerArgs(t *testing.T) {
	yes := [][]string{
		{"-V"},
		{"-V=full"},
		{"-flags"},
		{"--flags"},
		{"/tmp/vet.cfg"},
		{"-any", "/tmp/vet.cfg"},
		{"unitchecker", "-flags"},
	}
	for _, args := range yes {
		if !typedhost.IsUnitcheckerArgs(args) {
			t.Errorf("IsUnitcheckerArgs(%v) = false, want true", args)
		}
	}
	no := [][]string{
		nil,
		{"-version"},
		{"--version"},
		{"-vet-protocol"},
		{"typed-worker"},
		{"daemon"},
		{"run", "./..."},
		{"-fix", "./..."},
	}
	for _, args := range no {
		if typedhost.IsUnitcheckerArgs(args) {
			t.Errorf("IsUnitcheckerArgs(%v) = true, want false", args)
		}
	}
}

func TestUnitcheckerGoFixAndGoVet(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "vxc-typed")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", bin, "./vxc-typed")
	build.Dir = filepath.Join("..", "..", "..", "cmd", "vxc")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build vxc-typed: %v\n%s", err, out)
	}

	dir := t.TempDir()
	files := map[string]string{
		"go.mod": "module example.com/uc\n\ngo 1.26\n",
		"dep/dep.go": `package dep

//go:fix inline
func Old(x int) int { return New(x) }

func New(x int) int { return x + 1 }
`,
		"a.go": `package uc

import (
	"fmt"
	"net"

	"example.com/uc/dep"
)

func F(x interface{}, host string) (interface{}, int) {
	addr := fmt.Sprintf("%s:%d", host, 80)
	_, _ = net.Dial("tcp", addr)
	return x, dep.Old(1)
}
`,
	}
	for rel, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	fixCmd := exec.CommandContext(t.Context(), "go", "fix", "-fixtool="+bin, "-diff", "./...")
	fixCmd.Dir = dir
	fixOut, fixErr := fixCmd.CombinedOutput()
	if fixErr == nil {
		t.Fatalf("go fix -fixtool -diff exited 0, want non-zero diff\n%s", fixOut)
	}
	diffText := string(fixOut)
	for _, want := range []string{"func F(x any, host string) (any, int)", `net.JoinHostPort(host, "80")`, "dep.New(1)"} {
		if !strings.Contains(diffText, want) {
			t.Errorf("go fix -fixtool -diff missing %q:\n%s", want, diffText)
		}
	}

	gotA, err := os.ReadFile(filepath.Join(dir, "a.go"))
	if err != nil {
		t.Fatal(err)
	}
	if string(gotA) != files["a.go"] {
		t.Fatalf("go fix -fixtool -diff modified a.go")
	}

	vetCmd := exec.CommandContext(t.Context(), "go", "vet", "-vettool="+bin, "./...")
	vetCmd.Dir = dir
	vetOut, vetErr := vetCmd.CombinedOutput()
	if vetErr == nil {
		t.Fatalf("go vet -vettool exited 0, want diagnostics\n%s", vetOut)
	}
	if !strings.Contains(string(vetOut), "interface{} can be replaced by any") {
		t.Fatalf("go vet -vettool output missing expected diagnostic:\n%s", vetOut)
	}
}
