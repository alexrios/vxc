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
	autoYieldFloor  = 0.02
)

type analysisStat struct {
	cost, yield float64
}

func analysisStatPath(cacheDir, root string) string {
	sum := sha256.Sum256([]byte(root))
	return filepath.Join(cacheDir, "reach-cost", hex.EncodeToString(sum[:8]))
}

func readAnalysisStat(cacheDir, root string) analysisStat {
	st := analysisStat{cost: autoDefaultCost, yield: 1}
	raw, err := os.ReadFile(analysisStatPath(cacheDir, root))
	if err != nil {
		return st
	}
	fields := strings.Fields(string(raw))
	if len(fields) == 2 {
		c, cerr := strconv.ParseFloat(fields[0], 64)
		y, yerr := strconv.ParseFloat(fields[1], 64)
		if cerr == nil && yerr == nil && c > 0 && y >= 0 {
			st = analysisStat{cost: c, yield: y}
		}
	}
	return st
}

func writeAnalysisStat(cacheDir, root string, st analysisStat) {
	path := analysisStatPath(cacheDir, root)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "cost-*")
	if err != nil {
		return
	}
	_, werr := tmp.WriteString(strconv.FormatFloat(st.cost, 'f', 3, 64) + " " + strconv.FormatFloat(st.yield, 'f', 3, 64))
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
	st := readAnalysisStat(ld.cacheDir, ld.dir)
	expected := potential * max(st.yield, autoYieldFloor)
	if expected < autoFactor*st.cost {
		return fmt.Sprintf("auto: %.2fs recorded, of which the last analysis saved %.0f%%, does not exceed %dx the analysis cost of %.2fs, so they run whole", potential, 100*st.yield, autoFactor, st.cost)
	}
	return ""
}

func (o options) autoApply(g *Granular, packages []string, took time.Duration, ld loaded) {
	book := o.costBook()
	g.Auto = map[string]string{}
	recorded, saved := 0.0, 0.0
	for _, p := range packages {
		if e, ok := book.Get(p); ok && e.Seconds > 0 {
			recorded += e.Seconds
		}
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
		saved += saving
		g.Auto[p] = fmt.Sprintf("narrowed, skips %.2fs of %.2fs recorded", saving, e.Seconds)
	}
	st := readAnalysisStat(ld.cacheDir, ld.dir)
	st.cost = took.Seconds()
	if recorded > 0 {
		st.yield = saved / recorded
	}
	writeAnalysisStat(ld.cacheDir, ld.dir, st)
}

func (g *Granular) revert(p string) {
	delete(g.Tests, p)
	g.Build = slices.DeleteFunc(g.Build, func(b string) bool { return b == p })
}
