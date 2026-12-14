package prof

import (
	"fmt"
	"github.com/versatile-sh/vxc/audit/internal/golist"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const envHelperVar = "VXPROF_ENV_HELPER"

func emit(s string) { _, _ = os.Stdout.WriteString(s + "\n") }

func TestHelperDumpEnvironment(t *testing.T) {
	if os.Getenv(envHelperVar) == "" {
		t.Skip("helper process")
	}
	cwd, _ := os.Getwd()
	emit("CWD=" + cwd)
	for _, a := range os.Args[1:] {
		emit("ARG=" + a)
	}
	for _, kv := range os.Environ() {
		emit("ENV=" + kv)
	}
}

func processShape(out string) []string {
	var shape []string
	for _, line := range strings.Split(out, "\n") {
		switch {
		case strings.HasPrefix(line, "CWD="):
			shape = append(shape, line)
		case strings.HasPrefix(line, "ARG="):
			if !strings.HasPrefix(line, "ARG=-test.memprofile") && !strings.HasPrefix(line, "ARG=-test.outputdir") {
				shape = append(shape, line)
			}
		case strings.HasPrefix(line, "ENV="):
			name, value, _ := strings.Cut(strings.TrimPrefix(line, "ENV="), "=")
			if slices.Contains(toolchainVars, name) || name == "GOMAXPROCS" {
				shape = append(shape, line)
				continue
			}
			shape = append(shape, fmt.Sprintf("ENV=%s len=%d", name, len(value)))
		}
	}
	slices.Sort(shape)
	return shape
}

func TestExactAndNativeRunsShareOneEnvironment(t *testing.T) {
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	o := Options{}
	ctx := t.Context()
	exact, cleanExact := exactSpec(ctx, o, bin, dir, "^TestHelperDumpEnvironment$")
	defer cleanExact()
	exact.Extra = allocExactArgs(o, dir, 0)
	exact.Env = append(exact.Env, envHelperVar+"=1")
	native, cleanNative := nativeSeriesSpec(ctx, o, bin, dir, "^TestHelperDumpEnvironment$", dir+"/series.mem")
	defer cleanNative()
	native.Env = append(native.Env, envHelperVar+"=1")
	exactRun, err := Exec(ctx, exact)
	if err != nil {
		t.Fatal(err)
	}
	nativeRun, err := Exec(ctx, native)
	if err != nil {
		t.Fatal(err)
	}
	got, want := processShape(nativeRun.Output), processShape(exactRun.Output)
	if len(want) < 5 {
		t.Fatalf("helper printed nothing:\n%s", exactRun.Output)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("native series and exact run see different processes: only native %v, only exact %v", missing(got, want), missing(want, got))
	}
	if !slices.ContainsFunc(want, func(l string) bool { return strings.HasPrefix(l, "ENV=HOME len=") }) {
		t.Fatal("HOME missing")
	}
}

func TestNativeArgsCarryTheMemoryProfile(t *testing.T) {
	args := RunSpec{Native: true, Dir: "/p", Run: "^Test", Count: 1, Mem: "/m", MemRate: 1}.args()
	for _, want := range []string{"-test.memprofile=/m", "-test.memprofilerate=1"} {
		if !slices.Contains(args, want) {
			t.Fatalf("%s missing from %v", want, args)
		}
	}
}

func missing(a, b []string) []string {
	return slices.DeleteFunc(slices.Clone(a), func(x string) bool { return slices.Contains(b, x) })
}

func TestNativeBinaryHasTheSamePathShapeAsTheInstrumentedOne(t *testing.T) {
	pkg := golist.Package{ImportPath: "example.com/m/p", Dir: "/m/p"}
	a, b := labelBinary(pkg, ""), nativeBinary(pkg, "")
	if a == b || len(a) != len(b) || filepath.Base(a) != filepath.Base(b) || len(filepath.Dir(a)) != len(filepath.Dir(b)) {
		t.Fatalf("paths differ in shape: %s vs %s", a, b)
	}
}
