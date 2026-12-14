package app_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/fmt/app"
)

const fmtTuplesGolden = "testdata/fmttuples.json"

const fmtTupleSource = "package m\n\nvar a=[][]int{[]int{1}}\n"

type fmtTuple struct {
	Name   string `json:"name"`
	File   string `json:"file"`
	Config string `json:"config"`
	Exit   int    `json:"exit"`
	Stdout string `json:"stdout"`
	Stderr string `json:"stderr"`
}

var fmtTuples = []fmtTuple{
	{Name: "enable-comma-list", File: ".golangci.yml", Config: "version: \"2\"\nformatters:\n  enable: \"gofmt,goimports\"\n"},
	{Name: "enable-comma-list-toml", File: ".golangci.toml", Config: "version = \"2\"\n[formatters]\nenable = \"gofmt,goimports\"\n"},
	{Name: "enable-comma-list-json", File: ".golangci.json", Config: "{\"version\": \"2\", \"formatters\": {\"enable\": \"gofmt,goimports\"}}\n"},
	{Name: "enable-space-after-comma", File: ".golangci.yml", Config: "version: \"2\"\nformatters:\n  enable: \"gofmt, goimports\"\n"},
	{Name: "enable-space-after-comma-toml", File: ".golangci.toml", Config: "version = \"2\"\n[formatters]\nenable = \"gofmt, goimports\"\n"},
	{Name: "enable-space-after-comma-json", File: ".golangci.json", Config: "{\"version\": \"2\", \"formatters\": {\"enable\": \"gofmt, goimports\"}}\n"},
	{Name: "enable-dotted-mixed-case-key", File: ".golangci.yml", Config: "version: \"2\"\nFormatters.Enable: \"gofmt, goimports\"\n"},
	{Name: "enable-unknown-name", File: ".golangci.yml", Config: "version: \"2\"\nformatters:\n  enable: bogus\n"},
	{Name: "enable-unknown-name-in-a-list", File: ".golangci.yml", Config: "version: \"2\"\nformatters:\n  enable: [gofmt, bogus]\n"},
	{Name: "enable-number", File: ".golangci.yml", Config: "version: \"2\"\nformatters:\n  enable: 9\n"},
	{Name: "enable-empty-mapping", File: ".golangci.yml", Config: "version: \"2\"\nformatters:\n  enable: {}\n"},
	{Name: "formatter-in-linters-enable", File: ".golangci.yml", Config: "version: \"2\"\nlinters:\n  enable: [gofmt]\nformatters:\n  enable: [gofmt]\n"},
	{Name: "typecheck-in-linters-disable", File: ".golangci.yml", Config: "version: \"2\"\nlinters:\n  disable: [typecheck]\nformatters:\n  enable: [gofmt]\n"},
	{Name: "empty-root-mappings", File: ".golangci.yml", Config: "version: \"2\"\nrun: {}\noutput: {}\nlinters: {}\nformatters: {}\nissues: {}\n"},
	{Name: "version-twins-with-a-refused-setting", File: ".golangci.yml", Config: "Version: \"1\"\nVERSION: \"2\"\nformatters:\n  enable: [gofmt]\n  settings:\n    gofmt:\n      simplify: nope\n"},
	{Name: "version-1-declared", File: ".golangci.yml", Config: "version: \"1\"\nformatters:\n  enable: [gofmt]\n"},
	{Name: "version-2-point-0", File: ".golangci.yml", Config: "version: \"2.0\"\nformatters:\n  enable: [gofmt]\n"},
	{Name: "json-duplicate-version-last-one", File: ".golangci.json", Config: "{\"version\": \"2\", \"version\": \"1\", \"formatters\": {\"enable\": [\"gofmt\"]}}\n"},
	{Name: "toml-offset-date-time-in-a-message", File: ".golangci.toml", Config: "version = \"2\"\n[formatters]\nenable = [\"golines\"]\n[formatters.settings.golines]\nmax-len = 2020-01-01T03:00:00.050+00:00\n"},
	{Name: "v1-whole-document-empty-mapping", File: ".golangci.yml", Config: "run:\n  tests: {}\n  timeout: []\nlinters:\n  disable-all: true\n  enable: [gofmt]\nlinters-settings:\n  gofmt:\n    simplify: nope\n"},
	{Name: "v1-empty-root-mappings", File: ".golangci.yml", Config: "run: {}\noutput: {}\nlinters: {}\nlinters-settings: {}\nissues: {}\n"},
	{Name: "modules-download-mode-before-a-bad-formatter", File: ".golangci.yml", Config: "version: \"2\"\nrun:\n  modules-download-mode: nope\nformatters:\n  enable: [gofmt, bogus]\n"},
	{Name: "sort-order-repeated", File: ".golangci.yml", Config: "version: \"2\"\noutput:\n  sort-order: [file, file]\nformatters:\n  enable: [gofmt]\n"},
	{Name: "sort-order-unknown", File: ".golangci.toml", Config: "version = \"2\"\n[output]\nsort-order = [\"size\"]\n[formatters]\nenable = [\"gofmt\"]\n"},
	{Name: "path-mode-unknown", File: ".golangci.json", Config: "{\"version\": \"2\", \"output\": {\"path-mode\": \"rel\"}, \"formatters\": {\"enable\": [\"gofmt\"]}}\n"},
	{Name: "relative-path-mode-unknown", File: ".golangci.yml", Config: "version: \"2\"\nrun:\n  relative-path-mode: zz\nformatters:\n  enable: [gofmt]\n"},
	{Name: "exclusion-rule-regex", File: ".golangci.yml", Config: "version: \"2\"\nlinters:\n  exclusions:\n    rules: [{path: \"(\", linters: [errcheck]}]\nformatters:\n  enable: [gofmt]\n"},
	{Name: "exclusion-preset", File: ".golangci.yml", Config: "version: \"2\"\nlinters:\n  exclusions:\n    presets: [x]\nformatters:\n  enable: [gofmt]\n"},
	{Name: "severity-rule-without-default", File: ".golangci.yml", Config: "version: \"2\"\nseverity:\n  rules: [{linters: [errcheck], severity: low}]\nformatters:\n  enable: [gofmt]\n"},
	{Name: "severity-rule-path-and-path-except", File: ".golangci.yml", Config: "version: \"2\"\nseverity:\n  default: low\n  rules: [{path: a, path-except: b, severity: high}]\nformatters:\n  enable: [gofmt]\n"},
	{Name: "version-true", File: ".golangci.yml", Config: "version: true\nformatters:\n  enable: [gofmt]\n"},
	{Name: "exclusion-rule-ignored-dotted-key", File: ".golangci.yml", Config: "version: \"2\"\nlinters:\n  exclusions:\n    rules:\n      - linters: [errcheck]\n        path: foo\n        path.ignore: shallow\nformatters:\n  enable: [gofmt]\n"},
	{Name: "severity-rule-ignored-dotted-key", File: ".golangci.yml", Config: "version: \"2\"\nseverity:\n  default: error\n  rules:\n    - linters: [errcheck]\n      severity: warning\n      severity.ignore: shallow\nformatters:\n  enable: [gofmt]\n"},
	{Name: "exclusion-rule-exact-name-wins", File: ".golangci.yml", Config: "version: \"2\"\nlinters:\n  exclusions:\n    rules:\n      - linters: [errcheck]\n        path: \"^generated\"\n        Path: \"[\"\nformatters:\n  enable: [gofmt]\n"},
	{Name: "v1-gofmt", File: ".golangci.yml", Config: "linters:\n  disable-all: true\n  enable: [gofmt]\n"},
}

func TestFmtTuplesMatchGolangciLint(t *testing.T) {
	if *recordPeer {
		recordFmtTuples(t)
	}
	data, err := os.ReadFile(fmtTuplesGolden)
	if err != nil {
		t.Fatalf("%v: record it with go test ./app -run TestFmtTuplesMatchGolangciLint -record, golangci-lint 2.15.0 on PATH", err)
	}
	var golden []fmtTuple
	if err := json.Unmarshal(data, &golden); err != nil {
		t.Fatal(err)
	}
	for _, c := range fmtTuples {
		i := slices.IndexFunc(golden, func(g fmtTuple) bool { return g.Name == c.Name })
		if i < 0 || golden[i].Config != c.Config || golden[i].File != c.File {
			t.Fatalf("%s: the recording is stale; rerun with -record", c.Name)
		}
		want := golden[i]
		t.Run(c.Name, func(t *testing.T) {
			tr := newTree(t, map[string]string{"a.go": fmtTupleSource, c.File: c.Config})
			stdout, stderr, err := tr.run("", "-d", ".")
			exit := 0
			switch {
			case err == nil:
			case errors.Is(err, app.ErrFatal):
				exit = 3
			case errors.Is(err, app.ErrChanged):
				exit = 1
			default:
				exit = 2
				stderr += err.Error() + "\n"
			}
			if exit != want.Exit || stdout != want.Stdout || stderr != want.Stderr {
				t.Errorf("golangci-lint 2.15.0 fmt --diff exits %d with\n%s\n%s\nvxfmt -d exits %d with\n%s\n%s", want.Exit, want.Stdout, want.Stderr, exit, stdout, stderr)
			}
		})
	}
}

func recordFmtTuples(t *testing.T) {
	t.Helper()
	bin, err := exec.LookPath("golangci-lint")
	if err != nil {
		t.Fatal(err)
	}
	version, err := exec.Command(bin, "version").Output()
	if err != nil || !bytes.Contains(version, []byte("version 2.15.0 ")) {
		t.Fatalf("-record needs golangci-lint 2.15.0 on PATH, got %q %v", version, err)
	}
	cache := t.TempDir()
	out := make([]fmtTuple, 0, len(fmtTuples))
	for _, c := range fmtTuples {
		dir := t.TempDir()
		for name, body := range map[string]string{"go.mod": "module example.com/m\n\ngo 1.22\n", "a.go": fmtTupleSource, c.File: c.Config} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		run := func(args ...string) {
			cmd := exec.Command(bin, args...)
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "GOLANGCI_LINT_CACHE="+cache, "NO_COLOR=1")
			var stdout, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			err := cmd.Run()
			c.Exit = 0
			if ee := (*exec.ExitError)(nil); errors.As(err, &ee) {
				c.Exit = ee.ExitCode()
			} else if err != nil {
				t.Fatal(err)
			}
			c.Stdout, c.Stderr = stdout.String(), stderr.String()
		}
		if strings.HasPrefix(c.Name, "v1-") {
			run("migrate")
		}
		if c.Exit == 0 {
			run("fmt", "--diff")
		}
		out = append(out, c)
	}
	data, err := json.MarshalIndent(out, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fmtTuplesGolden, append(data, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestWriteLeavesTheSourceAloneWhenGolangciLintRefusesTheConfig(t *testing.T) {
	data, err := os.ReadFile(fmtTuplesGolden)
	if err != nil {
		t.Fatal(err)
	}
	var golden []fmtTuple
	if err := json.Unmarshal(data, &golden); err != nil {
		t.Fatal(err)
	}
	for _, c := range golden {
		if c.Exit != 3 {
			continue
		}
		t.Run(c.Name, func(t *testing.T) {
			tr := newTree(t, map[string]string{"a.go": fmtTupleSource, c.File: c.Config})
			_, _, err := tr.run("", "-w", ".")
			if !errors.Is(err, app.ErrFatal) {
				t.Errorf("vxfmt -w returned %v, want the fatal refusal of golangci-lint fmt", err)
			}
			if got := tr.read("a.go"); got != fmtTupleSource {
				t.Errorf("vxfmt -w rewrote a.go after a refused config:\n%s", got)
			}
		})
	}
}
