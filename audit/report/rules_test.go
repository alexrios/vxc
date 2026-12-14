package report

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCanonicalRuleMapsFormerIDs(t *testing.T) {
	cases := map[string]string{
		"VXP001": "VXA001",
		"vxp100": "VXA100",
		"VXA001": "VXA001",
		"VXP":    "VXP",
		"error":  "error",
		"":       "",
	}
	for in, want := range cases {
		if got := CanonicalRule(in); got != want {
			t.Errorf("CanonicalRule(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLoadCanonicalizesFormerRuleIDs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "report.json")
	data := `{"version":1,"findings":[{"rule":"VXP001"},{"rule":"VXA002"}],"perf":[{"rule":"VXP200"}]}`
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if r.Findings[0].Rule != "VXA001" || r.Findings[1].Rule != "VXA002" || r.Perf[0].Rule != "VXA200" {
		t.Fatalf("rules = %+v %+v", r.Findings, r.Perf)
	}
}
