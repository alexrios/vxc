package build_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/test/build"
)

const farSource = `package r

type Base struct{ N int }

func (b Base) Plus() int { return b.N + 10 }

func Small() int { return 1 }

func Same[T any](v T, n int) int { return n + 100 }

const C = 1

type Wide = int32

//go:noinline
func Deep() int { return 1000 }
`

var throughAnother = fixture{name: "through", goVersion: "1.26", files: map[string]string{
	"r/r.go":      farSource,
	"q/q.go":      "package q\n\nimport \"example.com/m/r\"\n\ntype E struct{ r.Base }\n\nfunc New() E { return E{r.Base{N: 5}} }\n\nfunc Plus() int { return New().Plus() }\n\nfunc Small() int { return r.Small() }\n\nfunc Generic() int { return r.Same(\"x\", 1) }\n\nconst C = r.C\n\nvar W r.Wide\n\nfunc Deep() int { return r.Deep() }\n",
	"p/p.go":      "package p\n\nimport \"example.com/m/q\"\n\nfunc All() []any {\n\t_, late := any(q.New()).(interface{ Late() })\n\treturn []any{q.New().Plus(), q.Plus(), q.Small(), q.Generic(), q.C, q.W, q.Deep(), late}\n}\n",
	"p/p_test.go": "package p\n\nimport \"testing\"\n\nfunc TestIn(t *testing.T) { t.Logf(\"in %v %T\", All(), All()[5]) }\n",
	"p/x_test.go": "package p_test\n\nimport (\n\t\"testing\"\n\n\t\"example.com/m/p\"\n\t\"example.com/m/q\"\n)\n\nfunc TestOut(t *testing.T) { t.Logf(\"out %v %d %d\", p.All(), q.New().Plus(), q.Generic()) }\n",
}, goFiles: []string{"p.go"}, testGoFiles: []string{"p_test.go"}, xtestGoFiles: []string{"x_test.go"}}

func slots(t *testing.T, dir string) map[string]bool {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, e := range entries {
		out[e.Name()] = true
	}
	return out
}

func TestWhatAnIndirectImportChangesReachesTheTestBinaryThroughTheDirectOne(t *testing.T) {
	f := throughAnother
	dir, kept, wiped := setup(t, f), t.TempDir(), t.TempDir()
	source := filepath.Join(dir, "r", "r.go")
	standard := fixture{name: "standard", goVersion: "1.26", files: map[string]string{
		"p/p.go": "package p\n", "p/p_test.go": "package p\n\nimport \"testing\"\n\nfunc TestNothing(*testing.T) {}\n",
	}, goFiles: []string{"p.go"}, testGoFiles: []string{"p_test.go"}}
	if _, err := scheduledBuild(t, standard, setup(t, standard), build.NewObjects(wiped, time.Now), build.Instrument{}); err != nil {
		t.Fatal(err)
	}
	std := slots(t, wiped)
	for _, step := range []struct{ name, old, new, in, out string }{
		{"as it is", "", "", "in [15 15 1 101 1 0 1000 false] int32", "out [15 15 1 101 1 0 1000 false] 15 101"},
		{"the inlined body of a promoted method", "b.N + 10 ", "b.N + 20 ", "in [25 25 1 101 1 0 1000 false] int32", "] 25 101"},
		{"the inlined body of a function", "return 1 ", "return 7 ", "in [15 15 7 101 1 0 1000 false] int32", "] 15 101"},
		{"the body of a generic function", "n + 100", "n + 200", "in [15 15 1 201 1 0 1000 false] int32", "] 15 201"},
		{"a constant", "C = 1", "C = 8", "in [15 15 1 101 8 0 1000 false] int32", "] 15 101"},
		{"an alias", "= int32", "= int64", "in [15 15 1 101 1 0 1000 false] int64", "] 15 101"},
		{"the method set of an embedded type", "type Wide", "func (Base) Late() {}\n\ntype Wide", "in [15 15 1 101 1 0 1000 true] int32", "] 15 101"},
		{"a body no importer sees", "return 1000 ", "return 2000 ", "in [15 15 1 101 1 0 2000 false] int32", "] 15 101"},
		{"back", "", "", "in [15 15 1 101 1 0 1000 false] int32", "] 15 101"},
	} {
		text := strings.Replace(farSource, step.old, step.new, 1)
		if step.old != "" && text == farSource {
			t.Fatalf("%s: the edit changes nothing", step.name)
		}
		if err := os.WriteFile(source, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		bin, err := scheduledBuild(t, f, dir, build.NewObjects(kept, time.Now), build.Instrument{})
		if err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		if _, out := runBinary(t, bin, filepath.Join(dir, "p"), "-test.v=true"); !strings.Contains(out, step.in) || !strings.Contains(out, step.out) {
			t.Errorf("%s: want %q and %q, the binary printed:\n%s", step.name, step.in, step.out, out)
		}
		for name := range slots(t, wiped) {
			if !std[name] {
				if err := os.RemoveAll(filepath.Join(wiped, name)); err != nil {
					t.Fatal(err)
				}
			}
		}
		fresh, err := scheduledBuild(t, f, dir, build.NewObjects(wiped, time.Now), build.Instrument{})
		if err != nil {
			t.Fatal(err)
		}
		a, err := os.ReadFile(bin)
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(fresh)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(a, b) {
			t.Errorf("%s: the binary is not the one a build without kept archives makes", step.name)
		}
	}
}
