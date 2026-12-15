package build_test

import (
	"archive/zip"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/kit/load"
	"github.com/versatile-sh/vxc/test/build"
)

const (
	infoStart = "BUILDINFO-START\n"
	infoEnd   = "BUILDINFO-END\n"
)

const infoTest = "package p\n\nimport (\n\t\"fmt\"\n\t\"runtime/debug\"\n\t\"testing\"\n)\n\nfunc TestInfo(t *testing.T) {\n\tbi, ok := debug.ReadBuildInfo()\n\tif !ok {\n\t\tt.Fatal(\"no build info\")\n\t}\n\tfmt.Print(\"BUILDINFO-START\\n\" + bi.String() + \"BUILDINFO-END\\n\")\n}\n"

type moduleSource struct {
	path, version string
	files         map[string]string
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func publish(t *testing.T, proxy string, m moduleSource) {
	t.Helper()
	base := filepath.Join(proxy, filepath.FromSlash(m.path), "@v")
	if err := os.MkdirAll(base, 0o750); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{"go.mod": "module " + m.path + "\n\ngo 1.22\n"}
	for k, v := range m.files {
		files[k] = v
	}
	zf, err := os.Create(filepath.Join(base, m.version+".zip"))
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(zf)
	for name, body := range files {
		w, err := zw.Create(m.path + "@" + m.version + "/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zf.Close(); err != nil {
		t.Fatal(err)
	}
	writeFiles(t, base, map[string]string{
		m.version + ".info": `{"Version":"` + m.version + `","Time":"2020-01-01T00:00:00Z"}`,
		m.version + ".mod":  files["go.mod"],
		"list":              m.version + "\n",
	})
}

func goIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "go", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

func moduleEnv(t *testing.T) {
	t.Helper()
	proxy := t.TempDir()
	publish(t, proxy, moduleSource{path: "example.org/dep", version: "v1.2.3", files: map[string]string{"dep.go": "package dep\n\nconst Name = \"dep\"\n"}})
	publish(t, proxy, moduleSource{path: "example.org/user", version: "v1.0.0", files: map[string]string{"go.mod": "module example.org/user\n\ngo 1.22\n\nrequire example.org/dep v1.2.3\n", "user.go": "package user\n\nimport \"example.org/dep\"\n\nconst Name = dep.Name\n"}})
	publish(t, proxy, moduleSource{path: "example.org/alt", version: "v1.0.0", files: map[string]string{"dep.go": "package dep\n\nconst Name = \"alt\"\n"}})
	t.Setenv("GOPROXY", "file://"+filepath.ToSlash(proxy))
	t.Setenv("GOSUMDB", "off")
	t.Setenv("GOMODCACHE", t.TempDir())
	t.Setenv("GOFLAGS", "-modcacherw")
	t.Setenv("GOWORK", "off")
	t.Setenv("GOTOOLCHAIN", "local")
}

type infoCase struct {
	name     string
	goMod    string
	extra    map[string]string
	vendor   bool
	work     bool
	goFlags  []string
	instr    build.Instrument
	needsCgo bool
	envFile  string
	env      map[string]string
}

const baseMod = "module example.com/m\n\ngo 1.22\n\nrequire example.org/dep v1.2.3\n"

var infoCases = []infoCase{
	{name: "plain-module", goMod: baseMod},
	{name: "tags", goMod: baseMod, goFlags: []string{"-tags=foo,bar"}, instr: build.Instrument{Tags: []string{"foo", "bar"}}},
	{name: "trimpath", goMod: baseMod, goFlags: []string{"-trimpath"}, instr: build.Instrument{Trimpath: true}},
	{name: "ldflags", goMod: baseMod, goFlags: []string{"-ldflags=-X example.com/m/p.Tag=x"}, instr: build.Instrument{Ldflags: build.PackageFlags{"-X example.com/m/p.Tag=x"}}},
	{name: "gcflags", goMod: baseMod, goFlags: []string{"-gcflags=-N"}, instr: build.Instrument{Gcflags: build.PackageFlags{"-N"}}},
	{name: "asmflags", goMod: baseMod, goFlags: []string{"-asmflags=-D=X"}, instr: build.Instrument{Asmflags: build.PackageFlags{"-D=X"}}},
	{name: "cover", goMod: baseMod, goFlags: []string{"-cover"}, instr: build.Instrument{Cover: &build.Cover{Mode: "set"}}},
	{name: "race", goMod: baseMod, goFlags: []string{"-race"}, instr: build.Instrument{Race: true}, needsCgo: true},
	{name: "cgo-flags-from-the-environment", goMod: baseMod, env: map[string]string{"CGO_CFLAGS": "-O1", "CGO_LDFLAGS": "-g"}},
	{name: "cgo-flags-from-the-go-env-file", goMod: baseMod, envFile: "CGO_CFLAGS=-O2 -g\nCGO_CXXFLAGS=-Wall\n"},
	{name: "replace-with-a-module", goMod: baseMod + "\nreplace example.org/dep => example.org/alt v1.0.0\n"},
	{name: "replace-with-a-directory", goMod: baseMod + "\nreplace example.org/dep => ./dep\n", extra: map[string]string{"dep/go.mod": "module example.org/dep\n\ngo 1.22\n", "dep/dep.go": "package dep\n\nconst Name = \"local\"\n"}},
	{name: "vendor", goMod: baseMod, vendor: true},
	{name: "workspace", goMod: "module example.com/m\n\ngo 1.22\n\nrequire example.org/dep v1.2.3\n", work: true, extra: map[string]string{"w/go.mod": "module example.org/w\n\ngo 1.22\n", "w/w.go": "package w\n\nconst Name = \"w\"\n"}},
}

func TestANativeTestBinaryCarriesTheBuildInfoGoTestStamps(t *testing.T) {
	for _, c := range infoCases {
		t.Run(c.name, func(t *testing.T) {
			if c.needsCgo && !cgoAvailable(t) {
				if testing.Short() {
					t.Skip("cgo is not available")
				}
				t.Fatal("cgo is not available")
			}
			moduleEnv(t)
			for k, v := range c.env {
				t.Setenv(k, v)
			}
			if c.envFile != "" {
				file := filepath.Join(t.TempDir(), "env")
				writeFiles(t, filepath.Dir(file), map[string]string{"env": c.envFile})
				t.Setenv("GOENV", file)
			}
			root := t.TempDir()
			mdir := filepath.Join(root, "m")
			files := map[string]string{
				"go.mod":      c.goMod,
				"p/p.go":      "package p\n\nimport \"example.org/dep\"\n\nvar Tag string\n\nconst V = dep.Name\n",
				"p/p_test.go": infoTest,
			}
			for k, v := range c.extra {
				files[k] = v
			}
			if c.work {
				files["p/p.go"] = "package p\n\nimport (\n\t\"example.org/dep\"\n\t\"example.org/w\"\n)\n\nvar Tag string\n\nconst V = dep.Name + w.Name\n"
			}
			writeFiles(t, mdir, files)
			if c.work {
				goIn(t, mdir, "mod", "tidy", "-e")
				writeFiles(t, root, map[string]string{"go.work": "go 1.22\n\nuse (\n\t./m\n\t./m/w\n)\n"})
				t.Setenv("GOWORK", filepath.Join(root, "go.work"))
			} else {
				goIn(t, mdir, "mod", "tidy")
			}
			if c.vendor {
				goIn(t, mdir, "mod", "vendor")
			}
			pdir := filepath.Join(mdir, "p")
			ref := filepath.Join(t.TempDir(), "ref.test")
			goIn(t, pdir, append([]string{"test", "-c", "-o", ref}, append(c.goFlags, ".")...)...)
			bin := filepath.Join(t.TempDir(), "native.test")
			req := build.Request{
				Package:    build.Package{ImportPath: "example.com/m/p", Dir: pdir, ModulePath: "example.com/m", GoVersion: "1.22", GoFiles: []string{"p.go"}, TestGoFiles: []string{"p_test.go"}},
				Binary:     bin,
				Work:       t.TempDir(),
				Env:        os.Environ(),
				Instrument: c.instr,
			}
			if err := build.Build(t.Context(), req); err != nil {
				t.Fatal(err)
			}
			_, want := runBinary(t, ref, pdir, "-test.run=TestInfo", "-test.v=false")
			_, got := runBinary(t, bin, pdir, "-test.run=TestInfo", "-test.v=false")
			want, got = between(t, want), between(t, got)
			if want != got {
				t.Errorf("build info differs\ngo test -c:\n%s\nnative:\n%s", want, got)
			}
			if !strings.Contains(got, "path\texample.com/m/p.test\nmod\texample.com/m") {
				t.Errorf("build info does not name the test binary and its module:\n%s", got)
			}
		})
	}
}

func TestAScheduledTestBinaryCarriesTheModulesGoRecords(t *testing.T) {
	local := map[string]string{"dep/go.mod": "module example.org/dep\n\ngo 1.22\n", "dep/dep.go": "package dep\n\nconst Name = \"local\"\n"}
	cases := []struct {
		name, goMod string
		work        bool
		want        []string
	}{
		{name: "a module of the cache", goMod: baseMod, want: []string{"dep\texample.org/dep\tv1.2.3\th1:"}},
		{name: "a replacement by a version", goMod: baseMod + "\nreplace example.org/dep => example.org/alt v1.0.0\n", want: []string{"=>\texample.org/alt\tv1.0.0\th1:"}},
		{name: "a replacement of one version by a directory", goMod: baseMod + "\nreplace example.org/dep v1.2.3 => ./dep\n", want: []string{"=>\t./dep\t(devel)"}},
		{name: "a replacement by a directory", goMod: baseMod + "\nreplace example.org/dep => ./dep\n", want: []string{"=>\t./dep\t(devel)"}},
		{name: "an indirect dependency", goMod: "module example.com/m\n\ngo 1.22\n\nrequire example.org/user v1.0.0\n", want: []string{"dep\texample.org/dep\tv1.2.3\th1:", "dep\texample.org/user\tv1.0.0\th1:"}},
		{name: "a workspace", goMod: baseMod, work: true, want: []string{"dep\texample.org/dep\tv1.2.3\th1:"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			moduleEnv(t)
			root := t.TempDir()
			files := map[string]string{
				"go.mod":      c.goMod,
				"p/p.go":      "package p\n\nimport \"example.org/dep\"\n\nconst V = dep.Name\n",
				"p/p_test.go": infoTest,
			}
			if strings.Contains(c.goMod, "example.org/user") {
				files["p/p.go"] = "package p\n\nimport \"example.org/user\"\n\nconst V = user.Name\n"
			}
			maps.Copy(files, local)
			writeFiles(t, root, files)
			goIn(t, root, "mod", "tidy")
			if c.work {
				writeFiles(t, root, map[string]string{"go.work": "go 1.22\n\nuse .\n"})
				t.Setenv("GOWORK", filepath.Join(root, "go.work"))
			}
			pkg := build.Package{ImportPath: "example.com/m/p", Dir: filepath.Join(root, "p"), ModulePath: "example.com/m", GoVersion: "1.22", GoFiles: []string{"p.go"}, TestGoFiles: []string{"p_test.go"}}
			ref := filepath.Join(t.TempDir(), "p.test")
			goIn(t, pkg.Dir, "test", "-c", "-o", ref, ".")
			environ := os.Environ()
			vals := goEnvMap(t, root, environ)
			cfg := load.FromGoEnv(vals, root)
			cfg.Tests = true
			res, err := load.Load(cfg, pkg.ImportPath)
			if err != nil {
				t.Fatal(err)
			}
			src, err := build.SourceFromLoad(res, vals, cfg.Tags, root)
			if c.work != errors.Is(err, build.ErrUnsupported) || !c.work && err != nil {
				t.Fatalf("loaded graph: %v, workspace %v", err, c.work)
			}
			in, objs := build.Instrument{KeepDebug: true}, build.NewObjects(t.TempDir(), time.Now)
			b, err := build.ResolveScheduledFrom(t.Context(), root, environ, in, []build.Package{pkg}, objs, src)
			if err != nil {
				t.Fatal(err)
			}
			defer b.Close()
			bin := filepath.Join(t.TempDir(), "p.test")
			if err := build.Build(t.Context(), build.Request{Package: pkg, Binary: bin, Work: t.TempDir(), Env: environ, Instrument: in, Batch: b, Objects: objs}); err != nil {
				t.Fatal(err)
			}
			read := func(file string) string {
				_, info, _ := strings.Cut(goIn(t, root, "version", "-m", file), "\n")
				return info
			}
			want, got := read(ref), read(bin)
			if want != got {
				t.Errorf("go version -m differs\ngo test -c:\n%s\nscheduled:\n%s", want, got)
			}
			for _, line := range c.want {
				if !strings.Contains(want, line) {
					t.Errorf("go's own binary does not hold %q, so the case proves nothing:\n%s", line, want)
				}
			}
		})
	}
}

func between(t *testing.T, out string) string {
	t.Helper()
	_, rest, ok := strings.Cut(out, infoStart)
	if !ok {
		t.Fatalf("no build info in the output:\n%s", out)
	}
	info, _, ok := strings.Cut(rest, infoEnd)
	if !ok {
		t.Fatalf("unterminated build info:\n%s", out)
	}
	return info
}

func cgoAvailable(t *testing.T) bool {
	t.Helper()
	return strings.TrimSpace(goIn(t, t.TempDir(), "env", "CGO_ENABLED")) == "1"
}
