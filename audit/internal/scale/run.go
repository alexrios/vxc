package scale

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/report"
)

const (
	defaultRepeats = 7
	procTimeout    = 45 * time.Second
	buildTimeout   = 5 * time.Minute
	batchTimeout   = 3 * time.Minute
	batchCap       = 10 * time.Minute
	packageBudget  = 15 * time.Minute
	perCandidate   = 30 * time.Second
	marker         = "VXSCALE "
	maxPerPackage  = 600
)

// Options tunes Check: Repeats is the number of timed runs per size (default 7), Tags the build tags, Log receives progress lines.
// Only keeps the candidates whose function name matches the expression, and List prints the candidates without probing them.
type Options struct {
	Repeats int
	Seed    bool
	Only    string
	List    bool
	Tags    string
	Log     io.Writer
}

// Stats counts what Check saw: static candidates, the ones it could probe, the ones proven and the packages whose probe did not build.
type Stats struct {
	Candidates  int
	Probed      int
	Proven      int
	BuildFailed int
	Seeded      int
	Panics      int
}

type result struct {
	ID      string        `json:"id"`
	Err     string        `json:"err"`
	Seeded  bool          `json:"seeded"`
	Wide    bool          `json:"wide"`
	Stretch bool          `json:"stretch"`
	Pair    string        `json:"pair"`
	Sizes   []int         `json:"sizes"`
	Ns      [][]int64     `json:"ns"`
	Out     []int         `json:"out"`
	Hits    [][]hitCounts `json:"hits"`
}

type hitCounts struct {
	Site  int `json:"site"`
	Max   int `json:"max"`
	Keys  int `json:"keys"`
	Total int `json:"total"`
}

// Check finds quadratic and repeated-work candidates in pkgs from syntax, then proves each one by driving its function at four input sizes.
// Only proven candidates become findings, sorted by file, line and rule.
func Check(ctx context.Context, root string, pkgs []golist.Package, opts Options) ([]report.Finding, Stats, error) {
	if opts.Repeats <= 0 {
		opts.Repeats = defaultRepeats
	}
	var all []report.Finding
	var stats Stats
	for _, p := range pkgs {
		if err := ctx.Err(); err != nil {
			return all, stats, err
		}
		found, s, err := checkPkg(ctx, root, p, opts)
		if err != nil {
			return all, stats, err
		}
		stats.Candidates += s.Candidates
		stats.Probed += s.Probed
		stats.Proven += s.Proven
		stats.BuildFailed += s.BuildFailed
		stats.Seeded += s.Seeded
		stats.Panics += s.Panics
		all = append(all, found...)
	}
	slices.SortFunc(all, func(a, b report.Finding) int {
		return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Rule, b.Rule))
	})
	return all, stats, nil
}

func hasTestMain(info *pkgInfo) bool {
	for _, u := range info.units {
		if u.test && strings.Contains(string(u.src), "func TestMain(") {
			return true
		}
	}
	return false
}

func checkPkg(ctx context.Context, root string, p golist.Package, opts Options) ([]report.Finding, Stats, error) {
	var stats Stats
	info, err := loadPkg(root, p)
	if err != nil {
		return nil, stats, err
	}
	cands := findCandidates(info)
	if opts.Only != "" {
		re, err := regexp.Compile(opts.Only)
		if err != nil {
			return nil, stats, fmt.Errorf("scale: -scale-only: %w", err)
		}
		cands = slices.DeleteFunc(cands, func(c candidate) bool { return !re.MatchString(c.fn) })
	}
	if opts.List {
		for _, c := range cands {
			logf(opts, "candidate %s %s %s:%d", c.rule.id, c.fn, c.unit.rel, c.line)
		}
		stats.Candidates = len(cands)
		return nil, stats, nil
	}
	if len(cands) > maxPerPackage {
		slices.SortStableFunc(cands, func(a, b candidate) int { return a.priority() - b.priority() })
		cands = cands[:maxPerPackage]
	}
	stats.Candidates = len(cands)
	if len(cands) == 0 || p.Name == "" || (hasTestMain(info) && !opts.Seed) {
		return nil, stats, nil
	}
	assignIDs(cands)
	tmp, err := os.MkdirTemp("", "vxaudit-scale-")
	if err != nil {
		return nil, stats, fmt.Errorf("scale: temp dir: %w", err)
	}
	defer os.RemoveAll(tmp)
	bins := map[bool]string{}
	for _, counting := range []bool{false, true} {
		if !hasKind(cands, counting) {
			continue
		}
		bin, err := buildBin(ctx, tmp, info, cands, counting, opts)
		if err != nil {
			return nil, stats, err
		}
		if bin == "" {
			stats.BuildFailed++
		}
		bins[counting] = bin
	}
	return runCandidates(ctx, p, info, cands, bins, opts, stats)
}

func assignIDs(cands []candidate) {
	first := map[string]int{}
	for i := range cands {
		cands[i].id = fmt.Sprintf("c%d", i)
		if _, ok := first[cands[i].fn]; !ok {
			first[cands[i].fn] = i
		}
		cands[i].seedID = first[cands[i].fn]
	}
	for i := range cands {
		cands[i].partnerSeed = -1
		if cands[i].pair {
			if at, ok := first[cands[i].partner]; ok {
				cands[i].partnerSeed = at
			}
		}
	}
}

func hasKind(cands []candidate, counting bool) bool {
	for _, c := range cands {
		if (c.site != nil) == counting {
			return true
		}
	}
	return false
}

func buildBin(ctx context.Context, tmp string, info *pkgInfo, cands []candidate, counting bool, opts Options) (string, error) {
	kind := "plain"
	if counting {
		kind = "count"
	}
	p := info.pkg
	probe := filepath.Join(tmp, kind+"_"+probeFile)
	if err := os.WriteFile(probe, []byte(probeSource(p.Name, cands, opts.Repeats, counting)), 0o600); err != nil {
		return "", fmt.Errorf("scale: write probe: %w", err)
	}
	replace := map[string]string{filepath.Join(p.Dir, probeFile): probe}
	if p.Name != "main" {
		run := filepath.Join(tmp, kind+"_"+runFile)
		if err := os.WriteFile(run, []byte(runSource(p.Name, p.ImportPath)), 0o600); err != nil {
			return "", fmt.Errorf("scale: write run file: %w", err)
		}
		replace[filepath.Join(p.Dir, runFile)] = run
	}
	byUnit := map[*unit][]edit{}
	seeded := map[int]bool{}
	for i, c := range cands {
		if (c.site != nil) != counting && !counting {
			continue
		}
		if opts.Seed && c.seedArgs != nil && !seeded[c.seedID] {
			seeded[c.seedID] = true
			byUnit[c.unit] = append(byUnit[c.unit], edit{c.seedAt, seedText(&cands[i])})
		}
		if counting && c.site != nil {
			byUnit[c.unit] = append(byUnit[c.unit], edit{c.site.offset, siteText(i, c.site)})
		}
	}
	n := 0
	for u, edits := range byUnit {
		path := filepath.Join(tmp, fmt.Sprintf("%s_instr%d.go.txt", kind, n))
		n++
		if err := os.WriteFile(path, instrument(u.src, edits), 0o600); err != nil {
			return "", fmt.Errorf("scale: write instrumented file: %w", err)
		}
		replace[u.abs] = path
	}
	ov, err := writeOverlay(tmp, kind+".json", replace)
	if err != nil {
		return "", err
	}
	bin := filepath.Join(tmp, kind+".test")
	if out, err := goTestC(ctx, p.Dir, bin, ov, opts.Tags); err != nil {
		logf(opts, "scale: %s: %s build failed: %s", p.ImportPath, kind, tail(out))
		return "", nil
	}
	return bin, nil
}

func goTestC(ctx context.Context, dir, out, overlay, tags string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, buildTimeout)
	defer cancel()
	args := []string{"test", "-c", "-o", out, "-overlay", overlay}
	if tags != "" {
		args = append(args, "-tags", tags)
	}
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = dir
	return cmd.CombinedOutput()
}

func tail(out []byte) string {
	s := strings.TrimSpace(string(out))
	if len(s) > 300 {
		s = s[len(s)-300:]
	}
	return s
}

func logf(opts Options, format string, args ...any) {
	if opts.Log != nil {
		fmt.Fprintf(opts.Log, format+"\n", args...)
	}
}

func runCandidates(ctx context.Context, p golist.Package, info *pkgInfo, cands []candidate, bins map[bool]string, opts Options, stats Stats) ([]report.Finding, Stats, error) {
	var out []report.Finding
	reported := map[string]bool{}
	batches := map[bool]map[string]result{}
	skipped := map[string]bool{}
	if opts.Seed {
		budget, cancelBudget := context.WithTimeout(ctx, packageBudget)
		defer cancelBudget()
		for _, chunk := range chunks(cands) {
			tests := reaching(info, chunk)
			if len(tests) == 0 {
				continue
			}
			if budget.Err() != nil && ctx.Err() == nil {
				logf(opts, "scale: %s: probe budget spent, %d candidates skipped", p.ImportPath, len(chunk))
				for _, c := range chunk {
					skipped[c.id] = true
				}
				continue
			}
			for counting, bin := range bins {
				if bin == "" {
					continue
				}
				var ids []string
				for _, c := range chunk {
					if (c.site != nil) == counting {
						ids = append(ids, c.id)
					}
				}
				if len(ids) == 0 {
					continue
				}
				res, err := runBatch(ctx, p.Dir, bin, ids, tests)
				if err != nil && ctx.Err() != nil {
					return out, stats, ctx.Err()
				}
				if err != nil {
					logf(opts, "scale: %s: seeded batch: %v", p.ImportPath, err)
				}
				if batches[counting] == nil {
					batches[counting] = map[string]result{}
				}
				for id, r := range res {
					batches[counting][id] = r
				}
			}
		}
	}
	memo := map[string]memoEntry{}
	for i, c := range cands {
		counting := c.site != nil
		if skipped[c.id] {
			continue
		}
		bin, mode := bins[counting], "time"
		if counting {
			mode = "count"
		}
		if bin == "" {
			continue
		}
		key := c.fn + "/" + mode
		if c.accum {
			key += "/accum"
		}
		if c.pair {
			key += "/" + c.partner
		}
		if mode == "time" && reported[key] {
			continue
		}
		mk := key + "/" + strings.Join(c.scale, ",")
		m, seen := memo[mk]
		if !seen || mode == "count" {
			stats.Probed++
			if r, ok := batches[counting][c.id]; ok {
				m.res = r
				if r.Err != "" {
					m.err = errors.New(r.Err)
				}
			} else {
				m.res, m.err = runProbe(ctx, p.Dir, bin, c.id, mode)
			}
			if m.res.Seeded {
				stats.Seeded++
			}
			if m.err != nil && strings.HasPrefix(m.err.Error(), "panic") {
				stats.Panics++
			}
			memo[mk] = m
		}
		res, err := m.res, m.err
		if err != nil {
			if ctx.Err() != nil {
				return out, stats, ctx.Err()
			}
			if !seen {
				logf(opts, "scale: %s %s: %v", p.ImportPath, c.fn, err)
			}
			continue
		}
		if !seen {
			logf(opts, "scale: %s %s (%s:%d): %s%s", p.ImportPath, c.fn, c.unit.rel, c.line, summary(res), seededNote(res))
		}
		var f *report.Finding
		if mode == "count" {
			f = countFinding(c, i, res)
		} else {
			f = timeFinding(c, cands, res)
		}
		if f != nil {
			reported[key] = true
			out = append(out, *f)
			stats.Proven++
		}
	}
	return out, stats, nil
}

const chunkFuncs = 6

func chunks(cands []candidate) [][]candidate {
	var out [][]candidate
	var cur []candidate
	names := map[string]bool{}
	for _, c := range cands {
		if !names[c.fn] && len(names) == chunkFuncs {
			out = append(out, cur)
			cur, names = nil, map[string]bool{}
		}
		names[c.fn] = true
		cur = append(cur, c)
	}
	if len(cur) > 0 {
		out = append(out, cur)
	}
	return out
}

func reaching(info *pkgInfo, cands []candidate) []string {
	names := map[string]bool{}
	for _, c := range cands {
		names[c.name] = true
	}
	return info.reachingTests(names)
}

func seededNote(res result) string {
	if res.Seeded {
		return " [seeded from tests]"
	}
	return ""
}

func runBatch(ctx context.Context, dir, bin string, ids []string, tests []string) (map[string]result, error) {
	ctx, cancel := context.WithTimeout(ctx, min(batchCap, batchTimeout+time.Duration(len(ids))*perCandidate))
	defer cancel()
	cmd := boundedCmd(ctx, bin, "-test.run=^("+strings.Join(append(slices.Clone(tests), "TestVxScaleProbe", "TestZZZVxScaleRun"), "|")+")$", "-test.short", "-test.count=1", "-test.timeout=30m", "--", "batch", strings.Join(ids, ","))
	cmd.Dir = dir
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	err := cmd.Run()
	res := map[string]result{}
	sc := bufio.NewScanner(&stdout)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		if rest, ok := strings.CutPrefix(sc.Text(), marker); ok {
			var r result
			if json.Unmarshal([]byte(rest), &r) == nil {
				res[r.ID] = better(res[r.ID], r)
			}
		}
	}
	if err != nil && len(res) == 0 {
		return res, errors.New("batch failed or timed out with no result")
	}
	return res, nil
}

func better(prev, next result) result {
	if prev.ID == "" || prev.Err != "" && next.Err == "" {
		return next
	}
	if next.Err != "" {
		return prev
	}
	pf, pok := fitExponent(prev.Sizes, prev.Ns)
	nf, nok := fitExponent(next.Sizes, next.Ns)
	if nok && (!pok || nf.Exp > pf.Exp) {
		return next
	}
	return prev
}

type memoEntry struct {
	res result
	err error
}

func runProbe(ctx context.Context, dir, bin, id, mode string) (result, error) {
	ctx, cancel := context.WithTimeout(ctx, procTimeout)
	defer cancel()
	cmd := boundedCmd(ctx, bin, "-test.run=^TestVxScaleProbe$", "-test.count=1", "--", id, mode)
	cmd.Dir = dir
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	err := cmd.Run()
	var res result
	sc := bufio.NewScanner(&stdout)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	found := false
	for sc.Scan() {
		if rest, ok := strings.CutPrefix(sc.Text(), marker); ok {
			if jerr := json.Unmarshal([]byte(rest), &res); jerr != nil {
				return res, fmt.Errorf("bad probe output: %w", jerr)
			}
			found = true
		}
	}
	switch {
	case !found && err != nil:
		var exit *exec.ExitError
		if errors.As(err, &exit) || ctx.Err() != nil {
			return res, errors.New("probe process failed or timed out")
		}
		return res, fmt.Errorf("run probe: %w", err)
	case !found:
		return res, errors.New("probe printed no result")
	case res.Err != "":
		return res, errors.New(res.Err)
	}
	return res, nil
}

func boundedCmd(ctx context.Context, bin string, args ...string) *exec.Cmd {
	return exec.CommandContext(ctx, "sh", append([]string{"-c", "ulimit -v 6291456; exec \"$0\" \"$@\"", bin}, args...)...)
}
