package app_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	fmtapp "github.com/versatile-sh/vxc/fmt/app"
	"github.com/versatile-sh/vxc/kit/port"
	"github.com/versatile-sh/vxc/lint/app"
	"github.com/versatile-sh/vxc/lint/app/typedhost"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

func fixTool() app.Tool {
	return app.Tool{
		Host:       typedhost.Host{},
		Format:     fmtapp.Check,
		Reproduced: fmtapp.Reproduced,
		FormatFix: func(root, config string, names []string, generated string, diffOnly bool) ([]string, []byte, error) {
			res, err := fmtapp.FormatFix(root, config, names, generated, diffOnly)
			return res.Changed, res.Diff, err
		},
		FormatFixFiles: func(root, config string, names, files []string, generated string, diffOnly bool) ([]string, []byte, error) {
			res, err := fmtapp.FormatFixFiles(root, config, names, files, generated, diffOnly)
			return res.Changed, res.Diff, err
		},
	}
}

func TestFixFlagsValidation(t *testing.T) {
	dir := module(t)
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"diff without fix", []string{"-diff", dir}, "-diff requires -fix"},
		{"max-passes zero", []string{"-fix", "-max-passes", "0", dir}, "-max-passes must be between 1 and 10"},
		{"max-passes too high", []string{"-fix", "-max-passes", "11", dir}, "-max-passes must be between 1 and 10"},
		{"max-passes negative", []string{"-fix", "-max-passes", "-1", dir}, "-max-passes must be between 1 and 10"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			err := app.Tool{}.Lint(tc.args, &out, &errOut)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Lint(%v) = %v, want substring %q", tc.args, err, tc.want)
			}
		})
	}
}

func TestFixReadOnlyWithoutFlagEvenWithIssuesFixConfig(t *testing.T) {
	dir := t.TempDir()
	src := "package m\n\nfunc F(x interface{}) interface{} { return x }\n"
	write(t, dir, map[string]string{
		"go.mod":        "module example.com/m\n\ngo 1.24\n",
		"a.go":          src,
		".golangci.yml": "version: \"2\"\nlinters:\n  default: none\n  enable: [modernize]\nissues:\n  fix: true\n",
	})
	t.Chdir(dir)
	var out, errOut bytes.Buffer
	err := fixTool().Lint([]string{"-no-cache", "-delegate=false", "-config", ".golangci.yml", "./..."}, &out, &errOut)
	if !errors.Is(err, app.ErrFindings) {
		t.Fatalf("err = %v, want ErrFindings; stderr: %s", err, errOut.String())
	}
	got, rerr := os.ReadFile(filepath.Join(dir, "a.go"))
	if rerr != nil {
		t.Fatal(rerr)
	}
	if string(got) != src {
		t.Fatalf("file modified without -fix:\ngot:\n%s", got)
	}
	if !strings.Contains(errOut.String(), "issues.fix is not applied") {
		t.Fatalf("stderr missing issues.fix note: %s", errOut.String())
	}
}

func TestFixDiffPrintsUnifiedDiffAndLeavesDiskUntouched(t *testing.T) {
	dir := t.TempDir()
	src := "package m\n\nfunc F(x interface{}) interface{} { return x }\n"
	write(t, dir, map[string]string{
		"go.mod":      "module example.com/m\n\ngo 1.24\n",
		"a.go":        src,
		".vxlint.yml": "rules: {}\n",
	})
	t.Chdir(dir)
	var out, errOut bytes.Buffer
	code := fixTool().Main("vxlint", []string{"-no-cache", "-rules", "none", "-typed", "modernize", "-fix", "-diff", "./..."}, &out, &errOut)
	if code != 1 {
		t.Fatalf("code = %d, want 1; out=%q err=%q", code, out.String(), errOut.String())
	}
	if !strings.Contains(out.String(), "-func F(x interface{}) interface{}") || !strings.Contains(out.String(), "+func F(x any) any") {
		t.Fatalf("unexpected diff:\n%s", out.String())
	}
	got, err := os.ReadFile(filepath.Join(dir, "a.go"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != src {
		t.Fatalf("-fix -diff modified file:\n%s", got)
	}
}

func TestFixAppliesModernizeAndCleansUnusedImports(t *testing.T) {
	dir := t.TempDir()
	src := "package m\n\nimport \"fmt\"\n\nfunc Addr(host, port string) string {\n\treturn fmt.Sprintf(\"%s:%s\", host, port)\n}\n\nfunc Identity(x interface{}) interface{} { return x }\n"
	write(t, dir, map[string]string{
		"go.mod":      "module example.com/m\n\ngo 1.24\n",
		"a.go":        src,
		".vxlint.yml": "rules: {}\n",
	})
	t.Chdir(dir)
	var out, errOut bytes.Buffer
	code := fixTool().Main("vxlint", []string{"-no-cache", "-rules", "none", "-typed", "modernize", "-fix", "./..."}, &out, &errOut)
	if code != 0 {
		t.Fatalf("code = %d, want 0; out=%q err=%q", code, out.String(), errOut.String())
	}
	got, err := os.ReadFile(filepath.Join(dir, "a.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "func Identity(x any) any") {
		t.Fatalf("modernize fix not applied:\n%s", got)
	}
}

func TestFixAppliesHostportAndRemovesUnusedFmtImport(t *testing.T) {
	dir := t.TempDir()
	src := "package m\n\nimport (\n\t\"fmt\"\n\t\"net\"\n)\n\nfunc Dial(host, port string) (net.Conn, error) {\n\treturn net.Dial(\"tcp\", fmt.Sprintf(\"%s:%s\", host, port))\n}\n"
	write(t, dir, map[string]string{
		"go.mod":      "module example.com/m\n\ngo 1.24\n",
		"a.go":        src,
		".vxlint.yml": "rules: {}\n",
	})
	t.Chdir(dir)
	var out, errOut bytes.Buffer
	code := fixTool().Main("vxlint", []string{"-no-cache", "-rules", "none", "-typed", "hostport", "-fix", "./..."}, &out, &errOut)
	if code != 0 {
		t.Fatalf("code = %d, want 0; out=%q err=%q", code, out.String(), errOut.String())
	}
	got, err := os.ReadFile(filepath.Join(dir, "a.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "net.JoinHostPort(host, port)") {
		t.Fatalf("hostport fix not applied:\n%s", got)
	}
	if strings.Contains(string(got), "\"fmt\"") {
		t.Fatalf("unused fmt import not removed:\n%s", got)
	}
}

func TestFixRespectsNolintAndGeneratedFiles(t *testing.T) {
	dir := t.TempDir()
	nolintSrc := "package m\n\nfunc Suppressed(x interface{}) interface{} { return x } //nolint:modernize\n"
	genSrc := "// Code generated by gen; DO NOT EDIT.\n\npackage m\n\nfunc Gen(x interface{}) interface{} { return x }\n"
	write(t, dir, map[string]string{
		"go.mod":        "module example.com/m\n\ngo 1.24\n",
		"suppressed.go": nolintSrc,
		"gen.go":        genSrc,
		".golangci.yml": "version: \"2\"\nlinters:\n  default: none\n  enable: [modernize]\n",
	})
	t.Chdir(dir)
	var out, errOut bytes.Buffer
	code := fixTool().Main("vxlint", []string{"-no-cache", "-delegate=false", "-config", ".golangci.yml", "-fix", "./..."}, &out, &errOut)
	if code != 0 {
		t.Fatalf("code = %d, want 0; out=%q err=%q", code, out.String(), errOut.String())
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "suppressed.go")); string(got) != nolintSrc {
		t.Fatalf("nolint file was modified:\n%s", got)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "gen.go")); string(got) != genSrc {
		t.Fatalf("generated file was modified:\n%s", got)
	}
}

func TestFixNotDroppedByUniqByLineWithUnfixableSyntaxFinding(t *testing.T) {
	dir := t.TempDir()
	src := "// Package m is a fixture.\npackage m\n\nfunc Exported(x interface{}) interface{} { return x }\n"
	write(t, dir, map[string]string{
		"go.mod":      "module example.com/m\n\ngo 1.24\n",
		"a.go":        src,
		".vxlint.yml": "rules: {}\n",
	})
	t.Chdir(dir)
	var out, errOut bytes.Buffer
	code := fixTool().Main("vxlint", []string{"-no-cache", "-rules", "doc-comment", "-typed", "modernize", "-fix", "./..."}, &out, &errOut)
	if code != 1 {
		t.Fatalf("code = %d, want 1 (unfixable doc-comment remains); out=%q err=%q", code, out.String(), errOut.String())
	}
	got, err := os.ReadFile(filepath.Join(dir, "a.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "func Exported(x any) any") {
		t.Fatalf("fixable typed finding was dropped by UniqByLine:\n%s", got)
	}
	if !strings.Contains(out.String(), "exported Exported has no doc comment") {
		t.Fatalf("expected remaining doc-comment finding, got:\n%s", out.String())
	}
}

func TestFixRunsConfiguredFormatters(t *testing.T) {
	dir := t.TempDir()
	src := "package m\n\nfunc F()  {}\n"
	write(t, dir, map[string]string{
		"go.mod":        "module example.com/m\n\ngo 1.24\n",
		"a.go":          src,
		".golangci.yml": "version: \"2\"\nlinters:\n  default: none\nformatters:\n  enable: [gofmt]\n",
	})
	t.Chdir(dir)
	var out, errOut bytes.Buffer
	code := fixTool().Main("vxlint", []string{"-no-cache", "-delegate=false", "-config", ".golangci.yml", "-fix", "./..."}, &out, &errOut)
	if code != 0 {
		t.Fatalf("code = %d, want 0; out=%q err=%q", code, out.String(), errOut.String())
	}
	got, err := os.ReadFile(filepath.Join(dir, "a.go"))
	if err != nil {
		t.Fatal(err)
	}
	want := "package m\n\nfunc F() {}\n"
	if string(got) != want {
		t.Fatalf("formatted file:\ngot:\n%s\nwant:\n%s", got, want)
	}
}

type stubFixHost struct {
	run func(req typedapi.Request) (typedapi.Outcome, error)
}

func (s stubFixHost) Run(_ context.Context, req typedapi.Request) (typedapi.Outcome, error) {
	return s.run(req)
}

func (s stubFixHost) Serve(string, time.Duration) error { return nil }

func TestFixMultiPassResolvesConflictingFixes(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.go")
	write(t, dir, map[string]string{
		"go.mod":      "module example.com/m\n\ngo 1.24\n",
		"a.go":        "package m\n\nvar x = 1\n",
		".vxlint.yml": "rules: {}\n",
	})
	t.Chdir(dir)

	calls := 0
	host := stubFixHost{run: func(req typedapi.Request) (typedapi.Outcome, error) {
		calls++
		data, err := os.ReadFile(path)
		if err != nil {
			return typedapi.Outcome{}, err
		}
		h := sha256.Sum256(data)
		hashes := map[string][32]byte{path: h}
		switch {
		case bytes.Contains(data, []byte("var x = 1")):
			idx := bytes.Index(data, []byte("1"))
			return typedapi.Outcome{
				Findings: []port.Finding{
					{Pos: token.Position{Filename: path, Line: 3, Column: 9}, Rule: "modernize", Message: "a-first"},
					{Pos: token.Position{Filename: path, Line: 3, Column: 9}, Rule: "modernize", Message: "b-conflict"},
				},
				Fixes: []port.FindingFix{
					{Finding: 0, Fixes: []port.SuggestedFix{{Message: "1->2", Edits: []port.TextEdit{{File: path, Start: idx, End: idx + 1, NewText: []byte("2")}}}}},
					{Finding: 1, Fixes: []port.SuggestedFix{{Message: "1->3", Edits: []port.TextEdit{{File: path, Start: idx, End: idx + 1, NewText: []byte("3")}}}}},
				},
				FileHashes: hashes,
			}, nil
		case bytes.Contains(data, []byte("var x = 2")):
			idx := bytes.Index(data, []byte("2"))
			return typedapi.Outcome{
				Findings: []port.Finding{
					{Pos: token.Position{Filename: path, Line: 3, Column: 9}, Rule: "modernize", Message: "second"},
				},
				Fixes: []port.FindingFix{
					{Finding: 0, Fixes: []port.SuggestedFix{{Message: "2->3", Edits: []port.TextEdit{{File: path, Start: idx, End: idx + 1, NewText: []byte("3")}}}}},
				},
				FileHashes: hashes,
			}, nil
		default:
			return typedapi.Outcome{FileHashes: hashes}, nil
		}
	}}

	var out, errOut bytes.Buffer
	code := app.Tool{Host: host}.Main("vxlint", []string{"-no-cache", "-rules", "none", "-typed", "modernize", "-fix", "./..."}, &out, &errOut)
	if code != 0 {
		t.Fatalf("code = %d, want 0; out=%q err=%q", code, out.String(), errOut.String())
	}
	got, _ := os.ReadFile(path)
	if !strings.Contains(string(got), "var x = 3") {
		t.Fatalf("expected multi-pass convergence to var x = 3, got:\n%s", got)
	}
	if calls < 3 {
		t.Fatalf("expected at least 3 passes to converge, got %d", calls)
	}
}

func TestFixStopsOnOscillationCycle(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.go")
	write(t, dir, map[string]string{
		"go.mod":      "module example.com/m\n\ngo 1.24\n",
		"a.go":        "package m\n\nvar x = 1\n",
		".vxlint.yml": "rules: {}\n",
	})
	t.Chdir(dir)

	calls := 0
	host := stubFixHost{run: func(req typedapi.Request) (typedapi.Outcome, error) {
		calls++
		data, err := os.ReadFile(path)
		if err != nil {
			return typedapi.Outcome{}, err
		}
		h := sha256.Sum256(data)
		hashes := map[string][32]byte{path: h}
		if idx := bytes.Index(data, []byte("1")); idx >= 0 {
			return typedapi.Outcome{
				Findings: []port.Finding{{Pos: token.Position{Filename: path, Line: 3, Column: 9}, Rule: "modernize", Message: "flip"}},
				Fixes: []port.FindingFix{{
					Finding: 0,
					Fixes:   []port.SuggestedFix{{Message: "1->2", Edits: []port.TextEdit{{File: path, Start: idx, End: idx + 1, NewText: []byte("2")}}}},
				}},
				FileHashes: hashes,
			}, nil
		}
		idx := bytes.Index(data, []byte("2"))
		return typedapi.Outcome{
			Findings: []port.Finding{{Pos: token.Position{Filename: path, Line: 3, Column: 9}, Rule: "modernize", Message: "flop"}},
			Fixes: []port.FindingFix{{
				Finding: 0,
				Fixes:   []port.SuggestedFix{{Message: "2->1", Edits: []port.TextEdit{{File: path, Start: idx, End: idx + 1, NewText: []byte("1")}}}},
			}},
			FileHashes: hashes,
		}, nil
	}}

	var out, errOut bytes.Buffer
	_ = app.Tool{Host: host}.Main("vxlint", []string{"-no-cache", "-rules", "none", "-typed", "modernize", "-fix", "-max-passes", "10", "./..."}, &out, &errOut)
	if !strings.Contains(errOut.String(), "fix cycle detected") {
		t.Fatalf("expected cycle warning in stderr, got:\n%s", errOut.String())
	}
	if calls > 4 {
		t.Fatalf("cycle detector should stop early instead of running all 10 passes; calls=%d", calls)
	}
}

func TestFixWarmCleanWithFormattersRunsSinglePassAndFormatsZeroFiles(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"go.mod":        "module example.com/m\n\ngo 1.24\n",
		"a.go":          "package m\n\nfunc F(x any) any { return x }\n",
		".golangci.yml": "version: \"2\"\nlinters:\n  default: none\n  enable: [modernize]\nformatters:\n  enable: [gofmt, gofumpt]\n",
	})
	t.Chdir(dir)

	var mu sync.Mutex
	hostCalls := 0
	fmtCheckCalls := 0
	fmtFixCalls := 0

	tool := app.Tool{
		Host: stubFixHost{run: func(req typedapi.Request) (typedapi.Outcome, error) {
			mu.Lock()
			hostCalls++
			mu.Unlock()
			return typedhost.Host{}.Run(context.Background(), req)
		}},
		Format: func(root, config, name, generated string) ([]port.Finding, error) {
			mu.Lock()
			fmtCheckCalls++
			mu.Unlock()
			return fmtapp.Check(root, config, name, generated)
		},
		Reproduced: fmtapp.Reproduced,
		FormatFixFiles: func(root, config string, names, files []string, generated string, diffOnly bool) ([]string, []byte, error) {
			mu.Lock()
			fmtFixCalls++
			mu.Unlock()
			res, err := fmtapp.FormatFixFiles(root, config, names, files, generated, diffOnly)
			return res.Changed, res.Diff, err
		},
	}

	var out, errOut bytes.Buffer
	code := tool.Main("vxlint", []string{"-no-cache", "-delegate=false", "-config", ".golangci.yml", "-fix", "./..."}, &out, &errOut)
	if code != 0 {
		t.Fatalf("code = %d, want 0; out=%q err=%q", code, out.String(), errOut.String())
	}
	if fmtFixCalls != 0 {
		t.Fatalf("FormatFixFiles called %d times on warm-clean repo, want 0", fmtFixCalls)
	}
	if hostCalls != 1 {
		t.Fatalf("Host.Run called %d times on warm-clean repo, want 1 (no redundant final pass)", hostCalls)
	}
	if fmtCheckCalls != 2 {
		t.Fatalf("Format called %d times on warm-clean repo, want 2 (1 pass x 2 formatters)", fmtCheckCalls)
	}
}

func TestFixFormatsOnlyFlaggedAndChangedFiles(t *testing.T) {
	dir := t.TempDir()
	cleanSrc := "package m\n\nfunc Clean() int { return 1 }\n"
	lintedSrc := "package m\n\nconst mode = 0755\n\nfunc Linted(x interface{}) any { return x }\n"
	fmtOnlySrc := "package m\n\nfunc FmtOnly()  {}\n"
	write(t, dir, map[string]string{
		"go.mod":        "module example.com/m\n\ngo 1.24\n",
		"clean.go":      cleanSrc,
		"linted.go":     lintedSrc,
		"fmtonly.go":    fmtOnlySrc,
		".golangci.yml": "version: \"2\"\nlinters:\n  default: none\n  enable: [modernize]\nformatters:\n  enable: [gofmt, gofumpt]\n",
	})
	t.Chdir(dir)

	var mu sync.Mutex
	hostCalls := 0
	var recorded [][]string

	tool := app.Tool{
		Host: stubFixHost{run: func(req typedapi.Request) (typedapi.Outcome, error) {
			mu.Lock()
			hostCalls++
			mu.Unlock()
			return typedhost.Host{}.Run(context.Background(), req)
		}},
		Format:     fmtapp.Check,
		Reproduced: fmtapp.Reproduced,
		FormatFixFiles: func(root, config string, names, files []string, generated string, diffOnly bool) ([]string, []byte, error) {
			mu.Lock()
			recorded = append(recorded, slices.Clone(files))
			mu.Unlock()
			res, err := fmtapp.FormatFixFiles(root, config, names, files, generated, diffOnly)
			return res.Changed, res.Diff, err
		},
	}

	var out, errOut bytes.Buffer
	code := tool.Main("vxlint", []string{"-no-cache", "-delegate=false", "-config", ".golangci.yml", "-fix", "./..."}, &out, &errOut)
	if code != 0 {
		t.Fatalf("code = %d, want 0; out=%q err=%q", code, out.String(), errOut.String())
	}
	if len(recorded) != 1 {
		t.Fatalf("FormatFixFiles called %d times, want 1; recorded=%v", len(recorded), recorded)
	}
	var gotBases []string
	for _, p := range recorded[0] {
		gotBases = append(gotBases, filepath.Base(p))
	}
	slices.Sort(gotBases)
	if !slices.Equal(gotBases, []string{"fmtonly.go", "linted.go"}) {
		t.Fatalf("targeted files = %v, want [fmtonly.go linted.go] (clean.go must not be formatted)", gotBases)
	}
	if hostCalls != 2 {
		t.Fatalf("Host.Run called %d times, want 2 (fix pass + clean convergence pass, no redundant 3rd pass)", hostCalls)
	}
	gotLinted, _ := os.ReadFile(filepath.Join(dir, "linted.go"))
	if !strings.Contains(string(gotLinted), "0o755") || !strings.Contains(string(gotLinted), "func Linted(x any) any") {
		t.Fatalf("linted.go not fully fixed+formatted:\n%s", gotLinted)
	}
	gotFmtOnly, _ := os.ReadFile(filepath.Join(dir, "fmtonly.go"))
	if string(gotFmtOnly) != "package m\n\nfunc FmtOnly() {}\n" {
		t.Fatalf("fmtonly.go not formatted:\n%s", gotFmtOnly)
	}
}

func TestFixDiffWithFormattersFormatsOnlyFlaggedFilesInMemory(t *testing.T) {
	dir := t.TempDir()
	cleanSrc := "package m\n\nfunc Clean() int { return 1 }\n"
	lintedSrc := "package m\n\nfunc Linted(x interface{}) any { return x }\n"
	fmtOnlySrc := "package m\n\nfunc FmtOnly()  {}\n"
	write(t, dir, map[string]string{
		"go.mod":        "module example.com/m\n\ngo 1.24\n",
		"clean.go":      cleanSrc,
		"linted.go":     lintedSrc,
		"fmtonly.go":    fmtOnlySrc,
		".golangci.yml": "version: \"2\"\nlinters:\n  default: none\n  enable: [modernize]\nformatters:\n  enable: [gofmt]\n",
	})
	t.Chdir(dir)

	var recorded [][]string
	tool := fixTool()
	orig := tool.FormatFixFiles
	tool.FormatFixFiles = func(root, config string, names, files []string, generated string, diffOnly bool) ([]string, []byte, error) {
		recorded = append(recorded, slices.Clone(files))
		return orig(root, config, names, files, generated, diffOnly)
	}

	var out, errOut bytes.Buffer
	code := tool.Main("vxlint", []string{"-no-cache", "-delegate=false", "-config", ".golangci.yml", "-fix", "-diff", "./..."}, &out, &errOut)
	if code != 1 {
		t.Fatalf("code = %d, want 1; out=%q err=%q", code, out.String(), errOut.String())
	}
	if len(recorded) != 1 || len(recorded[0]) != 1 || filepath.Base(recorded[0][0]) != "fmtonly.go" {
		t.Fatalf("FormatFixFiles targets = %v, want only [fmtonly.go]", recorded)
	}
	diffText := out.String()
	if !strings.Contains(diffText, "+func Linted(x any) any") || !strings.Contains(diffText, "+func FmtOnly() {}") {
		t.Fatalf("diff missing expected changes:\n%s", diffText)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "linted.go")); string(got) != lintedSrc {
		t.Fatalf("-diff modified linted.go")
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "fmtonly.go")); string(got) != fmtOnlySrc {
		t.Fatalf("-diff modified fmtonly.go")
	}
}

func TestFixRespectsVxcYmlFmtOnLinterChangedFiles(t *testing.T) {
	dir := t.TempDir()
	changedSrc := "package m\n\nconst mode = 0755\n\nfunc changed(x interface{}) any { return x }\n"
	untouchedSrc := "package m\n\nconst other = 0755\n"
	write(t, dir, map[string]string{
		"go.mod":       "module example.com/m\n\ngo 1.24\n",
		"vxc.yml":      "lint:\n  rules: {}\n  typed: [modernize]\nfmt:\n  enable: [gofumpt]\n",
		"changed.go":   changedSrc,
		"untouched.go": untouchedSrc,
	})
	t.Chdir(dir)

	var out, errOut bytes.Buffer
	code := fixTool().Main("vxlint", []string{"-no-cache", "-fix", "./..."}, &out, &errOut)
	if code != 0 {
		t.Fatalf("code = %d, want 0; out=%q err=%q", code, out.String(), errOut.String())
	}
	gotChanged, _ := os.ReadFile(filepath.Join(dir, "changed.go"))
	if !strings.Contains(string(gotChanged), "0o755") || !strings.Contains(string(gotChanged), "func changed(x any) any") {
		t.Fatalf("changed.go should have both modernize and vxc.yml gofumpt applied:\n%s", gotChanged)
	}
	gotUntouched, _ := os.ReadFile(filepath.Join(dir, "untouched.go"))
	if string(gotUntouched) != untouchedSrc {
		t.Fatalf("untouched.go should not have been formatted:\n%s", gotUntouched)
	}
}

func TestSettleTypecheckSkipsGoListOnCleanTypedRun(t *testing.T) {
	t.Setenv("GOFLAGS", "")
	calls := recordedCalls(t, "")
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"go.mod": "module example.com/m\n\ngo 1.24\n",
		"a/a.go": "package a\n\n// Add adds two ints.\nfunc Add(x, y int) int { return x + y }\n",
	})
	t.Chdir(dir)

	var out, errOut bytes.Buffer
	code := (app.Tool{Host: typedhost.Host{}}).Main("vxlint", []string{"-delegate=false", "-cache-dir", t.TempDir(), "-typed", "govet", "./..."}, &out, &errOut)
	if code != 0 {
		t.Fatalf("code = %d, want 0; out=%q err=%q", code, out.String(), errOut.String())
	}
	for _, l := range calls() {
		if strings.HasPrefix(l, "list ") || strings.Contains(l, " list ") {
			t.Errorf("clean typed run without gc-only risk should not shell out to go list, got: %s", l)
		}
	}
}

func TestFixSkipsFormatCheckOnSecondPass(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"go.mod":        "module example.com/m\n\ngo 1.24\n",
		"a.go":          "package m\n\nfunc F(x interface{}) any { return x }\n",
		".golangci.yml": "version: \"2\"\nlinters:\n  default: none\n  enable: [modernize]\nformatters:\n  enable: [gofmt]\n",
	})
	t.Chdir(dir)

	var fmtCheckCalls int
	tool := fixTool()
	origFmt := tool.Format
	tool.Format = func(root, config, name, generated string) ([]port.Finding, error) {
		fmtCheckCalls++
		return origFmt(root, config, name, generated)
	}

	var out, errOut bytes.Buffer
	code := tool.Main("vxlint", []string{"-no-cache", "-delegate=false", "-config", ".golangci.yml", "-fix", "./..."}, &out, &errOut)
	if code != 0 {
		t.Fatalf("code = %d, want 0; out=%q err=%q", code, out.String(), errOut.String())
	}
	if fmtCheckCalls != 1 {
		t.Fatalf("Format check called %d times across 2-pass fix, want 1", fmtCheckCalls)
	}
}

func TestFixScopedPass2MainPackagePreservesUntouchedFindings(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"go.mod":          "module example.com/m\n\ngo 1.24\n",
		"cmd/app/main.go": "package main\n\nimport \"example.com/m/lib\"\n\nfunc run(x interface{}) any { return lib.Use(x) }\n\nfunc main() { _ = run(1) }\n",
		"lib/lib.go":      "// Package lib has untouched findings.\npackage lib\n\nimport \"fmt\"\n\nfunc Use(x any) any {\n\t_ = fmt.Sprintf(\"%d\", \"not-an-int\")\n\treturn x\n}\n",
		".vxlint.yml":     "rules: {}\n",
	})
	t.Chdir(dir)

	var mu sync.Mutex
	var patterns [][]string
	tool := app.Tool{
		Host: stubFixHost{run: func(req typedapi.Request) (typedapi.Outcome, error) {
			mu.Lock()
			patterns = append(patterns, slices.Clone(req.Patterns))
			mu.Unlock()
			return typedhost.Host{}.Run(context.Background(), req)
		}},
	}

	var out, errOut bytes.Buffer
	code := tool.Main("vxlint", []string{"-no-cache", "-rules", "doc-comment", "-typed", "modernize,printf", "-fix", "./..."}, &out, &errOut)
	if code != 1 {
		t.Fatalf("code = %d, want 1 (untouched lib findings remain); out=%q err=%q", code, out.String(), errOut.String())
	}
	if len(patterns) != 2 {
		t.Fatalf("Host.Run called %d times, want 2; patterns=%v", len(patterns), patterns)
	}
	if len(patterns[0]) != 0 {
		t.Fatalf("pass 1 patterns = %v, want empty (full repo)", patterns[0])
	}
	if !slices.Equal(patterns[1], []string{"./cmd/app"}) {
		t.Fatalf("pass 2 patterns = %v, want [./cmd/app]", patterns[1])
	}
	gotMain, err := os.ReadFile(filepath.Join(dir, "cmd/app/main.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(gotMain), "func run(x any) any") {
		t.Fatalf("cmd/app/main.go not fixed:\n%s", gotMain)
	}
	outStr := out.String()
	if !strings.Contains(outStr, "exported Use has no doc comment") {
		t.Fatalf("missing carried-over syntax finding from untouched lib:\n%s", outStr)
	}
	if !strings.Contains(outStr, "fmt.Sprintf format %d") {
		t.Fatalf("missing carried-over typed finding from untouched lib:\n%s", outStr)
	}
	if strings.Contains(outStr, "cmd/app/main.go") {
		t.Fatalf("fixed finding on cmd/app/main.go should not remain:\n%s", outStr)
	}
}

func TestFixNonMainPackageFallsBackToFullPass2(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"go.mod":          "module example.com/m\n\ngo 1.24\n",
		"lib/lib.go":      "package lib\n\nfunc Identity(x interface{}) any { return x }\n",
		"cmd/app/main.go": "package main\n\nimport \"example.com/m/lib\"\n\nfunc main() { _ = lib.Identity(1) }\n",
		".vxlint.yml":     "rules: {}\n",
	})
	t.Chdir(dir)

	var mu sync.Mutex
	var patterns [][]string
	tool := app.Tool{
		Host: stubFixHost{run: func(req typedapi.Request) (typedapi.Outcome, error) {
			mu.Lock()
			patterns = append(patterns, slices.Clone(req.Patterns))
			mu.Unlock()
			return typedhost.Host{}.Run(context.Background(), req)
		}},
	}

	var out, errOut bytes.Buffer
	code := tool.Main("vxlint", []string{"-no-cache", "-rules", "none", "-typed", "modernize", "-fix", "./..."}, &out, &errOut)
	if code != 0 {
		t.Fatalf("code = %d, want 0; out=%q err=%q", code, out.String(), errOut.String())
	}
	if len(patterns) != 2 {
		t.Fatalf("Host.Run called %d times, want 2; patterns=%v", len(patterns), patterns)
	}
	if len(patterns[0]) != 0 || len(patterns[1]) != 0 {
		t.Fatalf("non-main package edit must fall back to full pass 2; patterns=%v", patterns)
	}
	gotLib, err := os.ReadFile(filepath.Join(dir, "lib/lib.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(gotLib), "func Identity(x any) any") {
		t.Fatalf("lib/lib.go not fixed:\n%s", gotLib)
	}
}

func TestFixScopedMultiPassMainPackageConverges(t *testing.T) {
	dir := t.TempDir()
	mainPath := filepath.Join(dir, "cmd/app/main.go")
	libPath := filepath.Join(dir, "lib/lib.go")
	write(t, dir, map[string]string{
		"go.mod":          "module example.com/m\n\ngo 1.24\n",
		"cmd/app/main.go": "package main\n\nvar x = 1\n\nfunc main() { _ = x }\n",
		"lib/lib.go":      "// Package lib is untouched.\npackage lib\n\nfunc Exported() {}\n\nfunc helper() {}\n",
		".vxlint.yml":     "rules: {}\n",
	})
	t.Chdir(dir)

	var mu sync.Mutex
	var patterns [][]string
	host := stubFixHost{run: func(req typedapi.Request) (typedapi.Outcome, error) {
		mu.Lock()
		patterns = append(patterns, slices.Clone(req.Patterns))
		mu.Unlock()

		data, err := os.ReadFile(mainPath)
		if err != nil {
			return typedapi.Outcome{}, err
		}
		h := sha256.Sum256(data)
		hashes := map[string][32]byte{mainPath: h}
		var findings []port.Finding
		var fixes []port.FindingFix
		if len(req.Patterns) == 0 {
			findings = append(findings, port.Finding{
				Pos:     token.Position{Filename: libPath, Line: 6, Column: 1},
				Rule:    "modernize",
				Message: "untouched typed issue",
			})
		}
		switch {
		case bytes.Contains(data, []byte("var x = 1")):
			idx := bytes.Index(data, []byte("1"))
			findings = append(findings, port.Finding{Pos: token.Position{Filename: mainPath, Line: 3, Column: 9}, Rule: "modernize", Message: "pass1"})
			fixes = append(fixes, port.FindingFix{
				Finding: len(findings) - 1,
				Fixes:   []port.SuggestedFix{{Message: "1->2", Edits: []port.TextEdit{{File: mainPath, Start: idx, End: idx + 1, NewText: []byte("2")}}}},
			})
		case bytes.Contains(data, []byte("var x = 2")):
			idx := bytes.Index(data, []byte("2"))
			findings = append(findings, port.Finding{Pos: token.Position{Filename: mainPath, Line: 3, Column: 9}, Rule: "modernize", Message: "pass2"})
			fixes = append(fixes, port.FindingFix{
				Finding: len(findings) - 1,
				Fixes:   []port.SuggestedFix{{Message: "2->3", Edits: []port.TextEdit{{File: mainPath, Start: idx, End: idx + 1, NewText: []byte("3")}}}},
			})
		}
		return typedapi.Outcome{Findings: findings, Fixes: fixes, FileHashes: hashes}, nil
	}}

	var out, errOut bytes.Buffer
	code := app.Tool{Host: host}.Main("vxlint", []string{"-no-cache", "-rules", "doc-comment", "-typed", "modernize", "-fix", "./..."}, &out, &errOut)
	if code != 1 {
		t.Fatalf("code = %d, want 1 (untouched lib findings remain); out=%q err=%q", code, out.String(), errOut.String())
	}
	if len(patterns) != 3 {
		t.Fatalf("Host.Run called %d times, want 3; patterns=%v", len(patterns), patterns)
	}
	if len(patterns[0]) != 0 || !slices.Equal(patterns[1], []string{"./cmd/app"}) || !slices.Equal(patterns[2], []string{"./cmd/app"}) {
		t.Fatalf("patterns across 3 passes = %v, want [[] [./cmd/app] [./cmd/app]]", patterns)
	}
	gotMain, _ := os.ReadFile(mainPath)
	if !strings.Contains(string(gotMain), "var x = 3") {
		t.Fatalf("expected convergence to var x = 3, got:\n%s", gotMain)
	}
	outStr := out.String()
	if !strings.Contains(outStr, "exported Exported has no doc comment") {
		t.Fatalf("missing carried-over syntax finding on lib/lib.go:\n%s", outStr)
	}
	if !strings.Contains(outStr, "untouched typed issue") {
		t.Fatalf("missing carried-over typed finding on lib/lib.go:\n%s", outStr)
	}
	if strings.Contains(outStr, "cmd/app/main.go") {
		t.Fatalf("fixed findings on cmd/app/main.go should not remain:\n%s", outStr)
	}
}

func TestFixScopedPassRetainsSyntaxCacheForUntouchedFiles(t *testing.T) {
	dir := t.TempDir()
	cacheDir := t.TempDir()
	mainPath := filepath.Join(dir, "cmd/app/main.go")
	files := map[string]string{
		"go.mod":          "module example.com/retain\n\ngo 1.24\n",
		"cmd/app/main.go": "package main\n\nvar x = 1\n\nfunc main() { _ = x }\n",
		".vxlint.yml":     "rules: {}\n",
	}
	for _, name := range []string{"a.go", "b.go", "c.go", "d.go", "e.go"} {
		files["lib/"+name] = "package lib\n\n// Fn" + strings.ToUpper(name[:1]) + " does nothing.\nfunc Fn" + strings.ToUpper(name[:1]) + "() {}\n"
	}
	write(t, dir, files)
	t.Chdir(dir)

	host := stubFixHost{run: func(req typedapi.Request) (typedapi.Outcome, error) {
		data, err := os.ReadFile(mainPath)
		if err != nil {
			return typedapi.Outcome{}, err
		}
		if bytes.Contains(data, []byte("var x = 1")) {
			idx := bytes.Index(data, []byte("1"))
			return typedapi.Outcome{
				Findings: []port.Finding{{
					Pos:     token.Position{Filename: mainPath, Line: 3, Column: 9},
					Rule:    "modernize",
					Message: "replace 1 with 2",
				}},
				Fixes: []port.FindingFix{{
					Finding: 0,
					Fixes: []port.SuggestedFix{{
						Message: "1->2",
						Edits:   []port.TextEdit{{File: mainPath, Start: idx, End: idx + 1, NewText: []byte("2")}},
					}},
				}},
				FileHashes: map[string][32]byte{mainPath: sha256.Sum256(data)},
			}, nil
		}
		return typedapi.Outcome{}, nil
	}}

	var out, errOut bytes.Buffer
	code := app.Tool{Host: host}.Main("vxlint", []string{"-cache-dir", cacheDir, "-rules", "doc-comment", "-typed", "modernize", "-fix", "./..."}, &out, &errOut)
	if code != 0 {
		t.Fatalf("first -fix run code=%d, want 0; out=%q err=%q", code, out.String(), errOut.String())
	}

	write(t, dir, map[string]string{
		"cmd/app/main.go": "package main\n\nvar x = 3\n\nfunc main() { _ = x }\n",
	})

	out.Reset()
	errOut.Reset()
	code = app.Tool{Host: host}.Main("vxlint", []string{"-cache-dir", cacheDir, "-rules", "doc-comment", "-typed", "none", "./..."}, &out, &errOut)
	if code != 0 {
		t.Fatalf("second run code=%d, want 0; out=%q err=%q", code, out.String(), errOut.String())
	}
	summary := errOut.String()
	if !strings.Contains(summary, "files=6 ") || !strings.Contains(summary, "cached=5\n") {
		t.Fatalf("expected 5 of 6 files cached after 1-file edit, got stderr:\n%s", summary)
	}
}

func TestFixCommentOnlyConvergesInSingleTypedPass(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"go.mod": "module example.com/m\n\ngo 1.24\n",
		"a.go": strings.Join([]string{
			"// Package m is a fixture.",
			"package m",
			"",
			"import \"fmt\"",
			"",
			"// Run does work",
			"func Run() string {",
			"\treturn fmt.Sprintf(\"%d\", \"bad\")",
			"}",
			"",
			"func Undocumented() {}",
			"",
		}, "\n"),
		"b.go": strings.Join([]string{
			"package m",
			"",
			"import \"fmt\"",
			"",
			"// Other formats a value.",
			"func Other() string {",
			"\treturn fmt.Sprintf(\"%d\", \"still-bad\")",
			"}",
			"",
		}, "\n"),
		".vxlint.yml": "rules: {}\n",
	})
	t.Chdir(dir)

	var mu sync.Mutex
	hostCalls := 0
	tool := app.Tool{
		Host: stubFixHost{run: func(req typedapi.Request) (typedapi.Outcome, error) {
			mu.Lock()
			hostCalls++
			mu.Unlock()
			return typedhost.Host{}.Run(context.Background(), req)
		}},
	}

	var out, errOut bytes.Buffer
	code := tool.Main("vxlint", []string{"-no-cache", "-rules", "doc-comment", "-typed", "godot,printf", "-fix", "./..."}, &out, &errOut)
	if code != 1 {
		t.Fatalf("code = %d, want 1 (untouched findings remain); out=%q err=%q", code, out.String(), errOut.String())
	}
	if hostCalls != 1 {
		t.Fatalf("Host.Run called %d times, want 1 (comment-only fix should skip typed pass 2)", hostCalls)
	}
	gotA, err := os.ReadFile(filepath.Join(dir, "a.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(gotA), "// Run does work.\n") {
		t.Fatalf("godot fix not applied to a.go:\n%s", gotA)
	}
	outStr := out.String()
	if strings.Contains(outStr, "godot") {
		t.Fatalf("fixed godot finding should not remain in output:\n%s", outStr)
	}
	for _, want := range []string{
		"a.go:8:",
		"a.go:11:",
		"exported Undocumented has no doc comment",
		"b.go:7:",
	} {
		if !strings.Contains(outStr, want) {
			t.Fatalf("output missing %q:\n%s", want, outStr)
		}
	}
}

func TestFixMixedCommentAndCodeStillRunsPass2(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"go.mod": "module example.com/m\n\ngo 1.24\n",
		"a.go": strings.Join([]string{
			"package m",
			"",
			"// Sum adds numbers",
			"func Sum() int {",
			"\ttotal := 0",
			"\tfor i := 0; i < 10; i++ {",
			"\t\ttotal += i",
			"\t}",
			"\treturn total",
			"}",
			"",
		}, "\n"),
		".vxlint.yml": "rules: {}\n",
	})
	t.Chdir(dir)

	var mu sync.Mutex
	hostCalls := 0
	tool := app.Tool{
		Host: stubFixHost{run: func(req typedapi.Request) (typedapi.Outcome, error) {
			mu.Lock()
			hostCalls++
			mu.Unlock()
			return typedhost.Host{}.Run(context.Background(), req)
		}},
	}

	var out, errOut bytes.Buffer
	code := tool.Main("vxlint", []string{"-no-cache", "-rules", "none", "-typed", "godot,intrange", "-fix", "./..."}, &out, &errOut)
	if code != 0 {
		t.Fatalf("code = %d, want 0; out=%q err=%q", code, out.String(), errOut.String())
	}
	if hostCalls != 2 {
		t.Fatalf("Host.Run called %d times, want 2 (mixed comment+code edit must run pass 2)", hostCalls)
	}
	gotA, err := os.ReadFile(filepath.Join(dir, "a.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(gotA), "// Sum adds numbers.\n") || !strings.Contains(string(gotA), "for i := range 10") {
		t.Fatalf("expected both godot and intrange fixes to be applied:\n%s", gotA)
	}
}

func TestFixConflictingCommentFixesStillRunsPass2(t *testing.T) {
	const typo = "te" + "h"
	dir := t.TempDir()
	path := filepath.Join(dir, "a.go")
	write(t, dir, map[string]string{
		"go.mod":      "module example.com/m\n\ngo 1.24\n",
		"a.go":        "package m\n\n// " + typo + " " + typo + " comment\nfunc Foo() {}\n",
		".vxlint.yml": "rules: {}\n",
	})
	t.Chdir(dir)

	calls := 0
	host := stubFixHost{run: func(req typedapi.Request) (typedapi.Outcome, error) {
		calls++
		data, err := os.ReadFile(path)
		if err != nil {
			return typedapi.Outcome{}, err
		}
		hashes := map[string][32]byte{path: sha256.Sum256(data)}
		switch {
		case bytes.Contains(data, []byte("// "+typo+" "+typo+" comment")):
			start := bytes.Index(data, []byte(typo+" "+typo))
			return typedapi.Outcome{
				Findings: []port.Finding{
					{Pos: token.Position{Filename: path, Line: 3, Column: 4}, Rule: "misspell", Message: "a-misspell"},
					{Pos: token.Position{Filename: path, Line: 3, Column: 4}, Rule: "dupword", Message: "b-dupword"},
				},
				Fixes: []port.FindingFix{
					{Finding: 0, Fixes: []port.SuggestedFix{{Message: typo + "->the", Edits: []port.TextEdit{{File: path, Start: start, End: start + 7, NewText: []byte("the the")}}}}},
					{Finding: 1, Fixes: []port.SuggestedFix{{Message: "dedupe", Edits: []port.TextEdit{{File: path, Start: start, End: start + 7, NewText: []byte(typo)}}}}},
				},
				FileHashes: hashes,
			}, nil
		case bytes.Contains(data, []byte("// "+typo+" comment")):
			start := bytes.Index(data, []byte(typo))
			return typedapi.Outcome{
				Findings: []port.Finding{
					{Pos: token.Position{Filename: path, Line: 3, Column: 4}, Rule: "misspell", Message: "a-misspell"},
				},
				Fixes: []port.FindingFix{
					{Finding: 0, Fixes: []port.SuggestedFix{{Message: typo + "->the", Edits: []port.TextEdit{{File: path, Start: start, End: start + len(typo), NewText: []byte("the")}}}}},
				},
				FileHashes: hashes,
			}, nil
		case bytes.Contains(data, []byte("// the the comment")):
			start := bytes.Index(data, []byte("the the"))
			return typedapi.Outcome{
				Findings: []port.Finding{
					{Pos: token.Position{Filename: path, Line: 3, Column: 4}, Rule: "dupword", Message: "b-dupword"},
				},
				Fixes: []port.FindingFix{
					{Finding: 0, Fixes: []port.SuggestedFix{{Message: "dedupe", Edits: []port.TextEdit{{File: path, Start: start, End: start + 7, NewText: []byte("the")}}}}},
				},
				FileHashes: hashes,
			}, nil
		default:
			return typedapi.Outcome{FileHashes: hashes}, nil
		}
	}}

	var out, errOut bytes.Buffer
	code := app.Tool{Host: host}.Main("vxlint", []string{"-no-cache", "-rules", "none", "-typed", "misspell,dupword", "-fix", "./..."}, &out, &errOut)
	if code != 0 {
		t.Fatalf("code = %d, want 0; out=%q err=%q", code, out.String(), errOut.String())
	}
	if calls != 2 {
		t.Fatalf("Host.Run called %d times, want 2 (conflict on pass 1 must run pass 2, then converge on comment-only pass 2)", calls)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "// the comment\n") {
		t.Fatalf("expected both conflicting comment fixes to converge, got:\n%s", got)
	}
}

func TestFixCommentOnlyWithGolangciConfigSkipsGoList(t *testing.T) {
	t.Setenv("GOFLAGS", "")
	calls := recordedCalls(t, "")
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"go.mod": "module example.com/m\n\ngo 1.24\n",
		"a.go": strings.Join([]string{
			"package m",
			"",
			"// Run does work",
			"func Run() int { return 1 }",
			"",
		}, "\n"),
		".golangci.yml": "version: \"2\"\nlinters:\n  default: none\n  enable: [godot, gochecknoinits]\n",
	})
	t.Chdir(dir)

	var mu sync.Mutex
	hostCalls := 0
	tool := app.Tool{
		Host: stubFixHost{run: func(req typedapi.Request) (typedapi.Outcome, error) {
			mu.Lock()
			hostCalls++
			mu.Unlock()
			return typedhost.Host{}.Run(context.Background(), req)
		}},
	}

	var out, errOut bytes.Buffer
	code := tool.Main("vxlint", []string{"-delegate=false", "-cache-dir", t.TempDir(), "-config", ".golangci.yml", "-fix", "./..."}, &out, &errOut)
	if code != 0 {
		t.Fatalf("code = %d, want 0; out=%q err=%q", code, out.String(), errOut.String())
	}
	if hostCalls != 1 {
		t.Fatalf("Host.Run called %d times, want 1", hostCalls)
	}
	got, err := os.ReadFile(filepath.Join(dir, "a.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "// Run does work.\n") {
		t.Fatalf("godot fix not applied:\n%s", got)
	}
	for _, l := range calls() {
		if strings.HasPrefix(l, "list ") || strings.Contains(l, " list ") {
			t.Errorf("comment-only fix with .golangci.yml + syntax rules must not shell out to go list, got: %s", l)
		}
	}
}
