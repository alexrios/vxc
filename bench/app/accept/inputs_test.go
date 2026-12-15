package accept

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestInputsMatchSide(t *testing.T) {
	for _, name := range append(allSides, "vxc") {
		t.Run(name, func(t *testing.T) {
			checkInputsMatchSide(t, newCLIFixture(t), name)
		})
	}
}

func TestInputsRedactRepoToken(t *testing.T) {
	f := newCLIFixture(t)
	f.setRepo("a", ".golangci.yml", map[string]string{"ACCESS_TOKEN": syntheticToken})
	got := checkInputsMatchSide(t, f, SideGolangci)
	if strings.Contains(canonicalInputs(t, got), syntheticToken) {
		t.Error("inputs exposed the repository token")
	}
	for _, step := range []string{"lint", "fmt"} {
		if !strings.Contains(strings.Join(got.Env[step], "\n"), "ACCESS_TOKEN="+fingerprintPrefix) {
			t.Errorf("%s inputs lack the token fingerprint", step)
		}
	}
}

func TestInputsUnidentified(t *testing.T) {
	f := newCLIFixture(t)
	writeFile(t, filepath.Join(f.clone, "a", "vendor", "v", "v.go"), "package v\n")
	got := checkInputsMatchSide(t, f, SideGolangci)
	if got.Digest != "" || !strings.Contains(strings.Join(got.Unidentified, "\n"), "a/vendor/v/v.go") {
		t.Errorf("want empty digest and the ignored file in unidentified, got %q and %q", got.Digest, got.Unidentified)
	}
}

func checkInputsMatchSide(t *testing.T, f *cliFixture, name string) Inputs {
	t.Helper()
	inputs := f.run("inputs", name, f.repo.Repo)
	if inputs.code != 0 {
		t.Fatalf("inputs exited %d: %s", inputs.code, inputs.stderr)
	}
	for _, dir := range []string{"out", "work", "logs"} {
		if _, err := os.Stat(filepath.Join(f.cache, dir)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected no %s after inputs, stat error: %v", dir, err)
		}
	}
	run := f.run("side", name, f.repo.Repo)
	if run.code != 0 {
		t.Fatalf("side exited %d: %s", run.code, run.stderr)
	}
	mode := name
	if mode == "vxc" {
		mode = SideMigrate
	}
	side, err := readSide(filepath.Join(f.cache, "out", slug(f.repo.Repo), mode+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var got Inputs
	if err := json.Unmarshal([]byte(inputs.stdout), &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, side.Inputs) {
		t.Error("decoded inputs differ from side")
	}
	gotJSON, wantJSON := canonicalInputs(t, got), canonicalInputs(t, side.Inputs)
	if gotJSON != wantJSON {
		t.Errorf("canonical inputs differ from side: %s", lineDiff(gotJSON, wantJSON))
	}
	if inputs.stdout != wantJSON {
		t.Errorf("unexpected stdout encoding: %s", lineDiff(inputs.stdout, wantJSON))
	}
	return got
}

func canonicalInputs(t *testing.T, in Inputs) string {
	t.Helper()
	b, err := json.MarshalIndent(in, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return string(b) + "\n"
}

func TestInputsErrors(t *testing.T) {
	f := newCLIFixture(t)
	f.setRepo("a", "missing.yml", nil)
	for _, tc := range []struct {
		side string
		args []string
		want string
	}{
		{SideGolangci, nil, "vxaccept inputs"},
		{"bad", []string{f.repo.Repo}, "ACCEPT_SIDE is"},
		{SideGolangci, []string{"unknown/repo"}, "not in accept/repos.jsonl"},
		{SideGolangci, []string{f.repo.Repo}, "config missing.yml"},
	} {
		r := f.run("inputs", tc.side, tc.args...)
		if r.code != 2 || r.stdout != "" || !strings.Contains(r.stderr, tc.want) {
			t.Errorf("inputs %v with ACCEPT_SIDE=%q: exit %d, stdout %q, stderr %q", tc.args, tc.side, r.code, r.stdout, r.stderr)
		}
	}
}

func TestInputsAndSideRejectConfigNone(t *testing.T) {
	f := newCLIFixture(t)
	f.setRepo("a", NoConfig, nil)
	inputs := f.run("inputs", SideGolangci, f.repo.Repo)
	side := f.run("side", SideGolangci, f.repo.Repo)
	if side.code != 2 || side.stdout != "" || !strings.Contains(side.stderr, "config none: .golangci.yml exists") {
		t.Fatalf("side: exit %d, stdout length %d, stderr %q", side.code, len(side.stdout), side.stderr)
	}
	if inputs.code != 2 || inputs.stdout != "" || inputs.stderr != side.stderr {
		t.Errorf("inputs: exit %d, stdout length %d, stderr %q, want same error as side: %q", inputs.code, len(inputs.stdout), inputs.stderr, side.stderr)
	}
}

func TestInputsRejectsRunFlags(t *testing.T) {
	f := newCLIFixture(t)
	for _, arg := range []string{"-reuse", "-reuse-failed", "-replay", "-date=2026-01-01", "-only=o/n", "-reuse=false", "-only="} {
		r := f.run("inputs", SideGolangci, arg, f.repo.Repo)
		name, _, _ := strings.Cut(arg, "=")
		if r.code != 2 || r.stdout != "" || !strings.Contains(r.stderr, "flag provided but not defined: "+name) {
			t.Errorf("inputs %s: exit %d, stdout length %d, stderr %q", arg, r.code, len(r.stdout), r.stderr)
		}
	}
}
