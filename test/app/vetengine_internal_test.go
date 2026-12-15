package app

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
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
}

func TestVetEngineDefaultsToVxlintWhenItsBinaryIsFound(t *testing.T) {
	exe := fakeVxlint(t, fmt.Sprint(vetProtocol, " id"))
	t.Setenv("VXTEST_VET_ENGINE", "")
	t.Setenv("VXTEST_VXLINT", exe)
	o, err := parse(t.Context(), suite(t, map[string]string{}), nil, io.Discard)
	if err != nil || o.vetEngine != "vxlint" || o.vxlintExe != exe {
		t.Fatalf("default with the binary: %q %q %v", o.vetEngine, o.vxlintExe, err)
	}
}

func TestVetEngineDefaultsToGoWithoutTheBinaryOrWithVetOff(t *testing.T) {
	t.Setenv("VXTEST_VET_ENGINE", "")
	t.Setenv("VXTEST_VXLINT", "")
	t.Setenv("PATH", t.TempDir())
	for _, args := range [][]string{nil, {"-vet", "off"}} {
		o, err := parse(t.Context(), suite(t, map[string]string{}), args, io.Discard)
		if err != nil || o.vetEngine != "go" || o.vxlintExe != "" {
			t.Fatalf("default %v: %q %q %v", args, o.vetEngine, o.vxlintExe, err)
		}
	}
}

func TestAnExplicitVxlintEngineStillNeedsTheBinary(t *testing.T) {
	t.Setenv("VXTEST_VET_ENGINE", "")
	t.Setenv("VXTEST_VXLINT", "")
	t.Setenv("PATH", t.TempDir())
	if _, err := parse(t.Context(), suite(t, map[string]string{}), []string{"-vet-engine", "vxlint"}, io.Discard); err == nil || !strings.Contains(err.Error(), "needs the vxlint binary") {
		t.Fatalf("an explicit vxlint with no binary must be a usage error: %v", err)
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

func fakeVxlint(t *testing.T, protocol string) string {
	t.Helper()
	exe := filepath.Join(t.TempDir(), "vxlint")
	script := "#!/bin/sh\ncase \"$1\" in\n-vet-protocol) " + protocol + " ;;\n--version) echo 'vxlint v0.0.1' ;;\nesac\n"
	if protocol != "" {
		script = strings.Replace(script, ") "+protocol+" ;;", ") echo "+protocol+" ;;", 1)
	}
	if err := os.WriteFile(exe, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return exe
}

func TestAutoFallsBackToGoWithOneWarningWhenTheVxlintOnPathIsOld(t *testing.T) {
	for _, protocol := range []string{"", "0", fmt.Sprint(vetProtocol), fmt.Sprint(vetProtocol+1, " id")} {
		exe := fakeVxlint(t, protocol)
		t.Setenv("VXTEST_VET_ENGINE", "")
		t.Setenv("VXTEST_VXLINT", "")
		t.Setenv("PATH", filepath.Dir(exe))
		var warn bytes.Buffer
		o, err := parse(t.Context(), suite(t, map[string]string{}), nil, &warn)
		if err != nil || o.vetEngine != "go" || o.vxlintExe != "" {
			t.Fatalf("protocol %q: %q %q %v", protocol, o.vetEngine, o.vxlintExe, err)
		}
		if got := warn.String(); strings.Count(got, "\n") != 1 || !strings.Contains(got, "vxlint v0.0.1") || !strings.Contains(got, "vxtest ") || !strings.Contains(got, "go vet engine runs instead") {
			t.Fatalf("protocol %q: want one warning naming both versions, got %q", protocol, got)
		}
	}
}

func TestAutoUsesTheVxlintOnPathWhenItsProtocolMatches(t *testing.T) {
	exe := fakeVxlint(t, fmt.Sprint(vetProtocol, " id"))
	t.Setenv("VXTEST_VET_ENGINE", "")
	t.Setenv("VXTEST_VXLINT", "")
	t.Setenv("PATH", filepath.Dir(exe))
	var warn bytes.Buffer
	o, err := parse(t.Context(), suite(t, map[string]string{}), nil, &warn)
	if err != nil || o.vetEngine != "vxlint" || o.vxlintExe != exe || warn.Len() != 0 {
		t.Fatalf("%q %q %v %q", o.vetEngine, o.vxlintExe, err, warn.String())
	}
}

func TestAnExplicitVxlintEngineWithAnOldBinaryIsAnError(t *testing.T) {
	exe := fakeVxlint(t, "")
	t.Setenv("VXTEST_VET_ENGINE", "vxlint")
	t.Setenv("VXTEST_VXLINT", exe)
	if _, err := parse(t.Context(), suite(t, map[string]string{}), nil, io.Discard); err == nil || !strings.Contains(err.Error(), "is not the vxlint of this vxtest") {
		t.Fatalf("an explicit vxlint with an old binary must be an error: %v", err)
	}
}

const VetProtocolForTests = vetProtocol
