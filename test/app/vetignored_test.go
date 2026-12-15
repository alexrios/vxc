package app_test

import (
	"crypto/rand"
	"testing"
)

var vetReadFiles = []struct {
	name, file, body string
	code             int
}{
	{"an excluded file with a bad build line", "a/ign.go", "//go:build never\n// +build other\n\npackage a\n", 1},
	{"an excluded file without a finding", "a/a_windows.go", "package a\n\nfunc w() {}\n", 0},
	{"an excluded assembly file with a bad build line", "a/a_windows.s", "//go:build windows\n// +build plan9\n\n", 1},
	{"an excluded assembly file without a finding", "a/a_windows.s", "//go:build windows\n\n// text\n", 0},
}

func TestAFileOnlyVetReadsDecidesAsUnderGoTest(t *testing.T) {
	exe, err := vxlintBinary()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range vetReadFiles {
		for _, mode := range []string{"go", "native"} {
			for _, engine := range []string{"go", "vxlint"} {
				t.Run(c.name+"/"+mode+"/"+engine, func(t *testing.T) {
					files := copyFiles(vetFixtures["clean"])
					files[c.file] = c.body
					files["a/a.go"] += "\nconst nonce = \"" + rand.Text() + "\"\n"
					dir := vetFixture(t, files)
					freshVxtestCaches(t)
					t.Setenv("VXTEST_VXLINT", exe)
					if code, out, errOut := run(t, dir, "-all", "-build", mode, "-vet-engine", engine, "-cache", t.TempDir(), "./..."); code != c.code {
						t.Errorf("code %d, want %d\n%s%s", code, c.code, out, errOut)
					}
					if code := goTestCode(t, dir); code != c.code {
						t.Errorf("go test exits %d, want %d: the fixture proves nothing", code, c.code)
					}
				})
			}
		}
	}
}
