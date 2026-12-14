package build

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Instrument is how go test builds a test binary: build Tags, coverage, fuzzing, the race detector, kept debug info, the
// per-package -gcflags, -asmflags and -ldflags, -trimpath and a -pgo profile; Cwd and Cmdline resolve the flag patterns.
type Instrument struct {
	Tags      []string
	Cover     *Cover
	Fuzz      bool
	Race      bool
	KeepDebug bool
	Gcflags   PackageFlags
	Asmflags  PackageFlags
	Ldflags   PackageFlags
	Trimpath  bool
	PGO       string
	VCS       bool
	Cwd       string
	Cmdline   []string
	Vet       *Vet
	Overlay   map[string]string
}

// Cover is go test's coverage setup: Mode, the -coverpkg Patterns (none covers only the tested package) and the
// import paths they selected across the run, in go test's order.
type Cover struct {
	Mode     string
	Patterns []string
	Selected []string
}

var fuzzSkip = []string{"context", "internal/fuzz", "internal/godebug", "internal/runtime/maps", "internal/sync", "reflect", "runtime", "sync", "sync/atomic", "syscall", "testing", "time"}

func (in Instrument) covers(importPath string) bool {
	c := in.Cover
	return c != nil && (len(c.Patterns) == 0 || slices.Contains(c.Selected, importPath))
}

func (in Instrument) roots() []string {
	var out []string
	if in.Race {
		out = append(out, "runtime/race")
	}
	if in.Cover != nil {
		out = append(out, "internal/coverage/cfile", "runtime/coverage")
		if in.Cover.Mode == "atomic" {
			out = append(out, "sync/atomic")
		}
	}
	return out
}

func (in Instrument) exportsReusable() bool {
	return in.Cover == nil && !in.Fuzz && len(in.Gcflags) == 0 && len(in.Asmflags) == 0
}

// FileTags returns the build tags that select which files the vet of the instrumented build reads.
func (in Instrument) FileTags() []string {
	if in.Race {
		return append(slices.Clone(in.Tags), "race")
	}
	return in.Tags
}

func (in Instrument) tagFlag() string {
	return "-tags=" + strings.Join(in.Tags, ",")
}

const maxListFlagsBytes = 150_000

func (in Instrument) listFlags(goos, goarch, dir string) ([]string, error) {
	out := []string{in.tagFlag()}
	out = append(out, "-trimpath="+strconv.FormatBool(in.Trimpath), "-race="+strconv.FormatBool(in.Race), "-pgo="+cmp.Or(in.PGO, "auto"))
	for _, f := range []struct {
		name  string
		flags PackageFlags
	}{{"gcflags", in.Gcflags}, {"asmflags", in.Asmflags}} {
		vals, err := f.flags.listed(f.name, in.Cwd, dir, in.Cmdline)
		if err != nil {
			return nil, err
		}
		out = append(out, vals...)
	}
	if n := len(strings.Join(out, " ")); n > maxListFlagsBytes {
		return nil, fmt.Errorf("%w: %d bytes of per-package build flags", ErrUnsupported, n)
	}
	if c := in.Cover; c != nil && len(c.Selected) > 0 {
		out = append(out, "-cover", "-covermode="+c.Mode, "-coverpkg="+strings.Join(c.Selected, ","))
	}
	if in.Fuzz && fuzzInstrumented(goos, goarch) {
		out = append(out, "-gcflags=all=-d=libfuzzer")
		for _, p := range fuzzSkip {
			out = append(out, "-gcflags="+p+"=")
		}
	}
	return out, nil
}

func (in Instrument) compileFlags() []string {
	if in.Race {
		return []string{"-race"}
	}
	return nil
}

func (in Instrument) gcflags(goos, goarch string) []string {
	if in.Fuzz && fuzzInstrumented(goos, goarch) {
		return []string{"-d=libfuzzer"}
	}
	return nil
}

func fuzzInstrumented(goos, goarch string) bool {
	switch goarch {
	case "amd64", "arm64", "loong64":
		return slices.Contains([]string{"darwin", "freebsd", "linux", "openbsd", "windows"}, goos)
	}
	return false
}

func (c *Cover) covered() string {
	if len(c.Patterns) == 0 {
		return ""
	}
	return " in " + strings.Join(c.Patterns, ", ")
}

func (c *Cover) selectedPackages(importPath string) []string {
	if len(c.Patterns) == 0 {
		return []string{importPath}
	}
	return c.Selected
}

type coverPkgConfig struct {
	OutConfig    string
	PkgPath      string
	PkgName      string
	Granularity  string
	ModulePath   string
	Local        bool
	EmitMetaFile string
}

func (c compiler) cover(ctx context.Context, tag, pkgPath, pkgName, modulePath, mode string, files []string) ([]string, string, error) {
	dir := filepath.Join(c.work, tag+".cover")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, "", err
	}
	cfg := coverPkgConfig{OutConfig: filepath.Join(dir, "coveragecfg"), PkgPath: pkgPath, PkgName: pkgName, Granularity: "perblock", ModulePath: modulePath}
	data, err := json.Marshal(cfg)
	if err != nil {
		return nil, "", err
	}
	out := []string{filepath.Join(dir, "covervars.go")}
	for _, f := range files {
		out = append(out, filepath.Join(dir, strings.TrimSuffix(filepath.Base(f), ".go")+".cover.go"))
	}
	pkgcfg, list := filepath.Join(dir, "pkgcfg.txt"), filepath.Join(dir, "coveroutfiles.txt")
	if err := os.WriteFile(pkgcfg, append(data, '\n'), 0o600); err != nil {
		return nil, "", err
	}
	if err := os.WriteFile(list, []byte(strings.Join(out, "\n")+"\n"), 0o600); err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256([]byte(pkgPath))
	args := slices.Concat([]string{"-pkgcfg", pkgcfg, "-mode", mode, "-var", fmt.Sprintf("goCover_%x_", sum[:6]), "-outfilelist", list}, files)
	if msg, err := combinedOutput(ctx, c.coverTool, dir, c.env, args); err != nil {
		return nil, "", &CompileError{Package: pkgPath, Output: string(msg)}
	}
	return out, cfg.OutConfig, nil
}
