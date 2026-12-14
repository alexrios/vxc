package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func cacheEntries(t *testing.T, goCache, engine string) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	for _, pattern := range []string{vetFactsGlob(engine), filepath.Join("obj", "*", "*.a")} {
		files, err := filepath.Glob(filepath.Join(goCache, "vxtest", pattern))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			out[f] = true
		}
	}
	return out
}

func newEntries(before, after map[string]bool) (vet, objects int) {
	for f := range after {
		if before[f] {
			continue
		}
		if !strings.Contains(f, string(filepath.Separator)+"obj"+string(filepath.Separator)) {
			vet++
		} else {
			objects++
		}
	}
	return vet, objects
}

func chain(a string) map[string]string {
	return map[string]string{
		"go.mod":      "module example.com/m\n\ngo 1.24\n",
		"a/a.go":      a,
		"a/a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {\n\tif A() < 1 {\n\t\tt.Fatal(A())\n\t}\n}\n",
		"b/b.go":      "package b\n\nimport \"example.com/m/a\"\n\nfunc B() int { return a.A() * 10 }\n",
		"b/b_test.go": "package b\n\nimport (\n\t\"testing\"\n\n\t\"example.com/m/a\"\n)\n\nfunc TestB(t *testing.T) {\n\tif B() != a.A()*10 {\n\t\tt.Fatal(B())\n\t}\n}\n",
		"c/c.go":      "package c\n\nimport \"example.com/m/b\"\n\nfunc C() int { return b.B() + 1 }\n",
		"c/c_test.go": "package c\n\nimport (\n\t\"testing\"\n\n\t\"example.com/m/b\"\n)\n\nfunc TestC(t *testing.T) {\n\tif C() != b.B()+1 {\n\t\tt.Fatal(C())\n\t}\n}\n",
	}
}

func TestABodyOnlyChangeOfADependencyKeepsTheVetFactsAndObjectsOfItsDependents(t *testing.T) {
	eachVetEngine(t, func(t *testing.T, engine string) {
		t.Helper()
		aBodyOnlyChangeOfADependencyKeepsTheVetFactsAndObjectsOfItsDependents(t, engine)
	})
}

func aBodyOnlyChangeOfADependencyKeepsTheVetFactsAndObjectsOfItsDependents(t *testing.T, engine string) {
	t.Helper()
	bodyVet := 0
	cases := []struct {
		name   string
		edit   string
		vet    func(int) bool
		object func(int) bool
	}{
		{"no edit", "package a\n\n//go:noinline\nfunc A() int { return 1 }\n", func(n int) bool { return n == 0 }, func(n int) bool { return n == 0 }},
		{"a function body", "package a\n\n//go:noinline\nfunc A() int {\n\tn := 1\n\tn += 1\n\treturn n\n}\n", func(n int) bool {
			bodyVet = n
			if engine == "vxlint" {
				return n > 0
			}
			return n == 3
		}, func(n int) bool { return n == 0 }},
		{"an exported signature", "package a\n\n//go:noinline\nfunc A() int { return 1 }\n\nfunc Added(n int) int { return n }\n", func(n int) bool {
			if engine == "vxlint" {
				return n > bodyVet
			}
			return n >= 6
		}, func(n int) bool { return true }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env(t)
			t.Setenv("VXTEST_VET_CACHE", "")
			t.Setenv("VXTEST_OBJECT_CACHE", "")
			goCache := t.TempDir()
			t.Setenv("GOCACHE", goCache)
			dir := coverRepo(t, chain("package a\n\n//go:noinline\nfunc A() int { return 1 }\n"))
			if code, out, errOut := run(t, dir, "-all", "-build", "native", "-cache", t.TempDir(), "./..."); code != 0 {
				t.Fatalf("first run: code %d out %q err %q", code, out, errOut)
			}
			before := cacheEntries(t, goCache, engine)
			old := time.Now().Add(-time.Hour)
			for f := range before {
				if err := os.Chtimes(f, old, old); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(dir, "a", "a.go"), []byte(tc.edit), 0o600); err != nil {
				t.Fatal(err)
			}
			code, out, errOut := run(t, dir, "-all", "-build", "native", "-cache", t.TempDir(), "./...")
			if code != 0 {
				t.Fatalf("second run: code %d out %q err %q", code, out, errOut)
			}
			for _, p := range []string{"example.com/m/a", "example.com/m/b", "example.com/m/c"} {
				if !strings.Contains(out, "ok  \t"+p) {
					t.Errorf("%s did not pass after the edit: %q", p, out)
				}
			}
			vet, objects := newEntries(before, cacheEntries(t, goCache, engine))
			if !tc.vet(vet) || !tc.object(objects) {
				t.Fatalf("%s: %d vet fact(s) and %d object(s) were recomputed", tc.name, vet, objects)
			}
		})
	}
}
