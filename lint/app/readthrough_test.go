package app_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestGolangciReadThrough(t *testing.T) {
	cases := []struct {
		name, config, want, warn string
	}{
		{"only its linters run", "version: \"2\"\nlinters:\n  default: none\n  enable: [gochecknoinits]\n", "init.go:3:1:", ""},
		{"nothing mapped runs no rule", "version: \"2\"\nlinters:\n  default: none\nformatters:\n  enable: [swaggo]\n", "", "vxlint: -delegate=false: not run: swaggo"},
		{"a missing linter is named", "version: \"2\"\nlinters:\n  default: none\n  enable: [gochecknoinits]\nformatters:\n  enable: [swaggo]\n", "init.go:3:1:", "vxlint: -delegate=false: not run: swaggo"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := module(t)
			write(t, dir, map[string]string{".golangci.yml": c.config, "init.go": "package m\n\nfunc init() {}\n"})
			out, errOut, err := lintIn(dir, "-delegate=false")
			if failed(err) {
				t.Fatalf("%v: %s", err, errOut)
			}
			if c.want == "" && out != "" || !strings.Contains(out, c.want) {
				t.Fatalf("stdout %q, want %q", out, c.want)
			}
			if strings.Contains(out, "doc-comment") {
				t.Fatalf("a rule the config does not enable ran: %q", out)
			}
			if c.warn != "" && !strings.Contains(errOut, c.warn) {
				t.Fatalf("stderr %q, want %q", errOut, c.warn)
			}
		})
	}
}

func TestGolangciDelegation(t *testing.T) {
	if _, err := exec.LookPath("golangci-lint"); testing.Short() || err != nil {
		t.Skip("golangci-lint is not installed")
	}
	dir := module(t)
	write(t, dir, map[string]string{
		".golangci.yml": "version: \"2\"\nlinters:\n  default: none\n  enable: [gochecknoinits]\nformatters:\n  enable: [swaggo]\n",
		"init.go":       "package m\n\nfunc init() {}\n",
		"api.go":        "package m\n\n// Get godoc\n// @Summary   Get one\n// @Param  id   path  int  true  \"ID\"\n// @Router /x [get]\nfunc Get() {}\n",
	})
	out, errOut, err := lintIn(dir)
	if failed(err) {
		t.Fatalf("%v: %s", err, errOut)
	}
	for _, want := range []string{"init.go:3:1:", "api.go:3:1: File is not properly formatted"} {
		if !strings.Contains(out, want) {
			t.Fatalf("stdout %q, want %q", out, want)
		}
	}
}

func TestGolangciNotReadWithExplicitRules(t *testing.T) {
	dir := module(t)
	write(t, dir, map[string]string{
		".golangci.yml": "version: \"2\"\nlinters:\n  default: none\nformatters:\n  enable: [swaggo]\n",
		"init.go":       "package m\n\nfunc init() {}\n",
	})
	out, errOut, err := lintIn(dir, "-rules", "no-init")
	if failed(err) {
		t.Fatalf("%v: %s", err, errOut)
	}
	if !strings.Contains(out, "init.go:3:1:") || strings.Contains(errOut, "not covered") {
		t.Fatalf("stdout %q stderr %q: -rules must not read the .golangci.yml", out, errOut)
	}
}

func TestGolangciFormattersAndV1Delegated(t *testing.T) {
	if _, err := exec.LookPath("golangci-lint"); testing.Short() || err != nil {
		t.Skip("golangci-lint is not installed")
	}
	cases := []struct{ name, config, want string }{
		{"v2 formatters", "version: \"2\"\nlinters:\n  default: none\nformatters:\n  enable: [gofmt]\n", "File is not properly formatted"},
		{"v1 config", "linters:\n  disable-all: true\n  enable: [gochecknoinits]\n", "don't use `init` function"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := module(t)
			write(t, dir, map[string]string{".golangci.yml": c.config, "dot.go": "package m\n\nimport \"encoding/json\"\n\ntype S struct{ A int }\n\nfunc f()  ([]byte, error) {\n\treturn json.Marshal(S{A: 1})\n}\n\nfunc init() {}\n"})
			out, errOut, err := lintIn(dir)
			if failed(err) {
				t.Fatalf("%v: %s", err, errOut)
			}
			if !strings.Contains(out, c.want) {
				t.Fatalf("stdout %q, want %q; stderr %s", out, c.want, errOut)
			}
		})
	}
}

func TestGocriticKeepsRuleguardEmissionOrder(t *testing.T) {
	const config = `version: "2"
linters:
  default: none
  enable: [gocritic]
  settings:
    gocritic:
      disable-all: true
      enabled-checks: [unslice]
`
	for _, tc := range []struct {
		name, body, want string
	}{
		{"max-same-issues", strings.Repeat("\t_ = z[:]\n\t_ = a[:]\n", 6) + "\t_ = z[:]\n", "4 5 6 7 9 12"},
		{"uniq-by-line", "\t_, _ = z[:], a[:]\n", "3"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := fixture(t, map[string]string{
				".golangci.yml": config,
				"m.go":          "package m\nfunc f(a, z []int) {\n" + tc.body + "}\n",
			})
			out, stderr, err := lint("-delegate=false", "-no-cache", dir)
			var lines []string
			for line := range strings.SplitSeq(out, "\n") {
				if _, rest, ok := strings.Cut(line, "m.go:"); ok {
					n, _, _ := strings.Cut(rest, ":")
					lines = append(lines, n)
				}
			}
			if !found(err) || strings.Join(lines, " ") != tc.want || !strings.Contains(out, "unslice: could simplify a[:] to a") {
				t.Fatalf("want lines %s including a[:], got %v\n%s%s", tc.want, err, out, stderr)
			}
		})
	}
}

func TestGolangciReadThroughCapsSameMessagesAndReadsBuildTags(t *testing.T) {
	files := map[string]string{"tagged.go": "//go:build special\n\npackage m\n\nfunc init() {}\n"}
	for _, n := range []string{"a", "b", "c", "d", "e"} {
		files[n+".go"] = "package m\n\nfunc init() {}\n"
	}
	cases := []struct {
		name, extra string
		want        int
	}{
		{"the default cap is three", "", 3},
		{"zero lifts the cap", "issues:\n  max-same-issues: 0\n", 5},
		{"a limit of two", "issues:\n  max-same-issues: 2\n", 2},
		{"build tags add the tagged file", "issues:\n  max-same-issues: 0\nrun:\n  build-tags: [special]\n", 6},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := module(t)
			write(t, dir, files)
			write(t, dir, map[string]string{".golangci.yml": "version: \"2\"\nlinters:\n  default: none\n  enable: [gochecknoinits]\n" + c.extra})
			out, errOut, err := lintIn(dir, "-delegate=false")
			if failed(err) {
				t.Fatalf("%v: %s", err, errOut)
			}
			if got := strings.Count(out, "don't use `init` function"); got != c.want {
				t.Fatalf("%d findings, want %d:\n%s", got, c.want, out)
			}
		})
	}
}

func TestADirectoryMayBeGivenAsAGoPackagePattern(t *testing.T) {
	dir := module(t)
	write(t, dir, map[string]string{".golangci.yml": "version: \"2\"\nlinters:\n  default: none\n  enable: [gochecknoinits]\n", "init.go": "package m\n\nfunc init() {}\n"})
	t.Chdir(dir)
	var want string
	for _, arg := range []string{".", "./...", "..."} {
		out, errOut, err := lintIn(arg, "-delegate=false")
		if failed(err) {
			t.Fatalf("%s: %v: %s", arg, err, errOut)
		}
		if want == "" {
			want = out
		}
		if out == "" || out != want {
			t.Errorf("%s: stdout %q, want %q", arg, out, want)
		}
	}
	plain, _, _ := lintIn(dir, "-delegate=false")
	dots, _, _ := lintIn(dir+"/...", "-delegate=false")
	if plain == "" || plain != dots {
		t.Errorf("dir/... gave %q, want %q", dots, plain)
	}
}

func TestGolangciReadThroughCapsEachLinterAndMatchesThePeer(t *testing.T) {
	files := map[string]string{}
	for i := range 55 {
		files[fmt.Sprintf("f%02d.go", i)] = "package m\n\nfunc init() {}\n"
	}
	cases := []struct {
		name, extra string
		want        int
	}{
		{"the default cap is fifty", "", 50},
		{"zero lifts the cap", "  max-issues-per-linter: 0\n", 55},
		{"a limit of two", "  max-issues-per-linter: 2\n", 2},
		{"the same-text cap runs first", "  max-issues-per-linter: 10\n  max-same-issues: 4\n", 4},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := module(t)
			write(t, dir, files)
			cfg := "version: \"2\"\nlinters:\n  default: none\n  enable: [gochecknoinits]\nissues:\n" + sameLimit(c.extra) + c.extra
			write(t, dir, map[string]string{".golangci.yml": cfg})
			out, errOut, err := lintIn(dir, "-delegate=false")
			if failed(err) {
				t.Fatalf("%v: %s", err, errOut)
			}
			if got := strings.Count(out, "don't use `init` function"); got != c.want {
				t.Fatalf("%d findings, want %d:\n%s", got, c.want, out)
			}
			if _, err := exec.LookPath("golangci-lint"); testing.Short() || err != nil {
				return
			}
			peer := peerRun(t, dir)
			if got := strings.Count(peer, "(gochecknoinits)"); got != c.want {
				t.Fatalf("golangci-lint reports %d, want %d", got, c.want)
			}
		})
	}
}

func TestGolangciReadThroughCapKeepsThePeersSurvivorsAcrossPackages(t *testing.T) {
	files := map[string]string{}
	for _, d := range []string{"", "aaa/", "zzz/"} {
		pkg := "m"
		if d != "" {
			pkg = strings.TrimSuffix(d, "/")
		}
		for i := range 30 {
			files[fmt.Sprintf("%sf%02d.go", d, i)] = "package " + pkg + "\n\nfunc init() {}\n"
		}
	}
	dir := module(t)
	write(t, dir, files)
	write(t, dir, map[string]string{".golangci.yml": "version: \"2\"\nlinters:\n  default: none\n  enable: [gochecknoinits]\nissues:\n  max-same-issues: 0\n"})
	out, errOut, err := lintIn(dir, "-delegate=false")
	if failed(err) {
		t.Fatalf("%v: %s", err, errOut)
	}
	got := survivorsByDir(dir, out)
	want := map[string]int{".": 30, "aaa": 20}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("survivors %v, want %v", got, want)
	}
	if _, err := exec.LookPath("golangci-lint"); testing.Short() || err != nil {
		return
	}
	peer := peerRun(t, dir)
	if fmt.Sprint(survivorsByDir(dir, peer)) != fmt.Sprint(got) {
		t.Fatalf("golangci-lint keeps %v, vxc keeps %v", survivorsByDir(dir, peer), got)
	}
}

func peerRun(t *testing.T, dir string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "golangci-lint", "run", "--allow-parallel-runners")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOLANGCI_LINT_CACHE="+t.TempDir())
	peer, _ := cmd.Output()
	return string(peer)
}

func TestGolangciReadThroughCapKeepsThePeersAnalyzerOrder(t *testing.T) {
	cases := []struct{ name, linter, body, tail string }{
		{"govet", "govet", "package m\n\nimport \"fmt\"\n\nfunc F%02d() {\n\tx := 1\n\tx = x\n\tfmt.Printf(\"%%d\", \"s\")\n}\n", ""},
		{"staticcheck", "staticcheck", "package m\n\nimport \"strings\"\n\nfunc F%02d(b bool) string {\n\tif b == true {\n\t\treturn \"\"\n\t}\n\treturn strings.Title(\"x\")\n}\n", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			files := map[string]string{}
			for i := range 30 {
				files[fmt.Sprintf("f%02d.go", i)] = fmt.Sprintf(c.body, i)
			}
			dir := module(t)
			write(t, dir, files)
			write(t, dir, map[string]string{".golangci.yml": "version: \"2\"\nlinters:\n  default: none\n  enable: [" + c.linter + "]\nissues:\n  max-same-issues: 0\n"})
			out, errOut, err := lint("-delegate=false", "-no-cache", dir)
			if failed(err) {
				t.Fatalf("%v: %s", err, errOut)
			}
			if _, err := exec.LookPath("golangci-lint"); testing.Short() || err != nil {
				return
			}
			got, want := analyzerCounts(out), analyzerCounts(peerRun(t, dir))
			if fmt.Sprint(got) != fmt.Sprint(want) {
				t.Fatalf("golangci-lint keeps %v, vxc keeps %v", want, got)
			}
		})
	}
}

func analyzerCounts(out string) map[string]int {
	by := map[string]int{}
	for line := range strings.SplitSeq(out, "\n") {
		if _, rest, ok := strings.Cut(line, ".go:"); ok {
			_, msg, _ := strings.Cut(rest, " ")
			name, _, _ := strings.Cut(strings.TrimPrefix(msg, "warning: "), ":")
			by[name]++
		}
	}
	return by
}

func survivorsByDir(dir, out string) map[string]int {
	by := map[string]int{}
	for line := range strings.SplitSeq(out, "\n") {
		path, rest, _ := strings.Cut(line, ".go:")
		if !strings.Contains(rest, "don't use `init`") {
			continue
		}
		path += ".go"
		if !filepath.IsAbs(path) {
			path = filepath.Join(dir, path)
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			continue
		}
		by[filepath.Dir(rel)]++
	}
	return by
}

func sameLimit(extra string) string {
	if strings.Contains(extra, "max-same-issues") {
		return ""
	}
	return "  max-same-issues: 0\n"
}

func TestGolangciDelegationIgnoresUserOutputFormats(t *testing.T) {
	if _, err := exec.LookPath("golangci-lint"); testing.Short() || err != nil {
		t.Skip("golangci-lint is not installed")
	}
	src := "package m\n\nfunc f(a bool) int {\n\tif a {\n\t\tprintln()\n\t\treturn 1\n\t}\n\treturn 2\n}\n"
	cases := []struct{ name, output string }{
		{"text to stdout", "output:\n  formats:\n    text:\n      path: stdout\n"},
		{"tab to stdout", "output:\n  formats:\n    tab:\n      path: stdout\n"},
		{"json to stderr", "output:\n  formats:\n    json:\n      path: stderr\n"},
	}
	var plain string
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := module(t)
			write(t, dir, map[string]string{
				".golangci.yml": "version: \"2\"\nlinters:\n  default: none\n  enable: [nlreturn]\n" + c.output,
				"d.go":          src,
			})
			out, errOut, err := lintIn(dir, "-typed-executable", nolintTypedExe(t))
			out = strings.ReplaceAll(out, dir, "")
			if failed(err) {
				t.Fatalf("%v: %s", err, errOut)
			}
			if !strings.Contains(out, "d.go:6:3: return with no blank line before") {
				t.Fatalf("stdout %q, want the nlreturn finding; stderr %s", out, errOut)
			}
			if plain == "" {
				plain = out
			} else if out != plain {
				t.Fatalf("stdout %q differs from %q", out, plain)
			}
		})
	}
}

func nolintTypedExe(t *testing.T) string {
	t.Helper()
	exe := filepath.Join(t.TempDir(), "vxlint-typed")
	if b, err := exec.Command("go", "build", "-buildvcs=false", "-o", exe, "github.com/versatile-sh/vxc/lint/cmd/vxlint-typed").CombinedOutput(); err != nil {
		t.Fatalf("build vxlint-typed: %v: %s", err, b)
	}
	return exe
}

func TestRunGoControlsReviveAndGocritic(t *testing.T) {
	dir := fixture(t, map[string]string{"a.go": `package m
import "time"
var v interface{}
func f(t time.Time) int64 { return t.Unix()/1000 }
`})
	cache := t.TempDir()
	for _, tc := range []struct {
		version    string
		any, milli bool
	}{
		{"1.16.7", false, false},
		{"1.17", false, true},
		{"1.18rc1", true, true},
		{"", true, true},
	} {
		write(t, dir, map[string]string{".golangci.yml": fmt.Sprintf(`version: "2"
run:
  go: %q
linters:
  default: none
  enable: [revive, gocritic]
  settings:
    revive:
      rules: [{name: use-any}]
    gocritic:
      enabled-checks: [timeExprSimplify]
`, tc.version)})
		out, stderr, err := lint("-cache-dir", cache, "-delegate=false", dir)
		if failed(err) || strings.Contains(out, "use-any:") != tc.any || strings.Contains(out, "timeExprSimplify:") != tc.milli {
			t.Errorf("run.go=%q: %v, stdout %q, stderr %q", tc.version, err, out, stderr)
		}
	}
}
