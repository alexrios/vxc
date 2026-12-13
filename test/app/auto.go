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
)

func analysisCostPath(cacheDir, root string) string {
	sum := sha256.Sum256([]byte(root))
	return filepath.Join(cacheDir, "reach-cost", hex.EncodeToString(sum[:8]))
}

func readAnalysisCost(cacheDir, root string) float64 {
	raw, err := os.ReadFile(analysisCostPath(cacheDir, root))
	if err != nil {
		return autoDefaultCost
	}
	if v, err := strconv.ParseFloat(strings.TrimSpace(string(raw)), 64); err == nil && v > 0 {
		return v
	}
	return autoDefaultCost
}

func writeAnalysisCost(cacheDir, root string, took time.Duration) {
	path := analysisCostPath(cacheDir, root)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "cost-*")
	if err != nil {
		return
	}
	_, werr := tmp.WriteString(strconv.FormatFloat(took.Seconds(), 'f', 3, 64))
	cerr := tmp.Close()
	if werr != nil || cerr != nil || os.Rename(tmp.Name(), path) != nil {
		_ = os.Remove(tmp.Name())
	}
}

func (o options) autoGate(ld loaded, packages []string) string {
	book := o.costBook()
	recorded, potential := 0, 0.0
	for _, p := range packages {
		if e, ok := book.Get(p); ok && e.Seconds > 0 {
			recorded++
			potential += e.Seconds
		}
	}
	if recorded == 0 {
		return "auto: no recorded run of the selected packages, so they run whole"
	}
	cost := readAnalysisCost(ld.cacheDir, ld.dir)
	if potential < autoFactor*cost {
		return fmt.Sprintf("auto: %.2fs recorded for the selected packages does not exceed %dx the analysis cost of %.2fs, so they run whole", potential, autoFactor, cost)
	}
	return ""
}

func (o options) autoApply(g *Granular, packages []string) {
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
			g.Auto[p] = "no recorded run, runs whole"
			g.revert(p)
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
	}
}

func (g *Granular) revert(p string) {
	delete(g.Tests, p)
	g.Build = slices.DeleteFunc(g.Build, func(b string) bool { return b == p })
}
