package format_test

import (
	"context"
	"go/build"
	"os"
	"path/filepath"
	"testing"

	gciconfig "github.com/daixiang0/gci/pkg/config"
	gcilog "github.com/daixiang0/gci/pkg/log"

	"github.com/versatile-sh/vxc/fmt/format"
	"github.com/versatile-sh/vxc/fmt/gomod"
)

const mldsa = `package p

import (
	"crypto/mldsa"
	"fmt"

	"example.com/x"
)

var _, _, _ = mldsa.Key, fmt.Sprint, x.Y
`

func TestGciStandardSectionFollowsTheToolchain(t *testing.T) {
	gcilog.InitLogger()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/m\n\ngo 1.27\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	std := gomod.StdPackages(build.Default.GOROOT)
	if !std["crypto/mldsa"] || !std["fmt"] || std["internal/abi"] || std["cmd/go"] || std["example.com/x"] {
		t.Fatalf("toolchain standard packages wrong: mldsa=%v fmt=%v", std["crypto/mldsa"], std["fmt"])
	}
	name := filepath.Join(dir, "x.go")
	format1 := func(toolchain bool) string {
		cfg, err := gciconfig.YamlConfig{SectionStrings: []string{"standard", "default"}}.Parse()
		if err != nil {
			t.Fatal(err)
		}
		if toolchain {
			format.StandardSection(cfg, std)
		}
		p := &format.Pipeline{Gci: cfg, Project: project(t, dir)}
		res, err := p.File(context.Background(), name, []byte(mldsa), false, false)
		if err != nil {
			t.Fatal(err)
		}
		return string(res.Out)
	}
	if got := format1(true); got != mldsa {
		t.Errorf("with the toolchain list, crypto/mldsa left the standard section:\n%s", got)
	}
	if got := format1(false); got == mldsa {
		t.Error("gci v0.14.0's own list now knows crypto/mldsa: drop the divergence from fmt/DIVERGENCES.md")
	}
}

func TestStdPackagesFallsBackToThePinnedTable(t *testing.T) {
	std := gomod.StdPackages(filepath.Join(t.TempDir(), "no-goroot"))
	if !std["crypto/mldsa"] || !std["net/http"] {
		t.Fatal("the x/tools table lacks a standard package")
	}
}

func TestStdPackagesFallbackKeepsSymbollessPackages(t *testing.T) {
	std := gomod.StdPackages(filepath.Join(t.TempDir(), "no-goroot"))
	for _, p := range []string{"time/tzdata", "runtime/race", "runtime/msan", "crypto/boring", "crypto/tls/fipsonly", "simd", "simd/archsimd"} {
		if !std[p] {
			t.Errorf("%s is missing from the fallback, so its section would depend on whether GOROOT is readable", p)
		}
	}
}

func TestCachedStdPackagesMatchesTheWalk(t *testing.T) {
	dir := t.TempDir()
	want := gomod.StdPackages(build.Default.GOROOT)
	for range 2 {
		got := gomod.CachedStdPackages(build.Default.GOROOT, dir)
		if len(got) != len(want) {
			t.Fatalf("cached list has %d packages, the walk %d", len(got), len(want))
		}
		for p := range want {
			if !got[p] {
				t.Fatalf("%s is missing from the cached list", p)
			}
		}
	}
	if got := gomod.CachedStdPackages(build.Default.GOROOT, ""); len(got) != len(want) {
		t.Fatalf("without a directory: %d packages, want %d", len(got), len(want))
	}
}

func TestGolangciStdPackagesIsTheTableOfTheRelease(t *testing.T) {
	std := gomod.GolangciStdPackages()
	if len(std) != 185 || !std["fmt"] || !std["crypto/mldsa"] || !std["arena"] || std[""] {
		t.Fatalf("golangci-lint 2.15.0's table has 185 packages, fmt, crypto/mldsa and arena among them: got %d", len(std))
	}
	for _, p := range []string{"simd", "simd/archsimd", "builtin", "runtime/asan", "runtime/msan"} {
		if std[p] {
			t.Errorf("%s is not in golangci-lint 2.15.0's table", p)
		}
	}
}
