package measure

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Row is one line of docs/benchmarks/history.jsonl: one measured tool on one corpus in one mode, optionally compared with a baseline tool.
// The PreRename fields and the gvbench sources exist only to read rows recorded before the rename.
type Row struct {
	Date             string            `json:"date"`
	Session          string            `json:"session"`
	VxlintCommit     string            `json:"vxlint_commit"`
	VxlintVersion    string            `json:"vxlint_version"`
	PreRenameCommit  string            `json:"gvlint_commit,omitempty"`
	PreRenameVersion string            `json:"gvlint_version,omitempty"`
	Tool             string            `json:"tool"`
	ToolVersion      string            `json:"tool_version"`
	Peers            string            `json:"peers,omitempty"`
	Corpus           string            `json:"corpus"`
	CorpusCommit     string            `json:"corpus_commit"`
	Rules            []string          `json:"rules"`
	Mode             string            `json:"mode"`
	Runs             *int              `json:"runs"`
	MedianS          *float64          `json:"median_s"`
	MinS             *float64          `json:"min_s"`
	CI95             *[2]float64       `json:"ci95"`
	CPUS             *float64          `json:"cpu_s"`
	RSSMB            *float64          `json:"rss_mb"`
	TreeRSSMB        *float64          `json:"tree_rss_mb,omitempty"`
	Findings         *int              `json:"findings"`
	BaselineTool     *string           `json:"baseline_tool"`
	Ratio            *float64          `json:"ratio"`
	RatioCI95        *[2]float64       `json:"ratio_ci95"`
	PValue           any               `json:"p_value,omitempty"`
	Source           string            `json:"source"`
	Note             string            `json:"note"`
	Suite            string            `json:"suite,omitempty"`
	PValueCPU        any               `json:"p_value_cpu,omitempty"`
	PValueRSS        any               `json:"p_value_rss,omitempty"`
	Preliminary      bool              `json:"preliminary,omitempty"`
	V                int               `json:"v,omitempty"`
	Scenario         string            `json:"scenario,omitempty"`
	Command          []string          `json:"command,omitempty"`
	BinarySHA256     string            `json:"binary_sha256,omitempty"`
	PeerSHA256       string            `json:"peer_sha256,omitempty"`
	CorpusTree       string            `json:"corpus_tree,omitempty"`
	Cache            string            `json:"cache,omitempty"`
	Lock             string            `json:"lock,omitempty"`
	Env              *RunEnv           `json:"env,omitempty"`
	Samples          *Samples          `json:"samples,omitempty"`
	IdleRSSMB        *float64          `json:"idle_rss_mb,omitempty"`
	SourceTrees      map[string]string `json:"source_trees,omitempty"`
	Instructions     *float64          `json:"instructions,omitempty"`
	Work             *Work             `json:"work,omitempty"`
	Equality         *Equality         `json:"equality,omitempty"`
	Provenance       string            `json:"provenance,omitempty"`
	Corrects         []string          `json:"corrects,omitempty"`
	Invalid          bool              `json:"invalid,omitempty"`
	Schema           string            `json:"schema,omitempty"`
	Debug            *DebugRef         `json:"debug,omitempty"`
}

// DebugRef links a record to the VXC_DEBUG bundle of one extra untimed pass: the bundle path and the SHA-256 of its report.json.
type DebugRef struct {
	Bundle       string `json:"bundle"`
	ReportSHA256 string `json:"report_sha256"`
}

// Recorded is the version of the record format with the reproduction fields; rows without it are legacy.
const Recorded = 2

// Core is the version of the record format that conforms to the measure/1 core: schema, peak_rss_bytes and instructions.
const Core = 3

// CoreSchema is the schema string a Core row carries.
const CoreSchema = "measure/1"

// LegacyUntil is the last day a row may be recorded without the reproduction fields or under a pre-rename tool or source name.
const LegacyUntil = "2026-11-22"

// CoreFrom is the last day a row may still be recorded below Core; later rows must be Core.
const CoreFrom = "2026-12-12"

// RunEnv is the machine and the budget of a record: machine id hash, CPU, kernel, governor, boost, Go, the pinned CPUs,
// GOMAXPROCS, GOGC, ASLR, the memory ceiling and the load average before and after.
type RunEnv struct {
	Machine     string  `json:"machine"`
	PMU         string  `json:"pmu,omitempty"`
	CPUModel    string  `json:"cpu_model,omitempty"`
	Kernel      string  `json:"kernel,omitempty"`
	Governor    string  `json:"governor,omitempty"`
	Boost       string  `json:"boost,omitempty"`
	Go          string  `json:"go,omitempty"`
	CPUs        string  `json:"cpus"`
	GOMAXPROCS  int     `json:"gomaxprocs"`
	GOGC        string  `json:"gogc"`
	ASLROff     bool    `json:"aslr_off"`
	MemoryMax   string  `json:"memory_max,omitempty"`
	Profile     string  `json:"profile,omitempty"`
	Load1Before float64 `json:"load1_before"`
	Load1After  float64 `json:"load1_after"`
}

// Samples holds every measured run of a record, in run order: wall and CPU seconds, peak RSS in KiB and instructions retired.
type Samples struct {
	WallS        []float64 `json:"wall_s"`
	CPUS         []float64 `json:"cpu_s"`
	RSSKiB       []int64   `json:"rss_kib"`
	PeakRSSBytes []int64   `json:"peak_rss_bytes,omitempty"`
	Instructions []int64   `json:"instructions,omitempty"`
	IdleRSSKiB   []int64   `json:"idle_rss_kib,omitempty"`
}

// Equality is the proof that a run reported what its baseline did: a subset of the full run with equal outcomes.
type Equality struct {
	Mode           string   `json:"mode"`
	Against        string   `json:"against"`
	Ran            int      `json:"ran"`
	Subset         bool     `json:"subset"`
	Mismatched     int      `json:"mismatched"`
	Missed         int      `json:"missed"`
	MissedPackages []string `json:"missed_packages,omitempty"`
}

// Work is the exact, machine-independent result of a record: exit code, output lines and the SHA-256 of the output.
type Work struct {
	Exit         int    `json:"exit"`
	OutputLines  int    `json:"output_lines"`
	OutputSHA256 string `json:"output_sha256"`
}

// Missing lists the reproduction fields a recorded row lacks; legacy rows (no v) report none, the check lists them apart.
func (r Row) Missing() []string {
	if r.V < Recorded {
		return nil
	}
	var out []string
	for name, empty := range map[string]bool{
		"scenario": r.Scenario == "", "command": len(r.Command) == 0, "tool_version": r.ToolVersion == "",
		"binary_sha256": r.BinarySHA256 == "" && r.PeerSHA256 == "", "corpus_commit": r.CorpusCommit == "", "corpus_tree": r.CorpusTree == "",
		"cache": r.Cache == "", "lock": r.Lock == "", "env": r.Env == nil || r.Env.Machine == "" || r.Env.CPUs == "",
		"samples": r.Samples == nil || len(r.Samples.WallS) == 0, "work": r.Work == nil || r.Work.OutputSHA256 == "",
	} {
		if empty {
			out = append(out, name)
		}
	}
	if r.Instructions == nil && (r.Env == nil || r.Env.PMU != "none") {
		out = append(out, "instructions")
	}
	if r.V >= Core {
		if r.Schema != CoreSchema {
			out = append(out, "schema")
		}
		if r.Samples == nil || len(r.Samples.PeakRSSBytes) != len(r.Samples.WallS) {
			out = append(out, "samples.peak_rss_bytes")
		}
		if r.Debug != nil && (r.Debug.Bundle == "" || r.Debug.ReportSHA256 == "") {
			out = append(out, "debug.bundle", "debug.report_sha256")
		}
	}
	slices.Sort(out)
	return out
}

var sources = []string{"vxbench scenario", "vxbench compare", "vxbench run", "vxbench probe parser", "gvbench compare", "gvbench run", "tm rusage", "backfill", "import", "correction"}

// UsesPreRenameNames reports whether the row carries a gvlint or gvbench name, which only rows recorded up to LegacyUntil may.
func (r Row) UsesPreRenameNames() bool {
	return strings.HasPrefix(r.Source, "gvbench") || strings.HasPrefix(r.Tool, "gv") || r.PreRenameCommit != "" || r.PreRenameVersion != ""
}

var modes = []string{"warm", "cold", "rerun", "inner", "new-from-rev"}

// ValidMode reports whether m is a mode a record may carry.
func ValidMode(m string) bool { return slices.Contains(modes, m) }

// Validate reports why a row may not enter the history: a missing identity field, an unknown mode or source, a bad date or an inverted interval.
func (r Row) Validate() error {
	if _, err := time.Parse(time.DateOnly, r.Date); err != nil {
		return fmt.Errorf("date %q is not an ISO day", r.Date)
	}
	for name, v := range map[string]string{"session": r.Session, "tool": r.Tool, "corpus": r.Corpus} {
		if v == "" {
			return fmt.Errorf("%s is empty", name)
		}
	}
	if !slices.Contains(modes, r.Mode) {
		return fmt.Errorf("mode %q is not one of %v", r.Mode, modes)
	}
	if !slices.Contains(sources, r.Source) {
		return fmt.Errorf("source %q is not one of %v", r.Source, sources)
	}
	for _, ci := range []*[2]float64{r.CI95, r.RatioCI95} {
		if ci != nil && ci[0] > ci[1] {
			return fmt.Errorf("interval [%g, %g] is inverted", ci[0], ci[1])
		}
	}
	if p, ok := r.PValue.(float64); ok && (p < 0 || p > 1) {
		return fmt.Errorf("p_value %g is outside [0, 1]", p)
	}
	if r.Date > LegacyUntil && r.Source != "correction" && r.UsesPreRenameNames() {
		return fmt.Errorf("tool %q, source %q and the gvlint fields are pre-rename names; a row after %s uses the vx names", r.Tool, r.Source, LegacyUntil)
	}
	if r.Ratio != nil && r.BaselineTool == nil {
		return errors.New("ratio without baseline_tool")
	}
	if (r.Source == "correction") != (len(r.Corrects) > 0) || (r.Source == "correction" && r.Note == "") {
		return errors.New("a correction names the records it corrects and why in note, and only a correction does")
	}
	if r.Source == "import" && r.Provenance == "" {
		return errors.New("an imported row needs provenance")
	}
	if m := r.Missing(); len(m) > 0 {
		return fmt.Errorf("recorded row lacks %v", m)
	}
	return nil
}

// AppendHistory validates rows and appends them to path as JSON lines in one write, creating the file; it never reads or rewrites what is there, and writes nothing when a row is invalid.
func AppendHistory(path string, rows ...Row) error {
	var buf bytes.Buffer
	for i, r := range rows {
		if err := r.Validate(); err != nil {
			return fmt.Errorf("history row %d: %w", i, err)
		}
		if r.Rules == nil {
			r.Rules = []string{}
		}
		line, err := json.Marshal(r)
		if err != nil {
			return err
		}
		buf.Write(line)
		buf.WriteByte('\n')
	}
	f, err := os.OpenFile(filepath.Clean(path), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(buf.Bytes()); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// Round4 rounds to four decimals so history lines stay short and stable.
func Round4(v float64) float64 { return math.Round(v*1e4) / 1e4 }

// LinkRatios fills Ratio for every row that names a baseline_tool, as the baseline's median over the row's median, when the batch holds the baseline in the same corpus, mode and note.
func LinkRatios(rows []Row) {
	for i := range rows {
		r := &rows[i]
		if r.BaselineTool == nil || r.MedianS == nil || *r.MedianS <= 0 {
			continue
		}
		for _, b := range rows {
			if b.Tool == *r.BaselineTool && b.Corpus == r.Corpus && b.Mode == r.Mode && b.Note == r.Note && b.MedianS != nil {
				ratio := Round4(*b.MedianS / *r.MedianS)
				r.Ratio = &ratio
			}
		}
	}
}

// RecordID is the immutable id of a history line: the first 10 hex digits of the SHA-256 of its bytes, so editing a line changes its id.
func RecordID(line []byte) string {
	sum := sha256.Sum256(bytes.TrimSpace(line))
	return hex.EncodeToString(sum[:5])
}

// Record is one history line with its id.
type Record struct {
	ID  string
	Row Row
}

// ReadHistory returns every line of a history file in order, with its id; a line that does not decode is an error naming it.
func ReadHistory(path string) ([]Record, error) {
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil, err
	}
	var out []Record
	for i, line := range bytes.Split(raw, []byte("\n")) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var r Row
		if err := json.Unmarshal(line, &r); err != nil {
			return nil, fmt.Errorf("%s:%d: %w", path, i+1, err)
		}
		out = append(out, Record{ID: RecordID(line), Row: r})
	}
	return out, nil
}
