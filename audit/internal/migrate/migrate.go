// Package migrate turns the configuration and CI lines of a peer mutation-testing tool into this tool's own config and command line, and lists every setting it cannot carry over.
package migrate

import (
	"bytes"
	"errors"
	"fmt"
	"github.com/versatile-sh/vxc/audit/internal/hostenv"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/policy"
)

// Options selects what Run reads and what it writes.
type Options struct {
	Root   string
	From   string
	Config string
	DryRun bool
	CI     bool
	Home   string
	Env    []string
	Host   hostenv.Env
}

// CIChange is one CI line holding a peer command and the line that replaces it.
type CIChange struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Before  string `json:"before"`
	After   string `json:"after"`
	Applied bool   `json:"applied"`
}

// Result is everything a migration found, decided and wrote.
type Result struct {
	Tool       string     `json:"tool"`
	Peers      []string   `json:"peers"`
	Sources    []string   `json:"sources"`
	ConfigPath string     `json:"config_path"`
	Config     string     `json:"config"`
	Written    bool       `json:"written"`
	Commands   []string   `json:"commands"`
	Mappings   []Mapping  `json:"mappings"`
	CI         []CIChange `json:"ci"`
	Diff       string     `json:"diff,omitempty"`
	Notes      []string   `json:"notes"`
	Gaps       []Gap      `json:"gaps"`
}

type peerRun struct {
	peer  *peer
	files []string
	hits  []ciHit
	env   []setting
}

// Run detects the peer tools under opts.Root, writes the config unless DryRun and rewrites CI lines when CI is set.
func Run(opts Options) (Result, error) {
	root, err := filepath.Abs(opts.Root)
	if err != nil {
		return Result{}, fmt.Errorf("migrate: %w", err)
	}
	selected, err := selectPeers(opts.From)
	if err != nil {
		return Result{}, err
	}
	ci, err := ciFiles(root)
	if err != nil {
		return Result{}, err
	}
	res := Result{Tool: Tool, Peers: []string{}, Sources: []string{}, Commands: []string{}, Notes: []string{}}
	cfgPath := opts.Config
	if cfgPath == "" {
		cfgPath = policy.FileNameYAML
	}
	res.ConfigPath = filepath.ToSlash(cfgPath)
	var runs []*peerRun
	for _, p := range selected {
		if run := detect(p, root, opts, ci); run != nil {
			runs = append(runs, run)
		}
	}
	if len(runs) == 0 {
		return res, errors.New("migrate: no peer configuration, CI line or environment variable found")
	}
	merged := &plan{}
	var changes []CIChange
	for _, run := range runs {
		out, err := migratePeer(run, root, ci, &res, opts)
		if err != nil {
			return res, err
		}
		mergePolicy(merged, out.base)
		for _, lp := range out.lines {
			merged.ignore = append(merged.ignore, lp.ignore...)
		}
		changes = append(changes, out.changes(cfgPath, run, ci, &res)...)
	}
	if err := writeConfig(&res, root, cfgPath, merged, opts.DryRun); err != nil {
		return res, err
	}
	return res, applyChanges(&res, root, ci, changes, opts)
}

func selectPeers(from string) ([]*peer, error) {
	switch from {
	case "", "auto":
		return peers, nil
	}
	p := peerByName(from)
	if p == nil {
		return nil, fmt.Errorf("migrate: -from %q: want gremlins, go-mutesting, gorgon or auto", from)
	}
	return []*peer{p}, nil
}

func detect(p *peer, root string, opts Options, ci []ciFile) *peerRun {
	run := &peerRun{peer: p, files: p.files(root, opts.Home)}
	for _, f := range ci {
		run.hits = append(run.hits, f.hits(p)...)
		if p == gremlinsPeer {
			run.env = append(run.env, f.envSettings()...)
		}
	}
	run.env = append(run.env, p.fromEnv(envOf(opts.Env, opts.Host))...)
	if len(run.files) == 0 && len(run.hits) == 0 && len(run.env) == 0 {
		return nil
	}
	return run
}

func envOf(env []string, host hostenv.Env) []string {
	if env != nil {
		return env
	}
	return host.List()
}

type peerOutcome struct {
	base  *plan
	lines []*plan
	hits  []ciHit
}

func migratePeer(run *peerRun, root string, ci []ciFile, res *Result, opts Options) (peerOutcome, error) {
	p := run.peer
	res.Peers = append(res.Peers, p.name)
	var base []setting
	for _, f := range run.files {
		rel := displayPath(root, opts.Home, f)
		sets, err := readSettings(p, root, f, rel)
		if err != nil {
			return peerOutcome{}, fmt.Errorf("migrate: %w", err)
		}
		res.Sources = append(res.Sources, p.name+": "+rel)
		base = append(base, sets...)
	}
	base = append(base, run.env...)
	for _, s := range run.env {
		res.Sources = append(res.Sources, p.name+": "+s.source)
	}
	base = lastWins(base)
	var lines [][]setting
	var kept []ciHit
	for _, h := range run.hits {
		sets, ok, err := lineSettings(run, root, h, res)
		if err != nil {
			return peerOutcome{}, err
		}
		if !ok {
			continue
		}
		lines = append(lines, sets)
		kept = append(kept, h)
	}
	tr := translate(p, base, lines)
	res.Mappings = append(res.Mappings, tr.mappings...)
	for _, f := range ci {
		res.Mappings = append(res.Mappings, filterPeer(f.actions(), p.name)...)
		res.Notes = append(res.Notes, f.installs()...)
	}
	return peerOutcome{base: tr.base, lines: tr.lines, hits: kept}, nil
}

func filterPeer(ms []Mapping, name string) []Mapping {
	var out []Mapping
	for _, m := range ms {
		if m.Peer == name {
			out = append(out, m)
		}
	}
	return out
}

func lineSettings(run *peerRun, root string, h ciHit, res *Result) ([]setting, bool, error) {
	src := fmt.Sprintf("%s:%d", h.file, h.line)
	sets, isRun := run.peer.parseArgs(h.inv.args, src)
	if !isRun {
		res.Notes = append(res.Notes, src+" is not a test run; left as is")
		return nil, false, nil
	}
	res.Sources = append(res.Sources, run.peer.name+": "+src)
	var out []setting
	for _, s := range sets {
		if s.key == run.peer.configFlag {
			cfg, err := readSettings(run.peer, root, s.first(), s.first())
			if err != nil {
				return nil, false, fmt.Errorf("migrate: %s: %w", src, err)
			}
			out = append(out, cfg...)
		}
	}
	return append(out, sets...), true, nil
}

func lastWins(sets []setting) []setting {
	last := map[string]int{}
	for i, s := range sets {
		last[s.key] = i
	}
	var out []setting
	for i, s := range sets {
		if last[s.key] == i || s.key == "arg" {
			out = append(out, s)
		}
	}
	return out
}

func mergePolicy(dst, src *plan) {
	if src.minScore != nil && (dst.minScore == nil || *src.minScore > *dst.minScore) {
		v := *src.minScore
		dst.minScore = &v
	}
	if src.maxSurvived != nil && (dst.maxSurvived == nil || *src.maxSurvived < *dst.maxSurvived) {
		v := *src.maxSurvived
		dst.maxSurvived = &v
	}
	dst.ignore = append(dst.ignore, src.ignore...)
}

func dedupe(ms []Mapping) []Mapping {
	seen := map[string]bool{}
	out := make([]Mapping, 0, len(ms))
	for _, m := range ms {
		id := strings.Join([]string{m.Peer, m.Setting, m.Ours, string(m.Status), m.Reason}, "\x00")
		if !seen[id] {
			seen[id] = true
			out = append(out, m)
		}
	}
	return out
}

func writeConfig(res *Result, root, cfgPath string, merged *plan, dryRun bool) error {
	full := cfgPath
	if !filepath.IsAbs(full) {
		full = filepath.Join(root, cfgPath)
	}
	old, err := os.ReadFile(full)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("migrate: read %s: %w", cfgPath, err)
	}
	dedupeIgnore(merged)
	var body []byte
	if policy.IsYAML(cfgPath) {
		body, err = merged.policyYAML(old)
	} else {
		body, err = merged.policyJSON(old)
	}
	if err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	if string(body) == "{}\n" || len(bytes.TrimSpace(body)) == 0 {
		res.Notes = append(res.Notes, "no gate or ignore setting to carry over; no config file written")
		return nil
	}
	res.Config = string(body)
	if dryRun {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	if err := os.WriteFile(full, body, 0o644); err != nil {
		return fmt.Errorf("migrate: write %s: %w", cfgPath, err)
	}
	res.Written = true
	return nil
}

func dedupeIgnore(p *plan) {
	seen := map[string]bool{}
	out := p.ignore[:0:0]
	for _, w := range p.ignore {
		if id := fmt.Sprintf("%+v", w); !seen[id] {
			seen[id] = true
			out = append(out, w)
		}
	}
	p.ignore = out
}

func (o peerOutcome) changes(cfgPath string, run *peerRun, ci []ciFile, res *Result) []CIChange {
	if len(o.hits) == 0 {
		base := o.base.clone()
		if len(base.patterns) == 0 {
			base.patterns = []string{"./..."}
		}
		res.Commands = append(res.Commands, base.command(cfgPath))
		return nil
	}
	var out []CIChange
	for i, h := range o.hits {
		lp := o.lines[i]
		if len(lp.patterns) == 0 {
			lp.patterns = []string{"./..."}
		}
		cmd := lp.command(cfgPath)
		res.Commands = append(res.Commands, cmd)
		if h.inv.cont {
			res.Mappings = append(res.Mappings, Mapping{
				Peer: run.peer.name, Setting: "line continuation", Ours: "-", Status: Unsupported,
				Reason: "a command that continues on the next line is not rewritten", Source: fmt.Sprintf("%s:%d", h.file, h.line),
			})
			continue
		}
		before := lineOf(ci, h)
		out = append(out, CIChange{File: h.file, Line: h.line, Before: before, After: before[:h.inv.start] + cmd + before[h.inv.end:]})
	}
	return out
}

func lineOf(ci []ciFile, h ciHit) string {
	for _, f := range ci {
		if f.rel == h.file {
			return f.lines[h.line-1]
		}
	}
	return ""
}

func applyChanges(res *Result, root string, ci []ciFile, changes []CIChange, opts Options) error {
	res.Mappings = dedupe(res.Mappings)
	res.Gaps = gapsOf(res.Mappings)
	sort.SliceStable(changes, func(i, j int) bool {
		if changes[i].File != changes[j].File {
			return changes[i].File < changes[j].File
		}
		return changes[i].Line < changes[j].Line
	})
	apply := opts.CI && !opts.DryRun
	byFile := map[string][]CIChange{}
	for i := range changes {
		changes[i].Applied = apply
		byFile[changes[i].File] = append(byFile[changes[i].File], changes[i])
	}
	res.CI = changes
	if res.CI == nil {
		res.CI = []CIChange{}
	}
	if opts.CI {
		res.Diff = renderDiff(changes)
	}
	if !apply {
		return nil
	}
	return writeCI(root, ci, byFile)
}

func writeCI(root string, ci []ciFile, byFile map[string][]CIChange) error {
	for _, f := range ci {
		cs := byFile[f.rel]
		if len(cs) == 0 {
			continue
		}
		lines := append([]string(nil), f.lines...)
		for _, c := range cs {
			lines[c.Line-1] = c.After
		}
		path := filepath.Join(root, f.rel)
		info, err := os.Stat(path)
		if err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
		if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")), info.Mode().Perm()); err != nil {
			return fmt.Errorf("migrate: write %s: %w", f.rel, err)
		}
	}
	return nil
}

func renderDiff(changes []CIChange) string {
	var b strings.Builder
	file := ""
	for _, c := range changes {
		if c.File != file {
			file = c.File
			fmt.Fprintf(&b, "--- a/%s\n+++ b/%s\n", file, file)
		}
		fmt.Fprintf(&b, "@@ -%d +%d @@\n-%s\n+%s\n", c.Line, c.Line, c.Before, c.After)
	}
	return b.String()
}
