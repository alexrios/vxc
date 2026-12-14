package mutate

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"
)

func enumerated(t *testing.T, fixture, loader string) []string {
	t.Helper()
	root, pkgs := loadFixtureDir(t, "testdata/"+fixture, "./...")
	out, err := Run(t.Context(), Options{Root: root, Enumerate: true, Operators: "all", TypeLoader: loader, CacheDir: ""}, pkgs)
	if err != nil {
		t.Fatalf("%s %s: %v", fixture, loader, err)
	}
	var keys []string
	for _, m := range out.Mutants {
		keys = append(keys, fmt.Sprint(m.Key, m.Operator, m.File, m.Line, m.Original, m.Replacement))
	}
	sort.Strings(keys)
	return keys
}

func TestTypeLoadersEnumerateTheSameMutants(t *testing.T) {
	for _, fixture := range []string{"sample", "xpkg", "consts", "ports", "edge", "cgomod"} {
		t.Run(fixture, func(t *testing.T) {
			want, got := enumerated(t, fixture, TypeLoaderGo), enumerated(t, fixture, TypeLoaderVxc)
			if len(want) == 0 {
				t.Fatal("no mutants enumerated")
			}
			if fmt.Sprint(want) != fmt.Sprint(got) {
				t.Fatalf("go loader gave %d mutants, vxc loader %d", len(want), len(got))
			}
		})
	}
}

func TestUnknownTypeLoaderIsRefused(t *testing.T) {
	if _, err := normalize(Options{Root: ".", TypeLoader: "x"}); err == nil {
		t.Fatal("want an error")
	}
}

func listSet(t *testing.T, ctx context.Context, opts Options, dir string, paths []string, tests bool) (map[string]string, map[string]string) {
	t.Helper()
	args := []string{"-e", "-deps", "-json=ImportPath,Dir,GoFiles,CgoFiles,TestGoFiles,XTestGoFiles,ForTest"}
	if tests {
		args = append(args, "-test")
	}
	res := runCommand(ctx, dir, childEnv(opts.Env), 0, "go", opts.goArgs("list", append(args, paths...)...)...)
	if res.Err != nil {
		t.Fatalf("go list: %v", res.Err)
	}
	var want map[string]string
	want = map[string]string{}
	dec := json.NewDecoder(bytes.NewReader(res.Out))
	for dec.More() {
		var p struct {
			ImportPath, Dir                              string
			GoFiles, CgoFiles, TestGoFiles, XTestGoFiles []string
		}
		if err := dec.Decode(&p); err != nil {
			t.Fatal(err)
		}
		files := append(append(append(append([]string(nil), p.GoFiles...), p.CgoFiles...), p.TestGoFiles...), p.XTestGoFiles...)
		sort.Strings(files)
		want[p.ImportPath] = fmt.Sprint(p.Dir, files)
	}
	return want, kitSet(t, ctx, opts, dir, paths, tests)
}

func kitSet(t *testing.T, ctx context.Context, opts Options, dir string, paths []string, tests bool) map[string]string {
	t.Helper()
	got := map[string]string{}
	for _, p := range kitLoad(ctx, opts, dir, paths, tests) {
		files := append(append(append(append([]string(nil), p.GoFiles...), p.CgoFiles...), p.TestGoFiles...), p.XTestGoFiles...)
		sort.Strings(files)
		got[p.ImportPath] = fmt.Sprint(p.Dir, files)
	}
	return got
}

func TestKitLoadListsWhatGoListLists(t *testing.T) {
	dir := os.Getenv("VXAUDIT_LISTCHECK_DIR")
	paths := []string{"./..."}
	if dir == "" {
		dir, _ = loadFixtureDir(t, "testdata/sample", "./...")
	} else if v := os.Getenv("VXAUDIT_LISTCHECK_PATHS"); v != "" {
		paths = strings.Fields(v)
	}
	for _, tags := range []string{"", "integration,e2e"} {
		for _, tests := range []bool{false, true} {
			t.Run(fmt.Sprint("tags=", tags, " tests=", tests), func(t *testing.T) {
				opts := Options{Tags: tags}
				want, got := listSet(t, t.Context(), opts, dir, paths, tests)
				if len(got) == 0 {
					t.Fatal("kit/load listed nothing")
				}
				for id, w := range want {
					if tests && (strings.Contains(id, ".test") || strings.Contains(id, " [")) {
						continue
					}
					if g, ok := got[id]; !ok || g != w {
						t.Errorf("%s: go list %s, kit/load %s (listed %v)", id, w, g, ok)
					}
				}
				for id := range got {
					if _, ok := want[id]; !ok && !strings.Contains(id, " [") && !strings.HasSuffix(id, ".test") {
						t.Errorf("%s: only kit/load lists it", id)
					}
				}
			})
		}
	}
}

func TestTypeLoadersAgreeOnLinkedPackages(t *testing.T) {
	root, pkgs := loadFixtureDir(t, "testdata/sample", "./...")
	for _, pkg := range pkgs {
		linked := func(loader string) map[string]bool {
			p := &pkgRun{pkg: pkg, opts: Options{Root: root, TypeLoader: loader}}
			got, ok := p.linkedPackages(t.Context())
			if !ok {
				t.Fatalf("%s %s: no linked packages", pkg.ImportPath, loader)
			}
			delete(got, "")
			return got
		}
		if want, got := linked(TypeLoaderGo), linked(TypeLoaderVxc); fmt.Sprint(sortedKeys(want)) != fmt.Sprint(sortedKeys(got)) {
			t.Errorf("%s: go %v, vxc %v", pkg.ImportPath, sortedKeys(want), sortedKeys(got))
		}
	}
}
