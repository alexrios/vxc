package build

import (
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/kit/load"
)

var unread = map[string]func(n *Node) bool{
	"GoFiles":           func(n *Node) bool { return isTestMain(n.ImportPath) },
	"CompiledGoFiles":   func(n *Node) bool { return isTestMain(n.ImportPath) },
	"DefaultGODEBUG":    func(n *Node) bool { return !isTestMain(n.ImportPath) },
	"CFiles":            func(n *Node) bool { return (n.DepOnly || n.Standard) && len(n.CgoFiles) > 0 },
	"CXXFiles":          func(n *Node) bool { return (n.DepOnly || n.Standard) && len(n.CgoFiles) > 0 },
	"HFiles":            func(n *Node) bool { return (n.DepOnly || n.Standard) && len(n.SFiles) == 0 },
	"IgnoredGoFiles":    func(n *Node) bool { return n.DepOnly || n.Standard },
	"IgnoredOtherFiles": func(n *Node) bool { return n.DepOnly || n.Standard },
}

func comparable(t *testing.T, n *Node, field string, v any) string {
	t.Helper()
	switch x := v.(type) {
	case []string:
		x = slices.Clone(x)
		if field == "Deps" {
			slices.Sort(x)
		}
		if field == "HFiles" && (n.DepOnly || n.Standard) {
			x = slices.DeleteFunc(x, func(h string) bool { return !slices.Contains(n.HFiles, h) })
		}
		return strings.Join(x, " ")
	case map[string]string:
		return strings.Join(slices.Sorted(func(yield func(string) bool) {
			for k, v := range x {
				if !yield(k + "=" + v) {
					return
				}
			}
		}), " ")
	case json.RawMessage:
		var m loadedModule
		if len(x) > 0 {
			if err := json.Unmarshal(x, &m); err != nil {
				t.Fatal(err)
			}
		}
		v = m
	}
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func sameGraphs(t *testing.T, dir string, patterns ...string) map[string]int {
	t.Helper()
	vals, err := goEnv(t.Context(), dir, os.Environ(), append([]string{"GOWORK", "GOMODCACHE", "GOFLAGS"}, toolEnv...)...)
	if err != nil {
		t.Fatal(err)
	}
	cfg := load.FromGoEnv(vals, dir)
	cfg.Tests = true
	res, err := load.Load(cfg, patterns...)
	if err != nil {
		t.Fatal(err)
	}
	src, err := SourceFromLoad(res, vals, cfg.Tags, dir)
	if err != nil {
		t.Fatal(err)
	}
	want, err := LoadGraph(t.Context(), dir, os.Environ(), []string{"-buildvcs=false"}, patterns)
	if err != nil {
		t.Fatal(err)
	}
	if a, b := slices.Sorted(maps.Keys(want.nodes)), slices.Sorted(maps.Keys(src.Graph.nodes)); !slices.Equal(a, b) {
		t.Fatalf("go list reports %d packages and the loaded graph %d", len(a), len(b))
	}
	filled := map[string]int{}
	for _, id := range want.Order() {
		w, g := want.nodes[id], src.Graph.nodes[id]
		for _, f := range reflect.VisibleFields(reflect.TypeFor[Node]()) {
			if skip := unread[f.Name]; f.Anonymous || skip != nil && skip(w) {
				continue
			}
			wv := reflect.ValueOf(*w).FieldByIndex(f.Index)
			a, b := comparable(t, w, f.Name, wv.Interface()), comparable(t, w, f.Name, reflect.ValueOf(*g).FieldByIndex(f.Index).Interface())
			if a != b {
				t.Errorf("%s of %s\n go list %.400s\n loaded  %.400s", f.Name, id, a, b)
			}
			if !wv.IsZero() {
				filled[f.Name]++
			}
		}
	}
	return filled
}

func TestTheLoadedGraphHoldsEveryFieldGoListReports(t *testing.T) {
	if module := os.Getenv("VXTEST_GRAPH_MODULE"); module != "" {
		t.Logf("fields compared in %s: %v", module, sameGraphs(t, module, "./..."))
		return
	}
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", "-mod=mod")
	t.Setenv("CGO_ENABLED", "1")
	dir := t.TempDir()
	for name, body := range map[string]string{
		"go.mod":              "module example.com/m\n\ngo 1.21\n\nrequire example.com/dep v0.0.0\n\nreplace example.com/dep => ./dep\n",
		"dep/go.mod":          "module example.com/dep\n\ngo 1.20\n",
		"dep/dep.go":          "package dep\n",
		"dep/dep_windows.go":  "package dep\n",
		"p/p.go":              "package p\n\nimport _ \"example.com/dep\"\n",
		"p/never.go":          "//go:build never\n\npackage p\n",
		"p/p_windows.go":      "package p\n",
		"p/in_test.go":        "package p\n",
		"p/x_test.go":         "package p_test\n\nimport _ \"example.com/m/q\"\n",
		"p/never_test.go":     "//go:build never\n\npackage p_test\n",
		"q/q.go":              "package q\n\nimport _ \"example.com/m/p\"\n",
		"asm/a.go":            "package asm\n",
		"asm/a_amd64.s":       "#include \"textflag.h\"\n",
		"asm/a_arm64.s":       "#include \"textflag.h\"\n",
		"asm/a.h":             "#define A 1\n",
		"asm/a_windows.h":     "#define A 2\n",
		"withc/c.go":          "package withc\n\n// int one(void);\nimport \"C\"\n\nfunc One() int { return int(C.one()) }\n",
		"withc/one.c":         "int one(void) { return 1; }\n",
		"withc/one_windows.c": "int one(void) { return 2; }\n",
		"withc/one.h":         "int one(void);\n",
		"cmd/main.go":         "package main\n\nimport _ \"embed\"\n\n//go:embed text.txt\nvar s string\n\nfunc main() { println(s) }\n",
		"cmd/text.txt":        "text\n",
		"cmd/main_test.go":    "package main\n",
	} {
		file := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	filled := sameGraphs(t, dir, "./...")
	for _, f := range reflect.VisibleFields(reflect.TypeFor[Node]()) {
		if !f.Anonymous && filled[f.Name] == 0 && !slices.Contains([]string{"Export", "Error", "CXXFiles", "SysoFiles"}, f.Name) {
			t.Errorf("no package of the fixture fills %s, so dropping it would go unseen", f.Name)
		}
	}
}

func TestAScheduledBuildVetsTheFilesBuildTagsExclude(t *testing.T) {
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", "")
	dir := t.TempDir()
	for name, body := range map[string]string{
		"go.mod":      "module example.com/m\n\ngo 1.21\n",
		"p/p.go":      "package p\n",
		"p/p_test.go": "package p\n\nimport \"testing\"\n\nfunc TestP(t *testing.T) {}\n",
		"p/never.go":  "//go:build never\n// +build other\n\npackage p\n",
	} {
		file := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const finding = "+build lines do not match //go:build condition"
	cmd := exec.CommandContext(t.Context(), "go", "test", "./p")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), finding) {
		t.Fatalf("go test must report %q: %v\n%s", finding, err, out)
	}
	vals, err := goEnv(t.Context(), dir, os.Environ(), append([]string{"GOWORK", "GOMODCACHE", "GOFLAGS"}, toolEnv...)...)
	if err != nil {
		t.Fatal(err)
	}
	cfg := load.FromGoEnv(vals, dir)
	cfg.Tests = true
	res, err := load.Load(cfg, "./p")
	if err != nil {
		t.Fatal(err)
	}
	src, err := SourceFromLoad(res, vals, cfg.Tags, dir)
	if err != nil {
		t.Fatal(err)
	}
	p := Package{ImportPath: "example.com/m/p", Dir: filepath.Join(dir, "p"), ModulePath: "example.com/m", GoVersion: "1.21", GoFiles: []string{"p.go"}, TestGoFiles: []string{"p_test.go"}}
	in := Instrument{Vet: &Vet{Flags: []string{"-buildtags"}, Explicit: true, Dir: filepath.Join(t.TempDir(), "vet")}}
	objs := NewObjects(t.TempDir(), time.Now)
	b, err := ResolveScheduledFrom(t.Context(), dir, os.Environ(), in, []Package{p}, objs, src)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	err = Build(t.Context(), Request{Package: p, Binary: filepath.Join(t.TempDir(), "p.test"), Work: t.TempDir(), Env: os.Environ(), Instrument: in, Batch: b, Objects: objs})
	if err == nil || !strings.Contains(err.Error(), finding) {
		t.Fatalf("got %v, want the vet finding %q", err, finding)
	}
}
