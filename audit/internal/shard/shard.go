// Package shard splits a package list into balanced, deterministic shards for parallel CI jobs.
package shard

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/golist"
)

// Parse reads "index/total" with a 1-based index, such as "2/5".
func Parse(s string) (index, total int, err error) {
	left, right, ok := strings.Cut(s, "/")
	if !ok {
		return 0, 0, fmt.Errorf("shard %q: want index/total", s)
	}
	index, err = strconv.Atoi(strings.TrimSpace(left))
	if err != nil {
		return 0, 0, fmt.Errorf("shard %q: index: %w", s, err)
	}
	total, err = strconv.Atoi(strings.TrimSpace(right))
	if err != nil {
		return 0, 0, fmt.Errorf("shard %q: total: %w", s, err)
	}
	if total < 1 || index < 1 || index > total {
		return 0, 0, fmt.Errorf("shard %q: need 1 <= index <= total", s)
	}
	return index, total, nil
}

// Select returns the packages of shard index (1-based) of total, sorted by import path.
// Packages are placed heaviest first, by GoFiles count, on the lightest shard; the result is independent of input order.
func Select(pkgs []golist.Package, index, total int) []golist.Package {
	if total < 1 || index < 1 || index > total {
		return nil
	}
	ordered := heaviestFirst(pkgs)
	loads := make([]int, total)
	var mine []golist.Package
	for _, p := range ordered {
		target := lightest(loads)
		loads[target] += weight(p)
		if target == index-1 {
			mine = append(mine, p)
		}
	}
	sort.Slice(mine, func(i, j int) bool { return mine[i].ImportPath < mine[j].ImportPath })
	return mine
}

func weight(p golist.Package) int {
	return max(1, len(p.GoFiles))
}

func heaviestFirst(pkgs []golist.Package) []golist.Package {
	ordered := append([]golist.Package(nil), pkgs...)
	digest := make(map[string]string, len(ordered))
	for _, p := range ordered {
		sum := sha256.Sum256([]byte(p.ImportPath))
		digest[p.ImportPath] = hex.EncodeToString(sum[:])
	}
	sort.Slice(ordered, func(i, j int) bool {
		a, b := ordered[i], ordered[j]
		if wa, wb := weight(a), weight(b); wa != wb {
			return wa > wb
		}
		if digest[a.ImportPath] != digest[b.ImportPath] {
			return digest[a.ImportPath] < digest[b.ImportPath]
		}
		return a.ImportPath < b.ImportPath
	})
	return ordered
}

func lightest(loads []int) int {
	best := 0
	for i, l := range loads {
		if l < loads[best] {
			best = i
		}
	}
	return best
}
