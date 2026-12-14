package mutate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"hash"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/mutate/cache"
)

func (m *modRun) openCache(ctx context.Context) {
	if m.opts.CacheDir == "" {
		return
	}
	h := sha256.New()
	cache.WriteParts(h, "vxaudit-cache", cache.Version, runtime.Version(), m.opts.Scope, m.opts.Selection, m.opts.Matrix, strings.Join(m.opts.Env, "\n"), m.opts.Tags, m.opts.Setup, m.opts.TimeoutFactor, m.opts.MinTimeout, m.opts.PinHistory, m.opts.ConfirmSurvivors)
	for _, p := range m.sortedPkgs() {
		digest, ok := p.inputDigest(ctx)
		if !ok {
			return
		}
		cache.WriteParts(h, p.pkg.ImportPath, digest)
	}
	group := hex.EncodeToString(h.Sum(nil))
	for _, p := range m.pkgs {
		p.digest = digestOf(group, p.pkg.ImportPath)
		p.cache = cache.Read(p.cachePath(), p.pkg.ImportPath, p.digest)
	}
}

func (m *modRun) sortedPkgs() []*pkgRun {
	sorted := slices.Clone(m.pkgs)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].pkg.ImportPath < sorted[j].pkg.ImportPath })
	return sorted
}

func (p *pkgRun) cachePath() string {
	return filepath.Join(p.opts.CacheDir, p.digest+".json")
}

func (m *modRun) fullHit() bool {
	if m.opts.Prune {
		return false
	}
	hit := false
	for _, p := range m.pkgs {
		if p.cache == nil && (len(p.mutants) > 0 || p.tester) {
			return false
		}
		if p.tester && !p.cache.Ran {
			return false
		}
		for _, mu := range p.mutants {
			if _, ok := p.cache.Mutants[mu.Key]; !ok {
				return false
			}
			hit = true
		}
	}
	return hit
}

func (p *pkgRun) cachedInfos() {
	for _, t := range p.cache.Tests {
		p.infos = append(p.infos, testInfo{Name: t.Name, Wall: time.Duration(t.WallMS) * time.Millisecond, Proc: time.Duration(t.ProcMS) * time.Millisecond, Failed: t.Failed})
	}
}

func (p *pkgRun) applyHits() {
	if p.cache == nil {
		return
	}
	for i := range p.mutants {
		entry, ok := p.cache.Mutants[p.mutants[i].Key]
		if !ok {
			continue
		}
		m := &p.mutants[i]
		m.Status, m.Covering, m.KilledBy, m.Cached = entry.Status, entry.Covering, entry.KilledBy, true
		p.covering[i] = parseTests(p.pkg.ImportPath, entry.Covering)
		p.hit[i] = true
		p.count(entry.Status)
	}
}

func (p *pkgRun) storeCache() {
	if p.digest == "" {
		return
	}
	file := cache.File{Version: cache.Version, Package: p.pkg.ImportPath, Digest: p.digest, Mutants: map[string]cache.Mutant{}}
	if p.cache != nil {
		file.Ran, file.Tests = p.cache.Ran, p.cache.Tests
		for k, v := range p.cache.Mutants {
			file.Mutants[k] = v
		}
	}
	fresh := false
	for _, m := range p.mutants {
		if m.Cached || !cache.Cacheable(m.Status) {
			continue
		}
		file.Mutants[m.Key] = cache.Mutant{Status: m.Status, Covering: m.Covering, KilledBy: m.KilledBy}
		fresh = true
	}
	ran := p.tester && p.bad == nil && len(p.infos) > 0
	if !fresh && (!ran || file.Ran) {
		return
	}
	if ran {
		file.Ran, file.Tests = true, file.Tests[:0]
		for _, in := range p.infos {
			file.Tests = append(file.Tests, cache.Test{Name: in.Name, WallMS: ms(in.Wall), ProcMS: ms(in.Proc), Failed: in.Failed})
		}
	}
	cache.Write(p.opts.CacheDir, p.cachePath(), file)
}

func (p *pkgRun) inputDigest(ctx context.Context) (string, bool) {
	h := sha256.New()
	cache.WriteParts(h, "files", strings.Join(sortedCopy(p.pkg.GoFiles), ","))
	cache.WriteParts(h, "decls", strings.Join(p.declDigests(), ","))
	for _, name := range sortedCopy(append(append([]string(nil), p.pkg.TestGoFiles...), p.pkg.XTestGoFiles...)) {
		if !cache.HashFile(h, filepath.Join(p.pkg.Dir, name), name) {
			return "", false
		}
	}
	if !cache.HashTree(h, filepath.Join(p.pkg.Dir, "testdata"), nil) || !p.hashModule(h) || !p.hashDeps(ctx, h) {
		return "", false
	}
	return hex.EncodeToString(h.Sum(nil)), true
}

func (p *pkgRun) declDigests() []string {
	digests := append([]string(nil), p.others...)
	digests = append(digests, p.siteKeys...)
	sort.Strings(digests)
	return digests
}

func sortedCopy(in []string) []string {
	out := slices.Clone(in)
	sort.Strings(out)
	return out
}

func (p *pkgRun) hashModule(h hash.Hash) bool {
	dir := p.pkg.Dir
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false
		}
		dir = parent
	}
	if !cache.HashFile(h, filepath.Join(dir, "go.mod"), "go.mod") {
		return false
	}
	if _, err := os.Stat(filepath.Join(dir, "go.sum")); err == nil {
		return cache.HashFile(h, filepath.Join(dir, "go.sum"), "go.sum")
	}
	return true
}

func (p *pkgRun) depDirs(ctx context.Context) ([]string, bool) {
	if p.opts.sourceLoader() {
		if pkgs := kitLoad(ctx, p.opts, p.pkg.Dir, []string{"."}, true); pkgs != nil {
			dirs := make([]string, 0, len(pkgs))
			for _, q := range pkgs {
				dirs = append(dirs, q.Dir)
			}
			return dirs, true
		}
	}
	res := runCommand(ctx, p.pkg.Dir, childEnv(p.opts.Env), 0, "go", p.opts.goArgs("list", "-deps", "-test", "-f", "{{.Dir}}", ".")...)
	if res.Err != nil || res.Failed {
		return nil, false
	}
	return strings.Split(string(res.Out), "\n"), true
}

func (p *pkgRun) hashDeps(ctx context.Context, h hash.Hash) bool {
	dirs, ok := p.depDirs(ctx)
	if !ok {
		return false
	}
	seen := map[string]bool{}
	for _, dir := range dirs {
		dir = strings.TrimSpace(dir)
		if dir == "" || dir == p.pkg.Dir || seen[dir] || !within(p.opts.Root, dir) {
			continue
		}
		seen[dir] = true
	}
	for _, dir := range sortedKeys(seen) {
		cache.WriteParts(h, "dep", p.rel(dir))
		if !cache.HashTree(h, dir, isLibraryFile) {
			return false
		}
	}
	return true
}

func isLibraryFile(name string) bool {
	return strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go")
}

func within(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
