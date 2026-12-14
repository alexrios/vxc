package policy

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/versatile-sh/vxc/audit/report"
)

// BaselineVersion is the schema version of the baseline file.
const BaselineVersion = 1

// Baseline is the accepted debt: survived mutant keys and finding fingerprints, sorted and unique.
type Baseline struct {
	Version  int      `json:"version"`
	Survived []string `json:"survived"`
	Findings []string `json:"findings"`
}

// Fingerprint identifies a finding across runs by rule, file, test and evidence, never by line.
func Fingerprint(f report.Finding) string {
	sum := sha256.Sum256([]byte(f.Evidence))
	return f.Rule + "|" + f.File + "|" + f.Test + "|" + hex.EncodeToString(sum[:8])
}

func canonicalFingerprint(key string) string {
	rule, rest, ok := strings.Cut(key, "|")
	if !ok {
		return key
	}
	return report.CanonicalRule(rule) + "|" + rest
}

// NewBaseline captures every survived mutant and finding of r.
func NewBaseline(r *report.Report) Baseline {
	return Baseline{Version: BaselineVersion, Survived: survivedKeys(r), Findings: fingerprints(r)}
}

// Ratchet returns b without the entries r no longer has; it never adds one.
func Ratchet(b Baseline, r *report.Report) Baseline {
	current := NewBaseline(r)
	return Baseline{
		Version:  BaselineVersion,
		Survived: intersect(b.Survived, current.Survived),
		Findings: intersect(b.Findings, current.Findings),
	}
}

// LoadBaseline reads a baseline file; a missing file returns an error wrapping fs.ErrNotExist.
func LoadBaseline(path string) (*Baseline, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("baseline: read %s: %w", path, err)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var b Baseline
	if err := dec.Decode(&b); err != nil {
		return nil, fmt.Errorf("baseline: %s: %w", path, err)
	}
	if b.Version != BaselineVersion {
		return nil, fmt.Errorf("baseline: %s: unsupported version %d", path, b.Version)
	}
	for i, key := range b.Findings {
		b.Findings[i] = canonicalFingerprint(key)
	}
	b.Survived, b.Findings = normalized(b.Survived), normalized(b.Findings)
	return &b, nil
}

// SaveBaseline writes b sorted and unique, atomically, with a trailing newline.
func SaveBaseline(path string, b Baseline) error {
	b.Version = BaselineVersion
	b.Survived, b.Findings = normalized(b.Survived), normalized(b.Findings)
	data, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return fmt.Errorf("baseline: encode: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".vxaudit-baseline-*")
	if err != nil {
		return fmt.Errorf("baseline: %w", err)
	}
	_, werr := tmp.Write(append(data, '\n'))
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr); err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("baseline: write %s: %w", path, err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("baseline: replace %s: %w", path, err)
	}
	return nil
}

func survivedKeys(r *report.Report) []string {
	var keys []string
	if r.Mutation == nil {
		return normalized(keys)
	}
	for _, m := range r.Mutation.Mutants {
		if m.Status == report.Survived {
			keys = append(keys, m.Key)
		}
	}
	return normalized(keys)
}

func fingerprints(r *report.Report) []string {
	var out []string
	for _, f := range r.Findings {
		out = append(out, Fingerprint(f))
	}
	return normalized(out)
}

func normalized(in []string) []string {
	set := map[string]bool{}
	for _, s := range in {
		set[s] = true
	}
	out := make([]string, 0, len(set))
	for s := range set {
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

func intersect(a, b []string) []string {
	in := toSet(b)
	var out []string
	for _, s := range a {
		if in[s] {
			out = append(out, s)
		}
	}
	return normalized(out)
}

func toSet(in []string) map[string]bool {
	set := make(map[string]bool, len(in))
	for _, s := range in {
		set[s] = true
	}
	return set
}
