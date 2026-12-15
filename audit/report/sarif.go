package report

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const (
	sarifVersion = "2.1.0"
	sarifSchema  = "https://json.schemastore.org/sarif-2.1.0.json"
	fingerprint  = "vxaudit/v1"

	// RulePseudoTested is the rule id of a function whose removal no test notices.
	RulePseudoTested = "VXA100"
	// RuleRedundantTest is the rule id of a test whose every kill another test also makes.
	RuleRedundantTest = "VXA101"
	// RuleOrderDependent is the rule id of a test that passes only because an earlier test leaves state behind.
	RuleOrderDependent = "VXA009"
)

type sarifLog struct {
	Version string     `json:"version"`
	Schema  string     `json:"$schema"`
	Runs    []sarifRun `json:"runs"`
}

type sarifRun struct {
	Tool    sarifTool     `json:"tool"`
	Results []sarifResult `json:"results"`
}

type sarifTool struct {
	Driver sarifDriver `json:"driver"`
}

type sarifDriver struct {
	Name  string      `json:"name"`
	Rules []sarifRule `json:"rules"`
}

type sarifText struct {
	Text string `json:"text"`
}

type sarifRule struct {
	ID               string          `json:"id"`
	Name             string          `json:"name"`
	ShortDescription sarifText       `json:"shortDescription"`
	Help             sarifText       `json:"help"`
	Default          sarifLevel      `json:"defaultConfiguration"`
	Properties       sarifProperties `json:"properties"`
}

type sarifLevel struct {
	Level string `json:"level"`
}

type sarifProperties struct {
	Tags []string `json:"tags"`
}

type sarifResult struct {
	RuleID              string            `json:"ruleId"`
	Level               string            `json:"level"`
	Message             sarifText         `json:"message"`
	Locations           []sarifLocation   `json:"locations"`
	PartialFingerprints map[string]string `json:"partialFingerprints"`
	Fixes               []sarifFix        `json:"fixes,omitempty"`
}

type sarifLocation struct {
	Physical sarifPhysical `json:"physicalLocation"`
}

type sarifPhysical struct {
	Artifact sarifArtifact `json:"artifactLocation"`
	Region   sarifRegion   `json:"region"`
}

type sarifArtifact struct {
	URI string `json:"uri"`
}

type sarifRegion struct {
	StartLine   int `json:"startLine"`
	StartColumn int `json:"startColumn,omitempty"`
}

type sarifFix struct {
	Description     sarifText     `json:"description"`
	ArtifactChanges []sarifChange `json:"artifactChanges"`
}

type sarifChange struct {
	Artifact     sarifArtifact      `json:"artifactLocation"`
	Replacements []sarifReplacement `json:"replacements"`
}

type sarifReplacement struct {
	DeletedRegion   sarifSpan `json:"deletedRegion"`
	InsertedContent sarifText `json:"insertedContent"`
}

type sarifSpan struct {
	StartLine   int `json:"startLine"`
	StartColumn int `json:"startColumn"`
	EndLine     int `json:"endLine"`
	EndColumn   int `json:"endColumn"`
}

// WriteSARIF writes r as a SARIF 2.1.0 log with one result per finding, survived mutant and deletion candidate.
// Each result carries a stable fingerprint so code scanning tracks it across commits.
func WriteSARIF(w io.Writer, r *Report) error {
	results := sarifResults(r)
	log := sarifLog{
		Version: sarifVersion,
		Schema:  sarifSchema,
		Runs: []sarifRun{{
			Tool:    sarifTool{Driver: sarifDriver{Name: "vxaudit", Rules: sarifRules(r, results)}},
			Results: results,
		}},
	}
	if err := EncodeIndented(w, log); err != nil {
		return fmt.Errorf("write sarif: %w", err)
	}
	return nil
}

func sarifResults(r *Report) []sarifResult {
	results := []sarifResult{}
	for _, f := range r.Findings {
		results = append(results, findingResult(r, f))
	}
	if r.Mutation == nil {
		return results
	}
	for i := range r.Mutation.Mutants {
		m := &r.Mutation.Mutants[i]
		if m.Status == Survived {
			results = append(results, mutantResult(r, m))
		}
	}
	uri := candidateURIs(r)
	for _, c := range r.Mutation.Candidates {
		results = append(results, candidateResult(uri(c), c))
	}
	return results
}

func findingResult(r *Report, f Finding) sarifResult {
	res := sarifResult{
		RuleID:    f.Rule,
		Level:     sarifSeverity(f.Severity),
		Message:   sarifText{Text: findingMessage(f)},
		Locations: sarifLocations(relURI(r.Root, f.File), f.Line, f.Column),
		PartialFingerprints: map[string]string{
			fingerprint: digest(f.Rule, f.File, f.Test, f.Evidence),
		},
	}
	res.Fixes = sarifFixes(f.Fix, res.Locations[0].Physical.Artifact.URI)
	return res
}

func findingMessage(f Finding) string {
	if f.Hint == "" {
		return f.Message
	}
	return f.Message + " (" + f.Hint + ")"
}

func mutantResult(r *Report, m *Mutant) sarifResult {
	key := m.Key
	if key == "" {
		key = digest(RulePseudoTested, m.File, m.Function, m.Package)
	}
	uri := relURI(r.Root, m.File)
	return sarifResult{
		RuleID: RulePseudoTested,
		Level:  "error",
		Message: sarifText{Text: fmt.Sprintf("%s survives with its body removed; covered by %s",
			m.Function, coveredBy(m.Covering))},
		Locations:           sarifLocations(uri, m.Line, 0),
		PartialFingerprints: map[string]string{fingerprint: key},
		Fixes:               sarifFixes(m.Fix, uri),
	}
}

func candidateResult(uri string, c DeletionCandidate) sarifResult {
	return sarifResult{
		RuleID: RuleRedundantTest,
		Level:  "warning",
		Message: sarifText{Text: fmt.Sprintf("%s costs %d ms per run and kills nothing another test does not: %s",
			c.Test, c.WallMS, c.Reason)},
		Locations:           sarifLocations(uri, 1, 0),
		PartialFingerprints: map[string]string{fingerprint: digest(RuleRedundantTest, c.Package, c.Test)},
	}
}

func candidateURIs(r *Report) func(DeletionCandidate) string {
	dirs := map[string]string{}
	if r.Mutation != nil {
		for i := range r.Mutation.Packages {
			p := &r.Mutation.Packages[i]
			if _, known := dirs[p.Path]; !known && p.Dir != "" {
				dirs[p.Path] = relURI(r.Root, p.Dir)
			}
		}
	}
	return func(c DeletionCandidate) string {
		if dir, ok := dirs[c.Package]; ok {
			return dir
		}
		return c.Package
	}
}

func sarifLocations(uri string, line, column int) []sarifLocation {
	return []sarifLocation{{Physical: sarifPhysical{
		Artifact: sarifArtifact{URI: uri},
		Region:   sarifRegion{StartLine: max(line, 1), StartColumn: column},
	}}}
}

func sarifSeverity(s Severity) string {
	switch s {
	case Error:
		return "error"
	case Warning:
		return "warning"
	}
	return "note"
}

func relURI(root, path string) string {
	if filepath.IsAbs(path) && root != "" {
		if rel, err := filepath.Rel(root, path); err == nil && !strings.HasPrefix(rel, "..") {
			path = rel
		}
	}
	return filepath.ToSlash(path)
}

func digest(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:16])
}

func sarifRules(r *Report, results []sarifResult) []sarifRule {
	byID := map[string]sarifRule{}
	for _, f := range r.Findings {
		byID[f.Rule] = sarifRule{ID: f.Rule, Name: f.Name, ShortDescription: sarifText{Text: f.Message},
			Help: sarifText{Text: f.Hint}, Default: sarifLevel{Level: sarifSeverity(f.Severity)}}
	}
	for _, res := range results {
		switch res.RuleID {
		case RulePseudoTested:
			byID[res.RuleID] = sarifRule{ID: res.RuleID, Name: "pseudo-tested",
				ShortDescription: sarifText{Text: "function is covered by tests that cannot notice its body being removed"},
				Help:             sarifText{Text: "assert on the function's result or effect so a test fails when the body is gone"},
				Default:          sarifLevel{Level: "error"}}
		case RuleRedundantTest:
			byID[res.RuleID] = sarifRule{ID: res.RuleID, Name: "redundant-test",
				ShortDescription: sarifText{Text: "test kills nothing another test does not already kill"},
				Help:             sarifText{Text: "delete the test or merge its unique cases into the test that subsumes it"},
				Default:          sarifLevel{Level: "warning"}}
		}
	}
	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	rules := make([]sarifRule, 0, len(ids))
	for _, id := range ids {
		rule := byID[id]
		rule.Properties = sarifProperties{Tags: []string{"tests"}}
		rules = append(rules, rule)
	}
	return rules
}

func sarifFixes(fix *Fix, uri string) []sarifFix {
	if fix == nil || fix.Patch == "" {
		return nil
	}
	reps := patchReplacements(fix.Patch)
	if len(reps) == 0 {
		return nil
	}
	return []sarifFix{{
		Description:     sarifText{Text: fix.Explanation},
		ArtifactChanges: []sarifChange{{Artifact: sarifArtifact{URI: uri}, Replacements: reps}},
	}}
}

func patchReplacements(patch string) []sarifReplacement {
	var reps []sarifReplacement
	var cur *sarifReplacement
	var added strings.Builder
	flush := func() {
		if cur != nil {
			cur.InsertedContent.Text = added.String()
			reps = append(reps, *cur)
			added.Reset()
			cur = nil
		}
	}
	for _, line := range strings.Split(patch, "\n") {
		if strings.HasPrefix(line, "@@") {
			flush()
			cur = parseHunk(line)
			continue
		}
		if cur == nil || line == "" {
			continue
		}
		if line[0] == ' ' || line[0] == '+' {
			added.WriteString(line[1:] + "\n")
		}
	}
	flush()
	return reps
}

func parseHunk(header string) *sarifReplacement {
	fields := strings.Fields(header)
	if len(fields) < 3 || !strings.HasPrefix(fields[1], "-") {
		return nil
	}
	start, count, ok := strings.Cut(strings.TrimPrefix(fields[1], "-"), ",")
	s, err := strconv.Atoi(start)
	if err != nil {
		return nil
	}
	n := 1
	if ok {
		if n, err = strconv.Atoi(count); err != nil {
			return nil
		}
	}
	if n == 0 {
		s++
	}
	return &sarifReplacement{DeletedRegion: sarifSpan{StartLine: s, StartColumn: 1, EndLine: s + n, EndColumn: 1}}
}
