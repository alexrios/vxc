package gocache_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/test/gocache"
)

func writeFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"go.mod":          "module fixture\n\ngo 1.20\n",
		"leaf/leaf.go":    "package leaf\n\nfunc Answer() int { return 42 }\n",
		"mid/mid.go":      "package mid\n\nimport (\n\t\"fixture/leaf\"\n\t\"net/http\"\n)\n\nfunc Code() int { return leaf.Answer() + http.StatusOK }\n",
		"mid/mid_test.go": "package mid\n\nimport \"testing\"\n\nfunc TestCode(t *testing.T) { _ = Code() }\n",
	}
	for name, body := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func goEnv(cache string) []string {
	return append(os.Environ(), "GOCACHE="+cache, "GOFLAGS=-mod=mod", "GOWORK=off", "GOTOOLCHAIN=local")
}

func run(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	cmd := exec.Command("go", args...)
	cmd.Dir, cmd.Env = dir, env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

func TestComputedActionIDsEqualTheOnesGoUses(t *testing.T) {
	dir := writeFixture(t)
	cache := t.TempDir()
	env := goEnv(cache)
	graph := filepath.Join(t.TempDir(), "graph.json")
	run(t, dir, env, "test", "-count=1", "-debug-actiongraph="+graph, "./...")

	raw, err := os.ReadFile(graph)
	if err != nil {
		t.Fatal(err)
	}
	var nodes []struct{ Mode, Package, ActionID, BuildID string }
	if err := json.Unmarshal(raw, &nodes); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{}
	for _, n := range nodes {
		if n.Mode == "build" && n.ActionID != "" {
			want[n.ActionID] = n.BuildID
		}
	}
	if len(want) < 50 {
		t.Fatalf("action graph has %d build actions, expected the std closure of net/http", len(want))
	}

	ctx := t.Context()
	genv, cacheDir, err := gocache.LoadEnv(ctx, dir, env)
	if err != nil {
		t.Fatal(err)
	}
	pkgs, err := gocache.ListPackages(ctx, dir, env, "./...")
	if err != nil {
		t.Fatal(err)
	}
	res := gocache.NewResolver(gocache.Cache{Dir: cacheDir, Now: time.Now}, genv, time.Now).Resolve(t.Context(), pkgs)

	hits := 0
	for _, p := range pkgs {
		r := res[p.ID]
		if r.Hit {
			hits++
			if r.ActionID == [32]byte{} {
				continue
			}
			if want[r.ActionString()] != r.BuildID {
				t.Errorf("%s: build id %q, go recorded %q", p.ID, r.BuildID, want[r.ActionString()])
			}
			continue
		}
		if r.Reason == gocache.ReasonUnsupport && strings.HasSuffix(p.ImportPath, ".test") {
			continue
		}
		if r.ActionID != [32]byte{} {
			if _, ok := want[r.ActionString()]; ok {
				t.Errorf("%s: computed a real action ID but missed: %s %s", p.ID, r.Reason, r.Detail)
			}
		}
	}
	if hits < len(want)/2 {
		t.Fatalf("only %d lookups hit for %d go build actions: the action ID formula drifted from this go toolchain", hits, len(want))
	}
	for _, id := range []string{"fixture/leaf", "fixture/mid [fixture/mid.test]", "net/http"} {
		if r := res[id]; r == nil || !r.Hit {
			t.Errorf("%s: not found in GOCACHE (%v)", id, r)
		}
	}
}

func TestStoredObjectIsFoundByGo(t *testing.T) {
	dir := writeFixture(t)
	cache := t.TempDir()
	env := goEnv(cache)
	ctx := t.Context()

	genv, cacheDir, err := gocache.LoadEnv(ctx, dir, env)
	if err != nil {
		t.Fatal(err)
	}
	pkgs, err := gocache.ListPackages(ctx, dir, env, "./leaf")
	if err != nil {
		t.Fatal(err)
	}
	var leaf *gocache.Package
	for _, p := range pkgs {
		if p.ImportPath == "fixture/leaf" {
			leaf = p
		}
	}
	if leaf == nil {
		t.Fatal("fixture/leaf not listed")
	}
	r := gocache.NewResolver(gocache.Cache{Dir: cacheDir, Now: time.Now}, genv, time.Now)
	id := r.Resolve(t.Context(), []*gocache.Package{leaf})[leaf.ID]
	if id.Hit || id.ActionID == [32]byte{} {
		t.Fatalf("empty cache: %+v", id)
	}
	placeholder := id.ActionString() + "/" + id.ActionString()
	obj := filepath.Join(t.TempDir(), "leaf.a")
	run(t, dir, env, "tool", "compile", "-p", "fixture/leaf", "-buildid", placeholder, "-pack", "-complete", "-o", obj, filepath.Join(dir, "leaf", "leaf.go"))
	stored, err := r.Store(t.Context(), leaf, nil, obj)
	if err != nil {
		t.Fatal(err)
	}
	again := r.Resolve(t.Context(), []*gocache.Package{leaf})[leaf.ID]
	if !again.Hit || again.BuildID != stored.BuildID {
		t.Fatalf("stored object not found by the lookup: %+v", again)
	}
	out := run(t, dir, env, "build", "-x", "./leaf")
	if strings.Contains(out, "-p fixture/leaf") {
		t.Fatalf("go recompiled fixture/leaf although its object was stored:\n%s", out)
	}
	graph := filepath.Join(t.TempDir(), "graph.json")
	run(t, dir, env, "build", "-debug-actiongraph="+graph, "./leaf")
	raw, err := os.ReadFile(graph)
	if err != nil {
		t.Fatal(err)
	}
	var nodes []struct{ Mode, Package, ActionID, BuildID string }
	if err := json.Unmarshal(raw, &nodes); err != nil {
		t.Fatal(err)
	}
	for _, n := range nodes {
		if n.Mode == "build" && n.Package == "fixture/leaf" && n.BuildID != stored.BuildID {
			t.Errorf("go reports build id %q, stored %q", n.BuildID, stored.BuildID)
		}
	}
}

func TestHashCacheNeverServesAStaleSourceHash(t *testing.T) {
	dir := writeFixture(t)
	env := goEnv(t.TempDir())
	genv, cacheDir, err := gocache.LoadEnv(t.Context(), dir, env)
	if err != nil {
		t.Fatal(err)
	}
	hashes := filepath.Join(t.TempDir(), "hashes")
	resolve := func(now time.Time) string {
		pkgs, err := gocache.ListPackages(t.Context(), dir, env, "./leaf")
		if err != nil {
			t.Fatal(err)
		}
		r := gocache.NewResolver(gocache.Cache{Dir: cacheDir}, genv, func() time.Time { return now })
		r.HashCache = hashes
		for _, p := range pkgs {
			if p.ImportPath == "fixture/leaf" {
				return r.Resolve(t.Context(), pkgs)[p.ID].ActionString()
			}
		}
		t.Fatal("fixture/leaf not listed")
		return ""
	}
	future := time.Now().Add(time.Hour)
	first := resolve(future)
	if again := resolve(future); again != first {
		t.Fatalf("same sources, ids %s and %s", first, again)
	}
	if _, err := os.Stat(hashes); err != nil {
		t.Fatalf("hash cache not written: %v", err)
	}
	leaf := filepath.Join(dir, "leaf", "leaf.go")
	if err := os.WriteFile(leaf, []byte("package leaf\n\nfunc Answer() int { return 43 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if changed := resolve(future); changed == first {
		t.Fatal("an edited source kept its cached hash")
	}
}

func TestLookupGivesTheActionIDOfAMissFromItsDependencies(t *testing.T) {
	dir := writeFixture(t)
	env := goEnv(t.TempDir())
	genv, cacheDir, err := gocache.LoadEnv(t.Context(), dir, env)
	if err != nil {
		t.Fatal(err)
	}
	pkgs, err := gocache.ListPackages(t.Context(), dir, env, "./leaf")
	if err != nil {
		t.Fatal(err)
	}
	var leaf *gocache.Package
	for _, p := range pkgs {
		if p.ImportPath == "fixture/leaf" {
			leaf = p
		}
	}
	r := gocache.NewResolver(gocache.Cache{Dir: cacheDir, Now: time.Now}, genv, time.Now)
	byTree := r.Resolve(t.Context(), []*gocache.Package{leaf})[leaf.ID]
	one := r.Lookup(t.Context(), leaf, nil)
	if one.Hit || one.ActionID == [32]byte{} || one.ActionID != byTree.ActionID {
		t.Fatalf("lookup %+v, resolve %+v", one, byTree)
	}
	covered := *leaf
	covered.CoverMode = "set"
	if c := r.Lookup(t.Context(), &covered, nil); c.Hit || c.ActionID != [32]byte{} || c.Reason != gocache.ReasonUnsupport {
		t.Fatalf("a coverage-instrumented package was resolved: %+v", c)
	}
	if bad := r.Lookup(t.Context(), leaf, []string{"x"}); bad.Hit || bad.ActionID != [32]byte{} {
		t.Fatalf("mismatched dependency list accepted: %+v", bad)
	}
}
