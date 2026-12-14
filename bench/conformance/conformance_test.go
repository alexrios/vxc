package conformance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/txtar"
)

func scenario(t *testing.T, header string) *Scenario {
	t.Helper()
	s, err := parse("x", &txtar.Archive{Comment: []byte(header), Files: []txtar.File{{Name: "a.go", Data: []byte("package a\n")}}})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

const base = "tool: vxlint\npeers: golangci-lint\nsummary: s\n"

var tool = Tool{Name: "vxlint", Self: Side{Name: "vxlint"}, Peers: []Side{{Name: "golangci-lint"}}, Rewrites: map[string]func(string) string{"text-rewrite": func(line string) string { return strings.ReplaceAll(line, "theirs", "mine") }}}

func TestJudge(t *testing.T) {
	finding := Observation{Class: Findings, Lines: []string{"a.go:1:1: x"}}
	noisy := finding
	noisy.Reason = "unexpected warning"
	other := Observation{Class: Findings, Lines: []string{"a.go:2:1: x"}}
	clean := Observation{Class: Clean}
	failed := Observation{Class: Errored, Reason: "a.go:1:1: expected ')'"}
	listed := map[string]bool{"type-errors": true, "text-rewrite": true}
	for _, c := range []struct {
		name, header string
		mine, theirs Observation
		want         string
	}{
		{"equal finding", "category: finding", finding, finding, Equal},
		{"quiet finding", "category: finding\nexpect.vxlint:", finding, finding, Equal},
		{"unexpected warning", "category: finding\nexpect.vxlint:", noisy, finding, Fail},
		{"different findings", "category: finding", finding, other, Fail},
		{"finding scenario with no finding", "category: finding", clean, clean, Fail},
		{"finding scenario that errored", "category: finding", failed, failed, Fail},
		{"success", "category: success", clean, clean, Equal},
		{"success that found something", "category: success", finding, finding, Fail},
		{"failure", "category: failure", tidy(Observation{Class: Errored, Lines: []string{"error: a.go:1:1: x"}}), tidy(Observation{Class: Errored, Lines: []string{"error: a.go:1:1: x"}}), Equal},
		{"failure with no line and no expect", "category: failure", failed, failed, Fail},
		{"failure with no line and one expect", "category: failure\nexpect.vxlint: expected", failed, failed, Fail},
		{"failure with no line and both expects", "category: failure\nexpect.vxlint: expected\nexpect.golangci-lint: expected", failed, failed, Equal},
		{"failure that did not fail", "category: failure", clean, clean, Fail},
		{"failure with another reason", "category: failure\nexpect.vxlint: panic\nexpect.golangci-lint: expected", failed, failed, Fail},
		{"class pin broken", "category: edge\nclass: vxlint=clean", finding, finding, Fail},
		{"listed divergence", "category: edge\ndiverge: golangci-lint=type-errors\nclass: vxlint=findings golangci-lint=error", finding, failed, Divergent},
		{"divergence without class pins", "category: edge\ndiverge: golangci-lint=type-errors", finding, failed, Fail},
		{"stale divergence", "category: edge\ndiverge: golangci-lint=type-errors\nclass: vxlint=findings golangci-lint=findings", finding, finding, Fail},
		{"unlisted divergence id", "category: edge\ndiverge: golangci-lint=nope\nclass: vxlint=findings golangci-lint=error", finding, failed, Fail},
		{
			"rewrite divergence", "category: finding\ndiverge: golangci-lint=text-rewrite",
			Observation{Class: Findings, Lines: []string{"a.go:3:9: mine"}},
			Observation{Class: Findings, Lines: []string{"a.go:3:9: theirs"}},
			Divergent,
		},
		{
			"rewrite divergence that differs elsewhere", "category: finding\ndiverge: golangci-lint=text-rewrite",
			Observation{Class: Findings, Lines: []string{"a.go:3:9: mine"}},
			Observation{Class: Findings, Lines: []string{"a.go:4:9: theirs"}},
			Fail,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := scenario(t, base+c.header)
			if got, detail := judge(tool, s, "golangci-lint", listed, tidy(c.mine), tidy(c.theirs)); got != c.want {
				t.Errorf("judge = %s (%s), want %s", got, detail, c.want)
			}
		})
	}
}

func TestParseRejectsBadHeaders(t *testing.T) {
	for _, h := range []string{
		"peers: p\ncategory: edge\nsummary: s",
		"tool: t\ncategory: edge\nsummary: s",
		"tool: t\npeers: p\ncategory: maybe\nsummary: s",
		"tool: t\npeers: p\ncategory: edge",
		"tool: t\npeers: p\ncategory: edge\nsummary: s\ndiverge: q=id",
		"tool: t\npeers: p\ncategory: edge\nsummary: s\ncolour: red",
		"tool: t\npeers: p\ncategory: edge\nsummary: s\nno colon",
	} {
		if _, err := parse("x", &txtar.Archive{Comment: []byte(h)}); err == nil {
			t.Errorf("accepted %q", h)
		}
	}
}

func TestValidateRejectsUnknownToolsPeersAndSides(t *testing.T) {
	for _, h := range []string{
		"tool: vxfmt\npeers: gofmt\ncategory: edge\nsummary: s",
		"tool: vxlint\npeers: revive\ncategory: edge\nsummary: s",
		base + "category: edge\nclass: vlint=clean",
		base + "category: edge\nexpect.vlint: x",
	} {
		if err := Validate([]*Scenario{scenario(t, h)}, []Tool{tool}); err == nil {
			t.Errorf("accepted %q", h)
		}
	}
	if err := Validate([]*Scenario{scenario(t, base+"category: edge")}, []Tool{tool}); err != nil {
		t.Error(err)
	}
}

func TestLoadRejectsDuplicates(t *testing.T) {
	dir := t.TempDir()
	body := base + "category: edge\n-- go.mod --\nmodule m\n"
	for _, name := range []string{"a.txtar", "b.txtar"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "same files") {
		t.Errorf("Load = %v, want a duplicate error", err)
	}
}

func TestGolangciCacheIsolatesUnreadableFiles(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	plain := scenario(t, base+"category: edge")
	locked := scenario(t, base+"category: edge\nunreadablefile: b.go")
	if golangciCache(first, plain) != golangciCache(second, plain) {
		t.Fatal("ordinary scenarios lost their shared cache")
	}
	cache := golangciCache(first, locked)
	if cache == golangciCache(first, plain) || cache == golangciCache(second, locked) {
		t.Fatal("an unreadable file can reuse a cached package result")
	}
}

func TestProblems(t *testing.T) {
	r := &Report{Matrix: []Count{{Tool: "t", Peer: "p", Equal: 100}, {Tool: "t", Peer: "q", Skipped: 3}, {Tool: "t", Peer: "r", Equal: 99, Failures: 1}}}
	if got := r.Problems(false, 100); len(got) != 2 {
		t.Errorf("Problems = %q, want the failure and the short count of r", got)
	}
	if got := r.Problems(true, 100); len(got) != 3 {
		t.Errorf("Problems = %q, want the skip of q too", got)
	}
}
