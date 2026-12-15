package build

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
)

const (
	modinfoStart = "\x30\x77\xaf\x0c\x92\x74\x08\x02\x41\xe1\xc1\x07\xe6\xd6\x18\xe6"
	modinfoEnd   = "\xf9\x32\x43\x31\x86\x18\x20\x72\x00\x82\x42\x10\x41\x16\xd8\xf2"
)

type listedModule struct {
	Path, Version, Sum string
	Replace            *listedModule
}

func (m *listedModule) debug() *debug.Module {
	out := &debug.Module{Path: m.Path, Version: cmp.Or(m.Version, "(devel)")}
	switch {
	case m.Replace != nil:
		out.Replace = m.Replace.debug()
	case m.Version != "":
		out.Sum = m.Sum
	}
	return out
}

func moduleOf(raw json.RawMessage) (m *listedModule, ok bool, err error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, false, nil
	}
	m = &listedModule{}
	if err := json.Unmarshal(raw, m); err != nil {
		return nil, false, err
	}
	return m, true, nil
}

type moduleMemo struct {
	mu    sync.Mutex
	known map[string]*listedModule
}

func (c *moduleMemo) of(raw json.RawMessage) (*listedModule, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if m, ok := c.known[string(raw)]; ok {
		return m, m != nil, nil
	}
	m, ok, err := moduleOf(raw)
	if err != nil {
		return nil, false, err
	}
	if c.known == nil {
		c.known = map[string]*listedModule{}
	}
	c.known[string(raw)] = m
	return m, ok, nil
}

var archEnv = map[string]string{
	"386": "GO386", "amd64": "GOAMD64", "arm": "GOARM", "arm64": "GOARM64", "mips": "GOMIPS", "mipsle": "GOMIPS",
	"mips64": "GOMIPS64", "mips64le": "GOMIPS64", "ppc64": "GOPPC64", "ppc64le": "GOPPC64", "riscv64": "GORISCV64", "wasm": "GOWASM",
}

func (b *Batch) modinfo(p Package, in Instrument, cfg importcfg, godebug string, environ []string) (string, error) {
	if in.VCS {
		return "", fmt.Errorf("%w: -buildvcs stamps version control data", ErrUnsupported)
	}
	if err := in.pgoSupported(p.Dir); err != nil {
		return "", err
	}
	all, err := b.tests()
	if err != nil {
		return "", err
	}
	mainMod, hasMain, err := moduleOf(all[p.ImportPath].Module)
	if err != nil {
		return "", err
	}
	info := debug.BuildInfo{Path: p.ImportPath + ".test"}
	if hasMain {
		info.Main = *mainMod.debug()
	}
	type key struct{ path, version string }
	seen := map[key]bool{}
	for name := range cfg {
		name = plain(name)
		if name == p.ImportPath || name == p.ImportPath+"_test" {
			continue
		}
		d, _, ok := b.entry(p.ImportPath, name)
		if !ok {
			return "", fmt.Errorf("%w: dependency %s was not listed", ErrUnsupported, name)
		}
		m, ok, err := b.modules.of(d.Module)
		if err != nil {
			return "", err
		}
		if !ok || (hasMain && m.Path == mainMod.Path) || seen[key{m.Path, m.Version}] {
			continue
		}
		seen[key{m.Path, m.Version}] = true
		info.Deps = append(info.Deps, m.debug())
	}
	slices.SortFunc(info.Deps, func(x, y *debug.Module) int {
		return cmp.Or(strings.Compare(x.Path, y.Path), strings.Compare(x.Version, y.Version))
	})
	if info.Settings, err = b.buildSettings(in, godebug, environ); err != nil {
		return "", err
	}
	return modinfoStart + info.String() + modinfoEnd, nil
}

func (b *Batch) buildSettings(in Instrument, godebug string, environ []string) ([]debug.BuildSetting, error) {
	if fips := b.env["GOFIPS140"]; fips != "" && fips != "off" {
		return nil, fmt.Errorf("%w: GOFIPS140=%s", ErrUnsupported, fips)
	}
	var out []debug.BuildSetting
	add := func(k, v string) {
		out = append(out, debug.BuildSetting{Key: k, Value: strings.ReplaceAll(v, "\n", " ")})
	}
	if len(in.Asmflags) > 0 {
		add("-asmflags", in.Asmflags[len(in.Asmflags)-1])
	}
	add("-buildmode", "exe")
	add("-compiler", "gc")
	if len(in.Gcflags) > 0 && in.Gcflags[len(in.Gcflags)-1] != "" {
		add("-gcflags", in.Gcflags[len(in.Gcflags)-1])
	}
	if len(in.Ldflags) > 0 && in.Ldflags[len(in.Ldflags)-1] != "" && !in.Trimpath {
		add("-ldflags", in.Ldflags[len(in.Ldflags)-1])
	}
	if in.Cover != nil {
		add("-cover", "true")
	}
	if in.Race {
		add("-race", "true")
	}
	if len(in.Tags) > 0 {
		add("-tags", strings.Join(in.Tags, ","))
	}
	if in.Trimpath {
		add("-trimpath", "true")
	}
	if godebug != "" {
		add("DefaultGODEBUG", godebug)
	}
	cgo := b.env["CGO_ENABLED"] == "1"
	add("CGO_ENABLED", map[bool]string{true: "1", false: "0"}[cgo])
	if cgo && !in.Trimpath {
		file := goEnvFile(b.env["GOENV"], b.env["GOROOT"])
		for _, k := range []string{"CGO_CFLAGS", "CGO_CPPFLAGS", "CGO_CXXFLAGS", "CGO_LDFLAGS"} {
			add(k, cgoFlag(environ, k, file))
		}
	}
	add("GOARCH", b.env["GOARCH"])
	if v := b.env["GOEXPERIMENT"]; v != "" {
		add("GOEXPERIMENT", v)
	}
	add("GOOS", b.env["GOOS"])
	if k, ok := archEnv[b.env["GOARCH"]]; ok && b.env[k] != "" {
		add(k, b.env[k])
	}
	return out, nil
}

func (in Instrument) pgoSupported(dir string) error {
	switch in.PGO {
	case "off":
		return nil
	case "":
		if _, err := os.Stat(filepath.Join(dir, "default.pgo")); err == nil {
			return fmt.Errorf("%w: default.pgo profile", ErrUnsupported)
		}
		return nil
	}
	return fmt.Errorf("%w: -pgo profile", ErrUnsupported)
}

func cgoFlag(environ []string, key string, file map[string]string) string {
	val := ""
	for _, kv := range environ {
		if v, ok := strings.CutPrefix(kv, key+"="); ok {
			val = v
		}
	}
	if val != "" {
		return val
	}
	return file[key]
}

func goEnvFile(user, goroot string) map[string]string {
	out := map[string]string{}
	if user != "" && user != "off" {
		readEnvFile(user, out)
	}
	if goroot != "" {
		readEnvFile(filepath.Join(goroot, "go.env"), out)
	}
	return out
}

func readEnvFile(path string, into map[string]string) {
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		k, v, ok := strings.Cut(line, "=")
		if _, set := into[k]; ok && !set && line[0] >= 'A' && line[0] <= 'Z' {
			into[k] = v
		}
	}
}
