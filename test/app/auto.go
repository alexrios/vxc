package app

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	autoFactor      = 4
	autoDefaultCost = 0.25
	autoMinSaving   = 0.05
	guardRecover    = 0.2
	guardMargin     = 1.5
)

func analysisCostPath(cacheDir, root string) string {
	sum := sha256.Sum256([]byte(root))
	return filepath.Join(cacheDir, "reach-cost", hex.EncodeToString(sum[:8]))
}

type guardState struct {
	cost, share float64
}

func readGuard(cacheDir, root string) guardState {
	g := guardState{cost: autoDefaultCost, share: 1.0 / autoFactor}
	raw, err := os.ReadFile(analysisCostPath(cacheDir, root))
	if err != nil {
		return g
	}
	f := strings.Fields(string(raw))
	if len(f) > 0 {
		if v, err := strconv.ParseFloat(f[0], 64); err == nil && v > 0 {
			g.cost = v
		}
	}
	if len(f) > 1 {
		if v, err := strconv.ParseFloat(f[1], 64); err == nil && v >= 0 && v <= 1 {
			g.share = v
		}
	}
	return g
}

func writeGuard(cacheDir, root string, g guardState) {
	path := analysisCostPath(cacheDir, root)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "cost-*")
	if err != nil {
		return
	}
	_, werr := tmp.WriteString(strconv.FormatFloat(g.cost, 'f', 3, 64) + " " + strconv.FormatFloat(g.share, 'f', 3, 64))
	cerr := tmp.Close()
	if werr != nil || cerr != nil || os.Rename(tmp.Name(), path) != nil {
		_ = os.Remove(tmp.Name())
	}
}

func writeAnalysisCost(cacheDir, root string, took time.Duration) {
	g := readGuard(cacheDir, root)
	g.cost = took.Seconds()
	writeGuard(cacheDir, root, g)
}

func noteSaving(cacheDir, root string, share float64) {
	g := readGuard(cacheDir, root)
	g.share = (g.share + min(max(share, 0), 1)) / 2
	writeGuard(cacheDir, root, g)
}

func noteSkip(cacheDir, root string) {
	g := readGuard(cacheDir, root)
	g.share += (1.0/autoFactor - g.share) * guardRecover
	writeGuard(cacheDir, root, g)
}

func (o options) packageSeconds(packages []string) (recorded int, potential float64) {
	book := o.costBook()
	for _, p := range packages {
		if e, ok := book.Get(p); ok && e.Seconds > 0 {
			recorded++
			potential += e.Seconds
		}
	}
	return recorded, potential
}

func (o options) guardWhy(ld loaded, packages []string) string {
	recorded, potential := o.packageSeconds(packages)
	if recorded == 0 {
		return ""
	}
	g := readGuard(ld.cacheDir, ld.dir)
	if potential*g.share < guardMargin*g.cost {
		noteSkip(ld.cacheDir, ld.dir)
		return fmt.Sprintf("guard: %.2fs recorded for the selected packages, of which %.0f%% was skipped by the last selections, does not exceed the analysis cost of %.2fs, so they run whole", potential, 100*g.share, g.cost)
	}
	return ""
}

func (o options) autoGate(ld loaded, packages []string) string {
	if recorded, _ := o.packageSeconds(packages); recorded == 0 {
		return "auto: no recorded run of the selected packages, so they run whole"
	}
	return o.guardWhy(ld, packages)
}

func (o options) autoApply(g *Granular, packages []string, strict bool) (saved, recorded float64) {
	book := o.costBook()
	g.Auto = map[string]string{}
	for _, p := range packages {
		tests, narrowed := g.Tests[p]
		build := slices.Contains(g.Build, p)
		if !narrowed && !build {
			continue
		}
		e, ok := book.Get(p)
		if !ok || e.Seconds <= 0 {
			if strict {
				g.Auto[p] = "no recorded run, runs whole"
				g.revert(p)
			}
			continue
		}
		saving := e.Seconds
		if narrowed {
			run := map[string]bool{}
			for _, t := range tests {
				run[t] = true
			}
			saving = 0
			for name, s := range book.TopLevelSeconds(p) {
				if !run[name] {
					saving += s
				}
			}
		}
		if saving < autoMinSaving {
			g.Auto[p] = fmt.Sprintf("narrowing saves %.2fs of the recorded time, runs whole", saving)
			g.revert(p)
			continue
		}
		g.Auto[p] = fmt.Sprintf("narrowed, skips %.2fs of %.2fs recorded", saving, e.Seconds)
		saved += saving
	}
	for _, p := range packages {
		if e, ok := book.Get(p); ok {
			recorded += e.Seconds
		}
	}
	return saved, recorded
}

func (g *Granular) revert(p string) {
	delete(g.Tests, p)
	g.Build = slices.DeleteFunc(g.Build, func(b string) bool { return b == p })
}
