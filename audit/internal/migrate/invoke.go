package migrate

import (
	"fmt"
	"github.com/versatile-sh/vxc/audit/internal/hostenv"
	"os"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/yamlmini"
)

// InvokeOptions locates what a peer invocation reads besides its arguments.
type InvokeOptions struct {
	Root string
	Home string
	Env  []string
	Host hostenv.Env
}

// Invocation is a peer command line read in full: every setting after flags, environment and config files are merged, and the native flags that run it.
type Invocation struct {
	Peer     string
	Settings map[string][]string
	Native   []string
	Mappings []Mapping
	DirRules []DirRule
	Suppress []SuppressEntry
}

// Invoke reads a peer command line (without the peer's own name), merges its config files, environment and flags in the peer's precedence and translates the result into native flags.
func Invoke(peerName string, args []string, o InvokeOptions) (*Invocation, error) {
	p := peerByName(peerName)
	if p == nil {
		return nil, fmt.Errorf("unknown peer %q", peerName)
	}
	argSets, run := p.parseArgs(args, "command line")
	if !run {
		return nil, fmt.Errorf("%s: this command line does not run a mutation test", peerName)
	}
	var ordered []setting
	files := p.files(o.Root, o.Home)
	for _, s := range argSets {
		if s.key == p.configFlag && len(s.values) == 1 {
			files = []string{s.values[0]}
		}
	}
	var rules []DirRule
	var suppress []SuppressEntry
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return nil, fmt.Errorf("%s: read %s: %w", peerName, f, err)
		}
		sets, err := p.fromFile(displayPath(o.Root, o.Home, f), data)
		if err != nil {
			return nil, fmt.Errorf("%s: %s: %w", peerName, f, err)
		}
		ordered = append(ordered, sets...)
		if peerName == "gorgon" {
			rules = append(rules, dirRules(data)...)
			suppress = append(suppress, suppressEntries(data)...)
		}
	}
	env := o.Env
	if env == nil {
		env = o.Host.List()
	}
	ordered = append(ordered, p.fromEnv(env)...)
	ordered = append(ordered, argSets...)
	merged, settings := mergeSettings(ordered)
	tr := translate(p, merged, nil)
	plan := tr.base
	plan.format, plan.out, plan.flagScore, plan.minScore, plan.maxSurvived, plan.baseline = "", "", nil, nil, nil, ""
	plan.ignore = nil
	if len(plan.patterns) == 0 {
		plan.patterns = []string{"./..."}
	}
	return &Invocation{Peer: peerName, Settings: settings, Native: plan.args(), Mappings: tr.mappings, DirRules: rules, Suppress: suppress}, nil
}

func mergeSettings(in []setting) ([]setting, map[string][]string) {
	last := map[string]int{}
	for i, s := range in {
		if s.key == "arg" {
			continue
		}
		last[s.key] = i
	}
	var out []setting
	set := map[string][]string{}
	for i, s := range in {
		if s.key != "arg" && last[s.key] != i {
			continue
		}
		out = append(out, s)
		if s.key == "arg" {
			set["arg"] = append(set["arg"], s.first())
			continue
		}
		set[s.key] = s.values
		if len(s.values) == 0 {
			set[s.key] = []string{}
		}
	}
	return out, set
}

// Notes lists the settings of inv that have no equivalent here and are not honoured by the compat renderers, one line each.
func (inv *Invocation) Notes() []string {
	var out []string
	for _, m := range inv.Mappings {
		if m.Status != Unsupported || handled[m.Peer+" "+settingKey(m.Setting)] {
			continue
		}
		out = append(out, fmt.Sprintf("%s %s: %s", m.Peer, strings.TrimSpace(m.Setting), m.Reason))
	}
	return out
}

func settingKey(label string) string {
	k, _, _ := strings.Cut(label, "=")
	return k
}

var handled = map[string]bool{
	"gremlins silent": true, "gremlins unleash.ci-output": true, "gremlins unleash.output-statuses": true,
	"gremlins unleash.output-diff-statuses": true, "gremlins unleash.dry-run": true, "gremlins unleash.fail-on": true,
	"gremlins unleash.mutant": true, "gremlins unleash.threshold.mutant-coverage": true,
	"gremlins unleash.coverpkg": true, "gremlins unleash.coverage-profile": true, "gremlins unleash.coverage-profile-out": true,
	"gremlins unleash.coverage-elapsed": true, "gremlins unleash.map-workers": true, "gremlins unleash.confirm-kills": true,
	"gremlins unleash.retry-timed-out": true, "gremlins unleash.test-memory-limit": true, "gremlins unleash.timeout-max": true,
	"gremlins unleash.cache-salt": true, "gremlins unleash.cache-env-ignore": true, "gremlins unleash.compile-allowance": true,
	"go-mutesting config:silent_mode": true, "go-mutesting blacklist": true, "go-mutesting arg": true, "go-mutesting exec": true, "go-mutesting match": true, "go-mutesting html-output": true, "go-mutesting config:html_output": true, "gorgon outputs": true, "gorgon exclude": true, "gorgon include": true, "gorgon skip": true, "gorgon skip_func": true, "gorgon dir_rules": true, "gorgon suppress": true, "gorgon base": true, "gorgon badge": true, "gorgon dry_run": true, "gorgon diff": true, "gorgon show_killed": true, "gorgon show_survived": true,
	"go-mutesting debug": true, "go-mutesting verbose": true, "go-mutesting no-exec": true,
}

// DirRule is one Gorgon dir_rules entry: the operators allowed or blocked under a directory prefix.
type DirRule struct {
	Dir       string
	Whitelist []string
	Blacklist []string
}

func dirRules(data []byte) []DirRule {
	root, err := yamlmini.Parse(data)
	if err != nil || root == nil || !root.IsMap {
		return nil
	}
	node := root.M["dir_rules"]
	if node == nil || !node.IsList {
		return nil
	}
	var out []DirRule
	for _, item := range node.List {
		if !item.IsMap {
			continue
		}
		r := DirRule{}
		if d := item.M["dir"]; d != nil {
			r.Dir = d.Scalar
		}
		r.Whitelist, r.Blacklist = listOf(item.M["whitelist"]), listOf(item.M["blacklist"])
		out = append(out, r)
	}
	return out
}

// SuppressEntry is one Gorgon suppress entry: a file:line location and the operators silenced there, all of them when none is named.
type SuppressEntry struct {
	Location  string
	Operators []string
}

func suppressEntries(data []byte) []SuppressEntry {
	root, err := yamlmini.Parse(data)
	if err != nil || root == nil || !root.IsMap {
		return nil
	}
	node := root.M["suppress"]
	if node == nil || !node.IsList {
		return nil
	}
	var out []SuppressEntry
	for _, item := range node.List {
		if !item.IsMap || item.M["location"] == nil {
			continue
		}
		out = append(out, SuppressEntry{Location: item.M["location"].Scalar, Operators: listOf(item.M["operators"])})
	}
	return out
}

func listOf(n *yamlmini.Node) []string {
	if n == nil || !n.IsList {
		return nil
	}
	var out []string
	for _, it := range n.List {
		out = append(out, it.Scalar)
	}
	return out
}
