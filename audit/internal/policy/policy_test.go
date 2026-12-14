package policy

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/audit/report"
)

var today = time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

func write(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func sample() *report.Report {
	r := &report.Report{
		Findings: []report.Finding{
			{Rule: "VXA101", Severity: report.Error, File: "pkg/a/a_test.go", Test: "TestA", Evidence: "e1"},
			{Rule: "VXA202", Severity: report.Warning, File: "pkg/b/b_test.go", Test: "TestB", Evidence: "e2"},
		},
		Mutation: &report.Mutation{Mutants: []report.Mutant{
			{Key: "k1", File: "pkg/a/a.go", Status: report.Survived},
			{Key: "k2", File: "pkg/a/a.go", Status: report.Killed},
			{Key: "k3", File: "pkg/b/b.go", Status: report.Survived},
		}},
	}
	r.Summarize()
	return r
}

func fmax(v int) *int         { return &v }
func fmin(v float64) *float64 { return &v }

func TestLoadMissingIsZero(t *testing.T) {
	p, err := Load(filepath.Join(t.TempDir(), FileName))
	if err != nil || p.MinScore != nil || len(p.Ignore) != 0 {
		t.Fatalf("got %+v err %v", p, err)
	}
}

func TestLoadRejectsUnknownKeysAndBadValues(t *testing.T) {
	dir := t.TempDir()
	bad := []string{
		`{"min_scor": 0.5}`,
		`{"min_score": 1.5}`,
		`{"max_survived": -1}`,
		`{"ignore":[{"reason":"x"}]}`,
		`{"ignore":[{"rule":"VXA101","expires":"12/10/2026"}]}`,
		`{"ignore":[{"path":"a[","rule":"x"}]}`,
		`{} {}`,
	}
	for _, body := range bad {
		if _, err := Load(write(t, dir, FileName, body)); err == nil {
			t.Errorf("accepted %s", body)
		}
	}
}

func TestLoadIncludeHash(t *testing.T) {
	dir := t.TempDir()
	org := `{"min_score":0.8,"max_survived":10,"fail_on":["VXA101"],"ignore":[{"rule":"VXA300","path":"gen/**"}]}`
	write(t, dir, "org.json", org)
	sum := sha256.Sum256([]byte(org))
	good := `{"min_score":0.5,"max_survived":3,"fail_on":["VXA202"],"include":"org.json","include_sha256":"` + hex.EncodeToString(sum[:]) + `"}`
	p, err := Load(write(t, dir, FileName, good))
	if err != nil {
		t.Fatal(err)
	}
	if *p.MinScore != 0.8 || *p.MaxSurvived != 3 || len(p.FailOn) != 2 || len(p.Ignore) != 1 || p.Include != "" {
		t.Fatalf("combined policy = %+v", p)
	}
}

func TestLoadIncludeHashMismatch(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "org.json", `{"min_score":0.1}`)
	bad := `{"include":"org.json","include_sha256":"` + strings.Repeat("0", 64) + `"}`
	_, err := Load(write(t, dir, FileName, bad))
	if err == nil || !strings.Contains(err.Error(), "sha256 mismatch") {
		t.Fatalf("err = %v", err)
	}
}

func TestLoadIncludeNestedAndMissing(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "org.json", `{"include":"other.json"}`)
	if _, err := Load(write(t, dir, FileName, `{"include":"org.json"}`)); err == nil {
		t.Fatal("nested include accepted")
	}
	if _, err := Load(write(t, dir, FileName, `{"include":"nope.json"}`)); err == nil {
		t.Fatal("missing include accepted")
	}
}

func TestApplyDefaultFailsOnErrorFindings(t *testing.T) {
	r := sample()
	v := Apply(Policy{}, r, nil, today)
	if !v.Fail || len(v.Reasons) != 1 || !strings.Contains(v.Reasons[0], "VXA101") {
		t.Fatalf("verdict = %+v", v)
	}
}

func TestApplyFailOnRule(t *testing.T) {
	v := Apply(Policy{FailOn: []string{"VXA202"}}, sample(), nil, today)
	if !v.Fail || !strings.Contains(v.Reasons[0], "VXA202") || len(v.Reasons) != 1 {
		t.Fatalf("verdict = %+v", v)
	}
}

func TestApplyThresholds(t *testing.T) {
	p := Policy{FailOn: []string{"none"}, MinScore: fmin(0.9), MaxSurvived: fmax(1)}
	v := Apply(p, sample(), nil, today)
	if !v.Fail || len(v.Reasons) != 2 {
		t.Fatalf("verdict = %+v", v)
	}
	ok := Apply(Policy{FailOn: []string{"none"}, MinScore: fmin(0.3), MaxSurvived: fmax(2)}, sample(), nil, today)
	if ok.Fail {
		t.Fatalf("should pass: %+v", ok)
	}
}

func TestApplyWaiverRemovesAndCounts(t *testing.T) {
	p := Policy{Ignore: []Waiver{
		{Rule: "VXA101", Path: "pkg/a/**", Reason: "legacy", Expires: "2026-12-10"},
		{Path: "pkg/b/b.go", Reason: "generated"},
	}}
	r := sample()
	v := Apply(p, r, nil, today)
	if v.Fail || v.Waived != 2 {
		t.Fatalf("verdict = %+v", v)
	}
	if len(r.Findings) != 1 || len(r.Mutation.Mutants) != 2 || r.Summary.Survived != 1 || r.Summary.Findings != 1 {
		t.Fatalf("report after waivers: %+v %+v", r.Findings, r.Summary)
	}
}

func TestApplyExpiredWaiverBecomesFinding(t *testing.T) {
	p := Policy{Ignore: []Waiver{{Rule: "VXA101", Path: "pkg/a/**", Reason: "legacy", Expires: "2026-12-09"}}}
	r := sample()
	v := Apply(p, r, nil, today)
	if v.Waived != 0 || !v.Fail {
		t.Fatalf("verdict = %+v", v)
	}
	var found bool
	for _, f := range r.Findings {
		found = found || (f.Rule == ExpiredRule && f.Name == "expired-waiver" && f.Severity == report.Error)
	}
	if !found || len(r.Findings) != 3 {
		t.Fatalf("findings = %+v", r.Findings)
	}
	if !strings.Contains(strings.Join(v.Reasons, ";"), ExpiredRule) {
		t.Fatalf("reasons = %v", v.Reasons)
	}
}

func TestApplyWaiverByMutantKey(t *testing.T) {
	r := sample()
	v := Apply(Policy{FailOn: []string{"none"}, MaxSurvived: fmax(0), Ignore: []Waiver{{Key: "k1"}, {Key: "k3"}}}, r, nil, today)
	if v.Fail || v.Waived != 2 {
		t.Fatalf("verdict = %+v", v)
	}
}

func TestRatchetFailsOnlyOnNew(t *testing.T) {
	old := sample()
	b := NewBaseline(old)
	r := sample()
	r.Mutation.Mutants = append(r.Mutation.Mutants, report.Mutant{Key: "k4", Status: report.Survived})
	r.Findings = append(r.Findings, report.Finding{Rule: "VXA103", Severity: report.Error, File: "n.go", Evidence: "new"})
	p := Policy{MaxNewSurvived: fmax(0), MinScore: fmin(0.99)}
	v := Apply(p, r, &b, today)
	if !v.Fail || v.NewSurvived != 1 || v.NewFindings != 1 || len(v.Reasons) != 2 {
		t.Fatalf("verdict = %+v", v)
	}
	same := Apply(p, sample(), &b, today)
	if same.Fail || same.Fixed != 0 {
		t.Fatalf("unchanged run failed: %+v", same)
	}
}

func TestRatchetReportsFixedAndNeverGrows(t *testing.T) {
	b := NewBaseline(sample())
	r := sample()
	r.Mutation.Mutants[0].Status = report.Killed
	r.Findings = r.Findings[1:]
	r.Findings = append(r.Findings, report.Finding{Rule: "VXA999", File: "z.go", Evidence: "brand-new"})
	r.Mutation.Mutants = append(r.Mutation.Mutants, report.Mutant{Key: "k9", Status: report.Survived})
	v := Apply(Policy{FailOn: []string{"none"}}, r, &b, today)
	if v.Fixed != 2 {
		t.Fatalf("fixed = %d", v.Fixed)
	}
	tight := Ratchet(b, r)
	if len(tight.Survived) != 1 || tight.Survived[0] != "k3" || len(tight.Findings) != 1 {
		t.Fatalf("tight = %+v", tight)
	}
	for _, k := range tight.Survived {
		if k == "k9" {
			t.Fatal("ratchet grew")
		}
	}
	if len(Ratchet(tight, r).Survived) != 1 {
		t.Fatal("ratchet not idempotent")
	}
}

func TestBaselineSaveLoadStable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "baseline.json")
	b := Baseline{Survived: []string{"b", "a", "b"}, Findings: []string{"z", "y"}}
	if err := SaveBaseline(path, b); err != nil {
		t.Fatal(err)
	}
	first, _ := os.ReadFile(path)
	got, err := LoadBaseline(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := SaveBaseline(path, *got); err != nil {
		t.Fatal(err)
	}
	second, _ := os.ReadFile(path)
	if string(first) != string(second) || got.Survived[0] != "a" || len(got.Survived) != 2 || got.Findings[0] != "y" {
		t.Fatalf("unstable: %s vs %s", first, second)
	}
	if _, err := LoadBaseline(filepath.Join(t.TempDir(), "none.json")); err == nil {
		t.Fatal("missing baseline loaded")
	}
}

func TestFingerprintIgnoresLine(t *testing.T) {
	a := report.Finding{Rule: "R", File: "f.go", Test: "T", Evidence: "e", Line: 1}
	b := a
	b.Line = 99
	c := a
	c.Evidence = "other"
	if Fingerprint(a) != Fingerprint(b) || Fingerprint(a) == Fingerprint(c) {
		t.Fatal("fingerprint wrong")
	}
}

func TestGlobMatch(t *testing.T) {
	cases := []struct {
		pat, name string
		want      bool
	}{
		{"*.go", "a/b/c.go", true},
		{"a/**", "a/b/c.go", true},
		{"**/gen/*.go", "x/y/gen/z.go", true},
		{"a/*.go", "a/b/c.go", false},
		{"pkg/a/a.go", "./pkg/a/a.go", true},
		{"pkg/a/a.go", "pkg/b/a.go", false},
	}
	for _, c := range cases {
		if got := globMatch(c.pat, c.name); got != c.want {
			t.Errorf("globMatch(%q,%q) = %v", c.pat, c.name, got)
		}
	}
}

func TestResolvePrefersCurrentNameAndFallsBackToFormer(t *testing.T) {
	dir := t.TempDir()
	if path, former, _ := Resolve(dir); path != filepath.Join(dir, FileName) || former {
		t.Fatalf("empty dir: %s %v", path, former)
	}
	if err := os.WriteFile(filepath.Join(dir, FormerFileName), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if path, former, _ := Resolve(dir); path != filepath.Join(dir, FormerFileName) || !former {
		t.Fatalf("former only: %s %v", path, former)
	}
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if path, former, _ := Resolve(dir); path != filepath.Join(dir, FileName) || former {
		t.Fatalf("both: %s %v", path, former)
	}
}

func TestFormerRuleIDsStillMatchWaiversFailOnAndBaselines(t *testing.T) {
	p, err := decode([]byte(`{"fail_on":["VXP001"],"ignore":[{"rule":"VXP002","path":"a_test.go","reason":"legacy"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if p.FailOn[0] != "VXA001" || p.Ignore[0].Rule != "VXA002" {
		t.Fatalf("policy = %+v", p)
	}
	path := filepath.Join(t.TempDir(), "baseline.json")
	if err := os.WriteFile(path, []byte(`{"version":1,"survived":[],"findings":["VXP001|a_test.go|TestA|abcd"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	b, err := LoadBaseline(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Findings) != 1 || b.Findings[0] != "VXA001|a_test.go|TestA|abcd" {
		t.Fatalf("baseline = %+v", b.Findings)
	}
}
