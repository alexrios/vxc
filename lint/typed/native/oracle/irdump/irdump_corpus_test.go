//go:build parity

package irdump_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/lint/typed"
	"github.com/versatile-sh/vxc/lint/typed/internal/oracletest"
)

func irCorpus(t *testing.T, dir string) {
	t.Helper()
	vs, err := irCompareAll(t, dir, typed.KitLoad{Environ: os.Environ()}, irModes)
	if err != nil {
		t.Fatal(err)
	}
	tot := irTotals{}
	tot.add(t, filepath.Base(dir), vs)
	tot.report(t)
}

func TestTheIRCopyBuildsWhatUpstreamBuildsOnCorpora(t *testing.T) {
	root := os.Getenv("VX_CORPUS")
	if root == "" {
		t.Fatal("set VX_CORPUS to the directory that holds the corpus checkouts: cobra, etcd, prometheus, hugo, kubernetes")
	}
	for _, name := range oracletest.Corpora {
		t.Run(name, func(t *testing.T) { irCorpus(t, filepath.Join(root, name)) })
	}
}

func TestTheIRCopyBuildsWhatUpstreamBuildsOnTheGoTree(t *testing.T) {
	out, err := exec.CommandContext(t.Context(), "go", "env", "GOROOT").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range oracletest.GoRoot {
		t.Run(g.Name, func(t *testing.T) { irCorpus(t, filepath.Join(strings.TrimSpace(string(out)), g.Dir)) })
	}
}

func TestTheIRCopyBuildsWhatUpstreamBuildsOnAllTheTestDataOfUpstream(t *testing.T) {
	dirs, err := filepath.Glob(filepath.Join(oracletest.UpstreamModule(t), "*", "*", "testdata", "go*"))
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no test data of upstream in the module cache (go mod download honnef.co/go/tools@v0.8.2): %v", err)
	}
	tot, unloaded := irTotals{}, 0
	for _, d := range dirs {
		f := oracletest.Fixture{Set: "module cache", Check: filepath.Base(filepath.Dir(filepath.Dir(d))), Version: filepath.Base(d), Dir: d}
		dir := f.Module(t)
		vs, err := irCompareAll(t, dir, oracletest.Loader(t, dir), irModes)
		if err != nil {
			unloaded++
			t.Logf("%s/%s not compared: %.200s", f.Check, f.Version, err.Error())
			continue
		}
		tot.add(t, f.Check+"/"+f.Version, vs)
	}
	t.Logf("%d test data modules, %d not compared", len(dirs), unloaded)
	if unloaded > oracletest.KnownUnloaded {
		t.Errorf("%d test data modules not compared, %d expected", unloaded, oracletest.KnownUnloaded)
	}
	tot.report(t)
}
