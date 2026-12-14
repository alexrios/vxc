package policy

import (
	"reflect"
	"strings"
	"testing"
)

const gateJSON = `{
  "min_score": 0.8,
  "max_survived": 40,
  "max_new_survived": 0,
  "fail_on": ["error", "VXA003"],
  "ignore": [
    {"rule": "VXA005", "path": "internal/legacy/**", "reason": "fixtures", "expires": "2027-03-31"},
    {"key": "abc", "test": "TestX"}
  ]
}`

const gateYAML = `min_score: 0.8
max_survived: 40
max_new_survived: 0
fail_on: [error, VXA003]
ignore:
  - rule: VXA005
    path: internal/legacy/**
    reason: fixtures
    expires: 2027-03-31
  - key: abc
    test: TestX
`

func TestYAMLAndJSONGateKeysAreEquivalent(t *testing.T) {
	dir := t.TempDir()
	fromJSON, err := Load(write(t, dir, ".vxaudit.json", gateJSON))
	if err != nil {
		t.Fatal(err)
	}
	fromYAML, err := Load(write(t, dir, ".vxaudit.yaml", gateYAML))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(fromJSON, fromYAML) {
		t.Fatalf("json %+v != yaml %+v", fromJSON, fromYAML)
	}
}

func TestYAMLUnknownKeyNamesTheLine(t *testing.T) {
	dir := t.TempDir()
	_, err := Load(write(t, dir, ".vxaudit.yaml", "min_score: 0.5\n\nmin_scor: 1\n"))
	if err == nil || !strings.Contains(err.Error(), "line 3") || !strings.Contains(err.Error(), `"min_scor"`) {
		t.Fatalf("err = %v", err)
	}
	_, err = Load(write(t, dir, ".vxaudit.yml", "ignore:\n  - rule: VXA005\n    why: x\n"))
	if err == nil || !strings.Contains(err.Error(), "line 3") {
		t.Fatalf("waiver err = %v", err)
	}
}

func TestYAMLRejectsBadValues(t *testing.T) {
	for _, body := range []string{"min_score: high\n", "max_survived: 1.5\n", "min_score: 2\n", "- a\n", "fail_on:\n  x: y\n"} {
		if _, err := Load(write(t, t.TempDir(), ".vxaudit.yaml", body)); err == nil {
			t.Fatalf("%q: want an error", body)
		}
	}
}

func TestYAMLRunSectionIsIgnoredByTheGateButNotInIncludes(t *testing.T) {
	dir := t.TempDir()
	p, err := Load(write(t, dir, ".vxaudit.yaml", "run:\n  level: quick\nmin_score: 0.7\n"))
	if err != nil || p.MinScore == nil || *p.MinScore != 0.7 {
		t.Fatalf("p = %+v err = %v", p, err)
	}
	write(t, dir, "org.yaml", "run:\n  level: quick\n")
	if _, err := Load(write(t, dir, ".vxaudit.yaml", "include: org.yaml\n")); err == nil || !strings.Contains(err.Error(), "run is not allowed") {
		t.Fatalf("err = %v", err)
	}
}

func TestYAMLIncludeMergesLikeJSON(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "org.yaml", "min_score: 0.9\nmax_survived: 10\n")
	p, err := Load(write(t, dir, ".vxaudit.yaml", "include: org.yaml\nmin_score: 0.8\nmax_survived: 20\n"))
	if err != nil || *p.MinScore != 0.9 || *p.MaxSurvived != 10 {
		t.Fatalf("p = %+v err = %v", p, err)
	}
}

func TestResolvePrefersTheOneFileAndRefusesTwo(t *testing.T) {
	dir := t.TempDir()
	if path, former, err := Resolve(dir); err != nil || former || !strings.HasSuffix(path, FileName) {
		t.Fatalf("empty dir: %s %v %v", path, former, err)
	}
	write(t, dir, FileNameYML, "")
	if path, _, err := Resolve(dir); err != nil || !strings.HasSuffix(path, FileNameYML) {
		t.Fatalf("yml: %s %v", path, err)
	}
	write(t, dir, FileName, "{}")
	if _, _, err := Resolve(dir); err == nil || !strings.Contains(err.Error(), "both exist") {
		t.Fatalf("both: %v", err)
	}
}
