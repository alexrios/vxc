package build_test

import (
	"bytes"
	"debug/elf"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/test/build"
)

var mixedKeys = fixture{goVersion: "1.27", files: map[string]string{
	"d/d.go":      "package d\n\ntype A int\n\ntype B string\n\ntype C struct{ X, Y int }\n\nfunc Map[T, U any](in []T, f func(T) U) (out []U) {\n\tfor _, t := range in {\n\t\tout = append(out, f(t))\n\t}\n\treturn out\n}\n",
	"p/p.go":      "package p\n",
	"p/p_test.go": "package p\n\nimport (\n\t\"fmt\"\n\t\"io/fs\"\n\t\"net/http\"\n\t\"reflect\"\n\t\"testing\"\n\t\"time\"\n\n\t\"example.com/m/d\"\n)\n\ntype own int\n\nfunc TestMixedKeys(t *testing.T) {\n\tt.Log(fmt.Sprint(map[any]int{1: 1, \"a\": 2, 2.5: 3, true: 4, own(1): 5, d.A(1): 6, d.B(\"b\"): 7, d.C{}: 8, time.Second: 9, time.May: 10, time.Monday: 11, fs.FileMode(1): 12, reflect.Int: 13, http.StateNew: 14, d.Map([]int{1}, func(int) int8 { return 1 })[0]: 15}))\n}\n",
}, goFiles: []string{"p.go"}, testGoFiles: []string{"p_test.go"}}

func goTestRuns(t *testing.T, dir string) string {
	t.Helper()
	ref, script := filepath.Join(t.TempDir(), "ref.test"), filepath.Join(t.TempDir(), "take.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\ncp \"$1\" \""+ref+"\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "go", "test", "-count=1", "-vet=off", "-exec="+script, ".")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go test: %v\n%s", err, out)
	}
	return ref
}

func TestAStrippedTestBinaryHoldsTheCodeAndTypesOfTheOneGoTestRuns(t *testing.T) {
	env(t)
	dir := setup(t, mixedKeys)
	ref := goTestRuns(t, filepath.Join(dir, "p"))
	own, err := scheduledBuild(t, mixedKeys, dir, build.NewObjects(t.TempDir(), time.Now), build.Instrument{})
	if err != nil {
		t.Fatal(err)
	}
	want, got := sections(t, ref), sections(t, own)
	for _, name := range []string{".text", ".rodata", ".go.type", ".gopclntab", ".go.func", ".data", ".noptrdata"} {
		if len(want[name]) == 0 {
			t.Fatalf("the binary of go test has no section %s", name)
		}
		if !bytes.Equal(want[name], got[name]) {
			t.Errorf("section %s: %d bytes in go's, %d in ours, or other content", name, len(want[name]), len(got[name]))
		}
	}
	_, wantOut := runBinary(t, ref, dir, "-test.v")
	_, gotOut := runBinary(t, own, dir, "-test.v")
	if durations.ReplaceAllString(wantOut, "D") != durations.ReplaceAllString(gotOut, "D") {
		t.Errorf("go test prints\n%s\nours\n%s", wantOut, gotOut)
	}
}

func sections(t *testing.T, path string) map[string][]byte {
	t.Helper()
	f, err := elf.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out := map[string][]byte{}
	for _, s := range f.Sections {
		if s.Type == elf.SHT_NOBITS {
			continue
		}
		if out[s.Name], err = s.Data(); err != nil {
			t.Fatal(err)
		}
	}
	return out
}
