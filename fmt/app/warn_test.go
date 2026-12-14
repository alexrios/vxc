package app_test

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/fmt/app"
)

func TestFormatterFailureWarnsLikeGolangciLintFmt(t *testing.T) {
	cases := []struct {
		name, set, src, warn string
	}{
		{"gci alone on valid Go gci cannot assemble", "gci", "package A\nimport (\"b\"\n\"a\")\n",
			"level=warning msg=\"(gci) formatting file x.go: 3:6: expected ';', found \\\"b\\\"\"\n"},
		{"gci alone on input that is not Go", "gci", "package A\nimport\"a\"\nfunc {\n",
			"level=warning msg=\"(gci) formatting file x.go: x.go:3:6: expected 'IDENT', found '{'\"\n"},
		{"gofmt alone on input that is not Go", "gofmt", "package A\nimport\"a\"\nfunc {\n",
			"level=warning msg=\"(gofmt) formatting file x.go: x.go:3:6: expected 'IDENT', found '{'\"\n"},
		{"gofumpt alone on input that is not Go", "gofumpt", "package A\nimport\"a\"\nfunc {\n",
			"level=warning msg=\"(gofumpt) formatting file x.go: 3:6: expected 'IDENT', found '{'\"\n"},
		{"goimports alone on input that is not Go", "goimports", "package A\nimport\"a\"\nfunc {\n",
			"level=warning msg=\"(goimports) formatting file x.go: x.go:3:6: expected 'IDENT', found '{'\"\n"},
		{"golines alone on input that is not Go", "golines", "package A\nimport\"a\"\nfunc {\n",
			"level=warning msg=\"(golines) formatting file x.go: error formatting source: 3:6: expected 'IDENT', found '{'\"\n"},
		{"gofmt and goimports on input that is not Go", "gofmt,goimports", "package A\nimport\"a\"\nfunc {\n",
			"level=warning msg=\"(gofmt) formatting file x.go: x.go:3:6: expected 'IDENT', found '{'\"\n" +
				"level=warning msg=\"(goimports) formatting file x.go: x.go:3:6: expected 'IDENT', found '{'\"\n"},
		{"gofmt and gci on input that is not Go", "gofmt,gci", "package A\nimport\"a\"\nfunc {\n",
			"level=warning msg=\"(gofmt) formatting file x.go: x.go:3:6: expected 'IDENT', found '{'\"\n" +
				"level=warning msg=\"(gci) formatting file x.go: x.go:3:6: expected 'IDENT', found '{'\"\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tr := newTree(t, map[string]string{"x.go": c.src, ".vxfmt.yml": "enable: [" + c.set + "]\n"})
			for range 2 {
				out, errOut, err := tr.run("", "-l", "x.go")
				if err != nil || out != "" || errOut != c.warn {
					t.Fatalf("-l: out=%q stderr=%q err=%v, want warning %q and exit 0", out, errOut, err, c.warn)
				}
			}
			if _, errOut, err := tr.run("", "-w", "x.go"); err != nil || errOut != c.warn || tr.read("x.go") != c.src {
				t.Fatalf("-w: stderr=%q err=%v file=%q, want warning, exit 0 and the file untouched", errOut, err, tr.read("x.go"))
			}
			peer, err := exec.LookPath("golangci-lint")
			if err != nil {
				return
			}
			if err := os.WriteFile("x.go", []byte(c.src), 0o600); err != nil {
				t.Fatal(err)
			}
			cfg := "version: \"2\"\nformatters:\n  enable: [" + strings.ReplaceAll(c.set, ",", ", ") + "]\n"
			if err := os.WriteFile(".golangci.yml", []byte(cfg), 0o600); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(peer, "fmt", "x.go")
			var stderr strings.Builder
			cmd.Stderr = &stderr
			if err := cmd.Run(); err != nil || stderr.String() != c.warn {
				t.Fatalf("golangci-lint fmt: stderr=%q err=%v, recorded golden %q is stale", stderr.String(), err, c.warn)
			}
		})
	}
}

func TestFormatterFailureWithoutConfigKeepsGofmtExit(t *testing.T) {
	tr := newTree(t, map[string]string{"x.go": "package A\nfunc {\n"})
	if _, errOut, err := tr.run("", "x.go"); !errors.Is(err, app.ErrFailed) || !strings.Contains(errOut, "expected 'IDENT'") {
		t.Fatalf("stderr=%q err=%v, want gofmt's failure", errOut, err)
	}
}

func TestNoPackageClauseEndsTheRunLikeGolangciLintFmt(t *testing.T) {
	const msg = "failed to process files: failed to parse file: x.go:1:1: expected 'package', found "
	for _, set := range []string{"gofmt", "gofumpt", "goimports", "gci", "golines", "gofmt,gci"} {
		for _, c := range []struct{ name, src, found string }{{"import", "import \"a\"\n", "'import'"}, {"empty", "", "'EOF'"}} {
			t.Run(set+" "+c.name, func(t *testing.T) {
				want := "Error: " + msg + c.found + "\nThe command is terminated due to an error: " + msg + c.found + "\n"
				tr := newTree(t, map[string]string{"x.go": c.src, ".vxfmt.yml": "enable: [" + set + "]\n"})
				if _, errOut, err := tr.run("", "-l", "x.go"); !errors.Is(err, app.ErrFatal) || errOut != want {
					t.Fatalf("stderr=%q err=%v, want %q and ErrFatal", errOut, err, want)
				}
				peer, err := exec.LookPath("golangci-lint")
				if err != nil {
					return
				}
				cfg := "version: \"2\"\nformatters:\n  enable: [" + strings.ReplaceAll(set, ",", ", ") + "]\n"
				if err := os.WriteFile(".golangci.yml", []byte(cfg), 0o600); err != nil {
					t.Fatal(err)
				}
				cmd := exec.Command(peer, "fmt", "x.go")
				var stderr strings.Builder
				cmd.Stderr = &stderr
				var exit *exec.ExitError
				if err := cmd.Run(); !errors.As(err, &exit) || exit.ExitCode() != 3 || stderr.String() != want {
					t.Fatalf("golangci-lint fmt: stderr=%q err=%v, recorded golden %q is stale", stderr.String(), err, want)
				}
			})
		}
	}
}

func TestEnableFlagWithoutConfigKeepsGofmtExit(t *testing.T) {
	tr := newTree(t, map[string]string{"x.go": "package A\nfunc {\n"})
	if _, errOut, err := tr.run("", "-enable", "gofmt", "x.go"); !errors.Is(err, app.ErrFailed) || !strings.Contains(errOut, "expected 'IDENT'") {
		t.Fatalf("stderr=%q err=%v, want gofmt's failure", errOut, err)
	}
}

func TestNoPackageClauseKeepsListingLaterFiles(t *testing.T) {
	tr := newTree(t, map[string]string{"a.go": "import \"a\"\n", "b.go": "package b\nfunc  f(){}\n", ".vxfmt.yml": "enable: [gofmt]\n"})
	out, errOut, err := tr.run("", "-l", ".")
	if !errors.Is(err, app.ErrFatal) || out != "b.go\n" || !strings.Contains(errOut, "Error: failed to process files") {
		t.Fatalf("out=%q stderr=%q err=%v, want b.go listed and ErrFatal", out, errOut, err)
	}
}

func TestNoPackageClausePrintsOnlyTheFirstPair(t *testing.T) {
	tr := newTree(t, map[string]string{"d.go": "import \"a\"\n", "e.go": "", "f.go": "package f\nfunc  f(){}\n", ".vxfmt.yml": "enable: [gofmt]\n"})
	out, errOut, err := tr.run("", "-l", ".")
	if !errors.Is(err, app.ErrFatal) || out != "f.go\n" || strings.Count(errOut, "Error: ") != 1 || !strings.Contains(errOut, "d.go:1:1") || strings.Contains(errOut, "e.go") {
		t.Fatalf("out=%q stderr=%q err=%v, want one pair for d.go, f.go listed and ErrFatal", out, errOut, err)
	}
}

func TestGolinesFailureOnValidGoWarnsLikeGolangciLintFmt(t *testing.T) {
	const src = "package fx\n\nvar x = `a\n//golines:shorten:6`\n"
	const warn = "level=warning msg=\"(golines) formatting file x.go: error formatting source: 3:9: raw string literal not terminated\"\n"
	for _, args := range [][]string{{"-d", "x.go"}, {"-l", "x.go"}, {"-w", "x.go"}} {
		tr := newTree(t, map[string]string{"x.go": src, ".golangci.yml": "version: \"2\"\nformatters:\n  enable: [golines]\n"})
		out, errOut, err := tr.run("", args...)
		if err != nil || out != "" || errOut != warn || tr.read("x.go") != src {
			t.Fatalf("%v: out=%q stderr=%q err=%v, want golangci-lint fmt's warning %q, exit 0 and the file untouched", args, out, errOut, err, warn)
		}
	}
}
