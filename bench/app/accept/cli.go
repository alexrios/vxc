package accept

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/versatile-sh/vxc/kit/port"
)

const usage = `usage:
  vxaccept side [-root dir] <owner/name>          one side, chosen by ACCEPT_SIDE=golangci|vxc-readthrough|vxc-migrate
                                                  (vxc is vxc-migrate); writes ACCEPT_OUT
                                                  (default $ACCEPT_CACHE/out/<owner>__<name>/<side>.json)
  vxaccept inputs [-root dir] <owner/name>        print the inputs for ACCEPT_SIDE as JSON without running the side
  vxaccept one [-root dir] [-reuse] <owner/name>  the three sides and the two comparisons
                                                  ($ACCEPT_CACHE/out/<owner>__<name>/comparison-<side>.json)
  vxaccept all [-root dir] [-reuse|-replay] [-date d] [-only a,b]
                                                  every repository of accept/repos.jsonl; writes accept/results/<date>/
  vxaccept compare [-root dir] <golangci.json> <vxc.json>
                                                  the comparison of two side outputs, on stdout

ACCEPT_CACHE defaults to the user cache directory's vxc-accept; -reuse reads a side output left by an earlier run
when the digest of its inputs (repository, commit, dir, config path and bytes, side, vxaccept binary, tool hashes,
the whole env of each step, which the harness builds from an allowlist, and the go env, go, go.env, compile and
delegated golangci-lint each step resolves) equals the digest of the current ones, and never when an input cannot be
identified or resolves outside the pinned tree; -reuse-failed also replays a failed output of the same inputs instead
of running it again. -replay assembles the run from the side outputs already in the cache, as they are, failed ones
included: it never resolves inputs or runs a tool, and stops on a missing output or one of another repository, commit
or side; it excludes -reuse and -reuse-failed.`

var errUsage = errors.New("wrong arguments")

// Env is what the composition root hands the harness: the environment, the clock and the output streams.
type Env struct {
	Getenv func(string) string
	Now    port.Clock
	Out    io.Writer
	Err    io.Writer
	// Executable is the running vxaccept, whose sha256 is part of every input digest; empty means os.Executable.
	Executable string
}

// Main runs vxaccept with args and returns the exit status: 0 when every compared repository is identical or known, 1 when
// one differs, 2 on a usage or run error.
func Main(ctx context.Context, args []string, e Env) int {
	if len(args) == 0 {
		fmt.Fprintln(e.Err, usage)
		return 2
	}
	fs := flag.NewFlagSet("vxaccept "+args[0], flag.ContinueOnError)
	fs.SetOutput(e.Err)
	root := fs.String("root", ".", "the vxc checkout")
	var reuse, reuseFailed, replay bool
	var date, only string
	if args[0] != "inputs" {
		fs.BoolVar(&reuse, "reuse", false, "reuse side outputs of an earlier run that match the current commits")
		fs.StringVar(&date, "date", "", "results folder name (default: today, UTC)")
		fs.StringVar(&only, "only", "", "comma-separated repositories to run (default: all)")
		fs.BoolVar(&reuseFailed, "reuse-failed", false, "with -reuse, replay a failed side output of the same inputs instead of running it again")
		fs.BoolVar(&replay, "replay", false, "assemble the run from the side outputs in the cache, as they are; never run a tool, fail on a missing output")
	}
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	h, err := newHarness(*root, e)
	if err != nil {
		fmt.Fprintln(e.Err, "vxaccept:", err)
		return 2
	}
	if replay && (reuse || reuseFailed) {
		fmt.Fprintln(e.Err, "vxaccept: -replay excludes -reuse and -reuse-failed")
		return 2
	}
	h.reuseFailed, h.replay = reuseFailed, replay
	out := redactor{h, e.Out}
	var code int
	switch args[0] {
	case "side":
		code, err = h.cmdSide(ctx, fs.Args())
	case "inputs":
		err = h.cmdInputs(ctx, fs.Args(), e.Out)
	case "one":
		code, err = h.cmdOne(ctx, fs.Args(), reuse, out)
	case "all":
		if date == "" {
			date = e.Now().UTC().Format("2006-01-02")
		}
		code, err = h.cmdAll(ctx, date, only, reuse, out)
	case "compare":
		code, err = h.cmdCompare(fs.Args(), out)
	default:
		err = errUsage
	}
	if errors.Is(err, errUsage) {
		fmt.Fprintln(e.Err, usage)
		return 2
	}
	if err != nil {
		fmt.Fprintln(h.log, "vxaccept:", err)
		return 2
	}
	return code
}

func newHarness(root string, e Env) (*harness, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(filepath.Join(abs, "accept", "repos.jsonl")); err != nil {
		return nil, fmt.Errorf("%s is not a vxc checkout with accept/repos.jsonl: %w", abs, err)
	}
	cache := e.Getenv("ACCEPT_CACHE")
	if cache == "" {
		base, err := os.UserCacheDir()
		if err != nil {
			return nil, err
		}
		cache = filepath.Join(base, "vxc-accept")
	}
	if cache, err = filepath.Abs(cache); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(cache, "tmp"), 0o750); err != nil {
		return nil, err
	}
	if cache, err = filepath.EvalSymlinks(cache); err != nil {
		return nil, err
	}
	home, _ := os.UserHomeDir()
	self := e.Executable
	if self == "" {
		self, _ = os.Executable()
	}
	sum, _ := fileSHA(self)
	salt, err := loadSalt(cache)
	if err != nil {
		return nil, err
	}
	h := &harness{root: abs, cache: cache, home: home, now: e.Now, getenv: e.Getenv, selfSHA: sum, salt: salt}
	h.log = redactor{h, e.Err}
	return h, nil
}

func (h *harness) repos() ([]Repo, error) {
	return readJSONL[Repo](filepath.Join(h.root, "accept", "repos.jsonl"))
}

func (h *harness) causeRules() ([]CauseRule, error) {
	return readJSONL[CauseRule](filepath.Join(h.root, "accept", "causes.jsonl"))
}

func (h *harness) knownDiffs() ([]Known, error) {
	return readJSONL[Known](filepath.Join(h.root, "accept", "known-differences.jsonl"))
}

func (h *harness) outPath(repo, side string) string {
	return filepath.Join(h.cache, "out", slug(repo), side+".json")
}

func (h *harness) writeJSON(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	b, err := h.marshalJSON(v)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}

func (h *harness) marshalJSON(v any) ([]byte, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}
	return []byte(h.redact(string(b)) + "\n"), nil
}

func readSide(path string) (Side, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Side{}, err
	}
	var s Side
	if err := json.Unmarshal(b, &s); err != nil {
		return Side{}, fmt.Errorf("%s: %w", path, err)
	}
	if s.Schema != sideSchema {
		return Side{}, fmt.Errorf("%s: schema %q, want %s", path, s.Schema, sideSchema)
	}
	return s, nil
}

func (h *harness) sideRepo(args []string) (Repo, error) {
	if len(args) != 1 {
		return Repo{}, errUsage
	}
	repos, err := h.repos()
	if err != nil {
		return Repo{}, err
	}
	return findRepo(repos, args[0])
}

func (h *harness) cmdInputs(ctx context.Context, args []string, out io.Writer) error {
	r, err := h.sideRepo(args)
	if err != nil {
		return err
	}
	p, err := h.plan(ctx, h.getenv("ACCEPT_SIDE"), r)
	if err != nil {
		return err
	}
	b, err := h.marshalJSON(p.in)
	if err != nil {
		return err
	}
	_, err = out.Write(b)
	return err
}

func (h *harness) cmdSide(ctx context.Context, args []string) (int, error) {
	r, err := h.sideRepo(args)
	if err != nil {
		return 2, err
	}
	name := h.getenv("ACCEPT_SIDE")
	s, err := h.side(ctx, name, r)
	if err != nil {
		return 2, err
	}
	out := h.getenv("ACCEPT_OUT")
	if out == "" {
		out = h.outPath(r.Repo, s.Side)
	}
	if err := h.writeJSON(out, s); err != nil {
		return 2, err
	}
	fmt.Fprintf(h.log, "vxaccept: %s %s: lint exit %d, %d findings, %d files to format; wrote %s\n", s.Side, r.Repo, s.Lint.Exit, len(s.Lint.Findings), len(s.Fmt.Changed), out)
	if f := Failures(s); len(f) > 0 {
		fmt.Fprintf(h.log, "vxaccept: %s %s failed: %s\n", s.Side, r.Repo, strings.Join(f, "; "))
		return 1, nil
	}
	return 0, nil
}

func (h *harness) cachedSide(ctx context.Context, name string, r Repo, reuse bool) (Side, error) {
	path := h.outPath(r.Repo, name)
	if h.replay {
		return replaySide(path, name, r)
	}
	if reuse {
		want, err := h.plan(ctx, name, r)
		if err != nil {
			return Side{}, err
		}
		if want.in.Digest == "" {
			fmt.Fprintf(h.log, "vxaccept: %s: %s inputs not identified, not reused: %s\n", r.Repo, name, strings.Join(want.in.Unidentified, "; "))
		} else if s, err := readSide(path); err == nil && reusable(s, want.in, h.reuseFailed) {
			if f := Failures(s); len(f) > 0 {
				fmt.Fprintf(h.log, "vxaccept: %s: replaying the failed %s result of the same inputs (-reuse-failed): %s\n", r.Repo, name, strings.Join(f, "; "))
			}
			return s, nil
		}
	}
	fmt.Fprintf(h.log, "vxaccept: %s: running %s\n", r.Repo, name)
	s, err := h.side(ctx, name, r)
	if err != nil {
		return s, err
	}
	return s, h.writeJSON(path, s)
}

func replaySide(path, name string, r Repo) (Side, error) {
	s, err := readSide(path)
	if errors.Is(err, os.ErrNotExist) {
		return Side{}, fmt.Errorf("-replay: no %s output at %s", name, path)
	}
	if err != nil {
		return Side{}, fmt.Errorf("-replay: %w", err)
	}
	if s.Side != name || s.Repo != r.Repo || s.Commit != r.Commit {
		return Side{}, fmt.Errorf("-replay: %s holds %s of %s at %s, want %s of %s at %s", path, s.Side, s.Repo, s.Commit, name, r.Repo, r.Commit)
	}
	return s, nil
}

func reusable(s Side, want Inputs, replayFailed bool) bool {
	if s.Inputs.Digest == "" || s.Inputs.Digest != want.Digest {
		return false
	}
	return replayFailed || len(Failures(s)) == 0
}

const reposEnvSource = " (accept/repos.jsonl)"

func envOverrides(r Repo) []string {
	var out []string
	for _, k := range slices.Sorted(maps.Keys(r.Env)) {
		out = append(out, "env "+k+"="+r.Env[k]+reposEnvSource)
	}
	return out
}

type outcome struct {
	repo  Repo
	base  Side
	sides map[string]Side
	cmps  []Comparison
}

func (h *harness) compareRepo(ctx context.Context, r Repo, known []Known, causes []CauseRule, reuse bool) (outcome, error) {
	base, err := h.cachedSide(ctx, SideGolangci, r, reuse)
	if err != nil {
		return outcome{}, fmt.Errorf("%s %s: %w", r.Repo, SideGolangci, err)
	}
	o := outcome{repo: r, base: base, sides: map[string]Side{}}
	for _, name := range ChangeSides {
		change, err := h.cachedSide(ctx, name, r, reuse)
		if err != nil {
			return outcome{}, fmt.Errorf("%s %s: %w", r.Repo, name, err)
		}
		c, err := Compare(base, change, known)
		if err != nil {
			return outcome{}, err
		}
		if c, err = Accept(c, causes, r.ConfigV); err != nil {
			return outcome{}, err
		}
		if err := h.writeJSON(filepath.Join(h.cache, "out", slug(r.Repo), "comparison-"+name+".json"), c); err != nil {
			return outcome{}, err
		}
		o.sides[name] = change
		o.cmps = append(o.cmps, c)
	}
	return o, nil
}

func line(c Comparison) string {
	return fmt.Sprintf("%s %s %s: %d matched, golangci-lint %d, vxlint %d; %s", c.Repo, c.Path, c.Verdict, c.Matched, c.Base.Findings, c.Change.Findings, classList(c.Classes))
}

func (h *harness) cmdOne(ctx context.Context, args []string, reuse bool, out io.Writer) (int, error) {
	if len(args) != 1 {
		return 2, errUsage
	}
	repos, err := h.repos()
	if err != nil {
		return 2, err
	}
	known, err := h.knownDiffs()
	if err != nil {
		return 2, err
	}
	r, err := findRepo(repos, args[0])
	if err != nil {
		return 2, err
	}
	if r.Exclude != "" {
		return 2, fmt.Errorf("%s is excluded: %s", r.Repo, r.Exclude)
	}
	causes, err := h.causeRules()
	if err != nil {
		return 2, err
	}
	o, err := h.compareRepo(ctx, r, known, causes, reuse)
	if err != nil {
		return 2, err
	}
	code := 0
	for _, c := range o.cmps {
		fmt.Fprintln(out, line(c))
		code = max(code, verdictCode(c.Verdict))
	}
	return code, nil
}

func verdictCode(v string) int {
	if v == verdictIdentical || v == verdictKnown {
		return 0
	}
	return 1
}

func (h *harness) cmdAll(ctx context.Context, date, only string, reuse bool, out io.Writer) (int, error) {
	repos, err := h.repos()
	if err != nil {
		return 2, err
	}
	known, err := h.knownDiffs()
	if err != nil {
		return 2, err
	}
	sel := map[string]bool{}
	for _, s := range strings.Split(only, ",") {
		if s != "" {
			sel[strings.ToLower(s)] = true
		}
	}
	causes, err := h.causeRules()
	if err != nil {
		return 2, err
	}
	var results []RepoResult
	var cmps []Comparison
	configs := map[string]string{}
	excluded := []Excluded{}
	var tools []Tool
	goVersion := ""
	code := 0
	for _, r := range repos {
		if len(sel) > 0 && !sel[strings.ToLower(r.Repo)] {
			continue
		}
		if r.Exclude != "" {
			excluded = append(excluded, Excluded{Repo: r.Repo, Stars: r.Stars, Commit: r.Commit, Reason: r.Exclude})
			continue
		}
		o, err := h.compareRepo(ctx, r, known, causes, reuse)
		if err != nil {
			return 2, err
		}
		for _, c := range o.cmps {
			fmt.Fprintln(out, line(c))
			results = append(results, repoResult(r, o.base, o.sides[c.Path], c))
			cmps = append(cmps, c)
			configs[c.Repo] = r.ConfigV
			code = max(code, verdictCode(c.Verdict))
		}
		if tools == nil {
			tools = append(append([]Tool{}, o.base.Tools...), o.sides[SideMigrate].Tools...)
			goVersion = o.base.GoVersion
		}
	}
	cmdline := "mise run accept"
	if only != "" {
		cmdline += " -- -only " + only
	}
	s := summarize(date, cmdline, tools, goVersion, results)
	s.Excluded = excluded
	ranked, breakdowns, err := Causes(causes, cmps, configs)
	if err != nil {
		return 2, err
	}
	s.Causes = ranked
	for i := range s.Repos {
		s.Repos[i].Breakdown = breakdowns[breakdownKey(s.Repos[i].Repo, s.Repos[i].Path)]
	}
	dir := filepath.Join(h.root, "accept", "results", date)
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return 2, err
	}
	var md bytes.Buffer
	if err := WriteReport(&md, s); err != nil {
		return 2, err
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return 2, err
	}
	if err := os.WriteFile(filepath.Join(dir, "summary.json"), []byte(h.public(string(b))+"\n"), 0o600); err != nil {
		return 2, err
	}
	if err := os.WriteFile(filepath.Join(dir, "report.md"), []byte(h.public(md.String())), 0o600); err != nil {
		return 2, err
	}
	fmt.Fprintf(h.log, "vxaccept: wrote %s\n", h.public(dir))
	return code, nil
}

func (h *harness) cmdCompare(args []string, out io.Writer) (int, error) {
	if len(args) != 2 {
		return 2, errUsage
	}
	known, err := h.knownDiffs()
	if err != nil {
		return 2, err
	}
	base, err := readSide(args[0])
	if err != nil {
		return 2, err
	}
	change, err := readSide(args[1])
	if err != nil {
		return 2, err
	}
	c, err := Compare(base, change, known)
	if err != nil {
		return 2, err
	}
	repos, err := h.repos()
	if err != nil {
		return 2, err
	}
	r, err := findRepo(repos, base.Repo)
	if err != nil {
		return 2, err
	}
	causes, err := h.causeRules()
	if err != nil {
		return 2, err
	}
	if c, err = Accept(c, causes, r.ConfigV); err != nil {
		return 2, err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return 2, err
	}
	_, err = out.Write(append(b, '\n'))
	return verdictCode(c.Verdict), err
}
