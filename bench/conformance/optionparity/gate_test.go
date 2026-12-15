package optionparity

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"golang.org/x/tools/txtar"

	"github.com/versatile-sh/vxc/bench/conformance"
)

func TestEveryPointIsCoveredOrAllowlisted(t *testing.T) {
	inv, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	cov, err := ReadCoverage("coverage.json")
	if err != nil {
		t.Fatal(err)
	}
	allow, err := ReadList("allowlist.txt")
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]bool{}
	for _, e := range allow {
		id := e.Linter + " " + e.Key
		if listed[id] {
			t.Errorf("allowlist.txt lists %s twice", id)
		}
		listed[id] = true
	}
	known := map[string]bool{}
	for _, l := range inv.Linters {
		for _, p := range l.Points {
			id := l.Name + " " + p.ID
			known[id] = true
			st, covered := cov[l.Name][p.ID]
			switch {
			case covered && listed[id]:
				t.Errorf("%s is covered by %s: delete its line from allowlist.txt", id, st.Scenario)
			case !covered && !listed[id]:
				t.Errorf("%s is neither covered nor allowlisted: add a fixture or a probe value and run the recorder (go test ./conformance/optionparity -run Record -record -linters %s)", id, l.Name)
			}
			if covered {
				if _, err := os.Stat(filepath.Join("scenarios", filepath.FromSlash(st.Scenario)+".txtar")); err != nil {
					t.Errorf("%s: %v", id, err)
				}
			}
		}
	}
	for linter, points := range cov {
		for id := range points {
			if !known[linter+" "+id] {
				t.Errorf("coverage.json lists %s %s, which is not in inventory.json", linter, id)
			}
		}
	}
	scenarios, err := conformance.Load("scenarios")
	if err != nil {
		t.Fatal(err)
	}
	missing := map[string][]string{}
	for _, s := range scenarios {
		linter, name, _ := strings.Cut(s.Name, "/")
		id := linter + " " + DefaultsFile + "/" + name
		known[id] = true
		if err := checkDefaults(s.Files, listed[id]); err != nil {
			missing[linter] = append(missing[linter], name+": "+err.Error())
		}
	}
	for _, linter := range slices.Sorted(maps.Keys(missing)) {
		t.Errorf("%s: %d uncovered defaults scenarios (first: %s). Run go test ./conformance/optionparity -run '^TestRecord$' -record-defaults -linters %s", linter, len(missing[linter]), missing[linter][0], linter)
	}
	for _, e := range allow {
		if !known[e.Linter+" "+e.Key] {
			t.Errorf("allowlist.txt lists %s %s, which is neither an inventory point nor a defaults scenario", e.Linter, e.Key)
		}
	}
}

func checkDefaults(files []txtar.File, listed bool) error {
	_, found, err := decode(DefaultsFile, files)
	switch {
	case err != nil:
		return err
	case !found && !listed:
		return fmt.Errorf("missing %s", DefaultsFile)
	case found && listed:
		return fmt.Errorf("%s recorded, delete its allowlist.txt entry", DefaultsFile)
	case found:
		_, err = defaultsFiles(files)
	}
	return err
}

func TestLiveRecordingsDifferWithoutTheirKey(t *testing.T) {
	cov, err := ReadCoverage("coverage.json")
	if err != nil {
		t.Fatal(err)
	}
	for linter, points := range cov {
		for id, st := range points {
			a, err := txtar.ParseFile(filepath.Join("scenarios", filepath.FromSlash(st.Scenario)+".txtar"))
			if err != nil {
				t.Errorf("%s %s: %v", linter, id, err)
				continue
			}
			want, _, err1 := decode(RecordedFile, a.Files)
			omitted, found, err2 := decode(BaseFile, a.Files)
			if err := errors.Join(err1, err2); err != nil || !found {
				t.Errorf("%s %s: %s has no %s member or a malformed one: %v", linter, id, st.Scenario, BaseFile, err)
				continue
			}
			if st.Status == Live && Same(want, omitted) {
				t.Errorf("%s %s: %s prints what golangci-lint prints with the key omitted, so vxlint ignoring the key passes it", linter, id, st.Scenario)
			}
		}
	}
}

var rescope = flag.Bool("rescope", false, "with the gate, rewrite the scope of every known.txt line to the fields its recording differs in now, pinned")

func TestRecordingsMatchVxlint(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs vxlint and vxfmt on every recording")
	}
	inv, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	scenarios, err := conformance.Load("scenarios")
	if err != nil {
		t.Fatal(err)
	}
	waivers, err := ReadWaivers("known.txt")
	if err != nil {
		t.Fatal(err)
	}
	waived := map[string]*Waiver{}
	for i, w := range waivers {
		waived[w.Linter+"/"+w.Scenario] = &waivers[i]
	}
	byLinter := map[string][]*conformance.Scenario{}
	for _, s := range scenarios {
		linter, _, _ := strings.Cut(s.Name, "/")
		byLinter[linter] = append(byLinter[linter], s)
	}
	bin := t.TempDir()
	built := sync.OnceValues(func() (gate, error) {
		vxlint, err := buildIn(bin, "./lint/cmd/vxlint")
		if err != nil {
			return gate{}, err
		}
		vxfmt, err := buildIn(bin, "./fmt/cmd/vxfmt")
		return gate{vxlint: vxlint, vxfmt: vxfmt}, err
	})
	sh := shim(t)
	env := os.Environ()
	sem := make(chan struct{}, 4)
	var judged atomic.Int64
	if *rescope {
		t.Cleanup(func() {
			for _, w := range waivers {
				if name := w.Linter + "/" + w.Scenario; !slices.ContainsFunc(scenarios, func(s *conformance.Scenario) bool { return s.Name == name }) {
					t.Fatalf("-rescope keeps known.txt as it is: it lists %s, which is not a recording", name)
				}
			}
			if n := judged.Load(); n != int64(len(scenarios)) {
				t.Fatalf("-rescope rewrites known.txt only after every recording ran; %d of %d did", n, len(scenarios))
			}
			if err := writeWaivers("known.txt", waivers); err != nil {
				t.Fatal(err)
			}
		})
	}
	for _, linter := range slices.Sorted(maps.Keys(byLinter)) {
		t.Run(linter, func(t *testing.T) {
			l, ok := inv.Find(linter)
			if !ok {
				t.Fatalf("%s is not in inventory.json", linter)
			}
			for _, s := range byLinter[linter] {
				_, leaf, _ := strings.Cut(s.Name, "/")
				if leaf == "" || strings.Contains(leaf, "/") {
					t.Errorf("%s: a recording sits directly under its linter's directory", s.Name)
					continue
				}
				t.Run(leaf, func(t *testing.T) {
					t.Parallel()
					sem <- struct{}{}
					defer func() { <-sem }()
					g, err := built()
					if err != nil {
						t.Fatal(err)
					}
					g.shim, g.env = sh, env
					diffs, failed, crash := g.replay(t, l, s)
					switch {
					case crash != "":
						t.Fatalf("vxlint crashed, which known.txt never waives (%s)\n%s", s.Summary, crash)
					case failed != "":
						t.Fatal(failed)
					}
					judged.Add(1)
					w := waived[s.Name]
					if *rescope && w != nil {
						w.Scope = map[string]string{}
						for _, d := range diffs {
							w.Scope[d.Key()] = d.Pin()
						}
						return
					}
					for _, problem := range Judge(diffs, w) {
						t.Errorf("%s: %s", s.Summary, problem)
					}
				})
			}
		})
	}
}

func TestEveryWaiverIsARecording(t *testing.T) {
	scenarios, err := conformance.Load("scenarios")
	if err != nil {
		t.Fatal(err)
	}
	waivers, err := ReadWaivers("known.txt")
	if err != nil {
		t.Fatal(err)
	}
	recorded := map[string]bool{}
	for _, s := range scenarios {
		recorded[s.Name] = true
	}
	for _, w := range waivers {
		if name := w.Linter + "/" + w.Scenario; !recorded[name] {
			t.Errorf("known.txt lists %s, which is not a recording", name)
		}
	}
}

func writeWaivers(path string, ws []Waiver) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var b strings.Builder
	for line := range strings.SplitSeq(strings.TrimRight(string(raw), "\n"), "\n") {
		if strings.HasPrefix(line, "#") {
			b.WriteString(line + "\n")
		}
	}
	for _, w := range ws {
		var diffs []Difference
		for _, key := range slices.Sorted(maps.Keys(w.Scope)) {
			side, field, _ := strings.Cut(key, "/")
			diffs = append(diffs, Difference{Side: side, Field: field})
		}
		items := make([]string, 0, len(diffs))
		for _, d := range diffs {
			item := d.Key()
			if p := w.Scope[d.Key()]; p != "" {
				item += "=" + p
			}
			items = append(items, item)
		}
		if len(items) == 0 {
			continue
		}
		fmt.Fprintf(&b, "%s %s %s %s\n", w.Linter, w.Scenario, strings.Join(items, ","), w.Reason)
	}
	return os.WriteFile(path, []byte(b.String()), 0o600)
}

type gate struct {
	vxlint, vxfmt, shim string
	env                 []string
}

func (g gate) replay(t *testing.T, l Linter, s *conformance.Scenario) ([]Difference, string, string) {
	t.Helper()
	var out []Difference
	var crashed []string
	for _, side := range []string{RecordedFile, BaseFile, DefaultsFile} {
		want, found, err := decode(side, s.Files)
		switch {
		case err != nil:
			return nil, err.Error(), ""
		case !found && side == DefaultsFile:
			continue
		case !found:
			return nil, "no " + side + " member", ""
		}
		got, delegated, err := g.run(t, l, s, side, want.Class() != conformance.Errored)
		if c := Crash(got.Result); c != "" {
			crashed = append(crashed, side+": "+c)
		}
		if c := Crash(Result{Exit: got.FmtExit, Stderr: got.FmtStderr}); c != "" {
			crashed = append(crashed, side+": vxfmt: "+c)
		}
		if err != nil {
			return nil, side + ": " + err.Error(), strings.Join(crashed, "\n")
		}
		if side == DefaultsFile && strings.HasPrefix(want.Stdout, outcomeMarker) {
			issues, err := defaultCandidates(s.Files, l.Name)
			if err != nil {
				return nil, side + ": " + err.Error(), strings.Join(crashed, "\n")
			}
			rule, err := defaultOutcome(issues, l.Name, got.Stdout)
			if err == nil && rule != want.Stdout {
				err = fmt.Errorf("unexpected issue count, want %s", want.Stdout)
			}
			if err != nil {
				out = append(out, Difference{Side: side, Field: FieldStdout, Got: got.Stdout, Text: fmt.Sprintf("%s stdout: %v\n%s", side, err, got.Stdout)})
			}
			want.Stdout = got.Stdout
		}
		out = append(out, Differences(side, want, got.Result)...)
		if got.FmtExit != 0 {
			out = append(out, Difference{Side: side, Field: FieldFmtExit, Got: strconv.Itoa(got.FmtExit), Text: fmt.Sprintf("%s vxfmt exited %d: %s", side, got.FmtExit, got.FmtStderr)})
		}
		if delegated != "" {
			out = append(out, Difference{Side: side, Field: FieldDelegated, Got: delegated, Text: side + ": vxlint started golangci-lint, so it did not run natively:\n" + delegated})
		}
	}
	return out, "", strings.Join(crashed, "\n")
}

type replayed struct {
	Result
	FmtExit int
}

func (g gate) run(t *testing.T, l Linter, s *conformance.Scenario, side string, format bool) (replayed, string, error) {
	t.Helper()
	dir := t.TempDir()
	files := s.Files
	if side == DefaultsFile {
		var err error
		files, err = defaultsFiles(files)
		if err != nil {
			return replayed{}, "", err
		}
	}
	if err := Materialise(dir, files); err != nil {
		return replayed{}, "", err
	}
	if side == BaseFile {
		i := slices.IndexFunc(s.Files, func(f txtar.File) bool { return f.Name == BaseConfig })
		if i < 0 {
			return replayed{}, "", fmt.Errorf("no %s member", BaseConfig)
		}
		if err := os.WriteFile(filepath.Join(dir, ".golangci.yml"), s.Files[i].Data, 0o600); err != nil {
			return replayed{}, "", err
		}
	}
	log := filepath.Join(t.TempDir(), "golangci-lint.log")
	env := append(conformance.Env(g.env, s), "XDG_CACHE_HOME="+t.TempDir(), "PATH="+filepath.Dir(g.shim)+string(os.PathListSeparator)+os.Getenv("PATH"), "VXC_GATE_GOLANGCI_LOG="+log)
	o, err := runBin(dir, env, g.vxlint, append(slices.Clone(s.Args), ".")...)
	if err != nil {
		return replayed{Result: o}, "", err
	}
	r := replayed{Result: o}
	if files := Formatted(s.Files); l.Section == "formatters" && format && len(files) > 0 {
		args := []string{"-no-cache", "-w"}
		for _, f := range files {
			args = append(args, f.Name)
		}
		f, err := runBin(dir, env, g.vxfmt, args...)
		r.FmtExit, r.FmtStderr = f.Exit, f.Stderr
		if err != nil {
			return r, "", err
		}
		if r.Fmt, err = rewritten(dir, s.Files); err != nil {
			return r, "", err
		}
	}
	started, err := os.ReadFile(log)
	if err != nil && !os.IsNotExist(err) {
		return r, "", err
	}
	return r, string(started), nil
}

func runBin(dir string, env []string, bin string, args ...string) (Result, error) {
	cmd := exec.CommandContext(context.Background(), bin, args...)
	cmd.Dir, cmd.Env = dir, env
	return capture(cmd)
}

func buildIn(dir, pkg string) (string, error) {
	bin := filepath.Join(dir, filepath.Base(pkg))
	cmd := exec.Command("go", "build", "-o", bin, pkg)
	cmd.Dir = filepath.Join("..", "..", "..")
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("build %s: %w: %s", pkg, err, out)
	}
	return bin, nil
}

func shim(t *testing.T) string {
	t.Helper()
	real, err := exec.LookPath("golangci-lint")
	if err != nil {
		real = "/nonexistent/golangci-lint"
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "golangci-lint")
	script := "#!/bin/sh\nprintf 'golangci-lint %s\\n' \"$*\" >> \"$VXC_GATE_GOLANGCI_LOG\"\nexec " + strconv.Quote(real) + " \"$@\"\n"
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAllowlistStaysWithinItsBudget(t *testing.T) {
	const budget = 14
	allow, err := ReadList("allowlist.txt")
	if err != nil {
		t.Fatal(err)
	}
	if len(allow) > budget {
		t.Errorf("allowlist.txt holds %d points, over its budget of %d: record a fixture that shows the new ones instead", len(allow), budget)
	}
}
