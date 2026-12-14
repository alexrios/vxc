package ci

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const setupFile = "setup.json"

var setupEnvKeys = []string{"GOFLAGS", "GOOS", "GOARCH", "CGO_ENABLED", "GOTOOLCHAIN", "GOEXPERIMENT", "GOWORK", "GOAMD64", "GOARM", "CC", "CXX", "CGO_CFLAGS", "CGO_LDFLAGS"}

var moduleFiles = []string{"go.mod", "go.sum", "go.work", "go.work.sum"}

var transientSetup = []string{"dial tcp", "i/o timeout", "no such host", "connection refused", "connection reset", "TLS handshake", "go: downloading", "context deadline", "signal: killed"}

type setupState struct {
	Key   string            `json:"key"`
	Dirs  []string          `json:"dirs"`
	Found map[string]string `json:"found,omitempty"`
}

func envValue(opts Options, key string) string {
	for i := len(opts.Env) - 1; i >= 0; i-- {
		if v, ok := strings.CutPrefix(opts.Env[i], key+"="); ok {
			return v
		}
	}
	if len(opts.Env) > 0 {
		return ""
	}
	return opts.Host.Get(key)
}

func modulePath(dir string) (string, bool) {
	data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return "", false
	}
	if _, err := os.Stat(filepath.Join(dir, "go.work")); err == nil {
		return "", false
	}
	var mod string
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if rest, ok := strings.CutPrefix(line, "module "); ok {
			mod = strings.Trim(strings.TrimSpace(rest), "\"")
		}
		if strings.HasPrefix(line, "replace ") || line == "replace (" {
			return "", false
		}
	}
	return mod, mod != ""
}

func relDir(mod, importPath string) (string, bool) {
	if importPath == mod {
		return ".", true
	}
	if rest, ok := strings.CutPrefix(importPath, mod+"/"); ok {
		return rest, true
	}
	return "", false
}

func scopeDirs(mod string, bare []string, deps map[string][]string) ([]string, bool) {
	seen := map[string]bool{}
	for _, p := range bare {
		d, ok := relDir(mod, p)
		if !ok {
			return nil, false
		}
		seen[d] = true
		for _, dep := range deps[p] {
			if d, ok := relDir(mod, dep); ok {
				seen[d] = true
			}
		}
	}
	dirs := make([]string, 0, len(seen))
	for d := range seen {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)
	return dirs, true
}

func inScope(file string, dirs []string) bool {
	for _, d := range dirs {
		if d == "." {
			if !strings.Contains(file, "/") {
				return true
			}
			continue
		}
		if strings.HasPrefix(file, d+"/") {
			return true
		}
	}
	return false
}

func cleanScope(ctx context.Context, opts Options, dirs []string) bool {
	out, err := goGit(ctx, opts, "status", "--porcelain=v1", "--untracked-files=all")
	if err != nil {
		return false
	}
	for _, line := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		if line == "" {
			continue
		}
		file := strings.Trim(strings.TrimSpace(line[min(3, len(line)):]), "\"")
		base := filepath.Base(file)
		for _, m := range moduleFiles {
			if base == m {
				return false
			}
		}
		if inScope(file, dirs) {
			return false
		}
	}
	return true
}

func setupKey(ctx context.Context, opts Options, bare, dirs []string) (string, bool) {
	if opts.CacheDir == "" || len(dirs) == 0 {
		return "", false
	}
	if !cleanScope(ctx, opts, dirs) {
		opts.logf("setup check: scope is not clean, nothing remembered")
		return "", false
	}
	goBin, err := exec.LookPath("go")
	if err != nil {
		return "", false
	}
	info, err := os.Stat(goBin)
	if err != nil {
		return "", false
	}
	files, err := goGit(ctx, opts, "ls-files", "-s", "-z")
	if err != nil {
		return "", false
	}
	h := sha256.New()
	h.Write([]byte(sprintf("%s %d %d\x00", goBin, info.Size(), info.ModTime().UnixNano())))
	for _, k := range setupEnvKeys {
		h.Write([]byte(k + "=" + envValue(opts, k) + "\x00"))
	}
	h.Write([]byte(strings.Join(bare, "\x00") + "\x01" + strings.Join(dirs, "\x00") + "\x01"))
	for _, entry := range strings.Split(string(files), "\x00") {
		meta, file, ok := strings.Cut(entry, "\t")
		if !ok {
			continue
		}
		isModule := false
		for _, m := range moduleFiles {
			isModule = isModule || file == m
		}
		if isModule || inScope(file, dirs) {
			h.Write([]byte(meta + "\t" + file + "\x00"))
		}
	}
	return hex.EncodeToString(h.Sum(nil)), true
}

func transient(found map[string]string) bool {
	for _, msg := range found {
		for _, marker := range transientSetup {
			if strings.Contains(msg, marker) {
				return true
			}
		}
	}
	return false
}

func loadSetup(cacheDir string) (setupState, bool) {
	var st setupState
	data, err := os.ReadFile(filepath.Join(cacheDir, setupFile))
	if err != nil || json.Unmarshal(data, &st) != nil {
		return st, false
	}
	return st, true
}

func storeSetup(cacheDir string, st setupState) {
	if data, err := json.Marshal(st); err == nil {
		_ = os.MkdirAll(cacheDir, 0o755)
		_ = os.WriteFile(filepath.Join(cacheDir, setupFile), data, 0o644)
	}
}

func checkedSetupFailures(ctx context.Context, opts Options, bare []string) map[string]string {
	var start time.Time
	if opts.Now != nil {
		start = opts.Now()
	}
	elapsed := func() int64 {
		if opts.Now == nil {
			return 0
		}
		return opts.Now().Sub(start).Milliseconds()
	}
	mod, haveMod := modulePath(opts.Dir)
	if haveMod {
		if st, ok := loadSetup(opts.CacheDir); ok && len(st.Dirs) > 0 {
			if key, ok := setupKey(ctx, opts, bare, st.Dirs); ok && key == st.Key {
				found := st.Found
				if found == nil {
					found = map[string]string{}
				}
				opts.logf("setup check: remembered, %dms", elapsed())
				return found
			}
		}
	}
	found, deps := setupFailuresWithDeps(ctx, opts, bare)
	opts.logf("setup check: ran, %dms", elapsed())
	if haveMod && !transient(found) {
		if dirs, ok := scopeDirs(mod, bare, deps); ok {
			if key, ok := setupKey(ctx, opts, bare, dirs); ok {
				storeSetup(opts.CacheDir, setupState{Key: key, Dirs: dirs, Found: found})
			}
		}
	}
	return found
}
