package ci

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

var parityFiles = map[string]string{
	"go.mod": "module example.com/vfix\n\ngo 1.22\n",
	"a.go": `package vfix

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync/atomic"
)

type T struct{ n int64 }

func F(x int, f func()) {
	var v int64
	v = atomic.AddInt64(&v, 1)
	if x == 1 || x == 1 {
		fmt.Printf("%d\n", "s")
	}
	var e error
	_ = errors.As(e, T{})
	var r io.Reader
	_ = r.(interface{ Read() })
	_ = string(x)
	slog.Info("m", "k")
	if F == nil {
	}
	_ = f
}
`,
	"a_test.go": "package vfix\n\nimport \"testing\"\n\nfunc Testbad(t *testing.T) {}\n\nfunc ExampleNope() {}\n",
	"b.go":      "// +build linux\n\npackage vfix\n\n//go:debug foo=bar\n",
	"c.go":      "//go:build ignore\n\npackage vfix\n\n//go:build x\n",
}

var vetLine = regexp.MustCompile(`^(\S+?):(\d+):\d+: (.*)$`)

func TestVetSubsetFindingsEqualGoVet(t *testing.T) {
	bin := FindLinter(Options{Linter: os.Getenv("VXLINT")})
	if bin == "" {
		t.Skip("vxlint not found: set VXLINT, or put it on PATH, to compare its vet subset with go vet")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go not found: go vet is the reference of this comparison")
	}
	t.Logf("comparing %s with go vet", bin)
	dir := fixture(t, parityFiles)
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	opts := Options{Dir: dir, Linter: bin}

	cmd := exec.CommandContext(t.Context(), "go", append(append([]string{"vet"}, vetFlags...), "./...")...)
	cmd.Dir = dir
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	_ = cmd.Run()
	var want []string
	for _, line := range strings.Split(out.String(), "\n") {
		if m := vetLine.FindStringSubmatch(line); m != nil {
			want = append(want, filepath.Base(m[1])+":"+m[2]+": "+m[3])
		}
	}
	found, err := runLinter(t.Context(), opts, bin, "-rules", "none", "-typed", vetAnalyzers, dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range found {
		_, msg, _ := strings.Cut(f.Message, ": ")
		got = append(got, filepath.Base(f.File)+":"+strconv.Itoa(f.Line)+": "+msg)
	}
	sort.Strings(want)
	sort.Strings(got)
	if len(want) != 12 {
		t.Fatalf("go vet reported %d findings, the fixture is built for 12:\n%s", len(want), out.String())
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("vxlint differs from go vet in %s\nvxlint:\n%s\ngo vet:\n%s", dir, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
