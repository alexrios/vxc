package app_test

import (
	"debug/elf"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
)

var tracer = map[string]string{
	"go.mod":      "module example.com/s\n\ngo 1.22\n",
	"p/p.go":      "package p\n\nimport (\n\t\"runtime\"\n\t\"strconv\"\n)\n\nfunc Where() string {\n\t_, file, line, _ := runtime.Caller(0)\n\treturn file + \":\" + strconv.Itoa(line)\n}\n",
	"p/p_test.go": "package p\n\nimport (\n\t\"runtime\"\n\t\"strings\"\n\t\"testing\"\n)\n\nfunc TestWhere(t *testing.T) {\n\tt.Log(Where(), runtime.FuncForPC(0) == nil)\n\tif !strings.HasSuffix(Where(), \"p.go:9\") {\n\t\tt.Fatal(Where())\n\t}\n}\n\nfunc TestFails(t *testing.T) {\n\tt.Run(\"sub\", func(t *testing.T) { t.Error(\"red\") })\n}\n\nfunc TestPanics(t *testing.T) {\n\tvar m map[string]int\n\tm[\"x\"]++\n}\n",
}

func elfSections(t *testing.T, bin string) []string {
	t.Helper()
	f, err := elf.Open(bin)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []string
	for _, s := range f.Sections {
		out = append(out, s.Name)
	}
	return out
}

func TestTestBinariesAreLinkedAsGoTestLinksThem(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("reads ELF sections")
	}
	env(t)
	dir := t.TempDir()
	write(t, dir, tracer)
	git(t, dir, "init", "-q", "-b", "main")
	cache := t.TempDir()
	if code, out, errOut := run(t, dir, "-all", "-cache", cache, "--", "-count=1"); code != 1 {
		t.Fatalf("code %d out %q err %q", code, out, errOut)
	}
	kept, _ := filepath.Glob(filepath.Join(os.Getenv("VXTEST_BINARY_CACHE"), "*", "*"))
	if len(kept) != 1 {
		t.Fatalf("one kept binary expected: %q", kept)
	}
	got := elfSections(t, kept[0])
	for _, s := range got {
		if strings.HasPrefix(s, ".debug_") || strings.HasPrefix(s, ".zdebug_") || s == ".symtab" {
			t.Fatalf("go test links the binaries it runs with -s -w; vxtest's has %s: %q", s, got)
		}
	}
}

var volatile = regexp.MustCompile(`\d+\.\d+s|0x[0-9a-f]+|goroutine \d+`)

func outputs(t *testing.T, stream string) []string {
	t.Helper()
	var out []string
	for line := range strings.SplitSeq(stream, "\n") {
		var e struct{ Action, Test, Output string }
		if json.Unmarshal([]byte(line), &e) != nil || e.Action == "" {
			continue
		}
		out = append(out, e.Action+" "+e.Test+" "+volatile.ReplaceAllString(e.Output, "_"))
	}
	slices.Sort(out)
	return out
}

func TestStrippedBinariesPrintWhatGoTestPrints(t *testing.T) {
	env(t)
	dir := t.TempDir()
	write(t, dir, tracer)
	git(t, dir, "init", "-q", "-b", "main")
	for _, flags := range [][]string{{"-json", "-count=1"}, {"-json", "-count=1", "-race"}} {
		if slices.Contains(flags, "-race") && os.Getenv("CGO_ENABLED") == "0" {
			continue
		}
		cmd := exec.CommandContext(t.Context(), "go", append(append([]string{"test"}, flags...), "./...")...)
		cmd.Dir = dir
		want, _ := cmd.Output()
		code, got, errOut := run(t, dir, append([]string{"-all", "--"}, flags...)...)
		if code != 1 {
			t.Fatalf("%q: code %d err %q", flags, code, errOut)
		}
		if w, g := outputs(t, string(want)), outputs(t, got); !slices.Equal(w, g) {
			t.Fatalf("%q: output differs from go test\ngo test: %q\nvxtest:  %q", flags, w, g)
		}
	}
}
