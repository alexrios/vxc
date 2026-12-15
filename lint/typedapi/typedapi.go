// Package typedapi is the light contract of the typed engine: its analyzer catalog, the request and outcome that cross a
// process boundary, and the build identity; it links none of the engine, so a syntax-only vxlint can import it.
package typedapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/versatile-sh/vxc/kit/port"
)

// Request asks for one typed run over the packages Patterns name (all of them when empty) in the module at Root (no tests if NoTests, no wait on speculative builds if Timed,
// stop at an ill-typed root if SkipOnIllTyped, then Outcome.Cut is set); Stop asks a daemon to exit instead.
type Request struct {
	Root           string
	Patterns       []string `json:",omitempty"`
	Cwd            string
	Names          []string
	Off            []string
	Loader         string
	CacheDir       string
	NoCache        bool
	Tags           []string
	Workers        int
	Environ        []string
	Remote         string
	RemoteReadOnly bool `json:",omitempty"`
	Settings       map[string]map[string]any
	Build          string
	Stop           bool
	NoTests        bool
	Golangci       bool              `json:",omitempty"`
	SkipOnIllTyped bool              `json:",omitempty"`
	Timed          bool              `json:",omitempty"`
	Exports        map[string]string `json:",omitempty"`
	ExportsLate    bool              `json:",omitempty"`
	CollectFixes   bool              `json:",omitempty"`

	LateExports func() map[string]string `json:"-"`
}

// Stats counts the packages a typed run listed, checked and replayed from the cache.
type Stats struct {
	Packages  int
	Roots     int
	Checked   int
	Hits      int
	Prefilter int
	DepErrors int
	Facts     int `json:",omitempty"`
	Skipped   int `json:",omitempty"`
	Exported  int `json:",omitempty"`
}

// AnalyzerPanicError is an analyzer that panicked on a package, reported as golangci-lint reports it.
type AnalyzerPanicError struct {
	Analyzer string
	Package  string
	Initial  bool
	Message  string
	Stack    string
}

// Error returns the panic message followed by its stack.
func (p *AnalyzerPanicError) Error() string { return "panic: " + p.Message + "\n" + p.Stack }

// Outcome is what a typed run reports: findings, the errors that fail the run (AnalyzerErrors repeats those of a failing analyzer),
// cache warnings, stats, Uncompiled for a cgo fallback, Broken for packages that failed to check and BrokenDirs for their directories, Cut for a stop after an ill-typed root.
type Outcome struct {
	Findings       []port.Finding
	Fixes          []port.FindingFix            `json:",omitempty"`
	PkgNames       map[string]map[string]string `json:",omitempty"`
	FileHashes     map[string][32]byte          `json:",omitempty"`
	Errors         []string
	Broken         []string            `json:",omitempty"`
	BrokenDirs     []string            `json:",omitempty"`
	AnalyzerErrors []string            `json:",omitempty"`
	Panic          *AnalyzerPanicError `json:",omitempty"`
	Uncompiled     bool                `json:",omitempty"`
	Cut            bool                `json:",omitempty"`
	CacheErr       string
	RemoteErr      string
	Stats          Stats
}

// Degraded reports whether the run left a package unchecked, checked a dependency without its cgo files or met one that failed to typecheck.
func (o Outcome) Degraded() bool {
	return o.Uncompiled || o.Stats.DepErrors > 0 || o.Stats.Prefilter > 0
}

// Reply is the answer of a worker or a daemon to one Request, with Err set when the run could not happen.
type Reply struct {
	Outcome Outcome
	Err     string
	Code    int  `json:",omitempty"`
	Beat    bool `json:",omitempty"`
}

// HeartbeatInterval is how often a Respond that is still running writes a Beat, so the asker can tell a busy engine from a dead one.
var HeartbeatInterval = 2 * time.Second

// LineOnly is the diagnostic category of a finding that golangci-lint prints as file:line, without a column.
const LineOnly = "vxc:line-only"

const linesTag = ":lines:"

// LinesCategory is the diagnostic category of a finding that golangci-lint shows with the source lines of its line
// range, from the diagnostic's line to line to; lineOnly also drops its column, as LineOnly does.
func LinesCategory(to int, lineOnly bool) string {
	head := "vxc"
	if lineOnly {
		head = LineOnly
	}
	return head + linesTag + strconv.Itoa(to)
}

// ParseCategory reads a diagnostic category: whether the finding drops its column, and the last line of its line range
// when it has one (ok).
func ParseCategory(c string) (lineOnly bool, to int, ok bool) {
	if c == LineOnly {
		return true, 0, false
	}
	rest, lineOnly := strings.CutPrefix(c, LineOnly)
	if !lineOnly {
		rest, _ = strings.CutPrefix(c, "vxc")
	}
	n, found := strings.CutPrefix(rest, linesTag)
	if !found {
		return false, 0, false
	}
	to, err := strconv.Atoi(n)
	if err != nil || to < 0 {
		return false, 0, false
	}
	return lineOnly, to, true
}

// NoGoFilesStatus is the exit status golangci-lint 2.15.0 gives a run with no Go file to analyze.
const NoGoFilesStatus = 5

// NoGoFilesLine is the standard error line golangci-lint 2.15.0 prints for a run with no Go file to analyze.
const NoGoFilesLine = `level=error msg="Running error: context loading failed: no go files to analyze: running ` + "`go mod tidy`" + ` may solve the problem"`

// ExitError is a run error with the exit status golangci-lint gives it: an invalid linters.settings entry, or a package load golangci-lint fails.
type ExitError struct {
	Code int
	Err  error
}

// Error is the message of the settings error.
func (e *ExitError) Error() string { return e.Err.Error() }

// Unwrap returns the settings error itself, without the exit status.
func (e *ExitError) Unwrap() error { return e.Err }

// Host is the typed engine linked into a binary: it runs one request, or serves requests on a socket until idle.
type Host interface {
	Run(ctx context.Context, r Request) (Outcome, error)
	Serve(sock string, idle time.Duration) error
}

// ProjectTier and DepsTier are the folders of the vxc cache that hold the typed results of the linted module and of the
// standard library and module dependencies.
const (
	ProjectTier = "typed"
	DepsTier    = "typed-deps"
)

// Levers lists the engine optimisations -typed-off can switch off for measurement.
var Levers = []string{"critical-path", "cutoff", "export-data", "list-cache", "memory-budget", "prefilter", "printf-scan", "scoped-facts", "shared-imports", "signature-deps", "vendor-deps"}

// CacheRoot returns the vxc cache folder, which holds lint/ and typed/: dir when set, else vxc under the user cache folder.
func CacheRoot(dir string) (string, error) {
	if dir != "" {
		return dir, nil
	}
	base, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("no user cache directory (set -cache-dir or -no-cache): %w", err)
	}
	return filepath.Join(base, "vxc"), nil
}

// BuildVersion identifies this build of vxc for cache keys and daemon sockets: the module, its version, its commit, its
// dependencies, the Go version and the build settings, or the hash of the executable for a modified checkout.
func BuildVersion() string {
	return BuildVersionWith(executableHash)
}

// BuildVersionWith is BuildVersion with exe naming a modified checkout's executable; an empty name falls back to its hash.
func BuildVersionWith(exe func() string) string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return orHash(exe())
	}
	modified, revision := "", ""
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			revision = s.Value
		case "vcs.modified":
			modified = s.Value
		}
	}
	if info.Main.Version == "(devel)" && (revision == "" || modified == "true") {
		return orHash(exe())
	}
	var b strings.Builder
	fmt.Fprint(&b, info.Main.Path, "@", info.Main.Version, "@", revision, ";", info.GoVersion)
	for _, s := range info.Settings {
		if s.Key != "vcs.time" {
			fmt.Fprint(&b, ";", s.Key, "=", s.Value)
		}
	}
	for _, d := range info.Deps {
		fmt.Fprint(&b, ";", d.Path, "@", d.Version)
	}
	return b.String()
}

// Release names the vxc source a binary was built from, the same for every binary of one checkout or tag: the module
// version and commit, with "+modified" for uncommitted changes.
func Release() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	out := info.Main.Version
	for _, s := range info.Settings {
		switch {
		case s.Key == "vcs.revision":
			out += "@" + s.Value
		case s.Key == "vcs.modified" && s.Value == "true":
			out += "+modified"
		}
	}
	return out
}

func orHash(v string) string {
	if v == "" {
		return executableHash()
	}
	return v
}

func executableHash() string {
	exe, err := os.Executable()
	if err != nil {
		return "unknown"
	}
	b, err := os.ReadFile(exe)
	if err != nil {
		return "unknown"
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// RespondContext reads one Request from in, runs it under ctx unless it is a Stop, and writes the Reply to out, beating while it runs.
// It cancels the run's context when a beat cannot be written, which means the asker has gone.
func RespondContext(ctx context.Context, in io.Reader, out io.Writer, run func(context.Context, Request) (Outcome, error)) (stop bool, err error) {
	var r Request
	dec := json.NewDecoder(in)
	if err := dec.Decode(&r); err != nil {
		return false, err
	}
	if r.ExportsLate {
		r.LateExports = lateExports(dec)
	}
	var rep Reply
	switch mine := Release(); {
	case r.Stop:
	case r.Build != "" && mine != "" && r.Build != mine:
		rep.Err = fmt.Sprintf("the typed engine is vxc %s and vxlint is %s; install both from the same release", mine, r.Build)
	default:
		o, err := beating(ctx, out, func(ctx context.Context) (Outcome, error) { return run(ctx, r) })
		if err != nil {
			rep.Err = err.Error()
			if se, ok := errors.AsType[*ExitError](err); ok {
				rep.Code = se.Code
			}
		}
		rep.Outcome = o
	}
	return r.Stop, json.NewEncoder(out).Encode(rep)
}

type exportsMessage struct{ Exports map[string]string }

func lateExports(dec *json.Decoder) func() map[string]string {
	var arrived atomic.Pointer[map[string]string]
	go func() {
		var m exportsMessage
		if dec.Decode(&m) == nil {
			arrived.Store(&m.Exports)
		}
	}()
	return func() map[string]string {
		if m := arrived.Load(); m != nil {
			return *m
		}
		return nil
	}
}

// SendExports writes the export data files a Request with ExportsLate waits for; nil or empty tells the worker there are none.
func SendExports(w io.Writer, files map[string]string) error {
	return json.NewEncoder(w).Encode(exportsMessage{Exports: files})
}

func beating(parent context.Context, out io.Writer, run func(context.Context) (Outcome, error)) (Outcome, error) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	done := make(chan struct{})
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		t := time.NewTicker(HeartbeatInterval)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				if err := json.NewEncoder(out).Encode(Reply{Beat: true}); err != nil {
					cancel()
					return
				}
			}
		}
	}()
	o, err := run(ctx)
	close(done)
	<-stopped
	return o, err
}

// Ask writes r to w and reads the Reply from rd, skipping beats, and returns its outcome or its error.
func Ask(w io.Writer, rd io.Reader, r Request) (Outcome, error) {
	if err := json.NewEncoder(w).Encode(r); err != nil {
		return Outcome{}, err
	}
	dec := json.NewDecoder(rd)
	var rep Reply
	for {
		rep = Reply{}
		if err := dec.Decode(&rep); err != nil {
			return Outcome{}, err
		}
		if !rep.Beat {
			break
		}
	}
	if rep.Err != "" {
		if rep.Code != 0 {
			return Outcome{}, &ExitError{Code: rep.Code, Err: errors.New(rep.Err)}
		}
		return Outcome{}, errors.New(rep.Err)
	}
	return rep.Outcome, nil
}
