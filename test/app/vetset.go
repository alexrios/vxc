package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/versatile-sh/vxc/test/build"
)

// vetSet is what go test runs for vet under one toolchain: the default analyzers, every registered analyzer and the
// flags it adds for standard-library packages.
type vetSet struct {
	Version   string
	Default   []string
	All       []string
	GorootOff []string
}

var (
	defaultVetBlock = regexp.MustCompile(`(?m)^\s*"-([a-z]+)",`)
	gorootOffFlag   = regexp.MustCompile(`"(-[a-z]+=false)"`)
	vetHelpLine     = regexp.MustCompile(`^\s+([a-z]+)\s`)
	legacyName      = regexp.MustCompile(`"([a-z]+)":\s+"([a-z]+)",`)
)

func parseDefaultVet(testGo string) ([]string, error) {
	_, block, ok := strings.Cut(testGo, "var defaultVetFlags = []string{")
	if !ok {
		return nil, errors.New("cmd/go test.go has no defaultVetFlags")
	}
	block, _, _ = strings.Cut(block, "\n}")
	var out []string
	for _, m := range defaultVetBlock.FindAllStringSubmatch(block, -1) {
		out = append(out, m[1])
	}
	if len(out) == 0 {
		return nil, errors.New("cmd/go test.go defaultVetFlags lists no analyzer")
	}
	return out, nil
}

func parseGorootOff(execGo string) ([]string, error) {
	_, block, ok := strings.Cut(execGo, "a.Package.Goroot && !VetExplicit")
	if !ok {
		return nil, errors.New("cmd/go exec.go has no standard-library vet flags")
	}
	block, _, _ = strings.Cut(block, "\n\t}\n")
	var out []string
	for _, m := range gorootOffFlag.FindAllStringSubmatch(block, -1) {
		out = append(out, m[1])
	}
	return out, nil
}

func parseLegacyNames(flagsGo string) map[string]string {
	_, block, _ := strings.Cut(flagsGo, "var vetLegacyFlags = map[string]string{")
	block, _, _ = strings.Cut(block, "\n}")
	out := map[string]string{}
	for _, m := range legacyName.FindAllStringSubmatch(block, -1) {
		out[m[1]] = m[2]
	}
	return out
}

func parseVetHelp(help string) []string {
	_, list, _ := strings.Cut(help, "Registered analyzers:")
	var out []string
	for l := range strings.SplitSeq(list, "\n") {
		if m := vetHelpLine.FindStringSubmatch(l); m != nil {
			out = append(out, m[1])
		}
	}
	return out
}

func deriveVetSet(ctx context.Context, dir, goroot, version string) (vetSet, error) {
	testGo, err := os.ReadFile(filepath.Join(goroot, "src", "cmd", "go", "internal", "test", "test.go"))
	if err != nil {
		return vetSet{}, err
	}
	execGo, err := os.ReadFile(filepath.Join(goroot, "src", "cmd", "go", "internal", "work", "exec.go"))
	if err != nil {
		return vetSet{}, err
	}
	set := vetSet{Version: version}
	if set.Default, err = parseDefaultVet(string(testGo)); err != nil {
		return vetSet{}, err
	}
	if set.GorootOff, err = parseGorootOff(string(execGo)); err != nil {
		return vetSet{}, err
	}
	help, err := command(ctx, dir, "go", "tool", "vet", "help").Output()
	if err != nil {
		return vetSet{}, fmt.Errorf("go tool vet help: %w", err)
	}
	if set.All = parseVetHelp(string(help)); len(set.All) == 0 {
		return vetSet{}, errors.New("go tool vet help lists no analyzer")
	}
	if flagsGo, err := os.ReadFile(filepath.Join(goroot, "src", "cmd", "vendor", "golang.org", "x", "tools", "go", "analysis", "internal", "analysisflags", "flags.go")); err == nil {
		legacy := parseLegacyNames(string(flagsGo))
		for i, a := range set.Default {
			if current, ok := legacy[a]; ok {
				set.Default[i] = current
			}
		}
	}
	for _, a := range set.Default {
		if !slices.Contains(set.All, a) {
			return vetSet{}, fmt.Errorf("go test runs analyzer %q that go vet does not register", a)
		}
	}
	return set, nil
}

var unsafeVersionChars = regexp.MustCompile(`[^A-Za-z0-9._-]`)

func vetSetPath(env environment, version string) string {
	if strings.Contains(version, "devel") {
		return ""
	}
	cache := defaultCache(env)
	if cache == "" {
		return ""
	}
	return filepath.Join(cache, "vetset", unsafeVersionChars.ReplaceAllString(version, "_")+".json")
}

// toolchainVetSet reads the vet analyzers and flags go test uses from the toolchain on PATH in dir, cached by version.
func toolchainVetSet(ctx context.Context, dir string) (vetSet, error) {
	env := envFrom(ctx)
	out, err := command(ctx, dir, "go", "env", "GOROOT", "GOVERSION").Output()
	if err != nil {
		return vetSet{}, fmt.Errorf("go env: %w", err)
	}
	vals := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(vals) != 2 {
		return vetSet{}, fmt.Errorf("go env: %d values for 2 keys", len(vals))
	}
	goroot, version := vals[0], vals[1]
	path := vetSetPath(env, version)
	if path != "" {
		if raw, err := os.ReadFile(filepath.Clean(path)); err == nil {
			var set vetSet
			if json.Unmarshal(raw, &set) == nil && set.Version == version && len(set.Default) > 0 && len(set.All) > 0 {
				return set, nil
			}
		}
	}
	set, err := deriveVetSet(ctx, dir, goroot, version)
	if err != nil {
		return vetSet{}, fmt.Errorf("cannot derive go test's vet analyzers from %s: %w", version, err)
	}
	if path != "" {
		writeVetSet(path, set)
	}
	return set, nil
}

func writeVetSet(path string, set vetSet) {
	raw, err := json.Marshal(set)
	if err != nil || os.MkdirAll(filepath.Dir(path), 0o750) != nil {
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".vetset-*")
	if err != nil {
		return
	}
	_, werr := bytes.NewReader(raw).WriteTo(tmp)
	if cerr := tmp.Close(); werr != nil || cerr != nil || os.Rename(tmp.Name(), path) != nil {
		_ = os.Remove(tmp.Name())
	}
}

func resolveVet(ctx context.Context, dir string, v *build.Vet) error {
	if v == nil || v.Explicit {
		return nil
	}
	set, err := toolchainVetSet(ctx, dir)
	if err != nil {
		return err
	}
	v.Flags = make([]string, len(set.Default))
	for i, a := range set.Default {
		v.Flags[i] = "-" + a
	}
	v.GorootFlags, v.Analyzers = set.GorootOff, set.All
	return nil
}
