package app_test

import (
	"bytes"
	"cmp"
	"encoding/json"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var nativeFailureFixture = map[string]string{
	"go.mod":           "module example.com/m\n\ngo 1.24\n",
	"dep/dep.go":       "package dep\n\nfunc Broken() int { return missing }\n",
	"uses1/u.go":       "package uses1\n\nimport \"example.com/m/dep\"\n\nvar _ = dep.Broken\n",
	"uses1/u_test.go":  "package uses1\n\nimport \"testing\"\n\nfunc TestU1(t *testing.T) {}\n",
	"uses2/u.go":       "package uses2\n\nimport \"example.com/m/dep\"\n\nvar _ = dep.Broken\n",
	"uses2/u_test.go":  "package uses2\n\nimport \"testing\"\n\nfunc TestU2(t *testing.T) {}\n",
	"inner/i.go":       "package inner\n",
	"inner/i_test.go":  "package inner\n\nimport \"testing\"\n\nfunc TestI(t *testing.T) { undefinedName() }\n",
	"vetted/v.go":      "package vetted\n",
	"vetted/v_test.go": "package vetted\n\nimport (\n\t\"fmt\"\n\t\"testing\"\n)\n\nfunc TestV(t *testing.T) { fmt.Printf(\"%d\\n\", \"x\") }\n",
	"good/g.go":        "package good\n",
	"good/g_test.go":   "package good\n\nimport \"testing\"\n\nfunc TestG(t *testing.T) {}\n",
}

var (
	goElapsed   = regexp.MustCompile(`\t\d+\.\d+s\n`)
	vxtestStats = regexp.MustCompile(`(?m)^vxtest: .*\n`)
)

func TestNativeBuildFailuresPrintWhatGoTestPrintsWithoutSpawningItUnderTheVxlintVetEngine(t *testing.T) {
	exe, err := vxlintBinary()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("VXTEST_VET_ENGINE", "vxlint")
	t.Setenv("VXTEST_VXLINT", exe)
	TestNativeBuildFailuresPrintWhatGoTestPrintsWithoutSpawningIt(t)
}

func TestNativeBuildFailuresPrintWhatGoTestPrintsWithoutSpawningIt(t *testing.T) {
	dir := repo(t)
	write(t, dir, nativeFailureFixture)
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "failing builds")
	log := goShim(t, dir)
	for _, patterns := range [][]string{{"./inner", "./good"}, {"./uses1", "./uses2", "./good"}, {"./inner", "./uses1", "./good"}} {
		for _, extra := range [][]string{nil, {"-json"}} {
			if slices.Contains(patterns, "./uses1") && slices.Contains(patterns, "./inner") && extra != nil {
				continue
			}
			oracle := exec.CommandContext(t.Context(), "go", slices.Concat([]string{"test", "-count=1"}, extra, patterns)...)
			oracle.Dir = dir
			var wantOut, wantErr bytes.Buffer
			oracle.Stdout, oracle.Stderr = &wantOut, &wantErr
			wantCode := 0
			if err := oracle.Run(); err != nil {
				wantCode = oracle.ProcessState.ExitCode()
			}
			before, _ := os.ReadFile(log)
			code, out, errOut := run(t, dir, slices.Concat([]string{"-all", "-build", "native", "-cache", t.TempDir()}, patterns, []string{"--", "-count=1"}, extra)...)
			errOut = vxtestStats.ReplaceAllString(errOut, "")
			if code != wantCode || normalize(out) != normalize(wantOut.String()) || sortedErrLines(errOut) != sortedErrLines(wantErr.String()) {
				t.Errorf("%v %v: go test: code %d\nstdout %s\nstderr %s\nvxtest: code %d\nstdout %s\nstderr %s", patterns, extra, wantCode, wantOut.String(), wantErr.String(), code, out, errOut)
			}
			if extra != nil && !buildEventsFirst(out) {
				t.Errorf("%v %v: a dependency's build events must come before the first package event:\n%s", patterns, extra, out)
			}
			after, _ := os.ReadFile(log)
			for line := range strings.Lines(strings.TrimPrefix(string(after), string(before))) {
				if strings.HasPrefix(line, "test ") {
					t.Errorf("%v %v: spawned go test: %q", patterns, extra, line)
				}
			}
		}
	}
}

type eventRow struct {
	rank int
	key  string
	line string
}

func normalize(s string) string {
	var rows []eventRow
	for line := range strings.Lines(s) {
		var ev map[string]any
		if json.Unmarshal([]byte(line), &ev) != nil {
			rows = append(rows, eventRow{line: goElapsed.ReplaceAllString(line, "\tT\n")})
			continue
		}
		if out, ok := ev["Output"].(string); ok {
			ev["Output"] = goElapsed.ReplaceAllString(out, "\tT\n")
		}
		row := eventRow{rank: 2}
		if pkg, ok := ev["Package"].(string); ok {
			row.key = pkg
		} else if path, ok := ev["ImportPath"].(string); ok {
			row.rank, row.key = 1, path
		}
		delete(ev, "Time")
		delete(ev, "Elapsed")
		b, _ := json.Marshal(ev)
		row.line = string(b) + "\n"
		rows = append(rows, row)
	}
	slices.SortStableFunc(rows, func(a, b eventRow) int {
		return cmp.Or(cmp.Compare(a.rank, b.rank), strings.Compare(a.key, b.key))
	})
	var lines []string
	for _, r := range rows {
		lines = append(lines, r.line)
	}
	return strings.Join(lines, "")
}

func buildEventsFirst(out string) bool {
	seenPackage := false
	for line := range strings.Lines(out) {
		var ev map[string]any
		if json.Unmarshal([]byte(line), &ev) != nil {
			continue
		}
		if _, ok := ev["Package"]; ok {
			seenPackage = true
		} else if _, ok := ev["ImportPath"]; ok && seenPackage {
			return false
		}
	}
	return true
}

func sortedErrLines(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	slices.Sort(lines)
	return strings.Join(lines, "\n")
}
