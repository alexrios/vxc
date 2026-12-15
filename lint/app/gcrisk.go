package app

import (
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
)

var gcOnlyDirectives = [][]byte{[]byte("//go:linkname"), []byte("//go:wasmimport"), []byte("//go:wasmexport"), []byte("//go:cgo_"), []byte("//go:embed")}

func gcOnlyRisk(memo *parseMemo, pkgs []listedPackage, noTests bool) []string {
	var local []listedPackage
	for _, p := range pkgs {
		if !p.Standard && p.ForTest == "" && !strings.Contains(p.ImportPath, " ") && editable(p.Module) {
			local = append(local, p)
		}
	}
	risky := make([]bool, len(local))
	next := make(chan int)
	var wg sync.WaitGroup
	for range runtime.GOMAXPROCS(0) {
		wg.Go(func() {
			for i := range next {
				p := local[i]
				files := slices.Concat(p.GoFiles, p.CgoFiles)
				if !noTests {
					files = slices.Concat(files, p.TestGoFiles, p.XTestGoFiles)
				}
				risky[i] = len(p.SFiles)+len(p.SysoFiles) > 0 || slices.ContainsFunc(files, func(f string) bool {
					facts, _ := memo.facts(filepath.Join(p.Dir, f))
					return facts.risk
				})
			}
		})
	}
	for i := range local {
		next <- i
	}
	close(next)
	wg.Wait()
	var out []string
	for i, p := range local {
		if risky[i] {
			out = append(out, p.ImportPath)
		}
	}
	return out
}

func editable(m *listedModule) bool {
	return m == nil || m.Main || m.Replace != nil && m.Replace.Version == ""
}

func compileFails(root, modRoot string, risky []string, build buildFlags, noTests bool) bool {
	if len(risky) == 0 {
		return false
	}
	args := []string{"list", "-e", "-export", "-json=ImportPath,Error,DepsErrors"}
	if !noTests {
		args = append(args, "-test")
	}
	out, _, err := goOutput(root, modRoot, args, risky, build)
	if err != nil {
		return true
	}
	return slices.ContainsFunc(decodeListed(out).all, func(p listedPackage) bool { return p.Error != nil || len(p.DepsErrors) > 0 })
}
