package prof

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/internal/stats"
)

const (
	benchDefaultCount   = 10
	benchDefaultTimeout = 10 * time.Minute
	benchFailTail       = 2 << 10
	benchLockPoll       = 50 * time.Millisecond
)

// BenchOptions selects which benchmarks to run and how often.
type BenchOptions struct {
	Root      string
	Patterns  []string
	Tags      string
	Bench     string
	Count     int
	BenchTime string
	Timeout   time.Duration
	KeepGoing bool
	Processes int
	BuildDir  string
	Against   string
	Pgo       string
	BasePgo   string
	HeadPgo   string
}

// BenchResult is the samples of one benchmark, one value per -count run.
type BenchResult struct {
	Package  string    `json:"package"`
	Name     string    `json:"name"`
	NsOp     []float64 `json:"ns_op"`
	BytesOp  []float64 `json:"bytes_op,omitempty"`
	AllocsOp []float64 `json:"allocs_op,omitempty"`
}

// BaselineBench is the recorded samples of one benchmark in the budget file.
type BaselineBench struct {
	NsOp     []float64 `json:"ns_op"`
	BytesOp  []float64 `json:"bytes_op,omitempty"`
	AllocsOp []float64 `json:"allocs_op,omitempty"`
}

// RunBenchmarks runs the selected benchmarks of the selected packages, one process at a time after building every test binary in one go command.
func RunBenchmarks(ctx context.Context, o BenchOptions) ([]BenchResult, error) {
	o = o.withDefaults()
	pkgs, err := benchPackages(ctx, o.Root, o)
	if err != nil {
		return nil, err
	}
	if len(pkgs) == 0 {
		return nil, fmt.Errorf("no package with tests matches %v under %s (a go.work above the root hides it: set GOWORK=off)", o.Patterns, o.Root)
	}
	dir, cleanup, err := o.buildDir()
	if err != nil {
		return nil, err
	}
	defer cleanup()
	bins, err := buildBenchBinaries(ctx, o, pkgs, dir)
	if err != nil {
		return nil, err
	}
	var out []BenchResult
	for _, pkg := range pkgs {
		rs, err := benchPackage(ctx, o, pkg, bins[pkg.ImportPath])
		if err != nil {
			return nil, err
		}
		out = append(out, rs...)
	}
	return out, nil
}

func (o BenchOptions) buildDir() (string, func(), error) {
	if o.BuildDir != "" {
		return o.BuildDir, func() {}, nil
	}
	dir, err := os.MkdirTemp("", "vxprof-bench-")
	if err != nil {
		return "", nil, fmt.Errorf("bench temp dir: %w", err)
	}
	return dir, func() { os.RemoveAll(dir) }, nil
}

func buildBenchBinaries(ctx context.Context, o BenchOptions, pkgs []golist.Package, dir string) (map[string]string, error) {
	unlock, err := lockBuildDir(ctx, o.Timeout, dir)
	if err != nil {
		return nil, err
	}
	defer unlock()
	rounds, rel := buildRounds(pkgs)
	staged := filepath.Join(dir, "staged")
	for _, p := range pkgs {
		offerLastBinary(filepath.Join(dir, "bin", rel[p.ImportPath]), filepath.Join(staged, rel[p.ImportPath]))
	}
	for r, batch := range rounds {
		err := buildTestBatch(ctx, o.Root, o.Tags, o.Pgo, filepath.Join(staged, roundDir(r)), batch)
		if err == nil {
			continue
		}
		if len(rounds) == 1 || ctx.Err() != nil {
			return nil, fmt.Errorf("bench: %w", err)
		}
		if err := buildClashesAlone(ctx, o, pkgs, rel, staged); err != nil {
			return nil, err
		}
		break
	}
	bins := map[string]string{}
	for _, p := range pkgs {
		final := filepath.Join(dir, "bin", rel[p.ImportPath])
		if err := os.MkdirAll(filepath.Dir(final), 0o755); err != nil {
			return nil, fmt.Errorf("bench %s: %w", p.ImportPath, err)
		}
		if err := os.Rename(filepath.Join(staged, rel[p.ImportPath]), final); err != nil {
			return nil, fmt.Errorf("bench %s: %w", p.ImportPath, err)
		}
		bins[p.ImportPath] = final
	}
	return bins, nil
}

// buildRounds splits the packages so that no two binaries of a round share a name: go test -c writes one round per command.
// rel is the path of each binary under the build directory.
func buildRounds(pkgs []golist.Package) (rounds [][]string, rel map[string]string) {
	rel = map[string]string{}
	seen := map[string]int{}
	for _, p := range pkgs {
		name := engine.TestBinaryName(p.ImportPath)
		r := seen[name]
		seen[name]++
		if r == len(rounds) {
			rounds = append(rounds, nil)
		}
		rounds[r] = append(rounds[r], p.ImportPath)
		rel[p.ImportPath] = filepath.Join(roundDir(r), name)
	}
	return rounds, rel
}

func roundDir(r int) string {
	if r == 0 {
		return "all"
	}
	return strconv.Itoa(r)
}

// buildClashesAlone builds every package that shares its binary name with another in its own command, then the others together.
// It runs after a failed round, so that the error names the package that does not build.
func buildClashesAlone(ctx context.Context, o BenchOptions, pkgs []golist.Package, rel map[string]string, staged string) error {
	names := map[string]int{}
	for _, p := range pkgs {
		names[engine.TestBinaryName(p.ImportPath)]++
	}
	var batch []string
	for _, p := range pkgs {
		if names[engine.TestBinaryName(p.ImportPath)] == 1 {
			batch = append(batch, p.ImportPath)
			continue
		}
		if err := buildTestBinary(ctx, o.Root, p.ImportPath, o.Tags, o.Pgo, filepath.Join(staged, rel[p.ImportPath])); err != nil {
			return fmt.Errorf("bench %s: %w", p.ImportPath, err)
		}
	}
	if err := buildTestBatch(ctx, o.Root, o.Tags, o.Pgo, filepath.Join(staged, roundDir(0)), batch); err != nil {
		return fmt.Errorf("bench: %w", err)
	}
	return nil
}

// offerLastBinary links the binary of the last run where go test -c is about to write.
// The go command compares its build ID with the one it would produce and skips the link step when they match; otherwise it replaces the file.
func offerLastBinary(last, staged string) {
	_ = os.Remove(staged)
	if os.MkdirAll(filepath.Dir(staged), 0o755) == nil {
		_ = os.Link(last, staged)
	}
}

func buildTestBatch(ctx context.Context, dir, tags, pgo, outDir string, importPaths []string) error {
	if len(importPaths) == 0 {
		return nil
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return fmt.Errorf("mkdir: %w", err)
	}
	args := append([]string{"test", "-c", "-o", outDir + string(os.PathSeparator)}, testFlags(tags, pgo)...)
	cmd := exec.CommandContext(ctx, "go", append(args, importPaths...)...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("go test -c: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

func buildTestBinary(ctx context.Context, dir, importPath, tags, pgo, out string) error {
	args := append([]string{"test", "-c", "-o", out}, testFlags(tags, pgo)...)
	cmd := exec.CommandContext(ctx, "go", append(args, importPath)...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("go test -c %s: %w: %s", importPath, err, strings.TrimSpace(stderr.String()))
	}
	if _, err := os.Stat(out); err != nil {
		return fmt.Errorf("go test -c %s: no test binary (package has no tests?)", importPath)
	}
	return nil
}

func testFlags(tags, pgo string) []string {
	args := []string{"-ldflags=-w"}
	if tags != "" {
		args = append(args, "-tags", tags)
	}
	if pgo != "" {
		args = append(args, "-pgo="+pgo)
	}
	return args
}

func lockBuildDir(ctx context.Context, timeout time.Duration, dir string) (func(), error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("bench build dir: %w", err)
	}
	path := filepath.Join(dir, "build.lock")
	var seen fs.FileInfo
	var idle time.Duration
	for {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			_, werr := fmt.Fprintln(f, os.Getpid())
			if cerr := f.Close(); werr == nil && cerr == nil {
				return func() { os.Remove(path) }, nil
			}
			os.Remove(path)
			return nil, fmt.Errorf("bench build lock: write %s", path)
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, fmt.Errorf("bench build lock: %w", err)
		}
		info, serr := os.Stat(path)
		if serr != nil {
			continue
		}
		if seen == nil || !info.ModTime().Equal(seen.ModTime()) {
			seen, idle = info, 0
		}
		if lockHolderGone(path) || idle >= timeout {
			os.Remove(path)
			continue
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("bench build lock %s: %w", path, ctx.Err())
		case <-time.After(benchLockPoll):
			idle += benchLockPoll
		}
	}
}

func lockHolderGone(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 0 {
		return false
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return true
	}
	err = proc.Signal(syscall.Signal(0))
	return errors.Is(err, os.ErrProcessDone) || errors.Is(err, syscall.ESRCH)
}

func (o BenchOptions) withDefaults() BenchOptions {
	if o.Root == "" {
		o.Root = "."
	}
	if o.Count <= 0 {
		o.Count = benchDefaultCount
	}
	if o.Bench == "" {
		o.Bench = "."
	}
	if len(o.Patterns) == 0 {
		o.Patterns = []string{"./..."}
	}
	if o.Timeout <= 0 {
		o.Timeout = benchDefaultTimeout
	}
	return o
}

func benchPackage(ctx context.Context, o BenchOptions, pkg golist.Package, bin string) ([]BenchResult, error) {
	procs := runtime.GOMAXPROCS(0)
	out := benchParser{pkg: pkg.ImportPath, procs: procs}
	for range max(o.Processes, 1) {
		res, err := Exec(ctx, RunSpec{Binary: bin, Dir: pkg.Dir, Run: "^$", Timeout: o.Timeout, Extra: o.runArgs(procs)})
		if err != nil {
			return nil, fmt.Errorf("bench %s: %w", pkg.ImportPath, err)
		}
		if !res.Passed && !o.KeepGoing {
			return nil, fmt.Errorf("bench %s failed: %s", pkg.ImportPath, lastBytes(res.Output, benchFailTail))
		}
		out.add(res.Output)
	}
	return out.results, nil
}

func (o BenchOptions) runArgs(procs int) []string {
	return o.runArgsFor(o.Bench, procs)
}

func (o BenchOptions) runArgsFor(bench string, procs int) []string {
	args := []string{"-test.bench", bench, "-test.benchmem", "-test.count", strconv.Itoa(o.Count), "-test.cpu", strconv.Itoa(procs)}
	if o.BenchTime != "" {
		args = append(args, "-test.benchtime", o.BenchTime)
	}
	return args
}

func lastBytes(s string, n int) string {
	if len(s) > n {
		return s[len(s)-n:]
	}
	return s
}

func parseBenchOutput(pkg, out string, procs int) []BenchResult {
	p := benchParser{pkg: pkg, procs: procs}
	p.add(out)
	return p.results
}

type benchParser struct {
	pkg     string
	procs   int
	results []BenchResult
	at      map[string]int
}

func (p *benchParser) add(out string) {
	for line := range strings.SplitSeq(out, "\n") {
		name, sample, ok := parseBenchLine(line, p.procs)
		if !ok {
			continue
		}
		i, seen := p.at[name]
		if !seen {
			if p.at == nil {
				p.at = map[string]int{}
			}
			i = len(p.results)
			p.at[name] = i
			p.results = append(p.results, BenchResult{Package: p.pkg, Name: name})
		}
		p.results[i].addSample(sample)
	}
}

type benchSample struct {
	ns, bytes, allocs          float64
	hasNs, hasBytes, hasAllocs bool
}

func parseBenchLine(line string, procs int) (string, benchSample, bool) {
	var s benchSample
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "Benchmark") {
		return "", s, false
	}
	f := strings.Fields(line)
	if len(f) < 4 || len(f)%2 != 0 {
		return "", s, false
	}
	if _, err := strconv.Atoi(f[1]); err != nil {
		return "", s, false
	}
	for i := 2; i < len(f); i += 2 {
		v, err := strconv.ParseFloat(f[i], 64)
		if err != nil {
			return "", s, false
		}
		switch f[i+1] {
		case "ns/op":
			s.ns, s.hasNs = v, true
		case "B/op":
			s.bytes, s.hasBytes = v, true
		case "allocs/op":
			s.allocs, s.hasAllocs = v, true
		}
	}
	return benchName(f[0], procs), s, s.hasNs
}

func benchName(s string, procs int) string {
	if procs <= 1 {
		return s
	}
	return strings.TrimSuffix(s, "-"+strconv.Itoa(procs))
}

func (r *BenchResult) addSample(s benchSample) {
	r.NsOp = append(r.NsOp, s.ns)
	if s.hasBytes {
		r.BytesOp = append(r.BytesOp, s.bytes)
	}
	if s.hasAllocs {
		r.AllocsOp = append(r.AllocsOp, s.allocs)
	}
}

func prettyBench(b *strings.Builder, r BenchResult) {
	fmt.Fprintf(b, "%s ns/op median %.1f (n=%d)  B/op %.1f  allocs/op %.1f\n", BenchID(r), stats.Median(r.NsOp), len(r.NsOp), stats.Median(r.BytesOp), stats.Median(r.AllocsOp))
}

func aiBench(b *strings.Builder, r BenchResult) {
	fmt.Fprintf(b, "k=bench t=%s ns=%.1f bytes=%.1f allocs=%.1f n=%d\n", aiValue(BenchID(r)), stats.Median(r.NsOp), stats.Median(r.BytesOp), stats.Median(r.AllocsOp), len(r.NsOp))
}

// RunPairedBenchmarks runs every benchmark of the head tree and of the Against revision in turn, base then head once per process, and returns the pairs and the head results.
func RunPairedBenchmarks(ctx context.Context, o BenchOptions) ([]BenchPair, []BenchResult, error) {
	o = o.withDefaults()
	if o.Against == "" {
		return nil, nil, errors.New("paired run needs a base revision")
	}
	cache, cleanup, err := o.buildDir()
	if err != nil {
		return nil, nil, err
	}
	defer cleanup()
	sha, err := gitOut(ctx, o.Root, "rev-parse", "--verify", "--quiet", o.Against+"^{commit}")
	if err != nil {
		return nil, nil, fmt.Errorf("base revision %s: %w", o.Against, err)
	}
	if o.BasePgo != o.HeadPgo {
		if err := requireSameSource(ctx, o.Root, sha); err != nil {
			return nil, nil, err
		}
	}
	where, err := gitOut(ctx, o.Root, "rev-parse", "--show-toplevel", "--show-prefix")
	if err != nil {
		return nil, nil, err
	}
	top, prefix, _ := strings.Cut(where, "\n")
	src, err := extractRevision(ctx, top, sha, filepath.Join(cache, "base", sha))
	if err != nil {
		return nil, nil, err
	}
	headPkgs, err := benchPackages(ctx, o.Root, o)
	if err != nil {
		return nil, nil, err
	}
	basePkgs, err := benchPackages(ctx, filepath.Join(src, prefix), o)
	if err != nil {
		return nil, nil, err
	}
	headOpts := o
	headOpts.Pgo = o.HeadPgo
	headBins, err := buildBenchBinaries(ctx, headOpts, headPkgs, filepath.Join(cache, "head"))
	if err != nil {
		return nil, nil, err
	}
	baseOpts := o
	baseOpts.Root = filepath.Join(src, prefix)
	baseOpts.Pgo = o.BasePgo
	baseBins, err := buildBenchBinaries(ctx, baseOpts, basePkgs, filepath.Join(cache, "base-bins", sha))
	if err != nil {
		return nil, nil, err
	}
	procs := runtime.GOMAXPROCS(0)
	list := func(ctx context.Context, pkg golist.Package) ([]string, error) {
		return benchNames(ctx, o, pkg.Dir, headBins[pkg.ImportPath])
	}
	run := func(ctx context.Context, head bool, pkg golist.Package, name string) ([]BenchResult, error) {
		bin := baseBins[pkg.ImportPath]
		if head {
			bin = headBins[pkg.ImportPath]
		}
		return benchSide(ctx, o, pkg.Dir, bin, pkg.ImportPath, name, procs)
	}
	return collectPairs(ctx, o, headPkgs, basePkgs, list, run)
}

type benchLister func(ctx context.Context, pkg golist.Package) ([]string, error)

type sideRunner func(ctx context.Context, head bool, pkg golist.Package, name string) ([]BenchResult, error)

func collectPairs(ctx context.Context, o BenchOptions, headPkgs, basePkgs []golist.Package, list benchLister, run sideRunner) ([]BenchPair, []BenchResult, error) {
	baseByPath := map[string]golist.Package{}
	for _, p := range basePkgs {
		baseByPath[p.ImportPath] = p
	}
	baseAcc, headAcc := map[string]*BenchResult{}, map[string]*BenchResult{}
	for _, hp := range headPkgs {
		bp, ok := baseByPath[hp.ImportPath]
		if !ok {
			continue
		}
		names, err := list(ctx, hp)
		if err != nil {
			return nil, nil, err
		}
		for _, name := range names {
			if ok, _ := regexp.MatchString(o.Bench, name); !ok {
				continue
			}
			for range max(o.Processes, 1) {
				bs, err := run(ctx, false, bp, name)
				if err != nil {
					return nil, nil, fmt.Errorf("base %s: %w", hp.ImportPath, err)
				}
				mergeSamples(baseAcc, bs)
				hs, err := run(ctx, true, hp, name)
				if err != nil {
					return nil, nil, fmt.Errorf("head %s: %w", hp.ImportPath, err)
				}
				mergeSamples(headAcc, hs)
			}
		}
	}
	pairs := pairSamples(baseAcc, headAcc)
	for i := range pairs {
		pairs[i].Block = o.Count
	}
	return pairs, sortedResults(headAcc), nil
}

func benchPackages(ctx context.Context, root string, o BenchOptions) ([]golist.Package, error) {
	pkgs, err := golist.LoadFiles(ctx, root, o.Tags, o.Patterns)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(pkgs, func(p golist.Package) bool { return len(p.TestGoFiles)+len(p.XTestGoFiles) == 0 }), nil
}

func benchNames(ctx context.Context, o BenchOptions, dir, bin string) ([]string, error) {
	res, err := Exec(ctx, RunSpec{Binary: bin, Dir: dir, Run: "^$", Timeout: o.Timeout, Extra: []string{"-test.list", "^Benchmark"}})
	if err != nil {
		return nil, err
	}
	if !res.Passed {
		return nil, fmt.Errorf("list benchmarks in %s: %s", dir, lastBytes(res.Output, benchFailTail))
	}
	var names []string
	for _, line := range strings.Split(res.Output, "\n") {
		if strings.HasPrefix(line, "Benchmark") {
			names = append(names, line)
		}
	}
	return names, nil
}

func benchSide(ctx context.Context, o BenchOptions, dir, bin, pkg, name string, procs int) ([]BenchResult, error) {
	pattern := "^" + regexp.QuoteMeta(name) + "$"
	res, err := Exec(ctx, RunSpec{Binary: bin, Dir: dir, Run: "^$", Timeout: o.Timeout, Extra: o.runArgsFor(pattern, procs)})
	if err != nil {
		return nil, err
	}
	if !res.Passed {
		return nil, fmt.Errorf("%s: %s", name, lastBytes(res.Output, benchFailTail))
	}
	return parseBenchOutput(pkg, res.Output, procs), nil
}

func mergeSamples(acc map[string]*BenchResult, rs []BenchResult) {
	for _, r := range rs {
		id := BenchID(r)
		a, ok := acc[id]
		if !ok {
			a = &BenchResult{Package: r.Package, Name: r.Name}
			acc[id] = a
		}
		a.NsOp = append(a.NsOp, r.NsOp...)
		a.BytesOp = append(a.BytesOp, r.BytesOp...)
		a.AllocsOp = append(a.AllocsOp, r.AllocsOp...)
	}
}

func pairSamples(base, head map[string]*BenchResult) []BenchPair {
	var out []BenchPair
	for _, id := range sortedKeys(head) {
		b, ok := base[id]
		if !ok {
			continue
		}
		h := head[id]
		out = append(out, BenchPair{ID: id, BaseNs: b.NsOp, HeadNs: h.NsOp, BaseAllocs: b.AllocsOp, HeadAllocs: h.AllocsOp, BaseBytes: b.BytesOp, HeadBytes: h.BytesOp})
	}
	return out
}

func sortedResults(acc map[string]*BenchResult) []BenchResult {
	var out []BenchResult
	for _, id := range sortedKeys(acc) {
		out = append(out, *acc[id])
	}
	return out
}

func sortedKeys(m map[string]*BenchResult) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func gitOut(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w", args[0], err)
	}
	return strings.TrimSpace(string(out)), nil
}

func requireSameSource(ctx context.Context, root, sha string) error {
	head, err := gitOut(ctx, root, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	if head != sha {
		return fmt.Errorf("PGO pair compares one source: HEAD %s is not the base %s", head[:12], sha[:12])
	}
	dirty, err := gitOut(ctx, root, "status", "--porcelain")
	if err != nil {
		return err
	}
	if dirty != "" {
		return errors.New("PGO pair compares one source: the working tree has changes")
	}
	return nil
}

func extractRevision(ctx context.Context, root, sha, dest string) (string, error) {
	marker := filepath.Join(dest, ".extracted")
	if _, err := os.Stat(marker); err == nil {
		return dest, nil
	}
	if err := os.RemoveAll(dest); err != nil {
		return "", fmt.Errorf("base tree: %w", err)
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return "", fmt.Errorf("base tree: %w", err)
	}
	tarball := dest + ".tar"
	if out, err := exec.CommandContext(ctx, "git", "-C", root, "archive", "--format=tar", "-o", tarball, sha).CombinedOutput(); err != nil {
		return "", fmt.Errorf("git archive %s: %w: %s", sha, err, strings.TrimSpace(string(out)))
	}
	defer os.Remove(tarball)
	if out, err := exec.CommandContext(ctx, "tar", "-x", "-f", tarball, "-C", dest).CombinedOutput(); err != nil {
		return "", fmt.Errorf("extract %s: %w: %s", sha, err, strings.TrimSpace(string(out)))
	}
	if err := os.WriteFile(marker, nil, 0o644); err != nil {
		return "", fmt.Errorf("base tree: %w", err)
	}
	return dest, nil
}
