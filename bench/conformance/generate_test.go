package conformance

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/txtar"
)

type gen struct {
	name           string
	tool           string
	peers          string
	category       string
	tags           string
	rules          string
	args           string
	env            string
	diverge        string
	class          string
	expect         []string
	noFinalNewline string
	unreadable     string
	unreadableFile string
	symlink        string
	huge           string
	target         string
	summary        string
	files          []string
}

func (g gen) archive() []byte {
	var h strings.Builder
	for _, kv := range [][2]string{
		{"tool", g.tool}, {"peers", g.peers}, {"category", g.category}, {"tags", g.tags}, {"rules", g.rules},
		{"args", g.args}, {"env", g.env}, {"nofinalnewline", g.noFinalNewline}, {"unreadable", g.unreadable}, {"unreadablefile", g.unreadableFile}, {"symlink", g.symlink}, {"huge", g.huge}, {"target", g.target}, {"diverge", g.diverge}, {"class", g.class}, {"summary", g.summary},
	} {
		if kv[1] != "" {
			fmt.Fprintf(&h, "%s: %s\n", kv[0], kv[1])
		}
	}
	for _, e := range g.expect {
		fmt.Fprintf(&h, "expect.%s\n", e)
	}
	a := &txtar.Archive{Comment: []byte(h.String())}
	for i := 0; i+1 < len(g.files); i += 2 {
		a.Files = append(a.Files, txtar.File{Name: g.files[i], Data: []byte(g.files[i+1])})
	}
	return txtar.Format(a)
}

func gomod(path string) string { return "module " + path + "\n\ngo 1.24\n" }

func generated() map[string][]gen {
	return map[string][]gen{
		filepath.Join("vxlint", "gen"): slices.Concat(golangciScenarios(), gplScenarios(), tagliatelleScenarios(), vlintScenarios(), withoutDuplicates(peerLintScenarios()), generatedModeScenarios(), edgeScenarios("vxlint"), reviveScenarios()),
		filepath.Join("load", "gen"):   slices.Concat(loadScenarios(), withoutDuplicates(peerLoadScenarios()), edgeScenarios("load")),
		filepath.Join("vxfmt", "gen"):  slices.Concat(fmtScenarios(), peerFmtScenarios(), edgeScenarios("vxfmt"), golangciFmtScenarios(), swaggoScenarios()),
		filepath.Join("parser", "gen"): slices.Concat(parserScenarios(), withoutDuplicates(peerParserScenarios()), edgeScenarios("parser")),
		filepath.Join("vxtest", "gen"): slices.Concat(vxtestScenarios(), withoutDuplicates(peerVxtestScenarios()), edgeScenarios("vxtest")),
	}
}

func TestGeneratedScenariosAreCurrent(t *testing.T) {
	write := os.Getenv("VX_CONFORM_WRITE") == "1"
	for dir, gens := range generated() {
		dir = filepath.Join("scenarios", dir)
		want := map[string][]byte{}
		for _, g := range gens {
			name := g.name + ".txtar"
			if _, dup := want[name]; dup {
				t.Fatalf("%s: generated twice", name)
			}
			want[name] = g.archive()
		}
		if write {
			if err := os.RemoveAll(dir); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(dir, 0o750); err != nil {
				t.Fatal(err)
			}
			for name, data := range want {
				if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o750); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			continue
		}
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			rel, err := filepath.Rel(dir, path)
			if _, ok := want[filepath.ToSlash(rel)]; err == nil && !ok {
				t.Errorf("%s: no generator makes it; run VX_CONFORM_WRITE=1 go test -run Generated ./conformance", path)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		for name, data := range want {
			got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
			if err != nil || !bytes.Equal(got, data) {
				t.Errorf("%s is stale; run VX_CONFORM_WRITE=1 go test -run Generated ./conformance", filepath.Join(dir, name))
			}
		}
	}
	scenarios, err := Load("scenarios")
	if err != nil {
		t.Fatal(err)
	}
	if err := Validate(scenarios, Tools("..", nil, nil)); err != nil {
		t.Fatal(err)
	}
}
