package app_test

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	fmtapp "github.com/versatile-sh/vxc/fmt/app"
	"github.com/versatile-sh/vxc/kit/port"
	"github.com/versatile-sh/vxc/lint/app"
)

const formatterConfig = "version: \"2\"\nlinters:\n  default: none\nformatters:\n  enable: [gci, gofmt, gofumpt, goimports, golines, swaggo]\n"

func fakeGolangci(t *testing.T) (marker string) {
	t.Helper()
	bin := t.TempDir()
	marker = filepath.Join(bin, "started")
	script := "#!/bin/sh\necho started > '" + marker + "'\nexit 3\n"
	if err := os.WriteFile(filepath.Join(bin, "golangci-lint"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	return marker
}

func recordingGolangci(t *testing.T) (config string) {
	t.Helper()
	bin := t.TempDir()
	config = filepath.Join(bin, "config")
	script := "#!/bin/sh\n[ \"$1\" = --version ] && echo 'golangci-lint has version 2.15.0 built with go1.26 from x on y' && exit 0\n[ \"$1\" = run ] || exit 3\nwhile IFS= read -r l; do printf '%s\\n' \"$l\"; done < \"$3\" > '" + config + "'\nexit 0\n"
	if err := os.WriteFile(filepath.Join(bin, "golangci-lint"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	return config
}

func TestNativeFormattersStartNoGolangciLintChild(t *testing.T) {
	marker := fakeGolangci(t)
	dir := module(t)
	write(t, dir, map[string]string{".golangci.yml": formatterConfig})
	var mu sync.Mutex
	var asked []string
	tool := app.Tool{Format: func(root, config, name, generated string) ([]port.Finding, error) {
		mu.Lock()
		asked = append(asked, name)
		mu.Unlock()
		f := port.Finding{Rule: name, Message: "File is not properly formatted"}
		f.Pos.Filename, f.Pos.Line, f.Pos.Column = filepath.Join(root, "m.go"), 7, 1
		return []port.Finding{f}, nil
	}}
	var out, errOut bytes.Buffer
	err := tool.Lint([]string{dir}, &out, &errOut)
	if failed(err) {
		t.Fatalf("%v: %s", err, errOut.String())
	}
	if _, statErr := os.Stat(marker); statErr == nil {
		t.Fatal("a config enabling only formatters started a golangci-lint child")
	}
	slices.Sort(asked)
	if strings.Join(asked, ",") != "gci,gofmt,gofumpt,goimports,golines,swaggo" {
		t.Fatalf("native formatters asked for %v", asked)
	}
	if !strings.Contains(out.String(), "m.go:7:1: File is not properly formatted") || strings.Contains(errOut.String(), "delegated to golangci-lint") {
		t.Fatalf("stdout %q stderr %q", out.String(), errOut.String())
	}
}

func TestFormattersStayDelegatedWithoutANativeFormatter(t *testing.T) {
	marker := fakeGolangci(t)
	dir := module(t)
	write(t, dir, map[string]string{".golangci.yml": formatterConfig})
	var out, errOut bytes.Buffer
	_ = app.Tool{}.Lint([]string{dir}, &out, &errOut)
	if _, err := os.Stat(marker); err != nil && !strings.Contains(errOut.String(), "gofmt, goimports") {
		t.Fatalf("formatters were not delegated: %s", errOut.String())
	}
}

func TestFormatterFindingsSkipTestFilesWhenRunTestsIsFalse(t *testing.T) {
	for _, tc := range []struct {
		runTests string
		want     bool
	}{{"", true}, {"run:\n  tests: false\n", false}} {
		dir := module(t)
		write(t, dir, map[string]string{".golangci.yml": "version: \"2\"\n" + tc.runTests + "linters:\n  default: none\nformatters:\n  enable: [gofmt]\n"})
		tool := app.Tool{Format: func(root, config, name, _ string) ([]port.Finding, error) {
			var out []port.Finding
			for _, file := range []string{"m.go", "m_test.go"} {
				f := port.Finding{Rule: name, Message: "File is not properly formatted"}
				f.Pos.Filename, f.Pos.Line, f.Pos.Column = filepath.Join(root, file), 7, 1
				out = append(out, f)
			}
			return out, nil
		}}
		var out, errOut bytes.Buffer
		if err := tool.Lint([]string{dir}, &out, &errOut); failed(err) {
			t.Fatalf("%v: %s", err, errOut.String())
		}
		if got := strings.Contains(out.String(), "m_test.go:7:1"); got != tc.want || !strings.Contains(out.String(), "m.go:7:1") {
			t.Errorf("run.tests %q: test file reported %v, want %v: %s", tc.runTests, got, tc.want, out.String())
		}
	}
}

func TestFormatterFindingsHonourLintersExclusions(t *testing.T) {
	for _, tc := range []struct{ name, exclusions string }{
		{"paths", "    paths: [\"m_test\\\\.go\"]\n"},
		{"rule by path", "    rules:\n      - path: m_test\\.go\n        linters: [gofmt]\n"},
		{"rule by text", "    rules:\n      - text: properly\n        path: m_test\\.go\n        linters: [gofmt]\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := module(t)
			write(t, dir, map[string]string{".golangci.yml": "version: \"2\"\nlinters:\n  default: none\n  exclusions:\n" + tc.exclusions + "formatters:\n  enable: [gofmt]\n"})
			tool := app.Tool{Format: func(root, config, name, _ string) ([]port.Finding, error) {
				var out []port.Finding
				for _, file := range []string{"m.go", "m_test.go"} {
					f := port.Finding{Rule: name, Message: "File is not properly formatted"}
					f.Pos.Filename, f.Pos.Line, f.Pos.Column = filepath.Join(root, file), 7, 1
					out = append(out, f)
				}
				return out, nil
			}}
			var out, errOut bytes.Buffer
			if err := tool.Lint([]string{dir}, &out, &errOut); failed(err) {
				t.Fatalf("%v: %s", err, errOut.String())
			}
			if strings.Contains(out.String(), "m_test.go:7:1") || !strings.Contains(out.String(), "m.go:7:1") {
				t.Errorf("want only m.go reported: %s", out.String())
			}
		})
	}
}

func formatterTool() app.Tool {
	return app.Tool{Format: func(root, config, name, _ string) ([]port.Finding, error) {
		f := port.Finding{Rule: name, Message: "File is not properly formatted"}
		f.Pos.Filename, f.Pos.Line, f.Pos.Column = filepath.Join(root, "m.go"), 7, 1
		return []port.Finding{f}, nil
	}}
}

func TestFormatterFindingsHonourNolintDirectives(t *testing.T) {
	const cfg = "version: \"2\"\nlinters:\n  default: none\n  enable: [nolintlint]\nformatters:\n  enable: [gofmt]\n"
	for _, tc := range []struct{ name, directive string }{
		{"by name", "//nolint:gofmt"},
		{"bare", "//nolint"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := module(t)
			write(t, dir, map[string]string{
				".golangci.yml": cfg,
				"m.go":          "// Package m is a fixture.\npackage m\n\n// Documented is fine.\nfunc Documented() error { return nil }\n\nfunc Missing() {} " + tc.directive + "\n",
			})
			var out, errOut bytes.Buffer
			if err := formatterTool().Lint([]string{dir}, &out, &errOut); failed(err) {
				t.Fatalf("%v: %s", err, errOut.String())
			}
			if strings.Contains(out.String(), "m.go:7:1") || strings.Contains(out.String(), "nolintlint") {
				t.Errorf("the directive must silence the formatter finding and stay used: %s", out.String())
			}
		})
	}
	dir := module(t)
	write(t, dir, map[string]string{".golangci.yml": cfg})
	var out, errOut bytes.Buffer
	if err := formatterTool().Lint([]string{dir}, &out, &errOut); failed(err) {
		t.Fatalf("%v: %s", err, errOut.String())
	}
	if !strings.Contains(out.String(), "m.go:7:1") {
		t.Errorf("without a directive the finding must be reported: %s", out.String())
	}
}

func TestFormatterFindingsFollowSeverityRules(t *testing.T) {
	dir := module(t)
	write(t, dir, map[string]string{".golangci.yml": "version: \"2\"\nlinters:\n  default: none\nformatters:\n  enable: [gofmt]\nseverity:\n  default: error\n  rules:\n    - linters: [gofmt]\n      severity: warning\n"})
	var out, errOut bytes.Buffer
	if err := formatterTool().Lint([]string{"-format", "json", dir}, &out, &errOut); failed(err) {
		t.Fatalf("%v: %s", err, errOut.String())
	}
	if !strings.Contains(out.String(), `"severity": "warning"`) && !strings.Contains(out.String(), `"severity":"warning"`) {
		t.Errorf("a severity rule for gofmt must reach its finding: %s", out.String())
	}
}

func TestOneFormatterTheToolDoesNotReproduceDelegatesThemAll(t *testing.T) {
	received := recordingGolangci(t)
	dir := module(t)
	write(t, dir, map[string]string{".golangci.yml": formatterConfig})
	var asked []string
	tool := app.Tool{
		Reproduced: func(root, config string) []string { return []string{"gci", "gofmt", "goimports"} },
		Format: func(root, config, name, generated string) ([]port.Finding, error) {
			asked = append(asked, name)
			return nil, nil
		},
	}
	var out, errOut bytes.Buffer
	_ = tool.Lint([]string{dir}, &out, &errOut)
	data, err := os.ReadFile(received)
	if err != nil {
		t.Fatalf("the formatters were not handed to golangci-lint: %v", err)
	}
	if !strings.Contains(string(data), "- gci\n") || !strings.Contains(string(data), "- gofmt\n") || !strings.Contains(string(data), "- gofumpt\n") || !strings.Contains(string(data), "- goimports\n") || !strings.Contains(string(data), "- golines\n") || !strings.Contains(string(data), "- swaggo\n") {
		t.Fatalf("the child must enable every formatter of the config, got:\n%s", data)
	}
	if len(asked) != 0 {
		t.Fatalf("native formatters asked for %v, want none", asked)
	}
}

func TestEachFormatterReportsOnlyItsFirstFindingInAFile(t *testing.T) {
	marker := fakeGolangci(t)
	dir := module(t)
	write(t, dir, map[string]string{".golangci.yml": "version: \"2\"\nlinters:\n  default: none\nformatters:\n  enable: [gofumpt, gci]\n"})
	tool := app.Tool{Format: func(root, config, name, _ string) ([]port.Finding, error) {
		var out []port.Finding
		for _, line := range []int{9, 3, 5} {
			f := port.Finding{Rule: name, Message: "File is not properly formatted"}
			f.Pos.Filename, f.Pos.Line, f.Pos.Column = filepath.Join(root, "m.go"), line+map[string]int{"gci": 100, "gofumpt": 0}[name], 1
			out = append(out, f)
		}
		return out, nil
	}}
	var out, errOut bytes.Buffer
	if err := tool.Lint([]string{dir}, &out, &errOut); failed(err) {
		t.Fatalf("%v: %s", err, errOut.String())
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("a golangci-lint child started")
	}
	if got := strings.Count(out.String(), "File is not properly formatted"); got != 2 || !strings.Contains(out.String(), "m.go:3:1") || !strings.Contains(out.String(), "m.go:103:1") {
		t.Fatalf("want the first finding of gofumpt and of gci, got: %s", out.String())
	}
}

func TestAGciSectionGolangciLintCannotParseStopsNativelyAsGolangciLintRun(t *testing.T) {
	marker := fakeGolangci(t)
	dir := module(t)
	write(t, dir, map[string]string{".golangci.yml": "version: \"2\"\nlinters:\n  default: none\nformatters:\n  enable: [gci]\n  settings:\n    gci:\n      sections: [true]\n"})
	var out, errOut bytes.Buffer
	code := app.Tool{Format: fmtapp.Check, Reproduced: fmtapp.Reproduced}.Main("vxlint", []string{dir}, &out, &errOut)
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("sections: [true] started a golangci-lint child")
	}
	if want := "level=error msg=\"[linter] gci: create analyzer: invalid params: 1\"\n"; code != 3 || errOut.String() != want {
		t.Fatalf("golangci-lint run exits 3 with %q, got %d %q", want, code, errOut.String())
	}
}

func TestNativeFormattersRunConcurrentlyWithDeterministicOrder(t *testing.T) {
	dir := module(t)
	write(t, dir, map[string]string{".golangci.yml": "version: \"2\"\nlinters:\n  default: none\nformatters:\n  enable: [gci, gofmt, gofumpt, goimports]\n"})
	const total = 4
	started := make(chan struct{}, total)
	release := make(chan struct{})
	othersDone := make(chan struct{}, total-1)
	tool := app.Tool{Format: func(root, config, name, _ string) ([]port.Finding, error) {
		started <- struct{}{}
		<-release
		if name == "gci" {
			for range total - 1 {
				<-othersDone
			}
		} else {
			othersDone <- struct{}{}
		}
		f := port.Finding{Rule: name, Message: "File is not properly formatted"}
		f.Pos.Filename, f.Pos.Line, f.Pos.Column = filepath.Join(root, "m.go"), 7, 1
		return []port.Finding{f}, nil
	}}
	go func() {
		for range total {
			<-started
		}
		close(release)
	}()
	var out, errOut bytes.Buffer
	if err := tool.Lint([]string{dir}, &out, &errOut); failed(err) {
		t.Fatalf("%v: %s", err, errOut.String())
	}
	if !strings.Contains(out.String(), "m.go:7:1: File is not properly formatted (gci)") {
		t.Fatalf("first formatter in config order must win even when finishing last, got:\n%s", out.String())
	}
}

func TestNativeFormattersBatchThroughCheckMany(t *testing.T) {
	marker := fakeGolangci(t)
	t.Setenv("VXFMT_CACHE", "")
	t.Setenv("VXC_CACHE_DIR", t.TempDir())
	dir := module(t)
	write(t, dir, map[string]string{
		".golangci.yml": "version: \"2\"\nlinters:\n  default: none\nformatters:\n  enable: [gci, gofmt, gofumpt, goimports]\n",
		"m.go":          "package m\n\nconst o = 0755\n",
	})
	var singleCalls int
	tool := app.Tool{
		Format: func(root, config, name, generated string) ([]port.Finding, error) {
			singleCalls++
			return fmtapp.Check(root, config, name, generated)
		},
		FormatMany: fmtapp.CheckMany,
		Reproduced: fmtapp.Reproduced,
	}
	for _, pass := range []string{"cold", "warm"} {
		var out, errOut bytes.Buffer
		err := tool.Lint([]string{dir}, &out, &errOut)
		if failed(err) {
			t.Fatalf("%s: %v: %s", pass, err, errOut.String())
		}
		if _, statErr := os.Stat(marker); statErr == nil {
			t.Fatalf("%s: started a golangci-lint child", pass)
		}
		if !strings.Contains(out.String(), "m.go:3:1: File is not properly formatted (gofumpt)") {
			t.Fatalf("%s: want gofumpt finding on m.go:3:1, got:\n%s", pass, out.String())
		}
	}
	if singleCalls != 0 {
		t.Fatalf("Format called %d times, want 0 when FormatMany handles multiple formatters", singleCalls)
	}
}
