package ci

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/engine"
)

// Binary is the built test binary of one package and where its tests must run.
type Binary struct {
	Package string `json:"package"`
	Dir     string `json:"-"`
	Path    string `json:"-"`
	Key     string `json:"key"`
	Cached  bool   `json:"cached"`
	NoTests bool   `json:"no_tests,omitempty"`
	Error   string `json:"build_error,omitempty"`
}

// BuildStats summarises the build stage.
type BuildStats struct {
	Packages int    `json:"packages"`
	Reused   int    `json:"reused"`
	Built    int    `json:"built"`
	Failed   int    `json:"failed"`
	WallMS   int64  `json:"wall_ms"`
	KeyMS    int64  `json:"key_ms"`
	CacheDir string `json:"cache_dir"`
}

type prepared struct {
	bins    []Binary
	missing []int
	stats   BuildStats
	start   time.Time
}

// Build returns the test binary of every target package, building in one batch those the cache does not hold.
func Build(ctx context.Context, opts Options, targets []Target, lst *listing) ([]Binary, BuildStats, error) {
	p := newPrepared(opts, targets)
	if err := p.fill(ctx, opts, targets, lst); err != nil {
		return nil, p.stats, err
	}
	if len(p.missing) > 0 {
		buildMissing(ctx, opts, p.bins, p.missing)
	}
	return p.bins, p.finish(opts), nil
}

func newPrepared(opts Options, targets []Target) *prepared {
	return &prepared{start: opts.Now(), stats: BuildStats{Packages: len(targets), CacheDir: opts.CacheDir}}
}

func (p *prepared) fill(ctx context.Context, opts Options, targets []Target, lst *listing) error {
	dirs := map[string]string{}
	for _, t := range lst.tested {
		dirs[t.ImportPath] = t.Dir
	}
	paths := targetPaths(targets)
	if len(paths) == 0 {
		return nil
	}
	keyed, err := lst.keys(ctx, opts, paths)
	if err != nil {
		return err
	}
	p.stats.KeyMS = opts.Now().Sub(p.start).Milliseconds()
	binDir := filepath.Join(opts.CacheDir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return fmt.Errorf("cache dir: %w", err)
	}
	p.bins = make([]Binary, len(paths))
	for i, path := range paths {
		p.bins[i] = Binary{Package: path, Dir: dirs[path], Key: keyed[path], Path: filepath.Join(binDir, keyed[path]+".test")}
		if _, err := os.Stat(p.bins[i].Path); err == nil {
			p.bins[i].Cached = true
			p.stats.Reused++
			continue
		}
		p.missing = append(p.missing, i)
	}
	return nil
}

func (p *prepared) finish(opts Options) BuildStats {
	for _, b := range p.bins {
		switch {
		case b.Error != "":
			p.stats.Failed++
		case !b.Cached:
			p.stats.Built++
		}
	}
	p.stats.WallMS = opts.Now().Sub(p.start).Milliseconds()
	return p.stats
}

func buildMissing(ctx context.Context, opts Options, bins []Binary, missing []int) {
	tmp, err := os.MkdirTemp(opts.CacheDir, "build-")
	if err != nil {
		fail(bins, missing, fmt.Sprintf("temp dir: %v", err))
		return
	}
	defer os.RemoveAll(tmp)
	names := map[string]int{}
	for _, i := range missing {
		names[engine.TestBinaryName(bins[i].Package)]++
	}
	var batch, alone []int
	for _, i := range missing {
		if names[engine.TestBinaryName(bins[i].Package)] == 1 {
			batch = append(batch, i)
		} else {
			alone = append(alone, i)
		}
	}
	if len(batch) > 0 {
		paths := make([]string, len(batch))
		for k, i := range batch {
			paths[k] = bins[i].Package
		}
		args := append([]string{"test", "-c", "-vet=off", "-o", tmp + string(filepath.Separator)}, paths...)
		if out, err := goRun(ctx, opts, args); err == nil {
			for _, i := range batch {
				place(&bins[i], filepath.Join(tmp, engine.TestBinaryName(bins[i].Package)))
			}
		} else {
			opts.logf("batch build failed, building each package alone: %s", engine.FirstErrorLine(out))
			alone = append(alone, batch...)
		}
	}
	sort.Ints(alone)
	for k, i := range alone {
		file := filepath.Join(tmp, fmt.Sprintf("alone-%d.test", k))
		if out, err := goRun(ctx, opts, []string{"test", "-c", "-vet=off", "-o", file, bins[i].Package}); err != nil {
			bins[i].Error = strings.TrimSpace(string(out))
			continue
		}
		place(&bins[i], file)
	}
}

func place(b *Binary, built string) {
	if _, err := os.Stat(built); err != nil {
		b.NoTests = true
		return
	}
	if err := os.Rename(built, b.Path); err != nil {
		b.Error = fmt.Sprintf("store binary: %v", err)
	}
}

func fail(bins []Binary, idx []int, msg string) {
	for _, i := range idx {
		bins[i].Error = msg
	}
}

func goRun(ctx context.Context, opts Options, args []string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = opts.Dir
	cmd.Env = opts.environ()
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &buf
	err := cmd.Run()
	return buf.Bytes(), err
}
