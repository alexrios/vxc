package app_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/test/trace"
)

func linkedByGo(t *testing.T, traceFile, pkg string) bool {
	t.Helper()
	b, err := os.ReadFile(traceFile)
	if err != nil {
		t.Fatal(err)
	}
	var tr trace.Trace
	if err := json.Unmarshal(b, &tr); err != nil {
		t.Fatal(err)
	}
	pk := tr.Packages[pkg]
	return pk != nil && pk.Phases[trace.Link] != nil
}

func TestANativeBuildRunsLikeGoTestWithoutGoTestC(t *testing.T) {
	buildModeRunsLikeGoTestWithoutGoTestC(t, "native")
}

func TestAScheduledBuildRunsLikeGoTestWithoutGoTestC(t *testing.T) {
	buildModeRunsLikeGoTestWithoutGoTestC(t, "scheduled")
}

func buildModeRunsLikeGoTestWithoutGoTestC(t *testing.T, mode string) {
	t.Helper()
	dir := repo(t)
	write(t, dir, map[string]string{"r/r.go": "package r\n", "r/r_test.go": reportOrderTests})
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "native")
	for _, flags := range [][]string{{"-count=1"}, {"-count=1", "-json"}} {
		t.Setenv("VXTEST_BINARY_CACHE", t.TempDir())
		cmd := exec.CommandContext(t.Context(), "go", slices.Concat([]string{"test"}, flags, []string{"./a", "./r"})...)
		cmd.Dir = dir
		want, _ := cmd.Output()
		tf := filepath.Join(t.TempDir(), "trace.json")
		code, got, errOut := run(t, dir, slices.Concat([]string{"-all", "-build", mode, "-cache", t.TempDir(), "-trace", tf, "./a", "./r", "--"}, flags)...)
		w, g := goTestTimes.ReplaceAllString(string(want), "T"), goTestTimes.ReplaceAllString(got, "T")
		if slices.Contains(flags, "-json") {
			w, g = strings.Join(normalizeJSON(string(want)), "\n"), strings.Join(normalizeJSON(got), "\n")
		}
		if code != 1 || w != g {
			t.Fatalf("%v: code %d\ngo test:\n%s\nvxtest:\n%s\nstderr %q", flags, code, w, g, errOut)
		}
		if linkedByGo(t, tf, "example.com/m/r") {
			t.Fatalf("%v: example.com/m/r was linked by go test -c", flags)
		}
	}
}

func TestAnUnknownBuildModeIsAUsageError(t *testing.T) {
	dir := repo(t)
	if code, _, errOut := run(t, dir, "-build", "bazel", "-dry-run"); code != 2 || !strings.Contains(errOut, `unknown -build "bazel": go, native or scheduled`) {
		t.Fatalf("code %d err %q", code, errOut)
	}
}

func TestANativeBuildWithTagsLinksTheTaggedFilesLikeGoTest(t *testing.T) {
	dir := repo(t)
	write(t, dir, map[string]string{
		"g/on.go":     "//go:build feat\n\npackage g\n\nfunc F() int { return 1 }\n",
		"g/off.go":    "//go:build !feat\n\npackage g\n\nfunc F() int { return 0 }\n",
		"g/g_test.go": "package g\n\nimport \"testing\"\n\nfunc TestF(t *testing.T) {\n\tif F() != 1 {\n\t\tt.Fatal(F())\n\t}\n}\n",
	})
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "tags")
	cmd := exec.CommandContext(t.Context(), "go", "test", "-count=1", "-tags", "feat", "./g")
	cmd.Dir = dir
	want, err := cmd.Output()
	if err != nil {
		t.Fatalf("go test: %v\n%s", err, want)
	}
	code, got, errOut := run(t, dir, "-all", "-build", "native", "-cache", t.TempDir(), "./g", "--", "-count=1", "-tags", "feat")
	if w, g := goTestTimes.ReplaceAllString(string(want), "T"), goTestTimes.ReplaceAllString(got, "T"); code != 0 || w != g {
		t.Fatalf("code %d\ngo test:\n%s\nvxtest:\n%s\nstderr %q", code, w, g, errOut)
	}
}

var raceLines = regexp.MustCompile(`(?m)^(--- FAIL.*|FAIL.*|ok .*|WARNING: DATA RACE|\s+testing\.go:\d+: race detected.*)$`)

func nativeMatchesGoTest(t *testing.T, dir string, goflags string, pkgs []string, flags []string, filter func(string) string) (code int, traceFile string) {
	t.Helper()
	return nativeMatchesGoTestStderr(t, dir, goflags, pkgs, flags, filter, false)
}

var vxtestLines = regexp.MustCompile(`(?m)^vxtest: .*\n`)

func nativeMatchesGoTestStderr(t *testing.T, dir string, goflags string, pkgs []string, flags []string, filter func(string) string, stderr bool) (code int, traceFile string) {
	t.Helper()
	t.Setenv("GOFLAGS", goflags)
	cmd := exec.CommandContext(t.Context(), "go", slices.Concat([]string{"test", "-count=1"}, flags, pkgs)...)
	cmd.Dir = dir
	var goErr bytes.Buffer
	cmd.Stderr = &goErr
	want, _ := cmd.Output()
	tf := filepath.Join(t.TempDir(), "trace.json")
	code, got, errOut := run(t, dir, slices.Concat([]string{"-all", "-build", "native", "-cache", t.TempDir(), "-trace", tf}, pkgs, []string{"--", "-count=1"}, flags)...)
	if w, g := filter(string(want)), filter(got); w != g {
		t.Fatalf("code %d\ngo test:\n%s\nvxtest:\n%s\nstderr %q", code, w, g, errOut)
	}
	if w, g := goErr.String(), vxtestLines.ReplaceAllString(errOut, ""); stderr && w != g {
		t.Fatalf("code %d\ngo test stderr:\n%s\nvxtest stderr:\n%s", code, w, g)
	}
	return code, tf
}

func timesOnly(s string) string { return goTestTimes.ReplaceAllString(s, "T") }

func raceOnly(s string) string {
	found := raceLines.FindAllString(s, -1)
	for i, l := range found {
		found[i] = strings.TrimSuffix(timesOnly(l+"\n"), "\n")
	}
	return strings.Join(found, "\n")
}

func raceRepo(t *testing.T) string {
	t.Helper()
	if out, err := exec.CommandContext(t.Context(), "go", "env", "CGO_ENABLED").Output(); err != nil || string(out) != "1\n" {
		if os.Getenv("VXC_SKIP_CGO") != "" {
			t.Skip("cgo is disabled")
		}
		t.Fatalf("cgo is disabled, set VXC_SKIP_CGO to skip: %v", err)
	}
	dir := repo(t)
	write(t, dir, map[string]string{
		"rc/rc.go":      "package rc\n",
		"rc/rc_test.go": "package rc\n\nimport \"testing\"\n\nfunc TestRace(t *testing.T) {\n\tvar n int\n\tdone := make(chan bool)\n\tgo func() {\n\t\tn++\n\t\tdone <- true\n\t}()\n\tn++\n\t<-done\n}\n",
		"ok/ok.go":      "package ok\n",
		"ok/ok_test.go": "package ok\n\nimport \"testing\"\n\nfunc TestOK(t *testing.T) {}\n",
	})
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "race")
	return dir
}

func TestANativeBuildWithRaceReportsADataRaceLikeGoTest(t *testing.T) {
	dir := raceRepo(t)
	for _, c := range []struct{ goflags, flags string }{{"", "-race"}, {"-race", ""}} {
		var flags []string
		if c.flags != "" {
			flags = []string{c.flags}
		}
		code, tf := nativeMatchesGoTest(t, dir, c.goflags, []string{"./ok", "./rc"}, flags, raceOnly)
		if code != 1 {
			t.Fatalf("%q %q: code %d, want 1", c.goflags, c.flags, code)
		}
		if linkedByGo(t, tf, "example.com/m/rc") {
			t.Fatalf("%q %q: example.com/m/rc was linked by go test -c", c.goflags, c.flags)
		}
	}
}

func TestANativeBuildWithGoflagsTagsLinksTheTaggedFilesLikeGoTest(t *testing.T) {
	dir := repo(t)
	write(t, dir, map[string]string{
		"g/on.go":     "//go:build feat\n\npackage g\n\nfunc F() int { return 1 }\n",
		"g/off.go":    "//go:build !feat\n\npackage g\n\nfunc F() int { return 0 }\n",
		"g/g_test.go": "package g\n\nimport \"testing\"\n\nfunc TestF(t *testing.T) {\n\tif F() != 1 {\n\t\tt.Fatal(F())\n\t}\n}\n",
	})
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "tags")
	code, tf := nativeMatchesGoTest(t, dir, "-tags=feat", []string{"./g"}, nil, timesOnly)
	if code != 0 || linkedByGo(t, tf, "example.com/m/g") {
		t.Fatalf("code %d, linked by go %v", code, linkedByGo(t, tf, "example.com/m/g"))
	}
}

func TestANativeBuildWithAnUnsupportedGoflagFallsBackToGoTest(t *testing.T) {
	dir := repo(t)
	write(t, dir, map[string]string{"r/r.go": "package r\n", "r/r_test.go": reportOrderTests})
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "native")
	code, tf := nativeMatchesGoTest(t, dir, "-compiler=gc", []string{"./r"}, nil, timesOnly)
	if code != 1 || !linkedByGo(t, tf, "example.com/m/r") {
		t.Fatalf("code %d, want 1 and go test -c linking example.com/m/r", code)
	}
}

var summaryLines = regexp.MustCompile(`(?m)^(--- FAIL.*|FAIL.*|ok .*|fatal error: .*|panic: .*)$`)

func summaryOnly(s string) string {
	found := summaryLines.FindAllString(s, -1)
	for i, l := range found {
		found[i] = strings.TrimSuffix(timesOnly(l+"\n"), "\n")
	}
	return strings.Join(found, "\n")
}

const checkptrLib = "package lib\n\nimport \"unsafe\"\n\n//go:noinline\nfunc Bad() bool {\n\tb := make([]byte, 16)\n\tp := (*[1]*int)(unsafe.Pointer(&b[1]))\n\treturn p[0] != nil\n}\n"

func TestANativeBuildWithGoflagsBuildsLikeGoTest(t *testing.T) {
	cases := map[string]struct {
		files   map[string]string
		goflags string
		flags   []string
		pkgs    []string
		pkg     string
		code    int
		goLinks bool
	}{
		"unscoped gcflags reach a command-line package that is only a dependency": {
			files: map[string]string{
				"lib/lib.go":      checkptrLib,
				"use/use.go":      "package use\n\nimport \"example.com/m/lib\"\n\nfunc Use() bool { return lib.Bad() }\n",
				"use/use_test.go": "package use\n\nimport \"testing\"\n\nfunc TestUse(t *testing.T) { _ = Use() }\n",
			},
			goflags: "-gcflags=-d=checkptr", pkgs: []string{"./lib", "./use"}, pkg: "example.com/m/use", code: 1,
		},
		"pattern gcflags": {
			files: map[string]string{
				"lib/lib.go":      checkptrLib,
				"use/use.go":      "package use\n\nimport \"example.com/m/lib\"\n\nfunc Use() bool { return lib.Bad() }\n",
				"use/use_test.go": "package use\n\nimport \"testing\"\n\nfunc TestUse(t *testing.T) { _ = Use() }\n",
			},
			goflags: "-gcflags=example.com/m/lib=-d=checkptr", pkgs: []string{"./use"}, pkg: "example.com/m/use", code: 1,
		},
		"ldflags -X": {
			files: map[string]string{
				"v/v.go":      "package v\n\nvar V = \"unset\"\n",
				"v/v_test.go": "package v\n\nimport \"testing\"\n\nfunc TestV(t *testing.T) {\n\tif V != \"set\" {\n\t\tt.Fatal(V)\n\t}\n}\n",
			},
			goflags: "-ldflags=-X=example.com/m/v.V=set", pkgs: []string{"./v"}, pkg: "example.com/m/v",
		},
		"trimpath": {
			files: map[string]string{
				"tp/tp.go":      "package tp\n",
				"tp/tp_test.go": "package tp\n\nimport (\n\t\"runtime\"\n\t\"strings\"\n\t\"testing\"\n)\n\nfunc TestTrimmed(t *testing.T) {\n\t_, file, _, _ := runtime.Caller(0)\n\tif !strings.HasPrefix(file, \"example.com/m/tp/\") {\n\t\tt.Fatal(file)\n\t}\n}\n",
			},
			goflags: "-trimpath", pkgs: []string{"./tp"}, pkg: "example.com/m/tp",
		},
		"modfile in GOFLAGS": {
			files:   modfileFiles,
			goflags: "-modfile=alt.mod", pkgs: []string{"./w"}, pkg: "example.com/m/w", goLinks: true,
		},
		"modfile on the command line falls back": {
			files: modfileFiles,
			flags: []string{"-modfile=alt.mod"}, pkgs: []string{"./w"}, pkg: "example.com/m/w", goLinks: true,
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			dir := repo(t)
			write(t, dir, c.files)
			git(t, dir, "add", ".")
			git(t, dir, "commit", "-q", "-m", "flags")
			code, tf := nativeMatchesGoTest(t, dir, c.goflags, c.pkgs, c.flags, summaryOnly)
			if code != c.code {
				t.Fatalf("code %d, want %d", code, c.code)
			}
			if got := linkedByGo(t, tf, c.pkg); got != c.goLinks {
				t.Fatalf("%s linked by go test -c: %v, want %v", c.pkg, got, c.goLinks)
			}
		})
	}
}

var modfileFiles = map[string]string{
	"go.mod":      "module example.com/m\n\ngo 1.22\n\nrequire example.com/dep v0.0.0\n\nreplace example.com/dep => ./dep1\n",
	"alt.mod":     "module example.com/m\n\ngo 1.22\n\nrequire example.com/dep v0.0.0\n\nreplace example.com/dep => ./dep2\n",
	"dep1/go.mod": "module example.com/dep\n\ngo 1.22\n",
	"dep1/dep.go": "package dep\n\nfunc V() int { return 1 }\n",
	"dep2/go.mod": "module example.com/dep\n\ngo 1.22\n",
	"dep2/dep.go": "package dep\n\nfunc V() int { return 2 }\n",
	"w/w.go":      "package w\n\nimport \"example.com/dep\"\n\nfunc W() int { return dep.V() }\n",
	"w/w_test.go": "package w\n\nimport \"testing\"\n\nfunc TestW(t *testing.T) {\n\tif W() != 2 {\n\t\tt.Fatal(W())\n\t}\n}\n",
}

var stackNoise = regexp.MustCompile(`0x[0-9a-f]+\??|goroutine \d+`)

func TestANativePanicPrintsTheStackPathsGoTestDoes(t *testing.T) {
	for _, flags := range [][]string{{"-count=1"}, {"-count=1", "-trimpath"}} {
		dir := repo(t)
		write(t, dir, map[string]string{"p/p.go": "package p\n\nfunc Boom() { panic(\"boom\") }\n", "p/p_test.go": "package p\n\nimport \"testing\"\n\nfunc TestBoom(t *testing.T) { Boom() }\n"})
		git(t, dir, "add", ".")
		git(t, dir, "commit", "-q", "-m", "panic")
		t.Setenv("GOROOT", "")
		cmd := exec.CommandContext(t.Context(), "go", slices.Concat([]string{"test"}, flags, []string{"./p"})...)
		cmd.Dir = dir
		want, _ := cmd.Output()
		code, got, errOut := run(t, dir, slices.Concat([]string{"-all", "-build", "native", "-cache", t.TempDir(), "./p", "--"}, flags)...)
		clean := func(s string) string { return stackNoise.ReplaceAllString(goTestTimes.ReplaceAllString(s, "T"), "N") }
		if code != 1 || clean(string(want)) != clean(got) || !strings.Contains(got, "runtime/panic.go") || strings.Contains(got, "$GOROOT") {
			t.Fatalf("%v: code %d\ngo test:\n%s\nvxtest:\n%s\nstderr %q", flags, code, want, got, errOut)
		}
	}
}

const vetWrapper = "package logw\n\nimport \"fmt\"\n\nfunc Logf(format string, args ...any) { fmt.Printf(format, args...) }\n"

func TestANativeBuildVetsAPrintfWrapperInACgoDependencyLikeGoTest(t *testing.T) {
	eachVetEngine(t, func(t *testing.T, _ string) {
		t.Helper()
		aNativeBuildVetsAPrintfWrapperInACgoDependency(t)
	})
}

func aNativeBuildVetsAPrintfWrapperInACgoDependency(t *testing.T) {
	t.Helper()
	if out, err := exec.CommandContext(t.Context(), "go", "env", "CGO_ENABLED").Output(); err != nil || string(out) != "1\n" {
		if os.Getenv("VXC_SKIP_CGO") != "" {
			t.Skip("cgo is disabled")
		}
		t.Fatalf("cgo is disabled, set VXC_SKIP_CGO to skip: %v", err)
	}
	cgoWrapper := "package cw\n\n// static int one(void) { return 1; }\nimport \"C\"\n\nimport \"fmt\"\n\nfunc One() int { return int(C.one()) }\n\nfunc Logf(format string, args ...any) { fmt.Printf(format, args...) }\n"
	for name, c := range map[string]struct {
		call    string
		code    int
		goLinks bool
	}{
		"a misuse of the wrapper": {call: "cw.Logf(\"%d\", \"x\")", code: 1, goLinks: true},
		"a correct use of it":     {call: "cw.Logf(\"%d\", cw.One())", code: 0},
	} {
		t.Run(name, func(t *testing.T) {
			dir := repo(t)
			write(t, dir, map[string]string{
				"cw/cw.go":      cgoWrapper,
				"vc/vc.go":      "package vc\n\nimport \"example.com/m/cw\"\n\nfunc S() { " + c.call + " }\n",
				"vc/vc_test.go": "package vc\n\nimport \"testing\"\n\nfunc TestS(t *testing.T) { S() }\n",
			})
			git(t, dir, "add", ".")
			git(t, dir, "commit", "-q", "-m", "vet")
			code, tf := nativeMatchesGoTestStderr(t, dir, "", []string{"./vc"}, nil, timesOnly, true)
			if code != c.code {
				t.Fatalf("code %d, want %d", code, c.code)
			}
			if got := linkedByGo(t, tf, "example.com/m/vc"); got != c.goLinks {
				t.Fatalf("linked by go test -c: %v, want %v", got, c.goLinks)
			}
		})
	}
}

func TestANativeBuildVetsLikeGoTest(t *testing.T) {
	eachVetEngine(t, func(t *testing.T, _ string) {
		t.Helper()
		aNativeBuildVetsLikeGoTest(t)
	})
}

func aNativeBuildVetsLikeGoTest(t *testing.T) {
	t.Helper()
	cases := map[string]struct {
		files   map[string]string
		goflags string
		flags   []string
		pkg     string
		code    int
		goLinks bool
	}{
		"a clean package builds natively": {
			files: map[string]string{
				"vc/vc.go":      "package vc\n\nimport \"fmt\"\n\nfunc S() string { return fmt.Sprintf(\"%d\", 1) }\n",
				"vc/vc_test.go": "package vc\n\nimport \"testing\"\n\nfunc TestS(t *testing.T) {\n\tif S() != \"1\" {\n\t\tt.Fatal(S())\n\t}\n}\n",
			},
			pkg: "vc",
		},
		"a printf mistake in a source file": {
			files: map[string]string{
				"vp/vp.go":      "package vp\n\nimport \"fmt\"\n\nfunc S() string { return fmt.Sprintf(\"%d\", \"x\") }\n",
				"vp/vp_test.go": "package vp\n\nimport \"testing\"\n\nfunc TestS(t *testing.T) { _ = S() }\n",
			},
			pkg: "vp", code: 1, goLinks: true,
		},
		"a printf mistake in an internal test file": {
			files: map[string]string{
				"vi/vi.go":      "package vi\n",
				"vi/vi_test.go": "package vi\n\nimport (\n\t\"fmt\"\n\t\"testing\"\n)\n\nfunc TestS(t *testing.T) { _ = fmt.Sprintf(\"%s\", 1) }\n",
			},
			pkg: "vi", code: 1, goLinks: true,
		},
		"a printf mistake in an external test file": {
			files: map[string]string{
				"vx/vx.go":      "package vx\n",
				"vx/vx_test.go": "package vx_test\n\nimport (\n\t\"fmt\"\n\t\"testing\"\n)\n\nfunc TestS(t *testing.T) { _ = fmt.Sprintf(\"%s\", 1) }\n",
			},
			pkg: "vx", code: 1, goLinks: true,
		},
		"a printf wrapper in a dependency": {
			files: map[string]string{
				"logw/logw.go":  vetWrapper,
				"vw/vw.go":      "package vw\n\nimport \"example.com/m/logw\"\n\nfunc S() { logw.Logf(\"%d\", \"x\") }\n",
				"vw/vw_test.go": "package vw\n\nimport \"testing\"\n\nfunc TestS(t *testing.T) { S() }\n",
			},
			pkg: "vw", code: 1, goLinks: true,
		},
		"a printf wrapper of the package under test called from its external tests": {
			files: map[string]string{
				"vt/vt.go":      "package vt\n\nimport \"fmt\"\n\nfunc Logf(format string, args ...any) { fmt.Printf(format, args...) }\n",
				"vt/vt_test.go": "package vt_test\n\nimport (\n\t\"testing\"\n\n\t\"example.com/m/vt\"\n)\n\nfunc TestS(t *testing.T) { vt.Logf(\"%d\", \"x\") }\n",
			},
			pkg: "vt", code: 1, goLinks: true,
		},
		"vet off in GOFLAGS": {
			files: map[string]string{
				"vo/vo.go":      "package vo\n\nimport \"fmt\"\n\nfunc S() string { return fmt.Sprintf(\"%d\", \"x\") }\n",
				"vo/vo_test.go": "package vo\n\nimport \"testing\"\n\nfunc TestS(t *testing.T) { _ = S() }\n",
			},
			goflags: "-vet=off", pkg: "vo",
		},
		"vet limited to another analyzer": {
			files: map[string]string{
				"vl/vl.go":      "package vl\n\nimport \"fmt\"\n\nfunc S() string { return fmt.Sprintf(\"%d\", \"x\") }\n",
				"vl/vl_test.go": "package vl\n\nimport \"testing\"\n\nfunc TestS(t *testing.T) { _ = S() }\n",
			},
			flags: []string{"-vet=bools"}, pkg: "vl",
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			dir := repo(t)
			write(t, dir, c.files)
			git(t, dir, "add", ".")
			git(t, dir, "commit", "-q", "-m", "vet")
			pkg := "example.com/m/" + c.pkg
			code, tf := nativeMatchesGoTestStderr(t, dir, c.goflags, []string{"./" + c.pkg}, c.flags, timesOnly, true)
			if code != c.code {
				t.Fatalf("code %d, want %d", code, c.code)
			}
			if got := linkedByGo(t, tf, pkg); got != c.goLinks {
				t.Fatalf("%s linked by go test -c: %v, want %v", pkg, got, c.goLinks)
			}
		})
	}
}
