package app_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var vetFailureFixture = map[string]string{
	"vetted/v.go":      "package vetted\n\nfunc F() {}\n",
	"vetted/v_test.go": "package vetted\n\nimport (\n\t\"fmt\"\n\t\"testing\"\n)\n\nfunc TestV(t *testing.T) {\n\tfmt.Printf(\"%d\\n\", \"x\")\n\tfmt.Printf(\"%s\\n\", 1)\n}\n",
	"user/u.go":        "package user\n\nimport \"example.com/m/vetted\"\n\nfunc G() { vetted.F() }\n",
	"user/u_test.go":   "package user\n\nimport \"testing\"\n\nfunc TestU(t *testing.T) {}\n",
	"good/g.go":        "package good\n",
	"good/g_test.go":   "package good\n\nimport \"testing\"\n\nfunc TestG(t *testing.T) {}\n",
}

var vetElapsed = regexp.MustCompile(`\t\d+\.\d+s\n`)

type vetLine struct{ pkg, text string }

func vetPackage(ev map[string]any) string {
	if pkg, ok := ev["Package"].(string); ok {
		return pkg
	}
	if path, ok := ev["ImportPath"].(string); ok {
		before, _, _ := strings.Cut(path, " [")
		return before
	}
	return ""
}

func vetNormalize(s string) string {
	var lines []vetLine
	for line := range strings.Lines(s) {
		var ev map[string]any
		if json.Unmarshal([]byte(line), &ev) != nil {
			lines = append(lines, vetLine{text: vetElapsed.ReplaceAllString(line, "\tT\n")})
			continue
		}
		if out, ok := ev["Output"].(string); ok {
			ev["Output"] = vetElapsed.ReplaceAllString(out, "\tT\n")
		}
		delete(ev, "Time")
		delete(ev, "Elapsed")
		b, _ := json.Marshal(ev)
		lines = append(lines, vetLine{pkg: vetPackage(ev), text: string(b) + "\n"})
	}
	slices.SortStableFunc(lines, func(a, b vetLine) int { return strings.Compare(a.pkg, b.pkg) })
	var out strings.Builder
	for _, l := range lines {
		out.WriteString(l.text)
	}
	return out.String()
}

func TestAVetFailureIsPrintedFromTheBuildThatFoundItNotFromASecondGoTest(t *testing.T) {
	eachVetEngine(t, func(t *testing.T, _ string) {
		t.Helper()
		aVetFailureIsPrintedFromTheBuildThatFoundItNotFromASecondGoTest(t)
	})
}

func aVetFailureIsPrintedFromTheBuildThatFoundItNotFromASecondGoTest(t *testing.T) {
	t.Helper()
	dir := repo(t)
	write(t, dir, vetFailureFixture)
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "vet failure fixture")
	real, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	shim, log := t.TempDir(), filepath.Join(t.TempDir(), "go.log")
	script := "#!/bin/sh\necho \"$@\" >> " + log + "\nexec " + real + " \"$@\"\n"
	if err := os.WriteFile(filepath.Join(shim, "go"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, patterns := range [][]string{{"./vetted"}, {"./vetted", "./good"}, {"./vetted", "./user", "./good"}} {
		for _, extra := range [][]string{nil, {"-json"}} {
			if extra != nil && len(patterns) > 2 {
				continue
			}
			oracle := exec.CommandContext(t.Context(), "go", slices.Concat([]string{"test", "-count=1"}, extra, patterns)...)
			oracle.Dir = dir
			var wantOut, wantErr bytes.Buffer
			oracle.Stdout, oracle.Stderr = &wantOut, &wantErr
			_ = oracle.Run()
			before, _ := os.ReadFile(log)
			t.Setenv("PATH", shim+string(os.PathListSeparator)+os.Getenv("PATH"))
			code, out, errOut := run(t, dir, slices.Concat([]string{"-all"}, patterns, []string{"--", "-count=1"}, extra)...)
			after, _ := os.ReadFile(log)
			if code != oracle.ProcessState.ExitCode() || vetNormalize(out) != vetNormalize(wantOut.String()) || !strings.HasPrefix(errOut, wantErr.String()) {
				t.Errorf("%v %v: go test: code %d\nstdout %s\nstderr %s\nvxtest: code %d\nstdout %s\nstderr %s", patterns, extra, oracle.ProcessState.ExitCode(), wantOut.String(), wantErr.String(), code, out, errOut)
			}
			for line := range strings.Lines(strings.TrimPrefix(string(after), string(before))) {
				if strings.HasPrefix(line, "test ") && !strings.HasPrefix(line, "test -c") && !slices.Contains(patterns, "./user") {
					t.Errorf("%v %v: ran go test again after go test -c: %q", patterns, extra, line)
				}
			}
		}
	}
}
