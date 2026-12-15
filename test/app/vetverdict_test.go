package app_test

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/test/app"
)

const cleanReply = `read -r request; echo '{"Outcome":{}}'`

func vxlintOf(t *testing.T, id, worker string) string {
	t.Helper()
	exe := filepath.Join(t.TempDir(), "vxlint")
	script := fmt.Sprintf("#!/bin/sh\ncase \"$1\" in\n-vet-protocol) echo '%s' ;;\ntyped-worker) %s ;;\nesac\n", vetReply(id), worker)
	if err := os.WriteFile(exe, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return exe
}

func vetReply(id string) string { return fmt.Sprint(app.VetProtocolForTests, " ", id) }

type vetRun struct {
	name, vxlint, build string
	args                []string
	fresh               bool
	code                int
	cached              bool
}

var vetModes = []string{"go", "native", "scheduled"}

func runVets(t *testing.T, modes []string, files map[string]string, steps []vetRun) {
	t.Helper()
	for _, mode := range modes {
		t.Run("build-"+mode, func(t *testing.T) {
			dir := vetFixture(t, copyFiles(files))
			freshVxtestCaches(t)
			t.Setenv("VXTEST_VET_ENGINE", "")
			results := t.TempDir()
			for _, s := range steps {
				t.Setenv("VXTEST_VXLINT", s.vxlint)
				if s.fresh {
					results = t.TempDir()
				}
				args := append([]string{"-all", "-build", cmp.Or(s.build, mode), "-cache", results}, s.args...)
				code, out, errOut := run(t, dir, args...)
				if code != s.code || s.cached && !strings.Contains(out, "(cached)") {
					t.Fatalf("%s: code %d cached %t, want %d %t\n%s%s", s.name, code, strings.Contains(out, "(cached)"), s.code, s.cached, out, errOut)
				}
			}
		})
	}
}

func TestAWrongPassOfOneVxlintIsServedToNoOtherEngine(t *testing.T) {
	wrong, crashes := vxlintOf(t, "wrong", cleanReply), vxlintOf(t, "crashes", "exit 3")
	goVet, broken := []string{"-vet-engine", "go"}, map[string]string{
		"a/a.go":      "package a\n\nimport \"fmt\"\n\nfunc A() { fmt.Printf(\"%d\", \"x\") }\n",
		"a/a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n",
	}
	first := vetRun{name: "the wrong pass", vxlint: wrong}
	for name, next := range map[string]vetRun{
		"go vet":                              {vxlint: wrong, args: goVet, code: 1},
		"go vet over fresh results":           {vxlint: wrong, args: goVet, fresh: true, code: 1},
		"go vet with -count=1":                {vxlint: wrong, args: slices.Concat(goVet, []string{"--", "-count=1"}), code: 1},
		"another vxlint":                      {vxlint: crashes, code: 1},
		"another vxlint over fresh results":   {vxlint: crashes, fresh: true, code: 1},
		"-build scheduled, which runs go vet": {vxlint: wrong, build: "scheduled", code: 1},
		"-build scheduled over fresh results": {vxlint: wrong, build: "scheduled", fresh: true, code: 1},
	} {
		t.Run(name, func(t *testing.T) {
			next.name = name
			runVets(t, []string{"go", "native"}, broken, []vetRun{first, next})
		})
	}
}

func TestAPassWithLessVetIsNotServedToARunWithVet(t *testing.T) {
	broken := map[string]string{
		"vxc.yml":     "lint:\n  typed: [printf, errorsas]\n",
		"a/a.go":      "package a\n\nimport \"fmt\"\n\nfunc A() { fmt.Printf(\"%d\", \"x\") }\n",
		"a/a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n",
	}
	for name, less := range map[string][]string{
		"-vet off":       {"-vet", "off"},
		"-vet auto":      {"-vet", "auto"},
		"-- -vet=off":    {"--", "-vet=off"},
		"-- -vet=atomic": {"--", "-vet=atomic"},
	} {
		t.Run(name, func(t *testing.T) {
			args := append([]string{"-vet-engine", "go"}, less...)
			runVets(t, vetModes, broken, []vetRun{
				{name: name, args: args},
				{name: name + " again", args: args, cached: true},
				{name: "vet on", args: []string{"-vet-engine", "go"}, code: 1},
				{name: "vet on over fresh results", args: []string{"-vet-engine", "go"}, fresh: true, code: 1},
			})
		})
	}
}

func TestARepeatWithTheSameVetEngineIsServedFromTheCache(t *testing.T) {
	one, same, other := vxlintOf(t, "one", cleanReply), vxlintOf(t, "one", "exit 3"), vxlintOf(t, "other", cleanReply)
	runVets(t, vetModes, vetFixtures["clean"], []vetRun{
		{name: "vxlint", vxlint: one},
		{name: "vxlint again", vxlint: one, cached: true},
		{name: "the same build at another path", vxlint: same, cached: true},
		{name: "another build", vxlint: other},
		{name: "go", args: []string{"-vet-engine", "go"}, vxlint: one},
		{name: "go again", args: []string{"-vet-engine", "go"}, cached: true},
		{name: "vxlint after go", vxlint: one, cached: true},
	})
}

const findingReply = `read -r request; echo "{\"Outcome\":{\"Findings\":[{\"Pos\":{\"Filename\":\"$(pwd)/a.go\",\"Line\":3,\"Column\":1},\"Rule\":\"printf\",\"Message\":\"planted\"}]}}"`

// Only -build go takes a finding of vxlint as it is: -build native asks go test about the package.
func TestAPassOfTheScheduledBuildIsNotServedToTheVxlintEngine(t *testing.T) {
	strict := vxlintOf(t, "strict", findingReply)
	runVets(t, []string{"go"}, vetFixtures["clean"], []vetRun{
		{name: "scheduled, which runs go vet", build: "scheduled", vxlint: strict},
		{name: "scheduled again", build: "scheduled", vxlint: strict, cached: true},
		{name: "the vxlint engine", vxlint: strict, code: 1},
		{name: "the vxlint engine over fresh results", vxlint: strict, fresh: true, code: 1},
	})
}
