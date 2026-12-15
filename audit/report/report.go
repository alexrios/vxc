// Package report is the output contract of vxaudit: findings, mutation results and the tool's own cost per pass.
// It is the single JSON document every pass writes into, stable for tools and AI agents to read.
package report

// Version is the schema version of Report; it changes only when a field changes meaning or is removed.
const Version = 1

// Report is everything one vxaudit run found and what the run itself cost.
type Report struct {
	Version  int       `json:"version"`
	Tool     string    `json:"tool"`
	Root     string    `json:"root"`
	Patterns []string  `json:"patterns"`
	Passes   []Pass    `json:"passes"`
	Findings []Finding `json:"findings"`
	Run      *TestRun  `json:"test_run,omitempty"`
	Mutation *Mutation `json:"mutation,omitempty"`

	MutationBlocked string      `json:"mutation_blocked,omitempty"`
	Partial         bool        `json:"partial,omitempty"`
	Perf            []PerfProof `json:"perf,omitempty"`
	Summary         Summary     `json:"summary"`
	Shard           *Shard      `json:"shard,omitempty"`
}

// MutationBlockedByTests is the reason a CI pass skips mutation: a test failed, and mutants judged against a broken suite mean nothing.
const MutationBlockedByTests = "tests failed"

// Shard says which part of a CI pass a report holds: shard Index of Count, and the digest of the planned units every shard must share.
type Shard struct {
	Index        int    `json:"index"`
	Count        int    `json:"count"`
	Digest       string `json:"digest"`
	MutateDigest string `json:"mutate_digest,omitempty"`
}

// PerfProof is the measured effect of one performance patch: median wall time of its covering tests before and after, and whether they still pass.
type PerfProof struct {
	Rule        string  `json:"rule"`
	File        string  `json:"file"`
	Line        int     `json:"line"`
	BeforeMS    float64 `json:"before_ms"`
	AfterMS     float64 `json:"after_ms"`
	Runs        int     `json:"runs"`
	P           float64 `json:"p"`
	Significant bool    `json:"significant"`
	TestsPass   bool    `json:"tests_pass"`
	Note        string  `json:"note,omitempty"`
}

// Pass is the cost of one pass of the run: wall time, CPU of the process and its children, and peak memory.
type Pass struct {
	Name        string `json:"name"`
	WallMS      int64  `json:"wall_ms"`
	CPUMS       int64  `json:"cpu_ms"`
	ChildCPUMS  int64  `json:"child_cpu_ms"`
	MaxRSSKiB   int64  `json:"max_rss_kib"`
	ChildRSSKiB int64  `json:"child_max_rss_kib"`
	Items       int    `json:"items"`
}

// Severity ranks a finding: error is a test that cannot catch a fault, warning a cost or reliability risk.
type Severity string

// The severities a finding may carry.
const (
	Error   Severity = "error"
	Warning Severity = "warning"
	Info    Severity = "info"
)

// Finding is one problem at one place, with a stable rule id, the reason and how to fix it.
type Finding struct {
	Rule     string   `json:"rule"`
	Name     string   `json:"name"`
	Severity Severity `json:"severity"`
	File     string   `json:"file"`
	Line     int      `json:"line"`
	Column   int      `json:"column"`
	Test     string   `json:"test,omitempty"`
	Message  string   `json:"message"`
	Hint     string   `json:"hint"`
	Evidence string   `json:"evidence,omitempty"`
	Fix      *Fix     `json:"fix,omitempty"`
	Owners   []string `json:"owners,omitempty"`
}

// Fix is what an AI agent or a person needs to repair a finding: why it matters, a ready prompt and a patch when known.
type Fix struct {
	Explanation string `json:"explanation"`
	Prompt      string `json:"prompt"`
	Patch       string `json:"patch,omitempty"`

	SuggestedTest string `json:"suggested_test,omitempty"`
}

// Status is the verdict on one mutant.
type Status string

// The verdicts of a mutant.
const (
	Killed           Status = "killed"
	Survived         Status = "survived"
	TimedOut         Status = "timed_out"
	NotCovered       Status = "not_covered"
	CompileError     Status = "compile_error"
	Skipped          Status = "skipped"
	Unstable         Status = "unstable"
	Nondeterministic Status = "nondeterministic"
	Unverified       Status = "unverified"
)

// Mutation is the result of the weak-oracle pass over every selected package.
type Mutation struct {
	Operator   string              `json:"operator"`
	Selection  string              `json:"selection"`
	Matrix     bool                `json:"matrix"`
	Packages   []PackageResult     `json:"packages"`
	Mutants    []Mutant            `json:"mutants"`
	Tests      []TestResult        `json:"tests"`
	Candidates []DeletionCandidate `json:"deletion_candidates"`
	Since      string              `json:"since,omitempty"`
	CacheHits  int                 `json:"cache_hits"`
	Arid       int                 `json:"arid"`
	NoVerdict  int                 `json:"no_verdict"`
	Dropped    int                 `json:"dropped,omitempty"`
	DroppedAt  []DroppedSite       `json:"dropped_sites,omitempty"`
	Prune      *Prune              `json:"prune,omitempty"`
	Oracle     *Oracle             `json:"oracle,omitempty"`
	Budget     *BudgetStats        `json:"budget,omitempty"`

	KilledByGenerated int `json:"killed_by_generated"`
}

// BudgetStats tells how much of the planned mutation work a wall budget or an interruption let run; the score covers the run mutants only.
type BudgetStats struct {
	BudgetMS   int64 `json:"budget_ms"`
	Planned    int   `json:"planned"`
	Run        int   `json:"run"`
	Skipped    int   `json:"skipped"`
	Unverified int   `json:"unverified,omitempty"`
	Partial    bool  `json:"partial"`
}

// Partial reports whether a budget or an interruption left mutants unrun.
func (m *Mutation) Partial() bool {
	return m.Budget != nil && m.Budget.Partial
}

// CountNoVerdict counts the mutants that never got a verdict: every compile_error, and every skipped mutant of a package that has errors.
func (m *Mutation) CountNoVerdict() int {
	broken := map[string]bool{}
	for _, p := range m.Packages {
		if len(p.Errors) > 0 {
			broken[p.Path] = true
		}
	}
	n := 0
	for i := range m.Mutants {
		mu := &m.Mutants[i]
		if mu.Status == CompileError || mu.Status == Unverified || (mu.Status == Skipped && broken[mu.Package]) {
			n++
		}
	}
	return n
}

// ErroredPackages lists the packages whose tests could not be built or run, each with its first error.
func (m *Mutation) ErroredPackages() []PackageResult {
	var out []PackageResult
	for _, p := range m.Packages {
		if len(p.Errors) > 0 {
			out = append(out, p)
		}
	}
	return out
}

// Oracle is the independent check of a sample of verdicts against mutants built as plain source, without the shared switch.
type Oracle struct {
	Checked    int      `json:"checked"`
	Agree      int      `json:"agree"`
	Disagree   int      `json:"disagree"`
	Mismatches []string `json:"mismatches"`
}

// Prune is a smaller suite whose kept tests kill every mutant and cover every block of the removed ones; Removed is empty unless Proven.
// Wall times are in-process elapsed; PackageOverheadMS is the unchanged rest of a package run.
type Prune struct {
	Kept              []TestRef        `json:"kept"`
	Removed           []TestRef        `json:"removed"`
	VerifiedMutants   int              `json:"verified_mutants"`
	StillKilled       int              `json:"still_killed"`
	TimeoutVerified   int              `json:"timeout_verifications"`
	Unproven          []TestRef        `json:"unproven,omitempty"`
	Proven            bool             `json:"proven"`
	Operator          string           `json:"operator"`
	WallBeforeMS      int64            `json:"wall_before_ms"`
	WallAfterMS       int64            `json:"wall_after_ms"`
	PackageOverheadMS int64            `json:"package_overhead_ms"`
	Pinned            []PinnedTest     `json:"pinned,omitempty"`
	ReducedVerified   bool             `json:"reduced_verified"`
	Restored          []Restored       `json:"restored,omitempty"`
	OrderDependent    []OrderDependent `json:"order_dependent,omitempty"`
	UnprovenReasons   []string         `json:"unproven_reasons,omitempty"`
}

// Restored is a test the prune would have removed but kept because a kept test fails without it: ProviderFor names that test.
type Restored struct {
	Package     string `json:"package"`
	Name        string `json:"name"`
	ProviderFor string `json:"provider_for"`
	Reason      string `json:"reason"`
}

// OrderDependent is a test that passes in the full suite but fails once its providers are removed or when run alone.
type OrderDependent struct {
	Package    string   `json:"package"`
	Test       string   `json:"test"`
	Providers  []string `json:"providers"`
	AloneFails bool     `json:"alone_fails"`
	Evidence   string   `json:"evidence"`
}

// PinnedTest is a test kept by pinning: Commit is the fix that added or changed it, or empty with Subject naming the concurrency it exercises.
type PinnedTest struct {
	Package string `json:"package"`
	Name    string `json:"name"`
	Commit  string `json:"commit"`
	Subject string `json:"subject"`
}

// TestRef names one top-level test of a package and its measured wall time.
type TestRef struct {
	Package string `json:"package"`
	Name    string `json:"name"`
	WallMS  int64  `json:"wall_ms"`
}

// PackageResult is the cost and the counts of one package: one baseline run, one cover build, one mutant build.
type PackageResult struct {
	Path             string   `json:"path"`
	Dir              string   `json:"dir"`
	Skipped          string   `json:"skipped,omitempty"`
	Errors           []string `json:"errors,omitempty"`
	Builds           int      `json:"builds"`
	BuildMS          int64    `json:"build_ms"`
	CoverMS          int64    `json:"cover_ms"`
	MutateMS         int64    `json:"mutate_ms"`
	Mutants          int      `json:"mutants"`
	Killed           int      `json:"killed"`
	Survived         int      `json:"survived"`
	TimedOut         int      `json:"timed_out"`
	NotCovered       int      `json:"not_covered"`
	Unstable         int      `json:"unstable,omitempty"`
	Nondeterministic int      `json:"nondeterministic,omitempty"`
	Unverified       int      `json:"unverified,omitempty"`
	TaskMS           int64    `json:"task_ms,omitempty"`
	VerifyMS         int64    `json:"verify_ms,omitempty"`
	EstimateMS       int64    `json:"estimate_ms,omitempty"`
	Executions       int      `json:"executions"`
	Flaky            int      `json:"flaky"`
	Rebuilt          int      `json:"rebuilt,omitempty"`
	Jobs             int      `json:"jobs,omitempty"`
	Revoted          int      `json:"revoted,omitempty"`
	Revotes          int      `json:"revotes,omitempty"`
	RevoteMS         int64    `json:"revote_ms,omitempty"`
	StandaloneJudged int      `json:"standalone_judged,omitempty"`
	SurvivorsRerun   int      `json:"survivors_rerun,omitempty"`
	StackRescued     int      `json:"stack_overflow_rescued,omitempty"`
}

// Mutant is one change to a function, and the tests that ran against it: its body replaced by a zero-value return, or one expression flipped.
// Operator names the kind; Original and Replacement show the expression for the expression operators.
type Mutant struct {
	ID                 int      `json:"id"`
	Key                string   `json:"key"`
	Package            string   `json:"package"`
	Function           string   `json:"function"`
	File               string   `json:"file"`
	Line               int      `json:"line"`
	Column             int      `json:"column,omitempty"`
	Status             Status   `json:"status"`
	Covering           []string `json:"covering,omitempty"`
	KilledBy           []string `json:"killed_by,omitempty"`
	Votes              []Status `json:"votes,omitempty"`
	StackOverflow      bool     `json:"stack_overflow,omitempty"`
	WouldTarget        *bool    `json:"would_target,omitempty"`
	NondeterministicBy []string `json:"nondeterministic_by,omitempty"`
	Reason             string   `json:"reason,omitempty"`
	Suspect            string   `json:"suspect,omitempty"`
	RunMS              int64    `json:"run_ms"`
	Cached             bool     `json:"cached,omitempty"`
	Fix                *Fix     `json:"fix,omitempty"`
	Owners             []string `json:"owners,omitempty"`
	Operator           string   `json:"operator"`
	Original           string   `json:"original,omitempty"`
	Replacement        string   `json:"replacement,omitempty"`

	GeneratedTest string `json:"generated_test,omitempty"`
}

// TestResult is one top-level test: its in-process elapsed time, what it covers and what it kills.
// IsolatedMS is the wall of the test run alone in its own process, used for timeouts and never for savings.
type TestResult struct {
	Package     string `json:"package"`
	Name        string `json:"name"`
	WallMS      int64  `json:"wall_ms"`
	IsolatedMS  int64  `json:"isolated_ms"`
	Covers      int    `json:"covers"`
	Kills       int    `json:"kills"`
	UniqueKills int    `json:"unique_kills"`
}

// DeletionCandidate is a test whose every kill another test also makes, with the time it costs each run.
type DeletionCandidate struct {
	Package  string   `json:"package"`
	Test     string   `json:"test"`
	WallMS   int64    `json:"wall_ms"`
	Kills    int      `json:"kills"`
	Subsumed []string `json:"subsumed_by"`
	Reason   string   `json:"reason"`
}

// Summary is the headline of the run.
type Summary struct {
	Findings         int     `json:"findings"`
	Mutants          int     `json:"mutants"`
	Killed           int     `json:"killed"`
	TimedOut         int     `json:"timed_out,omitempty"`
	Nondeterministic int     `json:"nondeterministic,omitempty"`
	StackOverflow    int     `json:"stack_overflow_kills,omitempty"`
	Survived         int     `json:"survived"`
	NoVerdict        int     `json:"no_verdict"`
	ErroredPackages  int     `json:"errored_packages"`
	MutationScore    float64 `json:"mutation_score"`
	PseudoTested     int     `json:"pseudo_tested"`
	Candidates       int     `json:"deletion_candidates"`
	CandidateWallMS  int64   `json:"deletion_candidate_wall_ms"`
	WallMS           int64   `json:"wall_ms"`
	SavedPerRunMS    int64   `json:"saved_per_run_ms"`
	CostPerRunUSD    float64 `json:"cost_per_run_usd"`
	SavedPerMonthUSD float64 `json:"saved_per_month_usd"`

	CoveredFunctions  int     `json:"covered_functions"`
	ProvenFunctions   int     `json:"proven_functions"`
	CoverageInflation float64 `json:"coverage_inflation"`
	FillerTests       int     `json:"filler_tests"`
}

// DroppedSite locates a mutant that was generated and dropped because the mutated program does not compile.
type DroppedSite struct {
	File        string `json:"file"`
	Line        int    `json:"line"`
	Column      int    `json:"column,omitempty"`
	Operator    string `json:"operator"`
	Original    string `json:"original,omitempty"`
	Replacement string `json:"replacement,omitempty"`
}
