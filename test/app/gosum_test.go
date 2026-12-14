package app_test

import (
	"slices"
	"strings"
	"testing"
)

var sumModule = map[string]string{
	"go.mod":      "module example.com/m\n\ngo 1.22\n\nrequire example.com/dep v1.0.0\n\nreplace example.com/dep => ./dep\n",
	"go.sum":      "example.com/dep v1.0.0 h1:aaaa=\nexample.com/dep v1.0.0/go.mod h1:bbbb=\n",
	"dep/go.mod":  "module example.com/dep\n\ngo 1.22\n",
	"dep/dep.go":  "package dep\n\nfunc D() int { return 1 }\n",
	"u/u.go":      "package u\n\nimport \"example.com/dep\"\n\nfunc U() int { return dep.D() }\n",
	"u/u_test.go": "package u\n\nimport \"testing\"\n\nfunc TestU(t *testing.T) {}\n",
	"v/v.go":      "package v\n",
	"v/v_test.go": "package v\n\nimport \"testing\"\n\nfunc TestV(t *testing.T) {}\n",
	"s/s.go":      "package s\n\nimport \"os/exec\"\n\nfunc S() error { _, err := exec.LookPath(\"true\"); return err }\n",
	"s/s_test.go": "package s\n\nimport \"testing\"\n\nfunc TestS(t *testing.T) { _ = S() }\n",
	"w/w_test.go": "package w\n\nimport \"testing\"\n\nfunc TestW(t *testing.T) {}\n",
	"w/w.go":      "package w\n",
}

func sumRepo(t *testing.T) string {
	t.Helper()
	env(t)
	dir := t.TempDir()
	write(t, dir, sumModule)
	git(t, dir, "init", "-q", "-b", "main")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "base")
	return dir
}

func TestGoSumEditsSelectOnlyWhatTheyCanChange(t *testing.T) {
	every := []string{"example.com/m/s", "example.com/m/u", "example.com/m/v", "example.com/m/w"}
	cases := []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{"go.sum line of a version go.mod does not require", map[string]string{"go.sum": sumModule["go.sum"] + "example.com/other v1.0.0 h1:cccc=\nexample.com/other v1.0.0/go.mod h1:dddd=\n"}, nil},
		{"go.sum line of another module version", map[string]string{"go.sum": sumModule["go.sum"] + "golang.org/x/tools v0.50.0 h1:eeee=\n"}, nil},
		{"foreign test file only", map[string]string{"v/v_test.go": "package v\n\nimport \"testing\"\n\nfunc TestV(t *testing.T) { t.Log(1) }\n"}, []string{"example.com/m/v"}},
		{"go.sum of an unused version and a foreign test file", map[string]string{"go.sum": sumModule["go.sum"] + "example.com/other v1.0.0 h1:cccc=\n", "w/w_test.go": "package w\n\nimport \"testing\"\n\nfunc TestW(t *testing.T) { t.Log(1) }\n"}, []string{"example.com/m/w"}},
		{"go.sum hash of a required module rewritten", map[string]string{"go.sum": "example.com/dep v1.0.0 h1:changed=\nexample.com/dep v1.0.0/go.mod h1:bbbb=\n"}, every},
		{"go.sum hash of a required module removed", map[string]string{"go.sum": "example.com/dep v1.0.0 h1:aaaa=\n"}, every},
		{"go.mod requirement bumped", map[string]string{"go.mod": "module example.com/m\n\ngo 1.22\n\nrequire example.com/dep v1.1.0\n\nreplace example.com/dep => ./dep\n"}, every},
		{"a file outside every package", map[string]string{"docs/readme.md": "more\n"}, every},
		{"module package source edited", map[string]string{"dep/dep.go": "package dep\n\nfunc D() int { return 2 }\n"}, []string{"example.com/m/u"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := sumRepo(t)
			write(t, dir, tc.files)
			code, out, errOut := run(t, dir, "-dry-run", "-since", "HEAD")
			got := slices.DeleteFunc(lines(out), func(p string) bool { return !strings.HasPrefix(p, "example.com/m/") })
			slices.Sort(got)
			if code != 0 || len(got) != len(tc.want) || len(got) > 0 && !slices.Equal(got, tc.want) {
				t.Fatalf("code %d out %q err %q, want %q", code, out, errOut, tc.want)
			}
		})
	}
}
