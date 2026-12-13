package app

import (
	"io"
	"strings"
	"testing"
)

func TestVetEngineFollowsFlagThenEnvThenConfig(t *testing.T) {
	dir := suite(t, map[string]string{"vxc.yml": "test:\n  vet-engine: bogus-from-file\n"})
	t.Setenv("VXTEST_VET_ENGINE", "")
	if _, err := parse(t.Context(), dir, nil, io.Discard); err == nil || !strings.Contains(err.Error(), `unknown -vet-engine "bogus-from-file"`) {
		t.Fatalf("the file must apply with no env and no flag: %v", err)
	}
	t.Setenv("VXTEST_VET_ENGINE", "go")
	o, err := parse(t.Context(), dir, nil, io.Discard)
	if err != nil || o.vetEngine != "go" {
		t.Fatalf("env must beat the file: %q %v", o.vetEngine, err)
	}
	t.Setenv("VXTEST_VET_ENGINE", "vxlint")
	if _, err := parse(t.Context(), dir, []string{"-vet-engine", "go"}, io.Discard); err != nil {
		t.Fatalf("flag must beat env: %v", err)
	}
	if _, err := parse(t.Context(), dir, nil, io.Discard); err == nil || !strings.Contains(err.Error(), "needs -build native") {
		t.Fatalf("env vxlint with the default build must say it needs -build native: %v", err)
	}
}

func TestVetEngineDefaultsToGo(t *testing.T) {
	t.Setenv("VXTEST_VET_ENGINE", "")
	o, err := parse(t.Context(), suite(t, map[string]string{}), []string{"-vet", "off"}, io.Discard)
	if err != nil || o.vetEngine != "go" {
		t.Fatalf("default: %q %v", o.vetEngine, err)
	}
}

func TestVetOffNeedsNoVxlintWorker(t *testing.T) {
	t.Setenv("VXTEST_VET_ENGINE", "")
	t.Setenv("VXTEST_VXLINT", "")
	t.Setenv("PATH", t.TempDir())
	dir := suite(t, map[string]string{})
	if _, err := parse(t.Context(), dir, []string{"-build", "native", "-vet", "off", "-vet-engine", "vxlint"}, io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, err := parse(t.Context(), dir, []string{"-build", "native", "-vet-engine", "vxlint"}, io.Discard); err == nil || !strings.Contains(err.Error(), "needs the vxlint binary") {
		t.Fatalf("want the missing-binary error, got %v", err)
	}
}
