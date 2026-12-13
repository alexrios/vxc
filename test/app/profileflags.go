package app

import (
	"cmp"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

type extraFlags struct {
	on       bool
	profiles []string
	fuzz     string
	bench    bool
	keep     bool
	outdir   string
	cwd      string
}

var profileOrder = []string{"blockprofile", "cpuprofile", "memprofile", "mutexprofile", "trace"}

func profileFlag(profiles []string) string {
	for _, name := range profileOrder {
		if slices.Contains(profiles, name) {
			return "-" + name
		}
	}
	return ""
}

func extraArg(name string, profile bool, valid func(string) bool) flagRule {
	return flagRule{value: true, apply: func(g *goFlags, v string) bool {
		g.test = append(g.test, "-test."+name+"="+v)
		g.extra.on = true
		if profile {
			g.extra.profiles = append(g.extra.profiles, name)
			g.extra.keep = g.extra.keep || name != "trace"
		}
		return v != "" && (valid == nil || valid(v))
	}}
}

func isRate(v string) bool {
	n, err := strconv.Atoi(v)
	return err == nil && n >= 0
}

func isBenchtime(v string) bool {
	if n, ok := strings.CutSuffix(v, "x"); ok {
		c, err := strconv.Atoi(n)
		return err == nil && c > 0
	}
	d, err := time.ParseDuration(v)
	return err == nil && d > 0
}

func (g *goFlags) settleExtra() {
	if g.extra.on {
		g.fresh = true
	}
	if g.cover.outdir != "" && !g.cover.on && len(g.extra.profiles) == 0 {
		g.cacheable = false
	}
}

func outputDir(dir string, rf goFlags) string {
	if rf.cover.outdir == "" {
		return dir
	}
	if filepath.IsAbs(rf.cover.outdir) {
		return rf.cover.outdir
	}
	return filepath.Join(dir, rf.cover.outdir)
}

func keepTestBinary(bin, cwd, importPath string) error {
	root, err := os.OpenRoot(filepath.Dir(bin))
	if err != nil {
		return err
	}
	defer root.Close()
	src, err := root.Open(filepath.Base(bin))
	if err != nil {
		return err
	}
	defer src.Close()
	out, err := os.OpenRoot(cwd)
	if err != nil {
		return err
	}
	defer out.Close()
	dst, err := out.OpenFile(execName(importPath)+".test"+exeSuffix(cmp.Or(os.Getenv("GOOS"), runtime.GOOS)), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(dst, src); err != nil {
		dst.Close()
		return fmt.Errorf("keeping the test binary: %w", err)
	}
	return dst.Close()
}

func (g goFlags) streams() bool {
	return g.extra.fuzz != "" || g.extra.bench
}

func exeSuffix(goos string) string {
	if goos == "windows" {
		return ".exe"
	}
	return ""
}
