package resultcache

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInputHashIgnoresPermissionBitsGitDoesNotKeep(t *testing.T) {
	root := t.TempDir()
	file, dir := filepath.Join(root, "in.txt"), filepath.Join(root, "d")
	if err := os.WriteFile(file, []byte("x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	s := Results{Root: root}
	hash := func(in Input) string {
		t.Helper()
		v, err := s.hashInput(in)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	inputs := []Input{{Op: "open", Name: "in.txt"}, {Op: opStatBody, Name: "in.txt"}, {Op: "open", Name: "d"}, {Op: opStatBody, Name: "d"}}
	chmod := func(file, dir os.FileMode) {
		t.Helper()
		if err := os.Chmod(filepath.Join(root, "in.txt"), file); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(filepath.Join(root, "d"), dir); err != nil {
			t.Fatal(err)
		}
	}
	chmod(0o644, 0o755)
	umask022 := make([]string, len(inputs))
	for i, in := range inputs {
		umask022[i] = hash(in)
	}
	chmod(0o664, 0o775)
	for i, in := range inputs {
		if got := hash(in); got != umask022[i] {
			t.Errorf("%s %s: a clone under umask 002 hashes differently from one under umask 022", in.Op, in.Name)
		}
	}
	chmod(0o755, 0o755)
	if hash(inputs[0]) == umask022[0] {
		t.Error("the executable bit of an opened file must change its hash")
	}
}

func TestAnInputThatCannotExistHashesAsMissingLikeGoTest(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "chart.tgz"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := Results{Root: root}
	for name, in := range map[string]Input{
		"below a file":        {Op: "stat", Name: "chart.tgz/charts"},
		"opened below a file": {Op: "open", Name: "chart.tgz/charts/Chart.yaml"},
		"a name with a NUL":   {Op: "stat", Name: "invalid\x00path"},
		"a missing file":      {Op: "open", Name: "gone"},
	} {
		got, err := s.hashInput(in)
		if err != nil || got != "missing" {
			t.Fatalf("%s: hash %q, err %v: the result of a test that stats it must stay cacheable", name, got, err)
		}
	}
}
