// Package policy loads the committed .vxaudit.yaml or .vxaudit.json, applies waivers and a ratchet baseline to a report and returns the gate verdict.
package policy

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/versatile-sh/vxc/audit/report"
)

// FileName is the conventional name of the policy file at the root of a repository.
const FileName = ".vxaudit.json"

// FileNameYAML is the YAML form of the policy file; FileNameYML is its short spelling.
const (
	FileNameYAML = ".vxaudit.yaml"
	FileNameYML  = ".vxaudit.yml"
)

// FormerFileName is the policy file name used before the tool was renamed; it is still read when FileName is absent.
const FormerFileName = ".vxprove.json"

const dateLayout = "2006-01-02"

// Waiver silences matching findings or mutants until Expires; an expired waiver stops applying and becomes finding VXA900. Line, Column and Operator narrow a path waiver to mutants.
type Waiver struct {
	Rule     string `json:"rule,omitempty"`
	Path     string `json:"path,omitempty"`
	Test     string `json:"test,omitempty"`
	Key      string `json:"key,omitempty"`
	Line     int    `json:"line,omitempty"`
	Column   int    `json:"column,omitempty"`
	Operator string `json:"operator,omitempty"`
	Reason   string `json:"reason,omitempty"`
	Expires  string `json:"expires,omitempty"`
}

// Policy is the committed gate configuration; unset limits are not enforced.
type Policy struct {
	MinScore       *float64 `json:"min_score,omitempty"`
	MaxSurvived    *int     `json:"max_survived,omitempty"`
	MaxNewSurvived *int     `json:"max_new_survived,omitempty"`
	FailOn         []string `json:"fail_on,omitempty"`
	Ignore         []Waiver `json:"ignore,omitempty"`
	Include        string   `json:"include,omitempty"`
	IncludeSHA256  string   `json:"include_sha256,omitempty"`
}

// Resolve returns the policy path under root: the one of FileNameYAML, FileNameYML and FileName that exists, or FormerFileName when none does and that file exists, with former set.
func Resolve(root string) (path string, former bool, err error) {
	var found []string
	for _, name := range []string{FileNameYAML, FileNameYML, FileName} {
		if _, statErr := os.Stat(filepath.Join(root, name)); statErr == nil {
			found = append(found, name)
		}
	}
	switch {
	case len(found) > 1:
		return "", false, fmt.Errorf("policy: %s both exist in %s; keep one", strings.Join(found, " and "), root)
	case len(found) == 1:
		return filepath.Join(root, found[0]), false, nil
	}
	old := filepath.Join(root, FormerFileName)
	if _, statErr := os.Stat(old); statErr == nil {
		return old, true, nil
	}
	return filepath.Join(root, FileName), false, nil
}

// IsYAML reports whether path names a YAML policy file by its extension.
func IsYAML(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".yaml" || ext == ".yml"
}

// Load reads the policy at path and merges its org include; a missing file is the zero policy.
func Load(path string) (Policy, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Policy{}, nil
	}
	if err != nil {
		return Policy{}, fmt.Errorf("policy: read %s: %w", path, err)
	}
	p, err := decodeFile(path, data, true)
	if err != nil {
		return Policy{}, fmt.Errorf("policy: %s: %w", path, err)
	}
	if p.Include == "" {
		return p, nil
	}
	org, err := loadInclude(filepath.Dir(path), p)
	if err != nil {
		return Policy{}, fmt.Errorf("policy: %s: %w", path, err)
	}
	return combine(org, p), nil
}

func loadInclude(dir string, p Policy) (Policy, error) {
	file := p.Include
	if !filepath.IsAbs(file) {
		file = filepath.Join(dir, file)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return Policy{}, fmt.Errorf("include %s: %w", p.Include, err)
	}
	if want := strings.ToLower(strings.TrimSpace(p.IncludeSHA256)); want != "" {
		sum := sha256.Sum256(data)
		if got := hex.EncodeToString(sum[:]); got != want {
			return Policy{}, fmt.Errorf("include %s: sha256 mismatch: got %s, want %s", p.Include, got, want)
		}
	}
	org, err := decodeFile(file, data, false)
	if err != nil {
		return Policy{}, fmt.Errorf("include %s: %w", p.Include, err)
	}
	if org.Include != "" {
		return Policy{}, fmt.Errorf("include %s: nested include is not allowed", p.Include)
	}
	return org, nil
}

func decodeFile(path string, data []byte, allowRun bool) (Policy, error) {
	if IsYAML(path) {
		return decodeYAML(data, allowRun)
	}
	return decode(data)
}

func decode(data []byte) (Policy, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var p Policy
	if err := dec.Decode(&p); err != nil {
		return Policy{}, fmt.Errorf("decode: %w", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return Policy{}, errors.New("decode: trailing data after the policy object")
	}
	p.canonicalizeRules()
	return p, p.validate()
}

func (p *Policy) canonicalizeRules() {
	for i, id := range p.FailOn {
		p.FailOn[i] = report.CanonicalRule(id)
	}
	for i := range p.Ignore {
		p.Ignore[i].Rule = report.CanonicalRule(p.Ignore[i].Rule)
	}
}

func (p Policy) validate() error {
	if p.MinScore != nil && (*p.MinScore < 0 || *p.MinScore > 1) {
		return fmt.Errorf("min_score %v outside [0, 1]", *p.MinScore)
	}
	if p.MaxSurvived != nil && *p.MaxSurvived < 0 {
		return errors.New("max_survived must not be negative")
	}
	if p.MaxNewSurvived != nil && *p.MaxNewSurvived < 0 {
		return errors.New("max_new_survived must not be negative")
	}
	for i, w := range p.Ignore {
		if err := w.validate(); err != nil {
			return fmt.Errorf("ignore[%d]: %w", i, err)
		}
	}
	return nil
}

func (w Waiver) validate() error {
	if w.Line < 0 || w.Column < 0 {
		return errors.New("line and column must not be negative")
	}
	if (w.Line > 0 || w.Column > 0 || w.Operator != "") && (w.Path == "" || w.Rule != "" || w.Test != "") {
		return errors.New("line, column and operator narrow a path waiver for mutants: they need path and no rule or test")
	}
	if w.Rule == "" && w.Path == "" && w.Test == "" && w.Key == "" {
		return errors.New("waiver needs at least one of rule, path, test, key")
	}
	if w.Expires != "" {
		if _, err := time.Parse(dateLayout, w.Expires); err != nil {
			return fmt.Errorf("expires %q is not YYYY-MM-DD", w.Expires)
		}
	}
	for _, seg := range strings.Split(w.Path, "/") {
		if _, err := path.Match(seg, ""); err != nil {
			return fmt.Errorf("path glob %q: %w", w.Path, err)
		}
	}
	return nil
}

func combine(org, local Policy) Policy {
	out := Policy{
		MinScore:       strictestMin(org.MinScore, local.MinScore),
		MaxSurvived:    strictestMax(org.MaxSurvived, local.MaxSurvived),
		MaxNewSurvived: strictestMax(org.MaxNewSurvived, local.MaxNewSurvived),
		FailOn:         unionStrings(org.FailOn, local.FailOn),
		Ignore:         append(append([]Waiver(nil), org.Ignore...), local.Ignore...),
	}
	return out
}

func strictestMin(a, b *float64) *float64 {
	if a == nil || (b != nil && *b > *a) {
		return b
	}
	return a
}

func strictestMax(a, b *int) *int {
	if a == nil || (b != nil && *b < *a) {
		return b
	}
	return a
}

func unionStrings(a, b []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range append(append([]string(nil), a...), b...) {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
