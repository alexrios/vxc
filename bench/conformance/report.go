package conformance

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"slices"
	"strings"
)

// Tools are the suites: vxlint against golangci-lint and vlint, vxfmt against gofmt, gofmt -s, gofumpt, goimports and golangci-lint fmt with golines,
// vxc_parser against go/parser, vxtest against go test, kit/load against go list. root is the repository root, bins the vxc binaries by name, env the sides' environment.
func Tools(root string, bins map[string]string, env []string) []Tool {
	vxlintBin := bins["vxlint"]
	return []Tool{
		{Name: "vxlint", Self: Vxlint(env, vxlintBin), Peers: []Side{GolangciLint(env), Vlint(env), Revive(env)}, Divergences: filepath.Join(root, "lint", "DIVERGENCES.md")},
		{Name: "vxfmt", Self: Vxfmt(env, bins["vxfmt"]), SelfPerPeer: true, Divergences: filepath.Join(root, "fmt", "DIVERGENCES.md"), Peers: []Side{
			Formatter(env, "gofmt", "gofmt", Pinned("go")),
			Formatter(env, "gofmt-s", "gofmt", Pinned("go"), "-s"),
			Formatter(env, "gofumpt", "gofumpt", Pinned("gofumpt")),
			Formatter(env, "goimports", "goimports", Pinned("goimports")),
			GolangciFmt(env, "goimports-embedded", golangciGoimports, PinnedEmbedded("goimports")),
			GolangciFmt(env, "golines", golangciLines, PinnedEmbedded("golines")),
			GolangciFmt(env, "swaggo", golangciSwaggo, PinnedEmbedded("swaggo")),
			GolangciFmtFolder(env, "golangci-fmt", Pinned("golangci-lint")),
		}},
		{Name: "vxc_parser", Self: VxcParser(), Peers: []Side{GoParser()}, Divergences: filepath.Join(root, "parser", "DIVERGENCES.md")},
		{Name: "vxtest", Self: Vxtest(env, bins["vxtest"]), Peers: []Side{GoTest(env)}, Divergences: filepath.Join(root, "test", "DIVERGENCES.md")},
		{Name: "kit/load", Self: KitLoad(env), Peers: []Side{GoList(env)}, Divergences: filepath.Join(root, "kit", "load", "DIVERGENCES.md")},
	}
}

// Pending names the tools that have no suite yet because their module is not on main, with the peers they will have.
var Pending = map[string][]string{}

// NotPeers names, per tool, the tools that look like peers but are not, with the reason; the report lists them.
var NotPeers = map[string]map[string]string{
	"vxlint": {
		"staticcheck": "ST1000, ST1020, ST1021 and ST1022 check doc comment wording, a different rule; vxlint migrate maps them only as partial",
	},
}

// Count is one tool and peer row of the matrix.
type Count struct {
	Tool        string `json:"tool"`
	Peer        string `json:"peer"`
	Version     string `json:"version,omitempty"`
	Scenarios   int    `json:"scenarios"`
	Equal       int    `json:"equal"`
	Divergences int    `json:"divergences"`
	Failures    int    `json:"failures"`
	Skipped     int    `json:"skipped"`
}

// Report is a whole run: the matrix rows, every cell, and the tools still pending.
type Report struct {
	Matrix   []Count                      `json:"matrix"`
	Cells    map[string][]Cell            `json:"cells"`
	Pending  map[string][]string          `json:"pending"`
	NotPeers map[string]map[string]string `json:"notPeers"`
	Pins     string                       `json:"pins"`
}

// Summarise counts the cells of one tool per peer.
func Summarise(tool string, peers []string, versions map[string]string, cells []Cell) []Count {
	var out []Count
	for _, p := range peers {
		c := Count{Tool: tool, Peer: p, Version: versions[p]}
		for _, cell := range cells {
			if cell.Peer != p {
				continue
			}
			c.Scenarios++
			switch cell.Status {
			case Equal:
				c.Equal++
			case Divergent:
				c.Divergences++
			case Fail:
				c.Failures++
			case Skip:
				c.Skipped++
			}
		}
		out = append(out, c)
	}
	return out
}

// Problems lists why the report must fail: any failure, a skip when peers are required, fewer than min equal scenarios.
func (r *Report) Problems(requirePeers bool, minEqual int) []string {
	var out []string
	for _, c := range r.Matrix {
		label := c.Tool + " vs " + c.Peer
		if c.Failures > 0 {
			out = append(out, fmt.Sprintf("%s: %d failures", label, c.Failures))
		}
		if requirePeers && c.Skipped > 0 {
			out = append(out, fmt.Sprintf("%s: %d skipped, %s is not installed", label, c.Skipped, c.Peer))
		}
		if c.Skipped == 0 && c.Equal < minEqual {
			out = append(out, fmt.Sprintf("%s: %d equal scenarios, fewer than %d", label, c.Equal, minEqual))
		}
	}
	return out
}

// WriteJSON writes the report as indented JSON.
func (r *Report) WriteJSON(w io.Writer) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", " ")
	return enc.Encode(r)
}

// WriteMarkdown writes the matrix, the pending tools, and every divergence and failure with its detail.
func (r *Report) WriteMarkdown(w io.Writer) error {
	var b strings.Builder
	fmt.Fprintf(&b, "# Conformance matrix\n\nPeer pins (kit/peers/peers.toml): %s\n\n", r.Pins)
	b.WriteString("| Tool | Peer | Version | Scenarios | Equal | Listed divergences | Failures | Skipped |\n|---|---|---|---:|---:|---:|---:|---:|\n")
	for _, c := range r.Matrix {
		fmt.Fprintf(&b, "| %s | %s | %s | %d | %d | %d | %d | %d |\n", c.Tool, c.Peer, c.Version, c.Scenarios, c.Equal, c.Divergences, c.Failures, c.Skipped)
	}
	if len(r.Pending) > 0 {
		b.WriteString("\n## Pending\n\nNo suite runs for these tools yet: their module is not on main.\n\n")
		for _, t := range slices.Sorted(maps.Keys(r.Pending)) {
			fmt.Fprintf(&b, "- %s: %s\n", t, strings.Join(r.Pending[t], ", "))
		}
	}
	if len(r.NotPeers) > 0 {
		b.WriteString("\n## Not peers\n\nThese tools are not compared: they do not implement the same rule.\n\n")
		for _, t := range slices.Sorted(maps.Keys(r.NotPeers)) {
			for _, p := range slices.Sorted(maps.Keys(r.NotPeers[t])) {
				fmt.Fprintf(&b, "- %s vs %s: %s\n", t, p, r.NotPeers[t][p])
			}
		}
	}
	for _, tool := range slices.Sorted(maps.Keys(r.Cells)) {
		var notable []Cell
		for _, c := range r.Cells[tool] {
			if c.Status != Equal {
				notable = append(notable, c)
			}
		}
		if len(notable) == 0 {
			continue
		}
		fmt.Fprintf(&b, "\n## %s: divergences, failures and skips\n\n", tool)
		for _, c := range notable {
			fmt.Fprintf(&b, "- `%s` vs %s: **%s**", c.Scenario, c.Peer, c.Status)
			if c.Divergence != "" {
				fmt.Fprintf(&b, " (%s)", c.Divergence)
			}
			b.WriteString("\n")
			if c.Detail != "" {
				fmt.Fprintf(&b, "\n  ```\n  %s\n  ```\n", strings.ReplaceAll(c.Detail, "\n", "\n  "))
			}
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}
