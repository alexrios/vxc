package conformance

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
)

// Exit classes of a run: what a caller of the tool can branch on.
const (
	Clean    = "clean"
	Findings = "findings"
	Errored  = "error"
)

// Observation is what one side did on a scenario, after the normalisers: its exit class and its sorted output lines.
// Reason is the side's own error text, never compared, asserted only by the expect headers of a scenario.
type Observation struct {
	Class  string   `json:"class"`
	Lines  []string `json:"lines,omitempty"`
	Reason string   `json:"reason,omitempty"`
}

// Side is the vxc tool or one peer: Version fails when it is not installed, Run observes it on a materialised scenario.
type Side struct {
	Name    string
	Version func(ctx context.Context) (string, error)
	Run     func(ctx context.Context, dir string, s *Scenario) (Observation, error)
	Env     []string
}

// Tool is a vxc tool, its peers, and the DIVERGENCES.md that lists its intentional differences. With SelfPerPeer the
// vxc side runs once per peer, on a copy of the scenario whose only peer is that one.
type Tool struct {
	Name        string
	Self        Side
	Peers       []Side
	Divergences string
	Rewrites    map[string]func(string) string
	SelfPerPeer bool
}

// Statuses of a cell of the matrix.
const (
	Equal     = "equal"
	Divergent = "divergence"
	Fail      = "fail"
	Skip      = "skip"
)

// Cell is one scenario against one peer.
type Cell struct {
	Scenario   string      `json:"scenario"`
	Category   string      `json:"category"`
	Tags       []string    `json:"tags,omitempty"`
	Peer       string      `json:"peer"`
	Status     string      `json:"status"`
	Divergence string      `json:"divergence,omitempty"`
	Detail     string      `json:"detail,omitempty"`
	Self       Observation `json:"self"`
	Theirs     Observation `json:"theirs"`
}

// Options select scenarios, by tags to keep and tags to leave out, and set the parallelism of a run.
type Options struct {
	Tags        []string
	ExcludeTags []string
	Workers     int
}

// Run observes every scenario of tool on the vxc side and on each peer, in a fresh directory each, and compares them.
func Run(ctx context.Context, tool Tool, scenarios []*Scenario, versions map[string]string, opts Options) ([]Cell, error) {
	listed, err := divergenceIDs(tool.Divergences)
	if err != nil {
		return nil, err
	}
	var picked []*Scenario
	for _, s := range scenarios {
		tagged := func(tags []string) bool {
			return slices.ContainsFunc(s.Tags, func(t string) bool { return slices.Contains(tags, t) })
		}
		if s.Tool == tool.Name && (len(opts.Tags) == 0 || tagged(opts.Tags)) && !tagged(opts.ExcludeTags) {
			picked = append(picked, s)
		}
	}
	cells := make([][]Cell, len(picked))
	sem := make(chan struct{}, max(opts.Workers, 1))
	var wg sync.WaitGroup
	for i, s := range picked {
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			cells[i] = runScenario(ctx, tool, s, versions, listed)
		})
	}
	wg.Wait()
	return slices.Concat(cells...), nil
}

func runScenario(ctx context.Context, tool Tool, s *Scenario, versions map[string]string, listed map[string]bool) []Cell {
	var out []Cell
	cell := func(peer string) Cell {
		return Cell{Scenario: s.Name, Category: s.Category, Tags: s.Tags, Peer: peer, Divergence: s.Diverge[peer]}
	}
	if slices.Contains(s.Tags, "cgo") && !cgoAvailable(ctx) {
		for _, peer := range tool.Peers {
			if slices.Contains(s.Peers, peer.Name) {
				c := cell(peer.Name)
				c.Status, c.Detail = Skip, "needs cgo: CGO_ENABLED=0 or no C compiler on PATH"
				out = append(out, c)
			}
		}
		return out
	}
	var self Observation
	var selfErr error
	if !tool.SelfPerPeer {
		self, selfErr = observe(ctx, tool.Self, s)
	}
	for _, peer := range tool.Peers {
		if !slices.Contains(s.Peers, peer.Name) {
			continue
		}
		c := cell(peer.Name)
		if _, ok := versions[peer.Name]; !ok {
			c.Status, c.Detail = Skip, peer.Name+" is not installed"
			out = append(out, c)
			continue
		}
		if tool.SelfPerPeer {
			one := *s
			one.Peers = []string{peer.Name}
			self, selfErr = observe(ctx, tool.Self, &one)
		}
		theirs, err := observe(ctx, peer, s)
		switch {
		case selfErr != nil:
			c.Status, c.Detail = Fail, "vxc side did not run: "+selfErr.Error()
		case err != nil:
			c.Status, c.Detail = Fail, peer.Name+" did not run: "+err.Error()
		default:
			mine := tidy(self)
			theirs = tidy(theirs)
			c.Status, c.Detail = judge(tool, s, peer.Name, listed, mine, theirs)
			c.Self, c.Theirs = mine, theirs
			if c.Status == Equal {
				c.Self.Lines, c.Theirs.Lines = nil, nil
			}
		}
		out = append(out, c)
	}
	return out
}

func observe(ctx context.Context, side Side, s *Scenario) (Observation, error) {
	dir, err := os.MkdirTemp("", "vxc-conform-")
	if err != nil {
		return Observation{}, err
	}
	defer func() { s.Restore(dir); _ = os.RemoveAll(dir) }()
	if err := s.Materialise(dir); err != nil {
		return Observation{}, err
	}
	o, err := side.Run(ctx, dir, s)
	if err != nil {
		return o, err
	}
	for i, l := range o.Lines {
		o.Lines[i] = strings.ReplaceAll(l, dir+string(os.PathSeparator), "")
	}
	return o, nil
}

func tidy(o Observation) Observation {
	for i, l := range o.Lines {
		o.Lines[i] = strings.Replace(l, "error: ./", "error: ", 1)
	}
	o.Lines = slices.Compact(slices.Sorted(slices.Values(o.Lines)))
	return o
}

func judge(tool Tool, s *Scenario, peer string, listed map[string]bool, mine, theirs Observation) (string, string) {
	for side, o := range map[string]Observation{tool.Self.Name: mine, peer: theirs} {
		if want, ok := s.Class[side]; ok && o.Class != want {
			return Fail, fmt.Sprintf("%s ended %s, the scenario pins %s\n%s", side, o.Class, want, diff(mine, theirs))
		}
		if want, ok := s.Expect[side]; ok {
			if want == "" && o.Reason != "" {
				return Fail, fmt.Sprintf("%s expected no diagnostic, got %q", side, o.Reason)
			}
			if !strings.Contains(o.Reason, want) {
				return Fail, fmt.Sprintf("%s error does not say %q: %s", side, want, o.Reason)
			}
		}
	}
	same := equal(mine, theirs)
	id := s.Diverge[peer]
	if id == "" {
		if !same {
			return Fail, diff(mine, theirs)
		}
		if msg := vacuous(s.Category, mine); msg != "" {
			return Fail, msg
		}
		if s.Category == Failure && len(mine.Lines) == 0 && (s.Expect[tool.Self.Name] == "" || s.Expect[peer] == "") {
			return Fail, "failure scenario compares no output line: add an expect header for each side"
		}
		return Equal, ""
	}
	switch {
	case !listed[id]:
		return Fail, "divergence " + id + " is not listed in DIVERGENCES.md"
	case same:
		return Fail, "listed divergence " + id + " no longer differs: delete it from the scenario"
	}
	if rw, ok := tool.Rewrites[id]; ok {
		rewritten := theirs
		rewritten.Lines = make([]string, len(theirs.Lines))
		for i, l := range theirs.Lines {
			rewritten.Lines[i] = rw(l)
		}
		if rewritten = tidy(rewritten); !equal(mine, rewritten) {
			return Fail, "differs beyond " + id + "\n" + diff(mine, rewritten)
		}
		return Divergent, diff(mine, theirs)
	}
	if _, ok := s.Class[tool.Self.Name]; !ok {
		return Fail, "divergence " + id + " needs a class header pinning both sides"
	}
	if _, ok := s.Class[peer]; !ok {
		return Fail, "divergence " + id + " needs a class header pinning both sides"
	}
	return Divergent, diff(mine, theirs)
}

func equal(a, b Observation) bool { return a.Class == b.Class && slices.Equal(a.Lines, b.Lines) }

func vacuous(category string, o Observation) string {
	switch {
	case category == Success && o.Class != Clean:
		return "success scenario ended " + o.Class
	case category == Finding && o.Class != Findings:
		return "finding scenario ended " + o.Class + " on both sides"
	case category == Failure && o.Class != Errored:
		return "failure scenario did not fail on either side"
	}
	return ""
}

// Validate fails on a scenario whose tool or one of whose peers no suite knows, so it can never be left out silently.
func Validate(scenarios []*Scenario, tools []Tool) error {
	for _, s := range scenarios {
		i := slices.IndexFunc(tools, func(t Tool) bool { return t.Name == s.Tool })
		if i < 0 {
			return fmt.Errorf("%s: unknown tool %s", s.Name, s.Tool)
		}
		for _, p := range s.Peers {
			if !slices.ContainsFunc(tools[i].Peers, func(side Side) bool { return side.Name == p }) {
				return fmt.Errorf("%s: %s has no peer %s", s.Name, s.Tool, p)
			}
		}
		for side := range s.Class {
			if side != tools[i].Self.Name && !slices.Contains(s.Peers, side) {
				return fmt.Errorf("%s: class header names %s, which is not a side", s.Name, side)
			}
		}
		for side := range s.Expect {
			if side != tools[i].Self.Name && !slices.Contains(s.Peers, side) {
				return fmt.Errorf("%s: expect header names %s, which is not a side", s.Name, side)
			}
		}
	}
	return nil
}

func diff(self, theirs Observation) string {
	var b strings.Builder
	if self.Class != theirs.Class {
		fmt.Fprintf(&b, "class: vxc %s, peer %s\n", self.Class, theirs.Class)
	}
	n := 0
	for _, l := range self.Lines {
		if _, found := slices.BinarySearch(theirs.Lines, l); !found && n < 8 {
			fmt.Fprintf(&b, "only vxc:  %s\n", l)
			n++
		}
	}
	for _, l := range theirs.Lines {
		if _, found := slices.BinarySearch(self.Lines, l); !found && n < 16 {
			fmt.Fprintf(&b, "only peer: %s\n", l)
			n++
		}
	}
	return strings.TrimSpace(b.String())
}

var divergenceHeading = regexp.MustCompile(`(?m)^## ([a-z0-9-]+)\s*$`)

func divergenceIDs(path string) (map[string]bool, error) {
	ids := map[string]bool{}
	if path == "" {
		return ids, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	for _, m := range divergenceHeading.FindAllStringSubmatch(string(data), -1) {
		ids[m[1]] = true
	}
	return ids, nil
}

func cgoAvailable(ctx context.Context) bool {
	out, err := exec.CommandContext(ctx, "go", "env", "CGO_ENABLED", "CC").Output()
	fields := strings.Fields(string(out))
	if err != nil || len(fields) < 2 || fields[0] != "1" {
		return false
	}
	_, err = exec.LookPath(fields[1])
	return err == nil
}
