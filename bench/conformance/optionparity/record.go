package optionparity

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/tools/txtar"

	"github.com/versatile-sh/vxc/bench/conformance"
	"github.com/versatile-sh/vxc/kit/port"
)

// RecordedFile is the archive member holding golangci-lint's result with the settings; the gate strips the members
// whose name starts with @ before it runs vxlint.
const RecordedFile = "@recorded"

// Module is the module path of every fixture.
const Module = "example.com/m"

// Statuses of a covered point.
const (
	Live    = "live"
	Default = "default"
)

// Status is how the recorder covered a point and the scenario that shows it.
type Status struct {
	Status   string `json:"status"`
	Scenario string `json:"scenario"`
}

// Coverage maps a linter, then a point ID, to its status; a point it does not list is uncovered.
type Coverage map[string]map[string]Status

// Uncovered is a point no probe made live, with why.
type Uncovered struct {
	Linter, Point, Reason string
}

// Recorder runs golangci-lint on each linter's fixtures, once per probe, and writes the live points as scenarios.
type Recorder struct {
	Root     string
	ModCache string
	Dir      string
	Workers  int
	Log      io.Writer
	Env      []string
	Now      port.Clock

	mu    sync.Mutex
	cache map[string]Result
}

type fixture struct {
	units  map[string]map[string]string
	gomod  string
	shared []txtar.File
}

func (f fixture) names() []string {
	names := make([]string, 0, len(f.units))
	for u := range f.units {
		names = append(names, u)
	}
	slices.Sort(names)
	return names
}

func (f fixture) size(unit string) int {
	n := 0
	for _, c := range f.units[unit] {
		n += len(c)
	}
	return n
}

// Record records every point of the linters named, replaces their scenarios under Dir/scenarios and returns their
// coverage and the points left uncovered.
func (r *Recorder) Record(ctx context.Context, inv Inventory, names []string) (Coverage, []Uncovered, error) {
	r.cache = map[string]Result{}
	cov := Coverage{}
	var uncovered []Uncovered
	for _, name := range names {
		l, ok := inv.Find(name)
		if !ok {
			return nil, nil, fmt.Errorf("%s is not in the inventory", name)
		}
		t := Probes[name]
		if len(l.Points) == 0 {
			cov[name] = map[string]Status{}
			continue
		}
		fx, err := r.fixture(name, t)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", name, err)
		}
		fx, err = r.dropBroken(ctx, l, fx)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", name, err)
		}
		fmt.Fprintf(r.Log, "%s: %d fixture packages, %d points\n", name, len(fx.units), len(l.Points))
		dir := filepath.Join(r.Dir, "scenarios", name)
		if err := os.RemoveAll(dir); err != nil {
			return nil, nil, err
		}
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return nil, nil, err
		}
		got, miss, err := r.linter(ctx, l, t, fx)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", name, err)
		}
		cov[name] = got
		uncovered = append(uncovered, miss...)
	}
	miss, err := r.recordDefaults(ctx, inv, names)
	return cov, append(uncovered, miss...), err
}

type outcome struct {
	point   Point
	status  string
	reason  string
	units   []string
	variant map[string]any
	archive *txtar.Archive
}

func (r *Recorder) linter(ctx context.Context, l Linter, t Table, fx fixture) (map[string]Status, []Uncovered, error) {
	pkgs := fx.names()
	results := make([]outcome, len(l.Points))
	errs := make([]error, len(l.Points))
	sem := make(chan struct{}, max(1, r.Workers))
	var wg sync.WaitGroup
	for i, p := range l.Points {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			results[i], errs[i] = r.point(ctx, l, t, fx, pkgs, p)
		}()
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return nil, nil, err
	}
	got := map[string]Status{}
	var miss []Uncovered
	w := writer{dir: filepath.Join(r.Dir, "scenarios"), written: map[string]string{}}
	for _, o := range results {
		if o.status == "" {
			miss = append(miss, Uncovered{Linter: l.Name, Point: o.point.ID, Reason: o.reason})
			fmt.Fprintf(r.Log, "  uncovered %s: %s\n", o.point.ID, o.reason)
			continue
		}
		name, err := w.write(l.Name+"/"+Slug(o.point.ID), o.archive)
		if err != nil {
			return nil, nil, err
		}
		got[o.point.ID] = Status{Status: o.status, Scenario: name}
		fmt.Fprintf(r.Log, "  %s %s -> %s\n", o.status, o.point.ID, name)
	}
	cases, err := r.decoderCases(ctx, l, t, fx, results)
	if err != nil {
		return nil, nil, err
	}
	explicit, err := r.cases(ctx, l, t, fx)
	if err != nil {
		return nil, nil, err
	}
	cases = append(cases, explicit...)
	for _, c := range cases {
		name, err := w.write(c.name, c.archive)
		if err != nil {
			return nil, nil, err
		}
		fmt.Fprintf(r.Log, "  case %s -> %s\n", c.name, name)
	}
	return got, miss, nil
}

type writer struct {
	dir     string
	written map[string]string
}

func (w writer) write(name string, a *txtar.Archive) (string, error) {
	key := fingerprint(a)
	if prev, dup := w.written[key]; dup {
		return prev, nil
	}
	if err := os.WriteFile(filepath.Join(w.dir, filepath.FromSlash(name)+".txtar"), txtar.Format(a), 0o600); err != nil {
		return "", err
	}
	w.written[key] = name
	return name, nil
}

// Slug is the file name of a point's scenario: "[]" becomes "_", "*" becomes "~".
func Slug(id string) string {
	return strings.NewReplacer("[]", "_", "*", "~", "/", "%").Replace(id)
}

func fingerprint(a *txtar.Archive) string {
	h := sha256.New()
	for _, f := range a.Files {
		if member(f.Name) {
			continue
		}
		fmt.Fprintf(h, "%s\n%d\n", f.Name, len(f.Data))
		h.Write(f.Data)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (t Table) isDefault(p Point) bool {
	if _, ok := t.Equivalent[p.ID]; ok {
		return true
	}
	if p.Value == nil {
		return false
	}
	if *p.Value == "" {
		return true
	}
	v, _ := json.Marshal(*p.Value)
	return bytes.Equal(v, p.Default)
}

func (r *Recorder) point(ctx context.Context, l Linter, t Table, fx fixture, pkgs []string, p Point) (outcome, error) {
	probes := t.Probes(p, pkgs)
	all := fx.names()
	extra := t.extra(p)
	ambiguous, weak := false, false
	for _, pr := range probes {
		base, err := r.loose(ctx, l, extra, pr.Base, fx, all)
		if err != nil {
			return outcome{}, err
		}
		variant, err := r.loose(ctx, l, extra, pr.Variant, fx, all)
		if err != nil {
			return outcome{}, err
		}
		units := r.candidates(fx, base, variant)
		if Same(base, variant) {
			if base.Class() != conformance.Errored {
				continue
			}
			units = singly(fx)
		}
		for _, units := range units {
			b, v, amb, err := r.pair(ctx, l, extra, pr, fx, units)
			if err != nil {
				return outcome{}, err
			}
			ambiguous = ambiguous || amb
			if amb || Same(b, v) {
				continue
			}
			without := Without(pr.Variant, p.Path)
			omitted, err := r.observe(ctx, l, extra, without, fx, units)
			if err != nil {
				return outcome{}, err
			}
			if Same(v, omitted) {
				weak = true
				continue
			}
			a, err := archive(l, extra, p, Live, pr.Variant, without, fx, units, v, omitted)
			return outcome{point: p, status: Live, units: units, variant: pr.Variant, archive: a}, err
		}
	}
	if t.isDefault(p) && len(probes) > 0 {
		base, err := r.loose(ctx, l, extra, nil, fx, all)
		if err != nil {
			return outcome{}, err
		}
		for _, units := range withFindings(fx, base) {
			_, v, amb, err := r.pair(ctx, l, extra, Probe{Variant: probes[0].Variant}, fx, units)
			if err != nil {
				return outcome{}, err
			}
			if amb {
				continue
			}
			without := Without(probes[0].Variant, p.Path)
			omitted, err := r.observe(ctx, l, extra, without, fx, units)
			if err != nil {
				return outcome{}, err
			}
			a, err := archive(l, extra, p, Default, probes[0].Variant, without, fx, units, v, omitted)
			return outcome{point: p, status: Default, units: units, variant: probes[0].Variant, archive: a}, err
		}
	}
	switch {
	case ambiguous:
		return outcome{point: p, reason: "golangci-lint's output is not deterministic on every fixture that shows it: two issues on one line, of which uniq-by-line keeps either"}, nil
	case weak:
		return outcome{point: p, reason: "every fixture that shows it prints what golangci-lint prints with the key omitted"}, nil
	case len(probes) == 0:
		return outcome{point: p, reason: "no probe value: add one to Probes"}, nil
	}
	return outcome{point: p, reason: "no fixture changes golangci-lint's output"}, nil
}

var issueHead = regexp.MustCompile(`^([^\s:]+\.go):\d+(:\d+)?: `)

func byUnit(o Result) map[string][]string {
	out := map[string][]string{}
	unit := ""
	for _, l := range o.Lines() {
		if m := issueHead.FindStringSubmatch(l); m != nil {
			unit, _, _ = strings.Cut(m[1], "/")
		} else if m := fileHead.FindStringSubmatch(l); m != nil {
			unit, _, _ = strings.Cut(m[1], "/")
		} else if summaryLine.MatchString(l) || strings.TrimSpace(l) == "</file>" {
			unit = ""
			continue
		}
		if unit != "" {
			out[unit] = append(out[unit], l)
		}
	}
	for f, c := range o.Fmt {
		unit, _, _ := strings.Cut(f, "/")
		out[unit] = append(out[unit], f+"\n"+c)
	}
	return out
}

var fileHead = regexp.MustCompile(`^\s*<file name="([^"]+)">`)

var summaryLine = regexp.MustCompile(`^(\d+ issues?:|\* \S+: \d+)$`)

func (r *Recorder) candidates(fx fixture, base, variant Result) [][]string {
	bu, vu := byUnit(base), byUnit(variant)
	var diff []string
	for _, u := range fx.names() {
		if !slices.Equal(bu[u], vu[u]) {
			diff = append(diff, u)
		}
	}
	slices.SortStableFunc(diff, func(a, b string) int { return fx.size(a) - fx.size(b) })
	var out [][]string
	for i, u := range diff {
		if i == 12 {
			break
		}
		out = append(out, []string{u})
	}
	if len(diff) > 1 {
		out = append(out, diff)
	}
	return append(out, fx.names())
}

func singly(fx fixture) [][]string {
	var out [][]string
	for _, u := range fx.names() {
		out = append(out, []string{u})
	}
	return out
}

func withFindings(fx fixture, base Result) [][]string {
	bu := byUnit(base)
	var units []string
	for _, u := range fx.names() {
		if len(bu[u]) > 0 {
			units = append(units, u)
		}
	}
	slices.SortStableFunc(units, func(a, b string) int { return fx.size(a) - fx.size(b) })
	var out [][]string
	for _, u := range units {
		out = append(out, []string{u})
	}
	return out
}

func (r *Recorder) pair(ctx context.Context, l Linter, extra Extra, pr Probe, fx fixture, units []string) (base, variant Result, ambiguous bool, err error) {
	for _, settings := range []map[string]any{pr.Base, pr.Variant} {
		o, err := r.loose(ctx, l, extra, settings, fx, units)
		if err != nil {
			return base, variant, false, err
		}
		if twoOnALine(o) {
			return base, variant, true, nil
		}
	}
	if base, err = r.observe(ctx, l, extra, pr.Base, fx, units); err != nil {
		return base, variant, false, err
	}
	variant, err = r.observe(ctx, l, extra, pr.Variant, fx, units)
	return base, variant, false, err
}

func (r *Recorder) loose(ctx context.Context, l Linter, extra Extra, settings map[string]any, fx fixture, units []string) (Result, error) {
	fs := files(l, extra, settings, fx, units)
	fs[1].Data = append(fs[1].Data, []byte("  uniq-by-line: false\n")...)
	return r.run(ctx, l, fs)
}

func twoOnALine(o Result) bool {
	seen := map[string]bool{}
	for _, line := range o.Lines() {
		if m := lineHead.FindStringSubmatch(line); m != nil {
			if seen[m[1]] {
				return true
			}
			seen[m[1]] = true
		}
	}
	return false
}

var lineHead = regexp.MustCompile(`^([^\s:]+\.go:\d+)(:\d+)?: `)

func archive(l Linter, extra Extra, p Point, status string, settings, without map[string]any, fx fixture, units []string, o, omitted Result) (*txtar.Archive, error) {
	return caseArchive(l, extra, fmt.Sprintf("%s %s is %s", l.Name, p.ID, status), settings, without, fx, units, o, omitted)
}

func caseArchive(l Linter, extra Extra, summary string, settings, without map[string]any, fx fixture, units []string, o, omitted Result) (*txtar.Archive, error) {
	if err := errors.Join(exact(o), exact(omitted)); err != nil {
		return nil, fmt.Errorf("%s: %w", summary, err)
	}
	category := map[string]string{conformance.Clean: conformance.Success, conformance.Findings: conformance.Finding}[o.Class()]
	if category == "" {
		category = conformance.Edge
	}
	header := fmt.Sprintf("tool: vxlint\npeers: golangci-lint\ncategory: %s\ntags: read-through option-parity %s\nsummary: %s\n", category, l.Name, summary)
	a := &txtar.Archive{Comment: []byte(header)}
	a.Files = append(a.Files, files(l, extra, settings, fx, units)...)
	a.Files = append(a.Files, encode(RecordedFile, o)...)
	a.Files = append(a.Files, txtar.File{Name: BaseConfig, Data: []byte(Config(l, extra, without))})
	a.Files = append(a.Files, encode(BaseFile, omitted)...)
	return a, nil
}

func files(l Linter, extra Extra, settings map[string]any, fx fixture, units []string) []txtar.File {
	gomod := fx.gomod
	if gomod == "" {
		gomod = "module " + Module + "\n\ngo 1.24\n"
	}
	out := []txtar.File{
		{Name: "go.mod", Data: []byte(gomod)},
		{Name: ".golangci.yml", Data: []byte(Config(l, extra, settings))},
	}
	out = append(out, fx.shared...)
	for _, u := range units {
		paths := make([]string, 0, len(fx.units[u]))
		for p := range fx.units[u] {
			paths = append(paths, p)
		}
		slices.Sort(paths)
		for _, p := range paths {
			out = append(out, txtar.File{Name: p, Data: []byte(fx.units[u][p])})
		}
	}
	return out
}

func (r *Recorder) observe(ctx context.Context, l Linter, extra Extra, settings map[string]any, fx fixture, units []string) (Result, error) {
	return r.run(ctx, l, files(l, extra, settings, fx, units))
}

func (r *Recorder) run(ctx context.Context, l Linter, fs []txtar.File) (Result, error) {
	key := fingerprint(&txtar.Archive{Files: fs})
	r.mu.Lock()
	o, ok := r.cache[key]
	r.mu.Unlock()
	if ok {
		return o, nil
	}
	o, err := Golangci(ctx, r.Env, fs, l.Section == "formatters")
	if err != nil {
		return o, err
	}
	r.mu.Lock()
	r.cache[key] = o
	r.mu.Unlock()
	return o, nil
}

// PeerTimeout bounds each golangci-lint command the recorder and -refresh start.
var PeerTimeout = 5 * time.Minute

// Golangci runs golangci-lint on fs in a fresh folder and cache, then with format golangci-lint fmt, keeping its files
// and standard error; a run that crashes, is killed or outlives PeerTimeout is an error.
func Golangci(ctx context.Context, base []string, fs []txtar.File, format bool) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, PeerTimeout)
	defer cancel()
	dir, err := os.MkdirTemp("", "vxc-optionparity-")
	if err != nil {
		return Result{}, err
	}
	defer os.RemoveAll(dir)
	work := filepath.Join(dir, "m")
	if err := Materialise(work, fs); err != nil {
		return Result{}, err
	}
	env := append(conformance.Env(base, &conformance.Scenario{}), "GOLANGCI_LINT_CACHE="+filepath.Join(dir, "cache"))
	var run *exec.Cmd
	if formatsSet(fs) {
		run = exec.CommandContext(ctx, "golangci-lint", "run", "--allow-parallel-runners", "-c", ".golangci.yml", "./...")
	} else {
		run = exec.CommandContext(ctx, "golangci-lint", "run", "--allow-parallel-runners", "-c", ".golangci.yml", "--output.text.path=stdout", "./...")
	}
	run.Dir, run.Env, run.WaitDelay = work, env, time.Second
	o, err := peer(ctx, run)
	if err != nil || !format || o.Class() == conformance.Errored {
		return o, err
	}
	fmtCmd := exec.CommandContext(ctx, "golangci-lint", "fmt", "-c", ".golangci.yml")
	fmtCmd.Dir, fmtCmd.Env, fmtCmd.WaitDelay = work, env, time.Second
	f, err := peer(ctx, fmtCmd)
	if err != nil {
		return o, err
	}
	if f.Exit != 0 {
		return o, fmt.Errorf("golangci-lint fmt exited %d: %s", f.Exit, f.Stderr)
	}
	o.FmtStderr = f.Stderr
	o.Fmt, err = rewritten(work, fs)
	return o, err
}

func formatsSet(fs []txtar.File) bool {
	i := slices.IndexFunc(fs, func(f txtar.File) bool { return f.Name == ".golangci.yml" })
	return i >= 0 && bytes.Contains(fs[i].Data, []byte("\noutput:\n"))
}

func peer(ctx context.Context, cmd *exec.Cmd) (Result, error) {
	o, err := capture(cmd)
	switch {
	case err != nil:
		return o, err
	case ctx.Err() != nil:
		return o, fmt.Errorf("%s did not finish within %s", strings.Join(cmd.Args, " "), PeerTimeout)
	}
	return o, nil
}

func placeholder(out, work string) string {
	out = strings.ReplaceAll(out, work, "<dir>")
	if real, err := filepath.EvalSymlinks(work); err == nil && real != work {
		out = strings.ReplaceAll(out, real, "<dir>")
	}
	return out
}

var logStamp = regexp.MustCompile(`(?m)^\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2} `)

func capture(cmd *exec.Cmd) (Result, error) {
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	o := Result{
		Stdout: placeholder(stdout.String(), cmd.Dir),
		Stderr: placeholder(logStamp.ReplaceAllString(stderr.String(), "0000/00/00 00:00:00 "), cmd.Dir),
	}
	var ee *exec.ExitError
	switch {
	case errors.As(err, &ee) && ee.ExitCode() < 0:
		return o, fmt.Errorf("%s was stopped: %w: %s", cmd.Path, ee, o.Stderr)
	case errors.As(err, &ee):
		o.Exit = ee.ExitCode()
	case err != nil:
		return o, err
	}
	if conformance.Crashed(stdout.Bytes()) || conformance.Crashed(stderr.Bytes()) {
		return o, fmt.Errorf("%s crashed: %s%s", cmd.Path, o.Stdout, o.Stderr)
	}
	return o, nil
}

// Formatted lists the Go files of fs outside the shared _ folders, the ones golangci-lint fmt and vxfmt format.
func Formatted(fs []txtar.File) []txtar.File {
	var out []txtar.File
	for _, f := range fs {
		if member(f.Name) || filepath.Ext(f.Name) != ".go" || strings.HasPrefix(f.Name, "_") {
			continue
		}
		out = append(out, f)
	}
	return out
}

func rewritten(dir string, fs []txtar.File) (map[string]string, error) {
	var out map[string]string
	for _, f := range Formatted(fs) {
		b, err := os.ReadFile(filepath.Clean(filepath.Join(dir, filepath.FromSlash(f.Name))))
		if err != nil {
			return nil, err
		}
		if !bytes.Equal(b, f.Data) {
			if out == nil {
				out = map[string]string{}
			}
			out[f.Name] = string(b)
		}
	}
	return out, nil
}

// Materialise writes the archive files under dir, leaving out the members whose name starts with @.
func Materialise(dir string, fs []txtar.File) error {
	for _, f := range fs {
		if member(f.Name) {
			continue
		}
		path := filepath.Join(dir, filepath.FromSlash(f.Name))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			return err
		}
		if err := os.WriteFile(path, f.Data, 0o600); err != nil {
			return err
		}
	}
	return nil
}

func (r *Recorder) dropBroken(ctx context.Context, l Linter, fx fixture) (fixture, error) {
	for {
		o, err := r.observe(ctx, l, Extra{}, nil, fx, fx.names())
		if err != nil {
			return fx, err
		}
		if o.Class() == conformance.Errored {
			return fx, fmt.Errorf("golangci-lint failed on the fixtures: %s", o.Stderr)
		}
		lines := o.Lines()
		if !slices.ContainsFunc(lines, func(line string) bool { return strings.HasSuffix(line, "(typecheck)") }) {
			return fx, nil
		}
		for _, line := range lines {
			if m := issueHead.FindStringSubmatch(line); m != nil {
				unit, _, _ := strings.Cut(m[1], "/")
				if _, ok := fx.units[unit]; ok {
					fmt.Fprintf(r.Log, "%s: fixture package %s does not type-check offline, left out\n", l.Name, unit)
					delete(fx.units, unit)
				}
			}
		}
	}
}

func (f fixture) with(path string) fixture {
	out := fixture{units: maps.Clone(f.units), gomod: f.gomod, shared: f.shared}
	a, err := txtar.ParseFile(path)
	if err != nil {
		return out
	}
	for _, file := range a.Files {
		if unit, rel, ok := strings.Cut(file.Name, "/"); ok {
			if out.units["x-"+unit] == nil {
				out.units["x-"+unit] = map[string]string{}
			}
			out.units["x-"+unit]["x-"+unit+"/"+rel] = string(file.Data)
		}
	}
	return out
}

func (r *Recorder) fixture(name string, t Table) (fixture, error) {
	fx := fixture{units: map[string]map[string]string{}}
	add := func(unit, rel, content string) {
		if fx.units[unit] == nil {
			fx.units[unit] = map[string]string{}
		}
		fx.units[unit][unit+"/"+rel] = content
	}
	if t.Upstream != "" {
		dir := filepath.Join(r.ModCache, filepath.FromSlash(SchemaModule), "pkg", "golinters", t.Upstream, "testdata")
		ents, err := os.ReadDir(dir)
		if err != nil && !os.IsNotExist(err) {
			return fx, err
		}
		for _, e := range ents {
			n := e.Name()
			if e.IsDir() || filepath.Ext(n) != ".go" || strings.Contains(n, "_cgo") || !strings.Contains(n, t.Match) {
				continue
			}
			b, err := os.ReadFile(filepath.Clean(filepath.Join(dir, n)))
			if err != nil {
				return fx, err
			}
			add("up-"+strings.TrimSuffix(n, ".go"), n, string(b))
		}
	}
	for _, rel := range t.Repo {
		root, err := os.OpenRoot(filepath.Join(r.Root, filepath.FromSlash(rel)))
		if err != nil {
			return fx, err
		}
		err = fs.WalkDir(root.FS(), ".", func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || filepath.Ext(path) != ".go" {
				return err
			}
			b, err := root.ReadFile(path)
			if err != nil {
				return err
			}
			add("repo-"+strings.ReplaceAll(filepath.ToSlash(filepath.Dir(path)), "/", "-"), filepath.Base(path), string(b))
			return nil
		})
		if err := errors.Join(err, root.Close()); err != nil {
			return fx, err
		}
	}
	extra := filepath.Join(r.Dir, "testdata", "extra", name+".txtar")
	if a, err := txtar.ParseFile(extra); err == nil {
		for _, f := range a.Files {
			switch {
			case f.Name == "go.mod":
				fx.gomod = string(f.Data)
				continue
			case strings.HasPrefix(f.Name, "_"):
				fx.shared = append(fx.shared, f)
				continue
			}
			unit, rel, ok := strings.Cut(f.Name, "/")
			if !ok {
				return fx, fmt.Errorf("%s: %s is not in a package folder", extra, f.Name)
			}
			add("x-"+unit, rel, string(f.Data))
		}
	} else if !os.IsNotExist(err) {
		return fx, err
	}
	return fx, nil
}

// Refresh reruns golangci-lint on every recording (of only, when set) and, once every run succeeds unchanged but for
// stderr with no new error line, replaces each file whole with the new stderr; otherwise it writes nothing.
func (r *Recorder) Refresh(ctx context.Context, inv Inventory, only []string) error {
	return r.rewrite(inv, only, func(l Linter, path string) ([]byte, error) {
		return r.refresh(ctx, l, path)
	})
}

func (r *Recorder) rewrite(inv Inventory, only []string, update func(Linter, string) ([]byte, error)) error {
	root := filepath.Join(r.Dir, "scenarios")
	var paths []string
	var linters []Linter
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".txtar" {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		name, _, _ := strings.Cut(filepath.ToSlash(rel), "/")
		if len(only) > 0 && !slices.Contains(only, name) {
			return nil
		}
		l, ok := inv.Find(name)
		if !ok {
			return fmt.Errorf("%s: %s is not in the inventory", path, name)
		}
		paths, linters = append(paths, path), append(linters, l)
		return nil
	})
	if err != nil {
		return err
	}
	errs := make([]error, len(paths))
	staged := make([][]byte, len(paths))
	sem := make(chan struct{}, max(1, r.Workers))
	var wg sync.WaitGroup
	for i, path := range paths {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			staged[i], errs[i] = update(linters[i], path)
		}()
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("no recording rewritten: %w", err)
	}
	for i, path := range paths {
		if staged[i] == nil {
			continue
		}
		if err := replace(path, staged[i]); err != nil {
			errs[i] = err
			continue
		}
		fmt.Fprintf(r.Log, "refreshed %s\n", path)
	}
	return errors.Join(errs...)
}

func replace(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	_, err = tmp.Write(data)
	if err = errors.Join(err, tmp.Chmod(0o600), tmp.Close()); err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
	}
	return err
}

var errorLine = regexp.MustCompile(`(?m)^.*(level=error|level=fatal|panic|fatal error).*$`)

func (r *Recorder) refresh(ctx context.Context, l Linter, path string) ([]byte, error) {
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil, err
	}
	a := txtar.Parse(raw)
	var files []txtar.File
	var base []byte
	for _, f := range a.Files {
		switch {
		case f.Name == BaseConfig:
			base = f.Data
		case !member(f.Name):
			files = append(files, f)
		}
	}
	if base == nil {
		return nil, fmt.Errorf("%s: no %s member", path, BaseConfig)
	}
	out := slices.Clone(files)
	for _, side := range []struct {
		name   string
		config []byte
	}{{RecordedFile, nil}, {BaseFile, base}, {DefaultsFile, nil}} {
		want, found, err := decode(side.name, a.Files)
		if !found && side.name == DefaultsFile {
			continue
		}
		if err != nil || !found {
			return nil, fmt.Errorf("%s: no %s member or a malformed one: %w", path, side.name, err)
		}
		fs := slices.Clone(files)
		if side.config != nil {
			i := slices.IndexFunc(fs, func(f txtar.File) bool { return f.Name == ".golangci.yml" })
			if i < 0 {
				return nil, fmt.Errorf("%s: no .golangci.yml member", path)
			}
			fs[i].Data = side.config
		}
		var got Result
		if side.name == DefaultsFile {
			got, err = r.defaults(ctx, l, a.Files)
		} else {
			got, err = Golangci(ctx, r.Env, fs, l.Section == "formatters")
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %s: %w", path, side.name, err)
		}
		if err := exact(got); err != nil {
			return nil, fmt.Errorf("%s: %s: %w", path, side.name, err)
		}
		for _, pair := range [][2]string{{want.Stderr, got.Stderr}, {want.FmtStderr, got.FmtStderr}} {
			for _, line := range errorLine.FindAllString(pair[1], -1) {
				if !slices.Contains(strings.Split(pair[0], "\n"), line) {
					return nil, fmt.Errorf("%s: %s: golangci-lint now prints an error line the recording does not hold: %s", path, side.name, line)
				}
			}
		}
		want.Stderr, want.FmtStderr = got.Stderr, got.FmtStderr
		if !Same(want, got) {
			return nil, fmt.Errorf("%s: golangci-lint now prints other output for %s: %s", path, side.name, Diff(want, got))
		}
		if side.config != nil {
			out = append(out, txtar.File{Name: BaseConfig, Data: base})
		}
		out = append(out, encode(side.name, got)...)
	}
	a.Files = out
	if b := txtar.Format(a); !bytes.Equal(b, raw) {
		return b, nil
	}
	return nil, nil
}
