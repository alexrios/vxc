package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/test/build"
)

const testGoSource = `package test

var defaultVetFlags = []string{
	// "-appends",
	"-atomic",
	// "-copylocks",
	"-printf",
	"-tests",
}

func runTest() {}
`

const execGoSource = `func vet() {
	if a.Package.Goroot && !VetExplicit && VetTool == base.Tool("vet") {
		vetFlags = []string{"-unsafeptr=false"}
		if cfg.CmdName == "test" {
			vetFlags = append(vetFlags, "-unreachable=false")
		}
	}
	if other {
		x = "-shadow=false"
	}
}
`

const vetHelpSource = `vet is a tool

Registered analyzers:

    appends      check for missing values after append
    stringintconv check for string(int) conversions
    unsafeptr    check for invalid conversions
`

func TestVetSetIsReadFromTheToolchainSources(t *testing.T) {
	got, err := parseDefaultVet(testGoSource)
	if err != nil || !slices.Equal(got, []string{"atomic", "printf", "tests"}) {
		t.Fatalf("default analyzers %q, %v", got, err)
	}
	off, err := parseGorootOff(execGoSource)
	if err != nil || !slices.Equal(off, []string{"-unsafeptr=false", "-unreachable=false"}) {
		t.Fatalf("standard library flags %q, %v", off, err)
	}
	if all := parseVetHelp(vetHelpSource); !slices.Equal(all, []string{"appends", "stringintconv", "unsafeptr"}) {
		t.Fatalf("registered analyzers %q", all)
	}
	for _, bad := range []string{"", "package test\n"} {
		if _, err := parseDefaultVet(bad); err == nil {
			t.Errorf("parseDefaultVet(%q) must fail", bad)
		}
		if _, err := parseGorootOff(bad); err == nil {
			t.Errorf("parseGorootOff(%q) must fail", bad)
		}
	}
}

func TestLegacyAnalyzerNamesAreReadFromTheVendoredFlags(t *testing.T) {
	src := "var vetLegacyFlags = map[string]string{\n\t\"bool\": \"bools\",\n\t\"printfuncs\": \"printf.funcs\",\n}\n"
	if got := parseLegacyNames(src); len(got) != 1 || got["bool"] != "bools" {
		t.Fatalf("legacy names %v", got)
	}
}

func TestVetSetOfTheRunningToolchainMatchesGoTestAndIsCachedByVersion(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("VXTEST_CACHE", cache)
	dir := t.TempDir()
	set, err := toolchainVetSet(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(set.Default) == 0 || !slices.Contains(set.Default, "printf") || slices.Contains(set.Default, "shadow") {
		t.Fatalf("default analyzers %q", set.Default)
	}
	if !slices.Contains(set.All, "unsafeptr") || !slices.Contains(set.All, "unreachable") {
		t.Fatalf("registered analyzers %q", set.All)
	}
	if !slices.Equal(set.GorootOff, []string{"-unsafeptr=false", "-unreachable=false"}) {
		t.Fatalf("standard library flags %q", set.GorootOff)
	}
	cached, err := os.ReadDir(filepath.Join(cache, "vetset"))
	if err != nil || len(cached) != 1 || !strings.HasPrefix(cached[0].Name(), "go") {
		t.Fatalf("cache %v, %v", cached, err)
	}
	path := filepath.Join(cache, "vetset", cached[0].Name())
	if err := os.WriteFile(path, []byte(strings.Replace(mustRead(t, path), `"printf"`, `"printfx"`, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	again, err := toolchainVetSet(t.Context(), dir)
	if err != nil || !slices.Contains(again.Default, "printfx") {
		t.Fatalf("a set cached for the toolchain version must be read back: %q, %v", again.Default, err)
	}
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestResolveVetFillsTheDefaultsAndLeavesAnExplicitVetAlone(t *testing.T) {
	t.Setenv("VXTEST_CACHE", t.TempDir())
	if _, err := exec.LookPath("go"); err != nil {
		t.Fatal(err)
	}
	v := &build.Vet{}
	if err := resolveVet(t.Context(), t.TempDir(), v); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(v.Flags, "-printf") || len(v.Analyzers) == 0 || len(v.GorootFlags) == 0 {
		t.Fatalf("resolved %+v", v)
	}
	explicit := &build.Vet{Explicit: true, Flags: []string{"-printf"}}
	if err := resolveVet(t.Context(), t.TempDir(), explicit); err != nil || len(explicit.Analyzers) != 0 || len(explicit.GorootFlags) != 0 {
		t.Fatalf("explicit vet changed: %+v, %v", explicit, err)
	}
}
