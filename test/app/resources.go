package app

import (
	"fmt"
	"runtime"
	"strconv"
	"strings"
)

type resources struct {
	cpus, procs, threads, nice int
	cpuset                     []int
	memory                     string
	shard, shards              int
}

var sizeUnits = map[string]int64{"": 1 << 10, "K": 1, "M": 1 << 10, "G": 1 << 20, "T": 1 << 30}

func parseSize(s string) (int64, bool) {
	s = strings.TrimSuffix(strings.TrimSuffix(strings.ToUpper(strings.TrimSpace(s)), "B"), "I")
	num := strings.TrimRight(s, "KMGT")
	unit, ok := sizeUnits[s[len(num):]]
	n, err := strconv.ParseFloat(num, 64)
	if !ok || err != nil || n < 0 {
		return 0, false
	}
	return int64(n * float64(unit)), true
}

func validSize(s string) bool {
	_, ok := parseSize(s)
	return ok
}

func parseCPUSet(s string) ([]int, error) {
	var out []int
	for part := range strings.SplitSeq(s, ",") {
		lo, hi, isRange := strings.Cut(strings.TrimSpace(part), "-")
		a, err := strconv.Atoi(lo)
		b := a
		if isRange {
			b, err = strconv.Atoi(hi)
		}
		if err != nil || a < 0 || b < a {
			return nil, fmt.Errorf("bad -cpuset %q: a list such as 0-3,8", s)
		}
		for c := a; c <= b; c++ {
			out = append(out, c)
		}
	}
	return out, nil
}

func parseShard(s string) (int, int, error) {
	if s == "" {
		return 0, 0, nil
	}
	a, b, ok := strings.Cut(s, "/")
	i, err1 := strconv.Atoi(a)
	n, err2 := strconv.Atoi(b)
	if !ok || err1 != nil || err2 != nil || n < 1 || i < 1 || i > n {
		return 0, 0, fmt.Errorf("bad -shard %q: i/n with 1 <= i <= n", s)
	}
	return i, n, nil
}

func (r resources) cpuCount() int {
	switch {
	case r.cpus > 0:
		return r.cpus
	case len(r.cpuset) > 0:
		return len(r.cpuset)
	}
	return runtime.GOMAXPROCS(0)
}

func (r resources) workers(fromGoFlags int, setByGoFlags bool) int {
	switch {
	case r.procs > 0:
		return r.procs
	case setByGoFlags:
		return fromGoFlags
	}
	return r.cpuCount()
}

func (r resources) gomaxprocs(workers int) int {
	switch {
	case r.threads > 0:
		return r.threads
	case r.cpus > 0 || len(r.cpuset) > 0:
		return max(1, r.cpuCount()/max(1, workers))
	}
	return 0
}

func (r resources) memBudgetKiB() int64 {
	if r.memory == "auto" {
		return memAvailableKiB() / 2
	}
	n, _ := parseSize(r.memory)
	return n
}

func (r resources) env(workers int) []string {
	var out []string
	if g := r.gomaxprocs(workers); g > 0 {
		out = append(out, "GOMAXPROCS="+strconv.Itoa(g))
	}
	if r.memory != "auto" && r.memory != "0" {
		if b := r.memBudgetKiB(); b > 0 {
			out = append(out, "GOMEMLIMIT="+strconv.FormatInt(b/int64(max(1, workers)), 10)+"KiB")
		}
	}
	return out
}
