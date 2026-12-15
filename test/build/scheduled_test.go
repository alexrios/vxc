package build_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/kit/load"
	"github.com/versatile-sh/vxc/test/build"
)

func scheduledBuild(t *testing.T, f fixture, dir string, objs *build.Objects, in build.Instrument) (string, error) {
	t.Helper()
	environ := env(t)
	pkg := fixturePackage(f, dir)
	b, err := build.ResolveScheduled(t.Context(), pkg.Dir, environ, in, []build.Package{pkg}, objs)
	if err != nil {
		return "", err
	}
	defer b.Close()
	bin := filepath.Join(t.TempDir(), "scheduled.test")
	err = build.Build(t.Context(), build.Request{Package: pkg, Binary: bin, Work: t.TempDir(), Env: environ, Instrument: in, Batch: b, Objects: objs})
	return bin, err
}

func TestAScheduledTestBinaryBehavesLikeTheOneGoTestBuilds(t *testing.T) {
	for _, f := range fixtures {
		t.Run(f.name, func(t *testing.T) {
			env(t)
			dir := setup(t, f)
			ref := goTestBinary(t, filepath.Join(dir, "p"))
			bin, err := scheduledBuild(t, f, dir, build.NewObjects(t.TempDir(), time.Now), build.Instrument{})
			if err != nil {
				t.Fatal(err)
			}
			sameBehaviour(t, ref, bin, filepath.Join(dir, "p"))
		})
	}
}

func TestAScheduledTestBinaryWithVetOnBehavesLikeTheOneGoTestBuilds(t *testing.T) {
	f := fixtures[0]
	env(t)
	dir := setup(t, f)
	ref := goTestBinary(t, filepath.Join(dir, "p"))
	in := build.Instrument{Vet: &build.Vet{Dir: t.TempDir(), Now: time.Now}}
	bin, err := scheduledBuild(t, f, dir, build.NewObjects(t.TempDir(), time.Now), in)
	if err != nil {
		t.Fatal(err)
	}
	sameBehaviour(t, ref, bin, filepath.Join(dir, "p"))
}

func TestAScheduledBuildNeverReusesAStaleDependency(t *testing.T) {
	f := fixture{name: "stale", goVersion: "1.27", files: map[string]string{
		"q/q.go":      "package q\n\nconst V = 1\n",
		"p/p.go":      "package p\n\nimport \"example.com/m/q\"\n\nconst W = q.V\n",
		"p/p_test.go": "package p\n\nimport \"testing\"\n\nfunc TestW(t *testing.T) { t.Log(\"w\", W) }\n",
	}, goFiles: []string{"p.go"}, testGoFiles: []string{"p_test.go"}}
	dir := setup(t, f)
	objs := build.NewObjects(t.TempDir(), time.Now)
	for _, v := range []string{"1", "2", "1"} {
		if err := os.WriteFile(filepath.Join(dir, "q", "q.go"), []byte("package q\n\nconst V = "+v+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		bin, err := scheduledBuild(t, f, dir, objs, build.Instrument{})
		if err != nil {
			t.Fatal(err)
		}
		if _, out := runBinary(t, bin, filepath.Join(dir, "p"), "-test.v=true"); !strings.Contains(out, "w "+v) {
			t.Fatalf("q.V = %s, the binary printed:\n%s", v, out)
		}
	}
}

func TestAWarmScheduledBuildCompilesNothing(t *testing.T) {
	f := fixtures[1]
	dir := setup(t, f)
	cache := t.TempDir()
	if _, err := scheduledBuild(t, f, dir, build.NewObjects(cache, time.Now), build.Instrument{}); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Hour).Truncate(time.Second)
	if _, err := scheduledBuild(t, f, dir, build.NewObjects(cache, func() time.Time { return later }), build.Instrument{}); err != nil {
		t.Fatal(err)
	}
	kept := 0
	err := filepath.WalkDir(cache, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".a") {
			return err
		}
		kept++
		info, err := d.Info()
		if err == nil && !info.ModTime().Equal(later) {
			t.Errorf("%s was written again, not taken from the cache", p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if kept < 20 {
		t.Errorf("the cache holds %d archives, want the standard library closure of testing", kept)
	}
}

func TestAScheduledBuildLeavesNoWorkDirectoryInTheCache(t *testing.T) {
	f := fixtures[1]
	dir := setup(t, f)
	cache := t.TempDir()
	if _, err := scheduledBuild(t, f, dir, build.NewObjects(cache, time.Now), build.Instrument{}); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(cache)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".work-") {
			t.Errorf("the work directory %s outlived the batch", e.Name())
		}
	}
}

func TestAScheduledBuildNamesWhyItFallsBack(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		in    build.Instrument
		want  string
	}{
		{"race", nil, build.Instrument{Race: true}, "-race"},
		{"coverage", nil, build.Instrument{Cover: &build.Cover{Mode: "set"}}, "coverage"},
		{"trimpath", nil, build.Instrument{Trimpath: true}, "-trimpath"},
		{"gcflags", nil, build.Instrument{Gcflags: build.PackageFlags{"all=-N"}}, "-gcflags"},
		{"embed in a dependency with an overlay", map[string]string{"q/q.go": "package q\n\nimport _ \"embed\"\n\n//go:embed a.txt\nvar A string\n", "q/a.txt": "a\n", "p/p.go": "package p\n\nimport _ \"example.com/m/q\"\n"}, build.Instrument{Overlay: map[string]string{"/nowhere/a.go": "/elsewhere/a.go"}}, "embedded files"},
		{"a profile", map[string]string{"p/default.pgo": ""}, build.Instrument{}, "profile-guided"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			files := map[string]string{"p/p.go": "package p\n", "p/p_test.go": "package p\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n"}
			for k, v := range tc.files {
				files[k] = v
			}
			f := fixture{goVersion: "1.27", files: files, goFiles: []string{"p.go"}, testGoFiles: []string{"p_test.go"}}
			_, err := scheduledBuild(t, f, setup(t, f), nil, tc.in)
			if !errors.Is(err, build.ErrUnsupported) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want ErrUnsupported naming %q", err, tc.want)
			}
		})
	}
}

func TestAScheduledBuildOfADependencyThatImportsThePackageUnderTestIsUnsupported(t *testing.T) {
	f := fixture{goVersion: "1.27", files: map[string]string{
		"p/p.go":      "package p\n",
		"p/p_test.go": "package p\n\nimport (\n\t\"testing\"\n\n\t_ \"example.com/m/q\"\n)\n\nfunc TestA(t *testing.T) {}\n",
		"q/q.go":      "package q\n\nimport _ \"example.com/m/p\"\n",
	}, goFiles: []string{"p.go"}, testGoFiles: []string{"p_test.go"}}
	_, err := scheduledBuild(t, f, setup(t, f), build.NewObjects(t.TempDir(), time.Now), build.Instrument{})
	if !errors.Is(err, build.ErrUnsupported) {
		t.Fatalf("got %v, want ErrUnsupported", err)
	}
}

func TestAScheduledBuildLinksTheVendoredPackagesOfTheStandardLibrary(t *testing.T) {
	f := fixture{goVersion: "1.27", files: map[string]string{
		"p/p.go":      "package p\n\nimport \"net/http\"\n\nvar Status = http.StatusOK\n",
		"p/p_test.go": "package p\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) { t.Log(Status) }\n",
	}, goFiles: []string{"p.go"}, testGoFiles: []string{"p_test.go"}}
	env(t)
	t.Setenv("CGO_ENABLED", "0")
	dir := setup(t, f)
	ref := goTestBinary(t, filepath.Join(dir, "p"))
	bin, err := scheduledBuild(t, f, dir, build.NewObjects(t.TempDir(), time.Now), build.Instrument{})
	if err != nil {
		t.Fatal(err)
	}
	sameBehaviour(t, ref, bin, filepath.Join(dir, "p"))
}

func withCgo(t *testing.T) {
	t.Helper()
	env(t)
	t.Setenv("CGO_ENABLED", "1")
	out, err := exec.CommandContext(t.Context(), "go", "env", "CC").Output()
	if err != nil {
		t.Fatal(err)
	}
	if cc := strings.Fields(string(out)); len(cc) == 0 || exec.CommandContext(t.Context(), cc[0], "--version").Run() != nil {
		if os.Getenv("VXC_SKIP_CGO") != "" {
			t.Skip("no C compiler")
		}
		t.Fatalf("no C compiler (go env CC: %q), set VXC_SKIP_CGO to skip", out)
	}
}

func TestAScheduledBuildLinksTheCgoPackagesOfItsDependencies(t *testing.T) {
	ownCgo := "package q\n\n// static int two(void) { return 2; }\nimport \"C\"\n\nfunc Two() int { return int(C.two()) }\n"
	for name, files := range map[string]map[string]string{
		"net in the standard library": {
			"p/p.go":      "package p\n\nimport \"net/http\"\n\nvar Status = http.StatusOK\n",
			"p/p_test.go": "package p\n\nimport (\n\t\"net\"\n\t\"testing\"\n)\n\nfunc TestAdd(t *testing.T) {\n\taddrs, err := (&net.Resolver{}).LookupHost(t.Context(), \"127.0.0.1\")\n\tt.Log(Status, addrs, err)\n}\n",
		},
		"a package of the module": {
			"q/q.go":      ownCgo,
			"p/p.go":      "package p\n\nimport \"example.com/m/q\"\n\nfunc Two() int { return q.Two() }\n",
			"p/p_test.go": "package p\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) { t.Log(Two()) }\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			withCgo(t)
			f := fixture{goVersion: "1.27", files: files, goFiles: []string{"p.go"}, testGoFiles: []string{"p_test.go"}}
			dir := setup(t, f)
			ref := goTestBinary(t, filepath.Join(dir, "p"))
			bin, err := scheduledBuild(t, f, dir, build.NewObjects(t.TempDir(), time.Now), build.Instrument{})
			if err != nil {
				t.Fatal(err)
			}
			sameBehaviour(t, ref, bin, filepath.Join(dir, "p"))
		})
	}
}

func TestAScheduledBuildEmbedsTheFilesOfADependencyAndFollowsTheirContent(t *testing.T) {
	f := fixture{goVersion: "1.27", files: map[string]string{
		"q/q.go":             "package q\n\nimport \"embed\"\n\n//go:embed greeting.txt\nvar Greeting string\n\n//go:embed static\nvar Static embed.FS\n",
		"q/greeting.txt":     "hello\n",
		"q/static/a.txt":     "a\n",
		"q/static/sub/b.txt": "b\n",
		"q/static/.hidden":   "h\n",
		"p/p.go":             "package p\n\nimport _ \"example.com/m/q\"\n",
		"p/p_test.go":        "package p\n\nimport (\n\t\"io/fs\"\n\t\"testing\"\n\n\t\"example.com/m/q\"\n)\n\nfunc TestEmbed(t *testing.T) {\n\terr := fs.WalkDir(q.Static, \".\", func(p string, d fs.DirEntry, err error) error {\n\t\tif err == nil && !d.IsDir() {\n\t\t\tb, _ := q.Static.ReadFile(p)\n\t\t\tt.Log(p, string(b))\n\t\t}\n\t\treturn err\n\t})\n\tt.Log(q.Greeting, err)\n}\n",
	}, goFiles: []string{"p.go"}, testGoFiles: []string{"p_test.go"}}
	dir := setup(t, f)
	objs := build.NewObjects(t.TempDir(), time.Now)
	for _, edit := range []struct{ name, file, body string }{
		{"first", "q/greeting.txt", "hello\n"},
		{"content", "q/greeting.txt", "bye\n"},
		{"content in a directory", "q/static/sub/b.txt", "c\n"},
		{"new file in a directory", "q/static/sub/n.txt", "n\n"},
		{"reverted", "q/greeting.txt", "hello\n"},
	} {
		t.Run(edit.name, func(t *testing.T) {
			if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(edit.file)), []byte(edit.body), 0o600); err != nil {
				t.Fatal(err)
			}
			ref := goTestBinary(t, filepath.Join(dir, "p"))
			bin, err := scheduledBuild(t, f, dir, objs, build.Instrument{})
			if err != nil {
				t.Fatal(err)
			}
			sameBehaviour(t, ref, bin, filepath.Join(dir, "p"))
		})
	}
}

func recompiledFixture() fixture {
	return fixture{goVersion: "1.27", files: map[string]string{
		"p/p.go":       "package p\n\ntype T struct{ N int }\n\nvar hidden = 1\n\nfunc Hidden() int { return hidden }\n",
		"p/in_test.go": "package p\n\nfunc SetHidden(n int) { hidden = n }\n",
		"p/x_test.go":  "package p_test\n\nimport (\n\t\"testing\"\n\n\t\"example.com/m/p\"\n\t\"example.com/m/r\"\n)\n\nfunc TestShared(t *testing.T) {\n\tp.SetHidden(7)\n\tvar v p.T = r.New()\n\tt.Log(v.N, r.Greeting, r.Addr, r.Hidden(), r.Logf(\"%d\", 1))\n\tif r.Hidden() != 7 {\n\t\tt.Fatal(\"r uses another copy of p\")\n\t}\n}\n",
		"q/q.go":       "package q\n\nimport \"example.com/m/p\"\n\nfunc Hidden() int { return p.Hidden() }\n\nfunc New() p.T { return p.T{N: 1} }\n",
		"r/greet.txt":  "hello\n",
		"r/embed.go":   "package r\n\nimport _ \"embed\"\n\n//go:embed greet.txt\nvar Greeting string\n",
		"r/r.go":       "package r\n\nimport (\n\t\"fmt\"\n\t\"net\"\n\n\t\"example.com/m/p\"\n\t\"example.com/m/q\"\n)\n\nvar Addr = net.ParseIP(\"127.0.0.1\").String()\n\nfunc Hidden() int { return q.Hidden() }\n\nfunc New() p.T { return q.New() }\n\nfunc Logf(f string, a ...any) string { return fmt.Sprintf(f, a...) }\n",
	}, goFiles: []string{"p.go"}, testGoFiles: []string{"in_test.go"}, xtestGoFiles: []string{"x_test.go"}}
}

func TestAScheduledBuildRecompilesTheDependenciesThatImportThePackageUnderTest(t *testing.T) {
	f := recompiledFixture()
	env(t)
	dir := setup(t, f)
	objs := build.NewObjects(t.TempDir(), time.Now)
	for _, edit := range []struct{ name, file, from, to string }{
		{"first", "", "", ""},
		{"the deepest variant changes", "q/q.go", "N: 1", "N: 2"},
		{"the package under test changes", "p/p.go", "return hidden", "return hidden + 0"},
		{"an embedded file of a variant changes", "r/greet.txt", "hello", "goodbye"},
		{"its test file changes", "p/in_test.go", "hidden = n", "hidden = n + 0"},
		{"reverted", "q/q.go", "N: 2", "N: 1"},
	} {
		t.Run(edit.name, func(t *testing.T) {
			if edit.file != "" {
				file := filepath.Join(dir, filepath.FromSlash(edit.file))
				raw, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				next := strings.Replace(string(raw), edit.from, edit.to, 1)
				if next == string(raw) {
					t.Fatalf("%s does not hold %q", edit.file, edit.from)
				}
				if err := os.WriteFile(file, []byte(next), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			ref := goTestBinary(t, filepath.Join(dir, "p"))
			for _, in := range []build.Instrument{{}, {Vet: &build.Vet{Dir: t.TempDir(), Now: time.Now}}} {
				bin, err := scheduledBuild(t, f, dir, objs, in)
				if err != nil {
					t.Fatal(err)
				}
				sameBehaviour(t, ref, bin, filepath.Join(dir, "p"))
			}
		})
	}
}

func TestAScheduledBuildVetsWithTheFactsOfARecompiledDependency(t *testing.T) {
	f := recompiledFixture()
	f.files["p/x_test.go"] = strings.Replace(f.files["p/x_test.go"], "r.Logf(\"%d\", 1)", "r.Logf(\"%d\", \"no number\")", 1)
	dir := setup(t, f)
	_, err := scheduledBuild(t, f, dir, build.NewObjects(t.TempDir(), time.Now), build.Instrument{Vet: &build.Vet{Flags: []string{"-printf"}, Explicit: true, Dir: t.TempDir(), Now: time.Now}})
	var vet *build.VetError
	if !errors.As(err, &vet) || !strings.Contains(vet.Output, "Logf format %d has arg") {
		t.Fatalf("got %v, want the printf report go vet gives for a wrapper in a recompiled dependency", err)
	}
}

func TestAScheduledBuildLeavesCoverageOfRecompiledPackagesToGo(t *testing.T) {
	for _, external := range []bool{false, true} {
		t.Run(fmt.Sprintf("only external tests %v", external), func(t *testing.T) {
			f := recompiledFixture()
			f.files["cov/cov.go"] = "package cov\n\nimport _ \"runtime/coverage\"\n"
			if external {
				delete(f.files, "p/in_test.go")
				f.testGoFiles = nil
				f.files["p/x_test.go"] = strings.Replace(f.files["p/x_test.go"], "\tp.SetHidden(7)\n", "", 1)
			}
			environ := env(t)
			dir := setup(t, f)
			pkg := fixturePackage(f, dir)
			vals := goEnvMap(t, dir, environ)
			cfg := load.FromGoEnv(vals, dir)
			cfg.Tests = true
			res, err := load.Load(cfg, pkg.ImportPath, "example.com/m/cov")
			if err != nil {
				t.Fatal(err)
			}
			src, err := build.SourceFromLoad(res, vals, cfg.Tags, dir)
			if err != nil {
				t.Fatal(err)
			}
			in, objs := build.Instrument{Cover: &build.Cover{Mode: "set"}}, build.NewObjects(t.TempDir(), time.Now)
			b, err := build.ResolveScheduledFrom(t.Context(), dir, environ, in, []build.Package{pkg}, objs, src)
			if err != nil {
				t.Fatal(err)
			}
			defer b.Close()
			err = build.Build(t.Context(), build.Request{Package: pkg, Binary: filepath.Join(t.TempDir(), "p.test"), Work: t.TempDir(), Env: environ, Instrument: in, Batch: b, Objects: objs})
			if !errors.Is(err, build.ErrUnsupported) || !strings.Contains(err.Error(), "coverage with the test variant of") {
				t.Fatalf("got %v, want ErrUnsupported naming coverage", err)
			}
		})
	}
}

func TestAScheduledBuildLeavesAnOverlaidRecompiledPackageToGo(t *testing.T) {
	f := recompiledFixture()
	dir := setup(t, f)
	shadow := filepath.Join(t.TempDir(), "q.go")
	if err := os.WriteFile(shadow, []byte(strings.Replace(f.files["q/q.go"], "N: 1", "N: 9", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	in := build.Instrument{Overlay: map[string]string{filepath.Join(dir, "q", "q.go"): shadow}}
	_, err := scheduledBuild(t, f, dir, build.NewObjects(t.TempDir(), time.Now), in)
	if !errors.Is(err, build.ErrUnsupported) || !strings.Contains(err.Error(), "-overlay") {
		t.Fatalf("got %v, want ErrUnsupported naming -overlay", err)
	}
}
