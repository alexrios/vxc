package app

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

const goEnvCacheKeep = 256

var goEnvPrefixes = []string{"GO", "CGO_", "PKG_CONFIG", "MISE_", "ASDF_"}

var goEnvSelectors = []string{"go.mod", "go.work", ".tool-versions", ".mise.toml", "mise.toml", ".go-version"}

var goEnvNames = []string{"CC", "CXX", "AR", "FC", "HOME", "XDG_CACHE_HOME", "XDG_CONFIG_HOME", "APPDATA", "LOCALAPPDATA", "USERPROFILE"}

func goEnvDir(env environment) string {
	dir, err := env.userCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "vxc", "goenv")
}

func goEnvKey(env environment, dir string) (string, bool) {
	if env.get("VXTEST_GOENV_CACHE") == "off" {
		return "", false
	}
	bin, err := env.lookPath("go")
	if err != nil {
		return "", false
	}
	h := sha256.New()
	put := func(parts ...string) {
		for _, p := range parts {
			h.Write([]byte(strconv.Itoa(len(p))))
			h.Write([]byte{':'})
			h.Write([]byte(p))
		}
	}
	put("vxtest-goenv-v2", dir, bin)
	real := resolveLinks(bin)
	info, err := os.Stat(real)
	if err != nil {
		return "", false
	}
	put(real, strconv.FormatInt(info.Size(), 10), strconv.FormatInt(info.ModTime().UnixNano(), 10))
	var vars []string
	for _, kv := range env.list() {
		name, _, _ := strings.Cut(kv, "=")
		if slices.Contains(goEnvNames, name) || slices.ContainsFunc(goEnvPrefixes, func(p string) bool { return strings.HasPrefix(name, p) }) {
			vars = append(vars, kv)
		}
	}
	slices.Sort(vars)
	put(vars...)
	put(fileOrAbsent(goEnvFile(env)))
	for _, name := range goEnvSelectors {
		put(nearest(dir, name))
	}
	return hex.EncodeToString(h.Sum(nil)), true
}

func goEnvFile(env environment) string {
	if p := env.get("GOENV"); p != "" {
		return p
	}
	dir, err := env.userConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "go", "env")
}

func goRootPresent(root string) bool {
	if root == "" {
		return true
	}
	info, err := os.Stat(filepath.Clean(root))
	return err == nil && info.IsDir()
}

func fileOrAbsent(path string) string {
	if path == "off" {
		return "off"
	}
	b, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return "absent"
	}
	return "present " + string(b)
}

func nearest(dir, name string) string {
	for d := dir; ; {
		if b, err := os.ReadFile(filepath.Clean(filepath.Join(d, name))); err == nil {
			return d + "\x00" + string(b)
		}
		up := filepath.Dir(d)
		if up == d {
			return "none"
		}
		d = up
	}
}

func readGoEnv(env environment, key string) ([]byte, bool) {
	root := goEnvDir(env)
	if root == "" {
		return nil, false
	}
	b, err := os.ReadFile(filepath.Clean(filepath.Join(root, key)))
	return b, err == nil && len(b) > 0
}

func writeGoEnv(env environment, key string, raw []byte) {
	root := goEnvDir(env)
	if root == "" || os.MkdirAll(root, 0o750) != nil {
		return
	}
	tmp, err := os.CreateTemp(root, ".tmp-")
	if err != nil {
		return
	}
	_, werr := tmp.Write(raw)
	if cerr := tmp.Close(); werr != nil || cerr != nil || os.Rename(tmp.Name(), filepath.Join(root, key)) != nil {
		_ = os.Remove(tmp.Name())
		return
	}
	trimGoEnv(root)
}

func trimGoEnv(root string) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	type entry struct {
		name string
		mod  time.Time
	}
	var kept []entry
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".tmp-") {
			continue
		}
		if info, err := e.Info(); err == nil {
			kept = append(kept, entry{e.Name(), info.ModTime()})
		}
	}
	if len(kept) <= goEnvCacheKeep {
		return
	}
	slices.SortFunc(kept, func(a, b entry) int {
		return cmp.Or(a.mod.Compare(b.mod), strings.Compare(a.name, b.name))
	})
	for _, e := range kept[:len(kept)-goEnvCacheKeep] {
		_ = os.Remove(filepath.Join(root, e.name))
	}
}
