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
			f := newCLIFixture(t)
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
		})
	}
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
