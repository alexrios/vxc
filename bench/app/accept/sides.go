package accept

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

func newSide(name string, r Repo) Side {
	return Side{Inputs: Inputs{Env: map[string][]string{}, Tools: []Tool{}},
		Schema: sideSchema, Side: name, Repo: r.Repo, Commit: r.Commit, Overrides: []string{}, Steps: []Step{},
		Lint: Lint{Findings: []Finding{}, FormatterFindings: []Finding{}}, Fmt: Fmt{Changed: []FileHash{}},
	}
}

func (h *harness) side(ctx context.Context, name string, r Repo) (Side, error) {
	p, err := h.plan(ctx, name, r)
	if err != nil {
		return newSide(h.current, r), err
	}
	if p.in.Mode == SideGolangci {
		return h.golangci(ctx, r, p)
	}
	return h.vxcSide(ctx, p.in.Mode, r, p)
}

type sideDirs struct {
	work, logs, tree string
}

func (h *harness) begin(name string, r Repo) {
	if name == "vxc" {
		name = SideMigrate
	}
	h.current, h.repoEnv, h.slug = name, r.Env, slug(r.Repo)
}

var configLookup = []string{".golangci.yml", ".golangci.yaml", ".golangci.toml", ".golangci.json"}

// NoConfig is the config of a repository with no golangci-lint config: each tool runs its own defaults.
const NoConfig = "none"

const noConfigNote = "config none: no golangci-lint config at the root; vxc migrate has nothing to migrate, so vxlint and vxfmt run with their defaults"

func checkConfig(tree, cfg string) error {
	if cfg == NoConfig {
		for _, name := range configLookup {
			if _, err := os.Stat(filepath.Join(tree, name)); err == nil {
				return fmt.Errorf("config none: %s exists at the root, so discovery would read it", name)
			}
		}
		return nil
	}
	if !slices.Contains(configLookup, cfg) {
		return fmt.Errorf("config %s: the vxc sides find the config by discovery at the root, so it must be one of %s", cfg, strings.Join(configLookup, ", "))
	}
	for _, name := range configLookup {
		if name == cfg {
			return nil
		}
		if _, err := os.Stat(filepath.Join(tree, name)); err == nil {
			return fmt.Errorf("config %s: %s comes first in golangci-lint's lookup order, so discovery would read it", cfg, name)
		}
	}
	return nil
}

func (h *harness) prepare(ctx context.Context, s *Side, r Repo) (sideDirs, error) {
	s.Overrides = append(s.Overrides, envOverrides(r)...)
	clone, err := h.clone(ctx, r)
	if err != nil {
		return sideDirs{}, err
	}
	d := sideDirs{work: filepath.Join(h.cache, "work", slug(r.Repo), s.Side), logs: filepath.Join(h.cache, "logs", slug(r.Repo))}
	top := filepath.Join(d.work, "tree")
	if err := h.copyTree(ctx, clone, top); err != nil {
		return d, err
	}
	d.tree = filepath.Join(top, filepath.FromSlash(r.Dir))
	if r.Dir != "" {
		s.Overrides = append(s.Overrides, "dir "+r.Dir+": every step runs in this module directory, and paths are relative to it")
	}
	return d, checkConfig(d.tree, r.Config)
}

func (d sideDirs) log(side, step string) string {
	return filepath.Join(d.logs, side+"-"+strings.ReplaceAll(step, " ", "-")+".log")
}

func (h *harness) failed(s *Side, st Step, log string) {
	s.Lint.Exit = st.Exit
	s.Lint.Errors = append(s.Lint.Errors, h.tail(log, st.Error)...)
}

func (h *harness) golangci(ctx context.Context, r Repo, p sidePlan) (Side, error) {
	s := newSide(SideGolangci, r)
	s.Inputs, s.Tools, s.GoVersion = p.in, p.in.Tools, p.in.Go
	gl := s.Tools[0]
	d, err := h.prepare(ctx, &s, r)
	if err != nil {
		return s, err
	}
	cfgArgs := []string{"-c", r.Config}
	if r.Config == NoConfig {
		cfgArgs = []string{"--no-config"}
		s.Overrides = append(s.Overrides, "--no-config: no golangci-lint config at the root, golangci-lint runs its default set")
	}
	if r.ConfigV == "1" {
		st := h.run(ctx, p.base, d.log(s.Side, "migrate"), "migrate", d.tree, "copy of clone", nil, gl.Path, "migrate", "--skip-validation", "-c", r.Config)
		s.Steps = append(s.Steps, st)
		s.Overrides = append(s.Overrides, "golangci-lint migrate --skip-validation -c "+r.Config)
		if st.Exit != 0 {
			h.failed(&s, st, d.log(s.Side, "migrate"))
			return s, nil
		}
	}
	if r.Config != NoConfig {
		s.Lint.Presets = presets(filepath.Join(d.tree, r.Config))
	}
	s.Overrides = append(s.Overrides, "--max-issues-per-linter=0", "--max-same-issues=0")
	jsonOut := filepath.Join(d.work, "golangci.json")
	_ = os.Remove(jsonOut)
	lint := h.run(ctx, p.lint, d.log(s.Side, "lint"), "lint", d.tree, "copy of clone", nil,
		append(append([]string{gl.Path, "run"}, cfgArgs...), "--output.json.path="+jsonOut, "--show-stats=false", "--issues-exit-code=1",
			"--max-issues-per-linter=0", "--max-same-issues=0", "--timeout=0", "./...")...)
	s.Steps = append(s.Steps, lint)
	s.Lint.Exit = lint.Exit
	readGolangciOutput(&s.Lint, jsonOut, d.tree)
	_ = h.redactFile(jsonOut)
	if lint.Exit > 1 || lint.Error != "" {
		h.failed(&s, lint, d.log(s.Side, "lint"))
	}
	f := h.run(ctx, p.base, d.log(s.Side, "fmt"), "fmt", d.tree, "copy of clone", nil, append([]string{gl.Path, "fmt"}, cfgArgs...)...)
	s.Steps = append(s.Steps, f)
	s.Fmt, err = h.changes(ctx, d.tree, f.Exit)
	return s, err
}

func readGolangciOutput(l *Lint, path, root string) {
	if l.Exit > 1 {
		return
	}
	b, err := os.ReadFile(path)
	if err != nil {
		l.Errors = append(l.Errors, fmt.Sprintf("golangci-lint exited %d without its JSON output: %v", l.Exit, err))
		return
	}
	if err := parseGolangci(l, b, root); err != nil {
		l.Errors = append(l.Errors, err.Error())
	}
}

func noConfigVXCArgs(t vxcTools, migrate bool) (lint, format []string) {
	lint = []string{t.vxlint.Path, "-no-config", "-format", "json"}
	if migrate {
		lint = append(lint, "-delegate=false")
	}
	lint = append(lint, noCapFlags...)
	return append(lint, "."), []string{t.vxfmt.Path, "-no-config", "-w", "."}
}

func (h *harness) vxcSide(ctx context.Context, name string, r Repo, p sidePlan) (Side, error) {
	s := newSide(name, r)
	s.Inputs, s.Tools, s.GoVersion = p.in, p.in.Tools, p.in.Go
	t, err := h.buildVxc(ctx)
	if err != nil {
		return s, err
	}
	d, err := h.prepare(ctx, &s, r)
	if err != nil {
		return s, err
	}
	none := r.Config == NoConfig
	if none {
		s.Overrides = append(s.Overrides, noConfigNote)
	}
	for _, n := range []struct{ tool, bin string }{{"vxlint", t.vxlint.Path}, {"vxfmt", t.vxfmt.Path}} {
		if name != SideMigrate || none {
			break
		}
		var out bytes.Buffer
		step := n.tool + " migrate"
		st := h.run(ctx, p.base, d.log(s.Side, step), step, d.tree, "copy of clone", &out, n.bin, "migrate", "-format", "json", ".")
		s.Steps = append(s.Steps, st)
		notes, err := migrateNotes(n.tool, st, out.Bytes())
		if err != nil {
			s.Lint.Errors = append(s.Lint.Errors, h.tail(d.log(s.Side, step), n.tool+" migrate: "+err.Error())...)
		}
		s.Notes = append(s.Notes, notes...)
	}
	lintArgs := []string{t.vxlint.Path, "-format", "json", "."}
	fmtArgs := []string{t.vxfmt.Path, "-config", "vxc.yml", "-w", "."}
	switch {
	case none:
		lintArgs, fmtArgs = noConfigVXCArgs(t, name == SideMigrate)
	case name == SideMigrate:
		mig := h.run(ctx, p.base, d.log(s.Side, "migrate"), "migrate", d.tree, "copy of clone", nil, t.vxc.Path, "migrate", "-write", ".")
		s.Steps = append(s.Steps, mig)
		if mig.Exit != 0 {
			h.failed(&s, mig, d.log(s.Side, "migrate"))
			return s, nil
		}
		o, err := uncap(filepath.Join(d.tree, "vxc.yml"))
		if err != nil {
			return s, err
		}
		s.Overrides = append(s.Overrides, o...)
		lintArgs = []string{t.vxlint.Path, "-format", "json", "-config", "vxc.yml", "-delegate=false", "."}
		if p.mode != "" {
			s.Overrides = append(s.Overrides, "env GOFLAGS="+p.flags+" for lint (run.modules-download-mode: "+p.mode+" of "+r.Config+" on the accept/repos.jsonl GOFLAGS; a vxc.yml cannot carry it)")
		}
	default:
		o, err := uncapGolangci(filepath.Join(d.tree, r.Config))
		if err != nil {
			s.Lint.Errors = append(s.Lint.Errors, "caps not removed: "+err.Error())
		}
		s.Overrides = append(s.Overrides, o...)
	}
	if none {
		s.Overrides = append(s.Overrides, "-no-config")
		s.Overrides = append(s.Overrides, noCapFlags...)
	}
	var out bytes.Buffer
	lint := h.run(ctx, p.lint, d.log(s.Side, "lint"), "lint", d.tree, "copy of clone", &out, lintArgs...)
	s.Steps = append(s.Steps, lint)
	s.Lint.Exit = lint.Exit
	if lint.Exit <= 1 {
		if err := parseVxlint(&s.Lint, out.Bytes(), d.tree); err != nil {
			s.Lint.Errors = append(s.Lint.Errors, err.Error())
		}
	}
	if lint.Exit > 1 || lint.Error != "" {
		h.failed(&s, lint, d.log(s.Side, "lint"))
	}
	if name == SideReadthrough {
		return s, nil
	}
	f := h.run(ctx, p.base, d.log(s.Side, "fmt"), "fmt", d.tree, "copy of clone", nil, fmtArgs...)
	s.Steps = append(s.Steps, f)
	s.Fmt, err = h.changes(ctx, d.tree, f.Exit)
	return s, err
}

var noCapFlags = []string{"-max-issues-per-linter=0", "-max-same-issues=0"}

const noCapsWritten = "vxc.yml: no max-same-issues or max-issues-per-linter written"

var capKeys = []string{"max-same-issues", "max-issues-per-linter"}

func readYAML(path string) (*yaml.Node, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	if len(doc.Content) == 0 {
		doc = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{{Kind: yaml.MappingNode}}}
	}
	if doc.Content[0].Kind != yaml.MappingNode {
		return nil, errors.New(filepath.Base(path) + ": not a YAML mapping")
	}
	return &doc, nil
}

func writeYAML(path string, doc *yaml.Node) error {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o600)
}

func uncap(path string) ([]string, error) {
	doc, err := readYAML(path)
	if err != nil {
		return nil, err
	}
	lint := child(doc.Content[0], "lint")
	var notes []string
	changed := false
	for _, k := range capKeys {
		v := child(lint, k)
		switch {
		case v == nil:
		case v.Value == "0":
			notes = append(notes, "vxc.yml "+k+" 0 (kept)")
		default:
			notes = append(notes, "vxc.yml "+k+" "+v.Value+" -> 0")
			v.Value, v.Tag, v.LineComment, changed = "0", "!!int", "", true
		}
	}
	if len(notes) == 0 {
		return []string{noCapsWritten}, nil
	}
	if !changed {
		return notes, nil
	}
	return notes, writeYAML(path, doc)
}

func uncapGolangci(path string) ([]string, error) {
	if !strings.HasSuffix(path, ".yml") && !strings.HasSuffix(path, ".yaml") && !strings.HasSuffix(path, ".json") {
		return nil, fmt.Errorf("%s: only YAML and JSON configs can be edited, so the delegated golangci-lint keeps its default caps", filepath.Base(path))
	}
	doc, err := readYAML(path)
	if err != nil {
		return nil, err
	}
	root := doc.Content[0]
	issues := child(root, "issues")
	if issues == nil {
		issues = &yaml.Node{Kind: yaml.MappingNode}
		root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: "issues"}, issues)
	} else if issues.Kind != yaml.MappingNode {
		*issues = yaml.Node{Kind: yaml.MappingNode}
	}
	var notes []string
	for _, k := range capKeys {
		v := child(issues, k)
		if v == nil {
			issues.Content = append(issues.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: k}, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: "0"})
			notes = append(notes, filepath.Base(path)+" issues."+k+" (unset) -> 0")
			continue
		}
		if v.Value != "0" {
			notes = append(notes, filepath.Base(path)+" issues."+k+" "+v.Value+" -> 0")
			v.Value, v.Tag = "0", "!!int"
		}
	}
	if len(notes) == 0 {
		return nil, nil
	}
	return notes, writeYAML(path, doc)
}

func child(m *yaml.Node, key string) *yaml.Node {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

func modulesMode(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var cfg struct {
		Run struct {
			Mode string `yaml:"modules-download-mode"`
		} `yaml:"run"`
	}
	if yaml.Unmarshal(b, &cfg) != nil {
		return ""
	}
	return cfg.Run.Mode
}

func presets(path string) []string {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var cfg struct {
		Linters struct {
			Exclusions struct {
				Presets []string `yaml:"presets"`
			} `yaml:"exclusions"`
		} `yaml:"linters"`
	}
	if yaml.Unmarshal(b, &cfg) != nil {
		return nil
	}
	return cfg.Linters.Exclusions.Presets
}

func (h *harness) tail(path, extra string) []string {
	var lines []string
	if extra != "" {
		lines = append(lines, extra)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return lines
	}
	all := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if len(all) > 8 {
		all = all[len(all)-8:]
	}
	for _, l := range all {
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, h.public(l))
		}
	}
	return lines
}

func (h *harness) changes(ctx context.Context, dir string, exit int) (Fmt, error) {
	f := Fmt{Ran: true, Exit: exit, Changed: []FileHash{}}
	names, err := h.output(ctx, dir, "git", "diff", "--relative", "--name-only", "-z", "--", "*.go")
	if err != nil {
		return f, err
	}
	for _, n := range strings.Split(names, "\x00") {
		if n == "" {
			continue
		}
		sum, err := fileSHA(filepath.Join(dir, n))
		if err != nil {
			return f, err
		}
		f.Changed = append(f.Changed, FileHash{File: n, SHA256: sum})
	}
	diff, err := h.output(ctx, dir, "git", "diff", "--relative", "--binary", "--", "*.go")
	if err != nil {
		return f, err
	}
	sum := sha256.Sum256([]byte(diff))
	f.DiffSHA256 = hex.EncodeToString(sum[:])
	return f, nil
}

type golangciReport struct {
	Issues []struct {
		FromLinter string
		Text       string
		Pos        struct {
			Filename     string
			Line, Column int
		}
	}
}

type collector struct {
	root string
	gen  map[string]bool
	lint *Lint
}

func (c *collector) add(file string, line, col int, linter, msg string) {
	f := newFinding(c.root, file, line, col, linter, msg)
	g, ok := c.gen[f.File]
	if !ok {
		g = isGenerated(filepath.Join(c.root, f.File))
		c.gen[f.File] = g
	}
	f.Generated = g
	if slices.Contains(formatterLinters, linter) {
		c.lint.FormatterFindings = append(c.lint.FormatterFindings, f)
		return
	}
	c.lint.Findings = append(c.lint.Findings, f)
}

func (c *collector) done() {
	sortFindings(c.lint.Findings)
	sortFindings(c.lint.FormatterFindings)
}

func parseGolangci(l *Lint, b []byte, root string) error {
	var rep golangciReport
	if err := json.Unmarshal(b, &rep); err != nil {
		return fmt.Errorf("golangci-lint json: %w", err)
	}
	c := collector{root: root, gen: map[string]bool{}, lint: l}
	for _, i := range rep.Issues {
		c.add(i.Pos.Filename, i.Pos.Line, i.Pos.Column, i.FromLinter, i.Text)
	}
	c.done()
	return nil
}

type vxlintFinding struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Col     int    `json:"col"`
	Rule    string `json:"rule"`
	Message string `json:"message"`
}

func parseVxlint(l *Lint, b []byte, root string) error {
	var raw []vxlintFinding
	if err := json.Unmarshal(b, &raw); err != nil {
		return fmt.Errorf("vxlint json: %w", err)
	}
	c := collector{root: root, gen: map[string]bool{}, lint: l}
	for _, f := range raw {
		linter := f.Rule
		if n, ok := vxlintRuleLinter[linter]; ok {
			linter = n
		}
		c.add(f.File, f.Line, f.Col, linter, f.Message)
	}
	c.done()
	return nil
}

var acceptLaxMarkers = []string{
	"code generated",
	"do not edit",
	"autogenerated file",
	"* generated by: swagger codegen ",
}

func isGenerated(path string) bool {
	f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.PackageClauseOnly|parser.ParseComments)
	if err != nil || f == nil {
		return false
	}
	for _, cg := range f.Comments {
		text := strings.ToLower(cg.Text())
		for _, marker := range acceptLaxMarkers {
			if strings.Contains(text, marker) {
				return true
			}
		}
	}
	return false
}

var rulePrefix = regexp.MustCompile(`^([A-Z]{1,4}[0-9]{1,5}|[a-z][a-zA-Z0-9]*(?:[-_][a-zA-Z0-9]+)*): `)

func newFinding(root, file string, line, col int, linter, msg string) Finding {
	if filepath.IsAbs(file) {
		if rel, err := filepath.Rel(root, file); err == nil {
			file = rel
		}
	}
	f := Finding{File: filepath.ToSlash(filepath.Clean(file)), Line: line, Col: col, Linter: linter, Message: msg}
	if m := rulePrefix.FindStringSubmatch(msg); m != nil {
		f.Rule = m[1]
	}
	return f
}

func sortFindings(fs []Finding) {
	slices.SortFunc(fs, compareFinding)
}

func compareFinding(a, b Finding) int {
	switch {
	case a.File != b.File:
		return strings.Compare(a.File, b.File)
	case a.Line != b.Line:
		return a.Line - b.Line
	case a.Col != b.Col:
		return a.Col - b.Col
	case a.Linter != b.Linter:
		return strings.Compare(a.Linter, b.Linter)
	}
	return strings.Compare(a.Message, b.Message)
}

type migrateReport struct {
	Items []struct {
		Linter string `json:"linter"`
		Rule   string `json:"rule"`
		Status string `json:"status"`
		Note   string `json:"note"`
	} `json:"items"`
	Notes []struct {
		Status  string `json:"status"`
		Setting string `json:"setting"`
		Detail  string `json:"detail"`
	} `json:"notes"`
}

func migrateNotes(tool string, st Step, out []byte) ([]Note, error) {
	switch {
	case st.Exit == 1 && len(bytes.TrimSpace(out)) == 0:
		return []Note{{Tool: tool, Linter: "(config)", Status: "unsupported", Note: "nothing to migrate: the config has no " + tool + " settings"}}, nil
	case st.Exit != 0 || st.Error != "":
		return nil, fmt.Errorf("exited %d %s", st.Exit, st.Error)
	}
	return parseNotes(tool, out)
}

func parseNotes(tool string, b []byte) ([]Note, error) {
	if len(bytes.TrimSpace(b)) == 0 {
		return nil, errors.New("no output")
	}
	var rep migrateReport
	if err := json.Unmarshal(b, &rep); err != nil {
		return nil, err
	}
	var out []Note
	for _, i := range rep.Items {
		out = append(out, Note{Tool: tool, Linter: i.Linter, Rule: i.Rule, Status: i.Status, Note: i.Note})
	}
	for _, n := range rep.Notes {
		out = append(out, Note{Tool: tool, Linter: n.Setting, Status: n.Status, Note: n.Detail})
	}
	return out, nil
}
