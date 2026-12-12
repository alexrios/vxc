//go:build realcorpus

package app_test

import (
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func realSources(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == "vendor" || d.Name() == "testdata" || d.Name() == "internal_tools" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, "_test.go") {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		src := string(b)
		if strings.Contains(src, "Code generated") || strings.Contains(src, "//go:build") || strings.Contains(src, "import \"C\"") {
			return nil
		}
		files[rel] = src
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestTestGranularityHasNoFalseNegativeOnRealRepositories(t *testing.T) {
	dirs := os.Getenv("VXTEST_REAL_REPOS")
	if dirs == "" {
		t.Fatal("set VXTEST_REAL_REPOS to a colon-separated list of clean git checkouts with their modules downloaded")
	}
	want := 20
	if v, err := strconv.Atoi(os.Getenv("VXTEST_REAL_FAULTS")); err == nil {
		want = v
	}
	env(t)
	t.Setenv("VXTEST_CACHE", t.TempDir())
	var totalMissed int
	for _, dir := range strings.Split(dirs, ":") {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			files := realSources(t, dir)
			faults := tokenFaults(files, func(string) string { return "" })
			rng := rand.New(rand.NewPCG(1, 2))
			rng.Shuffle(len(faults), func(i, j int) { faults[i], faults[j] = faults[j], faults[i] })
			_, baseline, _ := corpusRun(t, dir, []string{"./..."}, true, "-short")
			var discarded, tried, detected, missed, ranTotal, pkgTotal, suite int
			for _, f := range faults {
				if detected >= want || tried >= 4*want {
					break
				}
				tried++
				src := files[f.file]
				write(t, dir, map[string]string{f.file: src[:f.at] + f.to + src[f.at+len(f.from):]})
				restore := func() {
					cmd := exec.CommandContext(t.Context(), "git", "checkout", "-q", "--", ".")
					cmd.Dir = dir
					if out, err := cmd.CombinedOutput(); err != nil {
						t.Fatalf("restore: %v\n%s", err, out)
					}
				}
				wantRan, wantFailed, broken := corpusRun(t, dir, []string{"./..."}, true, "-short")
				for k := range baseline {
					delete(wantFailed, k)
				}
				if broken || len(wantFailed) == 0 {
					restore()
					continue
				}
				gotRan, gotFailed, _ := corpusRun(t, dir, []string{"./..."}, false, "-short")
				restore()
				detected++
				ranTotal += len(gotRan)
				suite += len(wantRan)
				pkgs := map[string]bool{}
				for k := range gotRan {
					pkg, _, _ := strings.Cut(k, "|")
					pkgs[pkg] = true
				}
				for k := range wantRan {
					if pkg, _, _ := strings.Cut(k, "|"); pkgs[pkg] {
						pkgTotal++
					}
				}
				for k := range wantFailed {
					if pkg, test, _ := strings.Cut(k, "|"); test == "" && packageHasFailedTest(wantFailed, pkg) {
						continue
					}
					if !gotFailed[k] {
						if _, again, _ := corpusRun(t, dir, []string{"./..."}, true, "-short"); !again[k] {
							t.Logf("discarded candidate: %s %s -> %s at %d: %s failed in the first go test run and vxtest did not run or fail it, and it passed in the second go test run (flaky failure)", f.file, f.from, f.to, f.at, k)
							discarded++
							continue
						}
						missed++
						t.Errorf("false negative: %s %s -> %s at %d: go test fails %s, vxtest does not", f.file, f.from, f.to, f.at, k)
					}
				}
			}
			totalMissed += missed
			t.Logf("%s: %d faults detected by go test (of %d tried), missed by vxtest %d, discarded as flaky %d; vxtest ran %d tests, package granularity would run %d, the suite holds %d", filepath.Base(dir), detected, tried, missed, discarded, ranTotal, pkgTotal, suite)
		})
	}
	if totalMissed > 0 {
		t.Errorf("%d false negatives", totalMissed)
	}
}
