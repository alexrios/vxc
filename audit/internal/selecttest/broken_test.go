package selecttest

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestRecordKeepsTheMapOfPackagesThatBuildAndSelectsTheOneThatDoesNot(t *testing.T) {
	r := newRepo(t)
	broken := filepath.Join(r.dir, "broken")
	if err := os.MkdirAll(broken, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"broken.go":      "package broken\n\nfunc One() int { return 1 }\n",
		"broken_test.go": "package broken\n\nimport \"testing\"\n\nfunc TestOne(t *testing.T) {\n\tif Missing() != 1 {\n\t\tt.Fatal(\"one\")\n\t}\n}\n",
	} {
		if err := os.WriteFile(filepath.Join(broken, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r.commit("add a package whose tests do not build")
	m, err := Record(t.Context(), r.dir, []string{"./..."})
	if err != nil {
		t.Fatalf("a package whose tests do not build must not stop the map: %v", err)
	}
	var paths []string
	for _, p := range m.Packages {
		paths = append(paths, p.Path)
	}
	if !slices.Contains(paths, corePkg) || !slices.Contains(paths, appPkg) || slices.Contains(paths, "example.com/fx/broken") {
		t.Fatalf("mapped packages %v, want core and app without broken", paths)
	}
	res, err := SelectWith(t.Context(), r.dir, m, "HEAD", []string{"./..."}, Levers{})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(res.Fresh, "example.com/fx/broken") {
		t.Fatalf("fresh packages %v, want the broken package always selected", res.Fresh)
	}
}
