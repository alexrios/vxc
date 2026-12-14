package mutate

import (
	"fmt"
	"sort"
	"testing"
)

func verdicts(t *testing.T, fixture, builder string) []string {
	t.Helper()
	root, pkgs := loadFixtureDir(t, "testdata/"+fixture, "./...")
	out, err := Run(t.Context(), Options{Root: root, Jobs: 2, Selection: "cover", Operators: "all", Builder: builder}, pkgs)
	if err != nil {
		t.Fatalf("%s %s: %v", fixture, builder, err)
	}
	var keys []string
	for _, m := range out.Mutants {
		keys = append(keys, fmt.Sprint(m.Key, m.Status))
	}
	sort.Strings(keys)
	return keys
}

func TestBuildersGiveTheSameVerdicts(t *testing.T) {
	if testing.Short() {
		t.Skip("builds modules")
	}
	for _, fixture := range []string{"sample", "xpkg"} {
		t.Run(fixture, func(t *testing.T) {
			want := verdicts(t, fixture, BuilderGo)
			before := nativeBuilt.Load()
			got := verdicts(t, fixture, BuilderNative)
			if nativeBuilt.Load() == before {
				t.Fatal("the native builder built nothing: every build went back to go test -c")
			}
			if len(want) == 0 {
				t.Fatal("no mutants")
			}
			if fmt.Sprint(want) != fmt.Sprint(got) {
				for i := range min(len(want), len(got)) {
					if want[i] != got[i] {
						t.Errorf("go %s, native %s", want[i], got[i])
					}
				}
				t.Fatalf("go builder gave %d verdicts, native %d, and they differ", len(want), len(got))
			}
		})
	}
}

func TestUnknownBuilderIsRefused(t *testing.T) {
	if _, err := normalize(Options{Root: ".", Builder: "x"}); err == nil {
		t.Fatal("want an error")
	}
}
