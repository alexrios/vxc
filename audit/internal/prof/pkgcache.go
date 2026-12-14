package prof

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/golist"
)

var loadPackages = golist.LoadFiles

var packageEnv = []string{"GOFLAGS", "GOOS", "GOARCH", "CGO_ENABLED", "GOEXPERIMENT", "GOWORK", "GOTOOLCHAIN", "GOROOT"}

func listPackages(ctx context.Context, o Options) ([]golist.Package, error) {
	key, ok := packageKey(o)
	if !ok {
		return loadPackages(ctx, o.Root, o.Tags, o.Patterns)
	}
	path := filepath.Join(cacheBase(), "pkgs-"+key+".json")
	if data, err := os.ReadFile(path); err == nil {
		var pkgs []golist.Package
		if json.Unmarshal(data, &pkgs) == nil {
			return pkgs, nil
		}
	}
	pkgs, err := loadPackages(ctx, o.Root, o.Tags, o.Patterns)
	if err != nil {
		return nil, err
	}
	if data, err := json.Marshal(pkgs); err == nil && os.MkdirAll(filepath.Dir(path), 0o700) == nil {
		tmp := path + "." + strconv.Itoa(os.Getpid())
		if os.WriteFile(tmp, data, 0o600) == nil {
			_ = os.Rename(tmp, path)
		}
	}
	return pkgs, nil
}

// Environ reads the process environment for the package list cache key; the command wires it, nil turns the cache off.
var Environ func() []string

func packageKey(o Options) (string, bool) {
	if Environ == nil {
		return "", false
	}
	root, err := filepath.Abs(o.Root)
	if err != nil {
		return "", false
	}
	goBin, err := exec.LookPath("go")
	if err != nil {
		return "", false
	}
	h := sha256.New()
	add := func(parts ...string) {
		for _, p := range parts {
			h.Write([]byte(p))
			h.Write([]byte{0})
		}
	}
	add(root, o.Tags, strings.Join(o.Patterns, "\x01"))
	for _, kv := range Environ() {
		if name, _, _ := strings.Cut(kv, "="); slices.Contains(packageEnv, name) {
			add(kv)
		}
	}
	if fi, err := os.Stat(goBin); err == nil {
		add(goBin, strconv.FormatInt(fi.Size(), 10), strconv.FormatInt(fi.ModTime().UnixNano(), 10))
	}
	walked := true
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			walked = false
			return fs.SkipAll
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return fs.SkipDir
			}
			add(p)
			return nil
		}
		if !isPackageFile(d.Name()) {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			walked = false
			return fs.SkipAll
		}
		add(p, strconv.FormatInt(fi.Size(), 10), strconv.FormatInt(fi.ModTime().UnixNano(), 10))
		return nil
	})
	if err != nil || !walked {
		return "", false
	}
	return hex.EncodeToString(h.Sum(nil))[:24], true
}

func isPackageFile(name string) bool {
	return strings.HasSuffix(name, ".go") || name == "go.mod" || name == "go.sum" || name == "go.work" || name == "go.work.sum"
}
