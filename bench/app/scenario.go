package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/bench-engine/core/stats"
	"github.com/versatile-sh/bench-engine/flock"
	"github.com/versatile-sh/bench-engine/hostinfo"
	"github.com/versatile-sh/bench-engine/perfstat"
	"github.com/versatile-sh/bench-engine/port"
	"github.com/versatile-sh/vxc/bench/measure"
)

const (
	scenarioFile   = "docs/benchmarks/scenarios.json"
	historyFile    = "docs/benchmarks/history.jsonl"
	defaultTol     = 0.01
	instructionsEv = "instructions"
)

// Corpus is a pinned checkout: the full commit and the git tree hash every scenario on it must find.
type Corpus struct {
	Repo   string `json:"repo"`
	Commit string `json:"commit"`
	Tree   string `json:"tree"`
}

// Scenario is one reproducible measurement: the tool, the corpus, the cache state and the command, with the budget it runs under.
// Build maps a placeholder of argv such as {vxc} to the package built from the measured tree; any other argv[0] is a pinned peer.
type Scenario struct {
	ID        string            `json:"id"`
	Tool      string            `json:"tool"`
	Corpus    string            `json:"corpus"`
	Mode      string            `json:"mode"`
	Rules     []string          `json:"rules"`
	Build     map[string]string `json:"build"`
	Argv      []string          `json:"argv"`
	Env       []string          `json:"env"`
	Cache     CacheState        `json:"cache"`
	Prime     []string          `json:"prime"`
	Reset     []string          `json:"reset"`
	Runs      int               `json:"runs"`
	Warmup    int               `json:"warmup"`
	CPUs      string            `json:"cpus"`
	GOGC      string            `json:"gogc"`
	Memory    string            `json:"memory_max"`
	ASLROff   bool              `json:"aslr_off"`
	OkExit    []int             `json:"ok_exit"`
	Baseline  string            `json:"baseline"`
	Tolerance float64           `json:"tolerance"`
	Tags      []string          `json:"tags"`
	Output    OutputSpec        `json:"output"`
	PrimeAt   string            `json:"prime_at"`
	Snapshot  []string          `json:"snapshot"`
	ResetCmd  []string          `json:"reset_cmd"`
	Seed      string            `json:"seed"`
	SeedPrime []string          `json:"seed_prime"`
	Profile   string            `json:"profile"`
	Idle      []string          `json:"idle"`
	Pending   string            `json:"pending"`
}

// CacheState declares what each cache holds when a run starts: none (no cache, -no-cache for vxc), cold (deleted before every run)
// or warm (primed once), for the tool's result cache and for the Go build cache (empty when the tool has none).
type CacheState struct {
	Result string `json:"result"`
	Build  string `json:"build"`
}

// String is the record form of the state, such as "result=none build=warm".
func (c CacheState) String() string {
	if c.Build == "" {
		return "result=" + c.Result
	}
	return "result=" + c.Result + " build=" + c.Build
}

var cacheRules = []struct {
	applies func(sc Scenario) bool
	why     string
}{
	{func(sc Scenario) bool { return !slices.Contains([]string{"none", "cold", "warm"}, sc.Cache.Result) }, "cache.result must be none, cold or warm"},
	{func(sc Scenario) bool { return !slices.Contains([]string{"", "cold", "warm"}, sc.Cache.Build) }, "cache.build must be empty, cold or warm"},
	{func(sc Scenario) bool {
		return built(sc) && sc.Cache.Result == "none" && !slices.Contains(sc.Argv, "-no-cache") && len(sc.Reset) == 0 && len(sc.ResetCmd) == 0
	}, "a vxc tool without a result cache runs with -no-cache or empties its result tiers before every run (reset)"},
	{func(sc Scenario) bool {
		return built(sc) && sc.Cache.Result == "warm" && slices.Contains(sc.Argv, "-no-cache")
	}, "a warm result cache cannot run with -no-cache"},
	{func(sc Scenario) bool {
		return !built(sc) && sc.Cache.Result != "warm" && len(sc.Reset) == 0 && len(sc.ResetCmd) == 0 && !slices.Contains(sc.Argv, "-count=1")
	}, "a peer without a served result cache deletes it before every run (reset, reset_cmd or -count=1)"},
	{func(sc Scenario) bool { return len(sc.Snapshot) > 0 && len(sc.Prime) == 0 }, "a snapshot is taken after the prime command"},
	{func(sc Scenario) bool { return sc.Output.validate() != nil }, "output must be a valid spec"},
	{func(sc Scenario) bool { return sc.Cache.Build == "cold" && len(sc.Reset) == 0 }, "a cold build cache is deleted before every run (reset)"},
	{func(sc Scenario) bool {
		return (sc.Cache.Result == "warm" || sc.Cache.Build == "warm") && len(sc.Prime) == 0
	}, "a warm cache is primed by a prime command"},
}

func built(sc Scenario) bool { return len(sc.Argv) > 0 && sc.Build[sc.Argv[0]] != "" }

func checkCache(sc Scenario, all []Scenario) error {
	for _, rule := range cacheRules {
		if rule.applies(sc) {
			return fmt.Errorf("%s: scenario %q: %s", scenarioFile, sc.ID, rule.why)
		}
	}
	if sc.Baseline == "" {
		return nil
	}
	i := slices.IndexFunc(all, func(b Scenario) bool { return b.ID == sc.Baseline })
	switch {
	case i < 0:
		return fmt.Errorf("%s: scenario %q: baseline %q does not exist", scenarioFile, sc.ID, sc.Baseline)
	case !sameWork(sc.Cache.String(), all[i].Cache.String()):
		return fmt.Errorf("%s: scenario %q: cache %s against baseline %s is not equal work", scenarioFile, sc.ID, sc.Cache, all[i].Cache)
	case all[i].Corpus != sc.Corpus || all[i].Mode != sc.Mode:
		return fmt.Errorf("%s: scenario %q: baseline on another corpus or mode", scenarioFile, sc.ID)
	}
	return nil
}

var hexCommit = regexp.MustCompile(`^[0-9a-f]{40}$`)

func checkFields(sc Scenario, pin Corpus) error {
	switch {
	case !measure.ValidMode(sc.Mode):
		return fmt.Errorf("%s: scenario %q: mode %q is not a record mode", scenarioFile, sc.ID, sc.Mode)
	case measure.Threads(sc.CPUs) < 1:
		return fmt.Errorf("%s: scenario %q: cpus %q is not a taskset list", scenarioFile, sc.ID, sc.CPUs)
	case sc.Memory == "":
		return fmt.Errorf("%s: scenario %q: memory_max is empty", scenarioFile, sc.ID)
	case !hexCommit.MatchString(pin.Commit) || (pin.Tree != "" && !hexCommit.MatchString(pin.Tree)):
		return fmt.Errorf("%s: scenario %q: corpus %q needs a full commit and tree hash", scenarioFile, sc.ID, sc.Corpus)
	}
	return nil
}

// Profile is a simulated runner: the cores a scenario is pinned to and its memory ceiling, which replace the scenario's own cpus and memory_max.
type Profile struct {
	CPUs      string `json:"cpus"`
	Memory    string `json:"memory_max"`
	VCPUs     int    `json:"vcpus"`
	Simulates string `json:"simulates"`
}

// Scenarios is docs/benchmarks/scenarios.json: the corpora by id and every scenario.
type Scenarios struct {
	Profiles  map[string]Profile  `json:"profiles"`
	Idle      map[string][]string `json:"idle"`
	Corpora   map[string]Corpus   `json:"corpora"`
	Scenarios []Scenario          `json:"scenarios"`
}

func loadScenarios(root string) (Scenarios, error) {
	raw, err := os.ReadFile(filepath.Join(root, scenarioFile))
	if err != nil {
		return Scenarios{}, err
	}
	var s Scenarios
	if err := json.Unmarshal(raw, &s); err != nil {
		return Scenarios{}, fmt.Errorf("%s: %w", scenarioFile, err)
	}
	seen := map[string]bool{}
	for i := range s.Scenarios {
		if err := applyProfile(&s.Scenarios[i], s.Profiles); err != nil {
			return s, err
		}
		sc := s.Scenarios[i]
		switch {
		case seen[sc.ID]:
			return s, fmt.Errorf("%s: scenario %q twice", scenarioFile, sc.ID)
		case len(sc.Argv) == 0 || sc.Runs < 1 || sc.CPUs == "":
			return s, fmt.Errorf("%s: scenario %q needs argv, runs >= 1 and cpus", scenarioFile, sc.ID)
		case s.Corpora[sc.Corpus].Commit == "":
			return s, fmt.Errorf("%s: scenario %q names corpus %q, which has no pinned commit", scenarioFile, sc.ID, sc.Corpus)
		}
		if err := checkFields(sc, s.Corpora[sc.Corpus]); err != nil {
			return s, err
		}
		if err := checkCache(sc, s.Scenarios); err != nil {
			return s, err
		}
		seen[sc.ID] = true
	}
	return s, nil
}

func applyProfile(sc *Scenario, profiles map[string]Profile) error {
	if sc.Profile == "" {
		return nil
	}
	p, ok := profiles[sc.Profile]
	if !ok || measure.Threads(p.CPUs) != p.VCPUs || p.Memory == "" {
		return fmt.Errorf("%s: scenario %q: profile %q is not declared with matching cpus, vcpus and memory_max", scenarioFile, sc.ID, sc.Profile)
	}
	sc.CPUs, sc.Memory = p.CPUs, p.Memory
	return nil
}

func (s Scenarios) pick(args, tags []string) ([]Scenario, error) {
	var out []Scenario
	for _, sc := range s.Scenarios {
		if slices.Contains(args, sc.ID) || (len(tags) > 0 && slices.ContainsFunc(tags, func(t string) bool { return slices.Contains(sc.Tags, t) })) {
			out = append(out, sc)
		}
	}
	for _, a := range args {
		if !slices.ContainsFunc(out, func(sc Scenario) bool { return sc.ID == a }) {
			return nil, fmt.Errorf("no scenario %q in %s", a, scenarioFile)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("no scenario selected")
	}
	return out, nil
}

type scenarioFlags struct {
	root, corpora, caches, lock, held, session, history, at string
	tags                                                    string
	workOnly                                                bool
}

func (f *scenarioFlags) register(fs *flag.FlagSet) {
	home, _ := os.UserHomeDir()
	fs.StringVar(&f.root, "root", ".", "the vxc checkout that holds docs/benchmarks")
	fs.StringVar(&f.corpora, "corpora", envOr("VX_CORPORA", filepath.Join(home, ".cache", "gvl-bench", "corpus")), "directory of the pinned corpus checkouts, one per corpus id")
	fs.StringVar(&f.caches, "caches", envOr("VX_BENCH_CACHE", filepath.Join(home, ".cache", "vxbench")), "directory of the private caches, {cache} is <caches>/<scenario id>")
	fs.StringVar(&f.lock, "lock", os.Getenv("VX_BENCH_LOCK"), "flock file held for the whole measurement, none when empty")
	fs.StringVar(&f.held, "held", "", "name of a lock the caller already holds for the whole measurement, recorded instead of taking -lock")
	fs.StringVar(&f.tags, "tags", "", "comma-separated tags: also select every scenario carrying one")
}

func envOr(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}

func scenarioCmd(args []string, out, errOut io.Writer) error {
	if len(args) == 0 || !slices.Contains([]string{"run", "verify", "check", "append"}, args[0]) {
		return errors.New("usage: vxbench scenario run|verify|check|append [flags] <scenario-id|commit|row.json>")
	}
	verb := args[0]
	fs := flag.NewFlagSet("vxbench scenario "+verb, flag.ContinueOnError)
	fs.SetOutput(errOut)
	var f scenarioFlags
	f.register(fs)
	if verb == "run" || verb == "append" {
		fs.StringVar(&f.history, "history", historyFile, "history file the records are appended to, relative to -root")
	}
	if verb == "run" {
		fs.StringVar(&f.session, "session", "", "session id of the records, the date and the commit when empty")
	}
	if verb == "verify" {
		fs.StringVar(&f.at, "at", "record", "build the vxc binaries at the record's commit (record) or from the -root tree (head)")
		fs.BoolVar(&f.workOnly, "work-only", false, "compare only the exact work (exit, output lines and hash); no hardware counters needed")
	}
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if verb == "append" {
		return appendRows(f, fs.Args(), out)
	}
	all, err := loadScenarios(f.root)
	if err != nil {
		return err
	}
	if verb == "check" {
		return checkScenarios(all, out)
	}
	if verb == "run" {
		chosen, err := all.pick(fs.Args(), splitList(f.tags))
		if err != nil {
			return err
		}
		return runScenarios(all, chosen, f, out)
	}
	return verifyScenarios(all, fs.Args(), f, out)
}

func splitList(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, ",")
}

func runScenarios(all Scenarios, chosen []Scenario, f scenarioFlags, out io.Writer) error {
	if dirty := probeOut(f.root, "git", "status", "--porcelain", "--untracked-files=no"); dirty != "" {
		return fmt.Errorf("the checkout has uncommitted changes, so no commit names the measured source: commit first\n%s", dirty)
	}
	release, lockName, err := takeLock(f)
	if err != nil {
		return err
	}
	defer release()
	bins, err := buildBinaries(f.root, chosen, "")
	if err != nil {
		return err
	}
	defer os.RemoveAll(bins.dir)
	st := historyFlags{session: f.session}.stamp()
	st.commit = gitCommit(f.root)
	var rows []measure.Row
	sets := map[string][]string{}
	trees := sourceTrees(f.root)
	for _, sc := range chosen {
		if sc.Pending != "" {
			return fmt.Errorf("%s: pending, not measurable yet: %s", sc.ID, sc.Pending)
		}
		m, results, err := measureScenario(all, sc, f, bins, lockName)
		if err != nil {
			return fmt.Errorf("%s: %w", sc.ID, err)
		}
		sets[sc.ID] = results
		r := m
		r.Date, r.Session, r.VxlintCommit, r.VxlintVersion = st.date, st.session, st.commit, gitVersion()
		if r.BinarySHA256 != "" {
			r.SourceTrees = trees
		}
		if err := writeSidecar(f.caches, sc, r); err != nil {
			return err
		}
		rows = append(rows, r)
		fmt.Fprintf(out, "%s\t%s\tinstructions=%s\twall=%.3fs\tcpu=%.3fs\toutput=%s (%d lines)\n", sc.ID, r.Tool, fmtInstr(r.Instructions), *r.MedianS, *r.CPUS, r.Work.OutputSHA256[:12], r.Work.OutputLines)
	}
	linkBaselines(chosen, rows)
	if err := proveSubsets(chosen, rows, sets); err != nil {
		return err
	}
	if err := writeSidecars(f.caches, chosen, rows); err != nil {
		return err
	}
	return measure.AppendHistory(filepath.Join(f.root, f.history), rows...)
}

func fmtInstr(v *float64) string {
	if v == nil {
		return "n/a"
	}
	return fmt.Sprintf("%.0f", *v)
}

func linkBaselines(chosen []Scenario, rows []measure.Row) {
	for i, sc := range chosen {
		j := slices.IndexFunc(chosen, func(b Scenario) bool { return b.ID == sc.Baseline })
		if sc.Baseline == "" || j < 0 {
			continue
		}
		base := rows[j].Tool
		ratio := measure.Round4(*rows[j].MedianS / *rows[i].MedianS)
		lo, hi := stats.BootstrapRatioCI(rows[i].Samples.WallS, rows[j].Samples.WallS, 10000, 1, 0.95)
		p := measure.Round4(stats.MannWhitneyP(rows[j].Samples.WallS, rows[i].Samples.WallS))
		rows[i].BaselineTool, rows[i].Ratio, rows[i].RatioCI95, rows[i].PValue = &base, &ratio, &[2]float64{measure.Round4(lo), measure.Round4(hi)}, p
	}
}

func takeLock(f scenarioFlags) (func(), string, error) {
	switch {
	case f.held != "":
		return func() {}, f.held, nil
	case f.lock == "":
		return func() {}, "none", nil
	}
	release, err := flock.Locker{Path: f.lock}.Acquire(context.Background())
	if err != nil {
		return nil, "", err
	}
	return func() { _ = release() }, filepath.Base(f.lock), nil
}

type binaries struct {
	dir, version string
	path, sum    map[string]string
}

func buildBinaries(root string, chosen []Scenario, commit string) (binaries, error) {
	dir, err := os.MkdirTemp("", "vxbench-bin-")
	if err != nil {
		return binaries{}, err
	}
	b := binaries{dir: dir, version: commit, path: map[string]string{}, sum: map[string]string{}}
	if commit == "" {
		b.version = gitCommit(root)
	}
	src := root
	if commit != "" {
		src = filepath.Join(dir, "src")
		if err := git(root, "worktree", "add", "--detach", src, commit); err != nil {
			return b, err
		}
		defer func() { _ = git(root, "worktree", "remove", "--force", src) }()
	}
	for _, sc := range chosen {
		for name, pkg := range sc.Build {
			if b.path[name] != "" {
				continue
			}
			bin := filepath.Join(dir, strings.Trim(name, "{}"))
			cmd := exec.CommandContext(context.Background(), "go", "build", "-trimpath", "-buildvcs=false", "-o", bin, pkg)
			cmd.Dir = src
			if raw, err := cmd.CombinedOutput(); err != nil {
				return b, fmt.Errorf("go build %s: %w: %s", pkg, err, raw)
			}
			if pkg == "./cmd/vxc" {
				typed := exec.CommandContext(context.Background(), "go", "build", "-trimpath", "-buildvcs=false", "-o", bin+"-typed", "./cmd/vxc/vxc-typed")
				typed.Dir = src
				if raw, err := typed.CombinedOutput(); err != nil {
					return b, fmt.Errorf("go build vxc-typed: %w: %s", err, raw)
				}
			}
			sum, err := fileSHA256(bin)
			if err != nil {
				return b, err
			}
			b.path[name], b.sum[name] = bin, sum
		}
	}
	return b, nil
}

func git(dir string, args ...string) error {
	cmd := exec.CommandContext(context.Background(), "git", args...)
	cmd.Dir = dir
	if raw, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git %v: %w: %s", args, err, raw)
	}
	return nil
}

func fileSHA256(path string) (string, error) {
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

func fetchCorpus(dir string, pin Corpus) error {
	if _, err := os.Stat(dir); err == nil {
		return nil
	}
	if err := git("", "clone", "--filter=blob:none", "--no-checkout", pin.Repo, dir); err != nil {
		return err
	}
	return git(dir, "checkout", "--detach", pin.Commit)
}

func checkCorpus(dir string, pin Corpus) (string, error) {
	head := probeOut(dir, "git", "rev-parse", "HEAD")
	tree := probeOut(dir, "git", "rev-parse", "HEAD^{tree}")
	dirty := probeOut(dir, "git", "status", "--porcelain", "--untracked-files=no")
	switch {
	case head == "":
		return "", fmt.Errorf("corpus %s is not a git checkout", dir)
	case !strings.HasPrefix(head, pin.Commit):
		return "", fmt.Errorf("corpus %s is at %s, pinned %s", dir, head, pin.Commit)
	case pin.Tree != "" && tree != pin.Tree:
		return "", fmt.Errorf("corpus %s has tree %s, pinned %s", dir, tree, pin.Tree)
	case dirty != "":
		return "", fmt.Errorf("corpus %s has local changes", dir)
	}
	return tree, nil
}

func measureScenario(all Scenarios, sc Scenario, f scenarioFlags, bins binaries, lockName string) (measure.Row, []string, error) {
	dir := filepath.Join(f.corpora, sc.Corpus)
	if err := fetchCorpus(dir, all.Corpora[sc.Corpus]); err != nil {
		return measure.Row{}, nil, err
	}
	tree, err := checkCorpus(dir, all.Corpora[sc.Corpus])
	if err != nil {
		return measure.Row{}, nil, err
	}
	root, err := filepath.Abs(f.root)
	if err != nil {
		return measure.Row{}, nil, err
	}
	fill := strings.NewReplacer("{root}", root, "{cache}", filepath.Join(f.caches, sc.ID), "{caches}", f.caches)
	expand := func(xs []string) []string {
		out := make([]string, len(xs))
		for i, x := range xs {
			out[i] = fill.Replace(x)
		}
		return out
	}
	argv := expand(sc.Argv)
	r := measure.Row{V: measure.Core, Schema: measure.CoreSchema, Scenario: sc.ID, Tool: sc.Tool, Corpus: sc.Corpus, CorpusCommit: all.Corpora[sc.Corpus].Commit, CorpusTree: tree, Rules: sc.Rules, Mode: sc.Mode, Cache: sc.Cache.String(), Lock: lockName, Command: sc.Argv, Source: "vxbench scenario"}
	if p := bins.path[argv[0]]; p != "" {
		argv[0], r.BinarySHA256, r.ToolVersion = p, bins.sum[sc.Argv[0]], "vxc@"+bins.version
	} else {
		if r.Peers, err = checkPeers(argv); err != nil {
			return measure.Row{}, nil, err
		}
		path, err := exec.LookPath(argv[0])
		if err != nil {
			return measure.Row{}, nil, err
		}
		if r.PeerSHA256, err = fileSHA256(path); err != nil {
			return measure.Row{}, nil, err
		}
		r.BinarySHA256, r.ToolVersion = r.PeerSHA256, r.Peers
	}
	suite := measure.Suite{Dir: dir, CPUs: sc.CPUs, Memory: sc.Memory, Nice: 19, Env: append(expand(sc.Env), "GOGC="+orDefault(sc.GOGC, "100"), fmt.Sprintf("GOMAXPROCS=%d", measure.Threads(sc.CPUs)))}
	cmd := measure.Command{Name: sc.Tool, Argv: argv, Reset: expand(sc.Reset), ResetCmd: expand(sc.ResetCmd), OkExit: sc.OkExit}
	if err := seedCache(suite, sc, expand); err != nil {
		return measure.Row{}, nil, err
	}
	if len(sc.Prime) > 0 {
		prime := expand(sc.Prime)
		if p := bins.path[prime[0]]; p != "" {
			prime[0] = p
		}
		if err := primeCaches(suite, sc, prime, expand, all.Corpora[sc.Corpus].Commit); err != nil {
			return measure.Row{}, nil, err
		}
	}
	host := hostinfo.Reader{}
	env := host.Read()
	facts := host.Facts(sc.CPUs)
	r.Env = &measure.RunEnv{Machine: machineID(), CPUModel: env.CPUModel, Kernel: env.Kernel, Governor: env.Governor, Boost: facts.Boost, Go: goVersion(), CPUs: sc.CPUs, GOMAXPROCS: measure.Threads(sc.CPUs), GOGC: orDefault(sc.GOGC, "100"), ASLROff: sc.ASLROff, MemoryMax: sc.Memory, Profile: sc.Profile, Load1Before: env.Load1}
	var samples []measure.Sample
	var results []string
	r.Samples = &measure.Samples{}
	var work *measure.Work
	for run := -sc.Warmup; run < sc.Runs; run++ {
		if err := resetCache(suite, cmd); err != nil {
			return measure.Row{}, nil, err
		}
		if err := restoreSnapshots(expand(sc.Snapshot)); err != nil {
			return measure.Row{}, nil, err
		}
		sm, w, instr, lines, err := oneRun(suite, cmd, sc, dir, f.workOnly)
		results = lines
		if err != nil {
			return measure.Row{}, nil, err
		}
		if !cmd.Accepts(sm.Exit) {
			return measure.Row{}, nil, fmt.Errorf("run %d exited %d, not an accepted exit", run, sm.Exit)
		}
		if work != nil && *work != w {
			return measure.Row{}, nil, fmt.Errorf("run %d gave different work (%+v) than run 0 (%+v): the command is not deterministic", run, w, *work)
		}
		work = &w
		if run < 0 {
			continue
		}
		samples = append(samples, sm)
		r.Samples.WallS = append(r.Samples.WallS, measure.Round4(sm.Wall.Seconds()))
		r.Samples.CPUS = append(r.Samples.CPUS, measure.Round4((sm.User + sm.Sys).Seconds()))
		r.Samples.RSSKiB = append(r.Samples.RSSKiB, sm.MaxRSSKiB)
		r.Samples.PeakRSSBytes = append(r.Samples.PeakRSSBytes, sm.MaxRSSKiB*1024)
		if instr >= 0 {
			r.Samples.Instructions = append(r.Samples.Instructions, instr)
		}
	}
	if err := measureIdle(&r, all, sc, suite, bins, expand); err != nil {
		return measure.Row{}, nil, err
	}
	r.Env.Load1After = host.Read().Load1
	r.Work = work
	if len(r.Samples.Instructions) == 0 {
		r.Env.PMU = "none"
	}
	r = summaryRow(r, measure.Summarize(samples))
	lo, hi := stats.BootstrapMedianCI(r.Samples.WallS, 10000, 1, 0.95)
	r.CI95 = &[2]float64{measure.Round4(lo), measure.Round4(hi)}
	if len(r.Samples.Instructions) == len(samples) && len(samples) > 0 {
		med := stats.Median(int64s(r.Samples.Instructions))
		r.Instructions = &med
	}
	return r, results, nil
}

func int64s(xs []int64) []float64 {
	out := make([]float64, len(xs))
	for i, x := range xs {
		out[i] = float64(x)
	}
	return out
}

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

func oneRun(suite measure.Suite, cmd measure.Command, sc Scenario, dir string, workOnly bool) (measure.Sample, measure.Work, int64, []string, error) {
	argv := cmd.Argv
	if sc.ASLROff && !workOnly {
		argv = append([]string{"setarch", "-R"}, argv...)
	}
	instr := int64(-1)
	var counting port.Counting
	if !workOnly {
		c, err := perfstat.Counter{}.Start([]string{instructionsEv})
		if err != nil {
			return measure.Sample{}, measure.Work{}, 0, nil, err
		}
		defer c.Close()
		counting = c
		argv = append(slices.Clone(c.Prefix()), argv...)
	}
	var buf bytes.Buffer
	ctx, cancel := runContext(0)
	defer cancel()
	if !workOnly {
		argv = suite.Wrap(sc.CPUs, argv)
	}
	sm, err := measure.Run(ctx, time.Now, suite.Dir, suite.Env, &buf, argv...)
	if err != nil {
		return sm, measure.Work{}, 0, nil, err
	}
	if counting != nil {
		got, err := counting.Read()
		if err != nil {
			return sm, measure.Work{}, 0, nil, err
		}
		instr = got[instructionsEv]
	}
	var results []string
	if sc.Output.Format == formatTestJSON {
		results = testResults(buf.Bytes())
	}
	return sm, sc.Output.work(buf.Bytes(), dir, sm.Exit), instr, results, nil
}

func workOf(output []byte, dir string, exit int) measure.Work {
	return OutputSpec{}.work(output, dir, exit)
}

func machineID() string {
	raw, err := os.ReadFile("/etc/machine-id")
	if err != nil {
		return "unknown"
	}
	sum := sha256.Sum256(bytes.TrimSpace(raw))
	return hex.EncodeToString(sum[:6])
}

func goVersion() string {
	return probeOut("", "go", "env", "GOVERSION")
}

func probeOut(dir string, argv ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()
	return capture(exec.CommandContext(ctx, argv[0], argv[1:]...), dir)
}

func verifyScenarios(all Scenarios, args []string, f scenarioFlags, out io.Writer) error {
	recs, err := measure.ReadHistory(filepath.Join(f.root, historyFile))
	if err != nil {
		return err
	}
	targets := verifyTargets(recs, args, splitList(f.tags), all)
	if len(targets) == 0 {
		return fmt.Errorf("no recorded scenario matches %v", args)
	}
	release, lockName, err := takeLock(f)
	if err != nil {
		return err
	}
	defer release()
	var failures []string
	for _, rec := range targets {
		sc := all.Scenarios[slices.IndexFunc(all.Scenarios, func(s Scenario) bool { return s.ID == rec.Row.Scenario })]
		commit := ""
		if f.at == "record" && len(sc.Build) > 0 {
			commit = rec.Row.VxlintCommit
		}
		bins, err := buildBinaries(f.root, []Scenario{sc}, commit)
		if err != nil {
			return err
		}
		m, _, err := measureScenario(all, sc, f, bins, lockName)
		os.RemoveAll(bins.dir)
		if err != nil {
			return fmt.Errorf("%s: %w", sc.ID, err)
		}
		d := drift(rec, m, sc, f.workOnly)
		for _, line := range d {
			failures = append(failures, fmt.Sprintf("%s (record %s): %s", sc.ID, rec.ID, line))
		}
		fmt.Fprintf(out, "%s\trecord %s\t%s\n", sc.ID, rec.ID, verdictOf(d))
	}
	if len(failures) > 0 {
		return fmt.Errorf("drift:\n%s", strings.Join(failures, "\n"))
	}
	return nil
}

func verdictOf(d []string) string {
	if len(d) == 0 {
		return "reproduced"
	}
	return "DRIFT"
}

func verifyTargets(recs []measure.Record, args, tags []string, all Scenarios) []measure.Record {
	latest := map[string]measure.Record{}
	var order []string
	for _, rec := range recs {
		r := rec.Row
		if r.V < measure.Recorded || r.Scenario == "" {
			continue
		}
		sc := slices.IndexFunc(all.Scenarios, func(s Scenario) bool { return s.ID == r.Scenario })
		if sc < 0 {
			continue
		}
		hit := slices.Contains(args, r.Scenario) || slices.ContainsFunc(args, func(a string) bool { return len(a) >= 7 && strings.HasPrefix(r.VxlintCommit, a) }) ||
			slices.ContainsFunc(tags, func(t string) bool { return slices.Contains(all.Scenarios[sc].Tags, t) })
		if !hit {
			continue
		}
		if _, ok := latest[r.Scenario]; !ok {
			order = append(order, r.Scenario)
		}
		latest[r.Scenario] = rec
	}
	out := make([]measure.Record, 0, len(order))
	for _, id := range order {
		out = append(out, latest[id])
	}
	return out
}

func drift(rec measure.Record, got measure.Row, sc Scenario, workOnly bool) []string {
	want := rec.Row
	var out []string
	if want.Work != nil && *want.Work != *got.Work {
		out = append(out, fmt.Sprintf("work %+v, recorded %+v", *got.Work, *want.Work))
	}
	if want.CorpusTree != got.CorpusTree {
		out = append(out, fmt.Sprintf("corpus tree %s, recorded %s", got.CorpusTree, want.CorpusTree))
	}
	if workOnly || want.Instructions == nil {
		return out
	}
	if got.BinarySHA256 != want.BinarySHA256 || got.PeerSHA256 != want.PeerSHA256 {
		return append(out, "binary differs from the record: not the same version")
	}
	if got.Instructions == nil {
		return append(out, "no instructions counted")
	}
	tol := sc.Tolerance
	if tol == 0 {
		tol = defaultTol
	}
	if d := *got.Instructions / *want.Instructions - 1; d > tol || d < -tol {
		out = append(out, fmt.Sprintf("instructions %.0f, recorded %.0f (%+.2f%%, tolerance %.1f%%)", *got.Instructions, *want.Instructions, d*100, tol*100))
	}
	return out
}

func primeCaches(suite measure.Suite, sc Scenario, argv []string, expand func([]string) []string, pin string) error {
	if sc.PrimeAt != "" {
		if err := git(suite.Dir, "checkout", "--quiet", "--detach", sc.PrimeAt); err != nil {
			return fmt.Errorf("prime_at: %w", err)
		}
	}
	prime := measure.Command{Name: "prime", Argv: argv, OkExit: []int{0, 1}}
	if _, _, err := runOnce(suite, prime, sc.CPUs, ""); err != nil {
		return fmt.Errorf("prime: %w", err)
	}
	if sc.PrimeAt != "" {
		if err := git(suite.Dir, "checkout", "--quiet", "--detach", pin); err != nil {
			return fmt.Errorf("back to the pin: %w", err)
		}
	}
	for _, p := range expand(sc.Snapshot) {
		if err := linkTree(p, p+".snap"); err != nil {
			return err
		}
	}
	return nil
}

func restoreSnapshots(paths []string) error {
	for _, p := range paths {
		if err := linkTree(p+".snap", p); err != nil {
			return err
		}
	}
	return nil
}

func linkTree(from, to string) error {
	if err := os.RemoveAll(to); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o750); err != nil {
		return err
	}
	if raw, err := exec.CommandContext(context.Background(), "cp", "-al", from, to).CombinedOutput(); err != nil {
		return fmt.Errorf("cp -al %s %s: %w: %s", from, to, err, strings.TrimSpace(string(raw)))
	}
	return nil
}

func proveSubsets(chosen []Scenario, rows []measure.Row, sets map[string][]string) error {
	for i, sc := range chosen {
		if sc.Output.Equality == "" {
			continue
		}
		if _, ok := sets[sc.Baseline]; !ok || sc.Baseline == "" {
			return fmt.Errorf("%s: equality %q needs its baseline %q measured in the same call", sc.ID, sc.Output.Equality, sc.Baseline)
		}
		rows[i].Equality = subsetOf(sets[sc.ID], sets[sc.Baseline], sc.Baseline)
	}
	return nil
}

func seedCache(suite measure.Suite, sc Scenario, expand func([]string) []string) error {
	if sc.Seed == "" {
		return nil
	}
	seed := expand([]string{sc.Seed})[0]
	if _, err := os.Stat(seed); err != nil {
		cmd := measure.Command{Name: "seed", Argv: expand(sc.SeedPrime), OkExit: []int{0, 1}}
		s := suite
		s.Env = append(slices.Clone(suite.Env), "GOCACHE="+seed)
		if _, _, err := runOnce(s, cmd, sc.CPUs, ""); err != nil {
			return fmt.Errorf("seed: %w", err)
		}
	}
	return linkTree(seed, expand([]string{"{cache}/go"})[0])
}

func checkScenarios(all Scenarios, out io.Writer) error {
	for _, sc := range all.Scenarios {
		if built(sc) {
			continue
		}
		if _, err := checkPeers(sc.Argv); err != nil {
			return fmt.Errorf("scenario %q: %w", sc.ID, err)
		}
	}
	fmt.Fprintf(out, "%d scenarios valid\n", len(all.Scenarios))
	return nil
}

func writeSidecar(caches string, sc Scenario, row measure.Row) error {
	raw, err := json.Marshal(row)
	if err != nil {
		return err
	}
	dir := filepath.Join(caches, sc.ID)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "row.json"), raw, 0o600)
}

func writeSidecars(caches string, chosen []Scenario, rows []measure.Row) error {
	for i, sc := range chosen {
		if err := writeSidecar(caches, sc, rows[i]); err != nil {
			return err
		}
	}
	return nil
}

func appendRows(f scenarioFlags, files []string, out io.Writer) error {
	var rows []measure.Row
	for _, name := range files {
		raw, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		var r measure.Row
		if err := json.Unmarshal(raw, &r); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		rows = append(rows, r)
	}
	if err := measure.AppendHistory(filepath.Join(f.root, f.history), rows...); err != nil {
		return err
	}
	fmt.Fprintf(out, "%d rows appended\n", len(rows))
	return nil
}

const idleRuns = 3

func measureIdle(r *measure.Row, all Scenarios, sc Scenario, suite measure.Suite, bins binaries, expand func([]string) []string) error {
	argv := sc.Idle
	if len(argv) == 0 {
		argv = all.Idle[sc.Tool]
	}
	if len(argv) == 0 {
		return nil
	}
	argv = expand(argv)
	if p := bins.path[argv[0]]; p != "" {
		argv[0] = p
	}
	for range idleRuns {
		ctx, cancel := runContext(0)
		sm, err := measure.Run(ctx, time.Now, suite.Dir, suite.Env, io.Discard, suite.Wrap(sc.CPUs, argv)...)
		cancel()
		if err != nil {
			return fmt.Errorf("idle %v: %w", argv, err)
		}
		r.Samples.IdleRSSKiB = append(r.Samples.IdleRSSKiB, sm.MaxRSSKiB)
	}
	mb := measure.Round4(stats.Median(int64s(r.Samples.IdleRSSKiB)) / 1024)
	r.IdleRSSMB = &mb
	return nil
}

func sourceTrees(root string) map[string]string {
	out := map[string]string{}
	for _, arg := range []string{"HEAD", "HEAD:cmd"} {
		for _, line := range strings.Split(probeOut(root, "git", "ls-tree", arg), "\n") {
			meta, path, ok := strings.Cut(line, "\t")
			fields := strings.Fields(meta)
			if !ok || len(fields) < 3 {
				continue
			}
			if arg == "HEAD:cmd" {
				path = "cmd/" + path
			}
			out[path] = fields[2]
		}
	}
	return out
}
