package gomod

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/versatile-sh/vxc/fmt/internal/stdlib"
)

var symbollessStd = []string{"crypto/boring", "crypto/tls/fipsonly", "runtime/msan", "runtime/race", "simd", "simd/archsimd", "time/tzdata"}

// StdPackages lists the standard library import paths of the toolchain at goroot: every directory of goroot/src with a
// non-test Go file, outside cmd, internal, vendor and testdata; without one, the x/tools table plus its symbol-less packages.
func StdPackages(goroot string) map[string]bool {
	std := map[string]bool{}
	src := filepath.Join(goroot, "src")
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if path != src && (name == "cmd" && filepath.Dir(path) == src || name == "internal" || name == "vendor" || name == "testdata" ||
				strings.HasPrefix(name, "_") || strings.HasPrefix(name, ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") {
			if rel, err := filepath.Rel(src, filepath.Dir(path)); err == nil && rel != "." {
				std[filepath.ToSlash(rel)] = true
			}
		}
		return nil
	})
	if goroot == "" || err != nil || len(std) == 0 {
		std = map[string]bool{}
		for p := range stdlib.PackageSymbols() {
			std[p] = true
		}
		for _, p := range symbollessStd {
			std[p] = true
		}
	}
	return std
}

// CachedStdPackages is StdPackages kept as a file under dir, keyed by goroot and its VERSION file, so a toolchain
// that has not changed is not walked again; an empty dir, an unreadable VERSION or a bad file walks goroot.
func CachedStdPackages(goroot, dir string) map[string]bool {
	version, err := os.ReadFile(filepath.Join(goroot, "VERSION"))
	if dir == "" || goroot == "" || err != nil {
		return StdPackages(goroot)
	}
	sum := sha256.Sum256(append([]byte(goroot+"\x00"), version...))
	path := filepath.Join(dir, "std", hex.EncodeToString(sum[:16])+".txt")
	if data, err := os.ReadFile(path); err == nil && len(data) > 0 {
		std := map[string]bool{}
		for _, p := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
			std[p] = true
		}
		return std
	}
	std := StdPackages(goroot)
	names := make([]string, 0, len(std))
	for p := range std {
		names = append(names, p)
	}
	slices.Sort(names)
	if err := writeAtomic(path, []byte(strings.Join(names, "\n")+"\n")); err != nil {
		return std
	}
	return std
}

func writeAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), path)
}
