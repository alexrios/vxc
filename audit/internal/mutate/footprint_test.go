package mutate

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/golist"
)

const fpLib = `package demo

import "sync"

var seq int

var lock sync.Mutex

var base = Compute()

func Compute() int { return 4 }

func Next() int {
	seq++
	return seq
}

func Add(a, b int) int {
	lock.Lock()
	defer lock.Unlock()
	_ = limit
	return a + b
}

var limit = 10

func Locked() int {
	lock.Lock()
	defer lock.Unlock()
	return 1
}
`

const fpTests = `package demo

import (
	"os"
	"testing"
)

func TestAdd(t *testing.T)   { _ = Add(1, 2) }
func TestSlow(t *testing.T)  { _ = loop(1000) }
func TestNext(t *testing.T)  { _ = Next() }
func TestNext2(t *testing.T) { _ = Next() }
func TestLocked(t *testing.T) { _ = Locked() }
func TestOS(t *testing.T)    { _, _ = os.ReadFile("x") }

func loop(n int) int {
	s := limit
	for i := 0; i < n; i++ {
		s += i
	}
	return s
}
`

func fpFixture(t *testing.T) (*footprint, *pkgRun) {
	t.Helper()
	dir := t.TempDir()
	for name, src := range map[string]string{"demo.go": fpLib, "demo_test.go": fpTests} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p := &pkgRun{pkg: golist.Package{ImportPath: "demo", Dir: dir, GoFiles: []string{"demo.go"}, TestGoFiles: []string{"demo_test.go"}}}
	return buildFootprint([]*pkgRun{p}), p
}

var fpAll = []string{"TestAdd", "TestSlow", "TestNext", "TestNext2", "TestOS", "TestLocked"}

func TestIndependentTestsSkipsOnlyWhatCannotObserveTheMutant(t *testing.T) {
	f, p := fpFixture(t)
	cases := []struct {
		name string
		line int
		keep []string
		want []string
	}{
		{"mutant in a stateless function that shares a read-only variable", 22, []string{"TestAdd"}, []string{"TestLocked", "TestNext", "TestNext2", "TestSlow"}},
		{"mutant in a stateful function keeps its sharers", 14, []string{"TestNext"}, []string{"TestAdd", "TestLocked", "TestSlow"}},
		{"mutant reached by a package variable initializer", 11, []string{"TestAdd"}, nil},
	}
	for _, c := range cases {
		keep := map[string]bool{}
		for _, n := range c.keep {
			keep[n] = true
		}
		got := f.independentTests(p, "demo.go", c.line, fpAll, keep)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: skipped %v, want %v", c.name, got, c.want)
		}
	}
}

func TestIndependentTestsNeverSkipsImpureTests(t *testing.T) {
	f, p := fpFixture(t)
	got := f.independentTests(p, "demo.go", 22, fpAll, map[string]bool{"TestAdd": true})
	if slices.Contains(got, "TestOS") {
		t.Fatalf("a test that reads the file system was skipped: %v", got)
	}
}

func TestIndependentTestsSkipsNothingWhenASourceFileDoesNotParse(t *testing.T) {
	_, p := fpFixture(t)
	if err := os.WriteFile(filepath.Join(p.pkg.Dir, "demo.go"), []byte("package demo\nfunc ("), 0o644); err != nil {
		t.Fatal(err)
	}
	f := buildFootprint([]*pkgRun{p})
	if got := f.independentTests(p, "demo.go", 22, fpAll, map[string]bool{"TestAdd": true}); got != nil {
		t.Fatalf("skipped %v from an unparsable package", got)
	}
}
