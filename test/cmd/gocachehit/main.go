// Command gocachehit resolves the compile action IDs of a package graph against GOCACHE and reports hits and misses.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"runtime/pprof"
	"sort"
	"time"

	"github.com/versatile-sh/vxc/test/gocache"
)

func main() {
	dir := flag.String("C", ".", "module directory")
	graph := flag.String("actiongraph", "", "go -debug-actiongraph JSON to compare computed action IDs with")
	showPre := flag.String("preimage", "", "print the computed preimage of this import path")
	cpuprofile := flag.String("cpuprofile", "", "write a CPU profile of the resolve phase")
	hashcache := flag.String("hashcache", "", "file keeping source hashes across runs")
	flag.Parse()
	ctx := context.Background()
	start := time.Now()
	env, cacheDir, err := gocache.LoadEnv(ctx, *dir, os.Environ())
	check(err)
	pkgs, err := gocache.ListPackages(ctx, *dir, os.Environ(), flag.Args()...)
	check(err)
	loaded := time.Since(start)
	r := gocache.NewResolver(gocache.Cache{Dir: cacheDir, Now: time.Now}, env, time.Now)
	r.HashCache = *hashcache
	r.Trace = *graph != "" || *showPre != ""
	t1 := time.Now()
	if *cpuprofile != "" {
		f, err := os.Create(*cpuprofile)
		check(err)
		check(pprof.StartCPUProfile(f))
	}
	res := r.Resolve(ctx, pkgs)
	if *cpuprofile != "" {
		pprof.StopCPUProfile()
	}
	fmt.Printf("packages %d  env+list %v  resolve %v\n", len(pkgs), loaded, time.Since(t1))
	actual := map[string]bool{}
	if *graph != "" {
		actual = readGraph(*graph)
	}
	hits, built, absent, generated := 0, 0, 0, 0
	reasons := map[string]int{}
	ids := make([]string, 0, len(res))
	for id := range res {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		x := res[id]
		if id == *showPre {
			for _, l := range x.Preimage {
				fmt.Printf("  %q\n", l)
			}
		}
		if x.Hit {
			hits++
			built++
			continue
		}
		if x.ActionID == [32]byte{} {
			if x.Reason == gocache.ReasonUnsupport && x.Detail == "generated test main" {
				generated++
				continue
			}
			if x.Reason == gocache.ReasonDep {
				continue
			}
		} else if len(actual) > 0 && !actual[x.ActionString()] {
			absent++
			continue
		}
		built++
		reasons[string(x.Reason)]++
		fmt.Printf("MISS %-50s %s %s\n", id, x.Reason, x.Detail)
	}
	fmt.Printf("hit %d/%d (%.1f%%) of the packages go test built; %d not built by go test, %d generated mains; miss reasons %v\n", hits, built, 100*float64(hits)/float64(built), absent, generated, reasons)
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func readGraph(path string) map[string]bool {
	raw, err := os.ReadFile(path)
	check(err)
	var nodes []struct{ Mode, ActionID string }
	check(json.Unmarshal(raw, &nodes))
	out := map[string]bool{}
	for _, n := range nodes {
		if n.Mode == "build" {
			out[n.ActionID] = true
		}
	}
	return out
}
