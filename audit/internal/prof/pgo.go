package prof

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"

	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/internal/golist"
)

// PGOProfile merges the CPU profiles of every test into one profile for go build -pgo; tests whose name matches filter count weight times.
func (r *Result) PGOProfile(filter *regexp.Regexp, weight int) (*Profile, error) {
	weight = max(weight, 1)
	matched := 0
	b := NewBuilder([]ValueType{{"cpu", "nanoseconds"}})
	add := func(t *TestProfile, n int) {
		dest := columnMap(t.cpu, map[string]int{"cpu": 0})
		labels := []Label{{"test", t.ID()}}
		first := len(b.p.Samples)
		b.Add(t.cpu, dest, labels)
		added := b.p.Samples[first:]
		for range n - 1 {
			b.p.Samples = append(b.p.Samples, added...)
		}
	}
	for _, t := range r.Tests {
		n := 1
		if filter != nil && filter.MatchString(t.Name) {
			n = weight
			matched++
		}
		add(t, n)
	}
	if filter != nil && matched == 0 {
		return nil, errors.New("-run matches no test")
	}
	for _, t := range r.Shared {
		add(t, 1)
	}
	return b.Profile(), nil
}

// Build compiles the main package in dir to out with -pgo set to pgo: a profile path, or off.
func Build(ctx context.Context, dir, pgo, out string) error {
	cmd := exec.CommandContext(ctx, "go", "build", "-pgo="+pgo, "-o", out, ".")
	cmd.Dir = dir
	b, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("go build -pgo=%s: %s: %w", filepath.Base(pgo), engine.FirstErrorLine(b), err)
	}
	return nil
}

// SizeDelta is the binary size of a main package built without and with a profile.
type SizeDelta struct{ Without, With int64 }

// Verify builds the main package in dir with -pgo=off and with the profile at pgo, and reports both binary sizes.
func Verify(ctx context.Context, dir, pgo string) (SizeDelta, error) {
	abs, err := filepath.Abs(pgo)
	if err != nil {
		return SizeDelta{}, err
	}
	tmp, err := os.MkdirTemp("", "vxprof-pgo-")
	if err != nil {
		return SizeDelta{}, fmt.Errorf("temp dir: %w", err)
	}
	defer os.RemoveAll(tmp)
	var d SizeDelta
	if d.Without, err = buildSize(ctx, dir, "off", filepath.Join(tmp, "off")); err != nil {
		return d, err
	}
	d.With, err = buildSize(ctx, dir, abs, filepath.Join(tmp, "pgo"))
	return d, err
}

func buildSize(ctx context.Context, dir, pgo, out string) (int64, error) {
	if err := Build(ctx, dir, pgo, out); err != nil {
		return 0, err
	}
	fi, err := os.Stat(out)
	if err != nil {
		return 0, err
	}
	return fi.Size(), nil
}

// CheckMain returns an error unless dir holds a main package.
func CheckMain(ctx context.Context, dir string) error {
	pkgs, err := golist.LoadFiles(ctx, dir, "", []string{"."})
	if err != nil {
		return err
	}
	if len(pkgs) != 1 || pkgs[0].Name != "main" {
		return fmt.Errorf("%s is not a main package", dir)
	}
	return nil
}

// TopDiff is one hot function with its flat CPU share, in percent, in the old and the new profile.
type TopDiff struct {
	Name           string
	OldPct, NewPct float64
}

// TopDiffs lists the n functions with the most flat CPU in next, each with its share in prev.
func TopDiffs(prev, next *Profile, n int) []TopDiff {
	c := next.TypeIndex("cpu")
	if c < 0 {
		return nil
	}
	oldFlat, oldTotal := cpuFlat(prev)
	newTotal := next.Total(c)
	top := headOf(next.Top(c), n)
	out := make([]TopDiff, len(top))
	for i, s := range top {
		out[i] = TopDiff{Name: s.Name, OldPct: shareOf(oldFlat[s.Name], oldTotal), NewPct: shareOf(s.Flat, newTotal)}
	}
	return out
}

func cpuFlat(p *Profile) (map[string]int64, int64) {
	c := p.TypeIndex("cpu")
	if c < 0 {
		return nil, 0
	}
	flat := map[string]int64{}
	for _, s := range p.Top(c) {
		flat[s.Name] = s.Flat
	}
	return flat, p.Total(c)
}

func shareOf(part, total int64) float64 {
	if total == 0 {
		return 0
	}
	return 100 * float64(part) / float64(total)
}
