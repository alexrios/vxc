package accept

import (
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

type cliFixture struct {
	t        *testing.T
	root     string
	cache    string
	bin      string
	peer     string
	golangci string
	goroot   string
	utils    string
	binutils string
	outside  string
	self     string
	goenv    string
	plugin   string
	failMark string
	commit   string
	clone    string
	repo     Repo
}

type cliRun struct {
	stdout, stderr string
	code           int
	sides          map[string]string
}

func writeExec(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o700); err != nil {
		t.Fatal(err)
	}
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func hostTool(t *testing.T, name string) string {
	t.Helper()
	p, err := exec.LookPath(name)
	if err != nil {
		t.Fatalf("no %s on PATH", name)
	}
	return p
}

func probeMessage(t *testing.T) string {
	t.Helper()
	tr, cut, sort := hostTool(t, "tr"), hostTool(t, "cut"), hostTool(t, "sort")
	return `m="go=[$(go env GOFLAGS GOEXPERIMENT CGO_ENABLED 2>&1 | '` + tr + `' '\n"' ' _')] keys=[$('` + tr + `' '\0' '\n' < /proc/$$/environ | '` + cut + `' -d= -f1 | '` + sort + `' | '` + tr + `' '\n' ,)] fumpt=[$GOFUMPT_SPLIT_LONG_LINES] proxy=[$GOPROXY] token=[$ACCESS_TOKEN] procs=[$GOMAXPROCS] gitroot=[$(git rev-parse --show-toplevel 2>&1 | '` + tr + `' '\n"' ' _')]"
[ -f cgo.go ] && m="$m vet=[$(go vet . 2>&1 | '` + tr + `' '\n"[]' ' _()')]"
echo "proxy $GOPROXY token $ACCESS_TOKEN" >&2
`
}

func newCLIFixture(t *testing.T) *cliFixture {
	t.Helper()
	realGo := hostTool(t, "go")
	goroot, err := exec.Command(realGo, "env", "GOROOT").Output()
	if err != nil {
		t.Fatal(err)
	}
	realGo = filepath.Join(strings.TrimSpace(string(goroot)), "bin", "go")
	f := &cliFixture{t: t, root: t.TempDir(), cache: t.TempDir(), bin: t.TempDir(), peer: t.TempDir(), goroot: t.TempDir(),
		utils: t.TempDir(), binutils: t.TempDir(), outside: t.TempDir()}
	f.golangci = filepath.Join(f.peer, "golangci-lint")
	scratch := t.TempDir()
	f.self, f.goenv, f.plugin, f.failMark = filepath.Join(scratch, "vxaccept"), filepath.Join(scratch, "goenv"), filepath.Join(scratch, "x.so"), filepath.Join(scratch, "fail")
	writeFile(t, f.self, "harness 1\n")
	writeFile(t, f.goenv, "")
	writeFile(t, f.plugin, "plugin 1\n")
	t.Setenv("GOENV", f.goenv)
	t.Setenv("CGO_ENABLED", "1")
	t.Setenv("GOFLAGS", "")
	t.Setenv("GOPROXY", "https://proxy.golang.org,direct")
	t.Setenv("GOFUMPT_SPLIT_LONG_LINES", "")
	if err := os.Symlink(hostTool(t, "cp"), filepath.Join(f.utils, "cp")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"git", "gcc", "g++"} {
		writeExec(t, filepath.Join(f.utils, name), `exec '`+hostTool(t, name)+`' "$@"
`)
	}
	for _, name := range compilerProgs {
		writeExec(t, filepath.Join(f.binutils, name), `exec '`+hostTool(t, name)+`' "$@"
`)
	}
	writeExec(t, filepath.Join(f.goroot, "bin", "go"), `if [ "$1 $2" = "env -json" ]; then
  out=$('`+realGo+`' "$@") || exit $?
  printf '%s\n' "$out" | '`+hostTool(t, "sed")+`' -e 's|"GOROOT": ".*"|"GOROOT": "`+f.goroot+`"|' -e 's|"GOTOOLDIR": ".*"|"GOTOOLDIR": "`+f.goroot+`/pkg/tool"|'
  exit 0
fi
exec '`+realGo+`' "$@"
`)
	writeFile(t, filepath.Join(f.goroot, "go.env"), "GOTOOLCHAIN=auto\n")
	writeExec(t, filepath.Join(f.goroot, "pkg", "tool", "compile"), "exit 0\n")
	probe := probeMessage(t)
	tr := hostTool(t, "tr")
	writeExec(t, f.golangci, `case "$1" in
version|--version) echo 'golangci-lint has version `+golangciVersion+` built with go1.27.3 from pinned on y'; exit 0 ;;
fmt|migrate) exit 0 ;;
esac
[ -e '`+f.failMark+`' ] && { echo boom >&2; exit 3; }
out=
for a; do case "$a" in --output.json.path=*) out=${a#*=} ;; esac; done
`+probe+`printf '{"Issues":[{"FromLinter":"probe","Text":"%s","Pos":{"Filename":"x.go","Line":1,"Column":1}}]}' "$m" > "$out"
exit 1
`)
	writeExec(t, filepath.Join(f.bin, "vxc"), `case "$1" in
version) echo "vxc 1.0" ;;
migrate) printf 'lint: {}\n' > vxc.yml ;;
esac
`)
	writeExec(t, filepath.Join(f.bin, "vxlint"), `case "$1" in
-version) echo "vxlint 1.0"; exit 0 ;;
migrate) exit 1 ;;
esac
`+probe+`case " $* " in *" -delegate=false "*) ;; *) m="$m delegate=[$(golangci-lint version 2>&1 | '`+tr+`' '"' _)]" ;; esac
printf '[{"file":"x.go","line":1,"col":1,"rule":"probe","message":"%s GOFLAGS=[%s]"}]\n' "$m" "$(printf '%s' "$GOFLAGS" | '`+tr+`' '"' _)"
`)
	writeExec(t, filepath.Join(f.bin, "vxfmt"), `case "$1" in
version) echo "vxfmt 1.0" ;;
migrate) exit 1 ;;
esac
`)
	writeFile(t, filepath.Join(f.outside, "lib", "go.mod"), "module example.com/lib\n\ngo 1.21\n")
	writeFile(t, filepath.Join(f.outside, "plugin.so"), "outside plugin\n")
	writeFile(t, filepath.Join(f.outside, "go.work"), "go 1.21\n\nuse .\n")
	f.clone = filepath.Join(f.cache, "repos", slug("o/n"))
	cfg := "version: \"2\"\n"
	goheader := func(path string) string {
		return cfg + "linters:\n  settings:\n    goheader:\n      template-path: " + path + "\n"
	}
	ruleguard := func(rules string) string {
		return cfg + "linters:\n  enable: [gocritic]\n  settings:\n    gocritic:\n      enabled-checks: [ruleGuard]\n      settings:\n        ruleguard:\n          rules: " + rules + "\n"
	}
	custom := func(path string) string {
		return cfg + "linters:\n  settings:\n    custom:\n      x:\n        path: " + path + "\n"
	}
	files := map[string]string{
		".gitignore":      "vendor/\n",
		"a/.golangci.yml": cfg + "run:\n  modules-download-mode: vendor\n",
		"a/x.go":          "package a\n",
		"b/x.go":          "package b\n",
		"p/.golangci.yml": custom(f.plugin),
		"q/.golangci.yml": custom("../../outside.so"),
		"m/.golangci.yml": custom("missing.so"),
		"s/.golangci.yml": custom("plugin.so"),
		"g/.golangci.yml": goheader("${config-path}/../../hdr.txt"),
		"h/.golangci.yml": goheader("${base-path}/../../hdr.txt"),
		"i/.golangci.yml": "run:\n  relative-path-mode: gitroot\n" + goheader("${base-path}/../hdr.txt"),
		"j/.golangci.yml": goheader("${unknown}/hdr.txt"),
		"k/.golangci.yml": ruleguard("${config-path}/../../rules.go"),
		"l/.golangci.yml": ruleguard("../k/rules.go, ../../rules.go"),
		"n/.golangci.yml": ruleguard("../k/*.go"),
		"o/.golangci.yml": ruleguard("../../*/rules.go"),
		"k/rules.go":      "package gorules\n",
		"c/.golangci.yml": cfg,
		"c/go.mod":        "module example.com/c\n\ngo 1.21\n",
		"c/x.go":          "package c\n",
		"c/cgo.go":        "package c\n\nimport \"C\"\n\nfunc f() {\n\tunused := C.int(1)\n}\n",
		"r/.golangci.yml": cfg,
		"r/go.mod":        "module example.com/r\n\ngo 1.21\n\nreplace example.com/lib => " + filepath.Join(f.outside, "lib") + "\n",
		"u/.golangci.yml": cfg,
		"u/go.mod":        "module example.com/u\n\ngo 1.21\n",
		"u/go.work":       "go 1.21\n\nuse (\n\t.\n\t" + filepath.Join(f.outside, "lib") + "\n)\n",
		"v/.golangci.yml": cfg,
		"v/go.mod":        "module example.com/v\n\ngo 1.21\n",
	}
	for name, body := range files {
		writeFile(t, filepath.Join(f.clone, filepath.FromSlash(name)), body)
	}
	f.git("init", "-q")
	f.commitAll()
	writeFile(t, filepath.Join(f.root, "accept", "causes.jsonl"), "")
	writeFile(t, filepath.Join(f.root, "accept", "known-differences.jsonl"), "")
	f.setRepo("a", ".golangci.yml", map[string]string{"GOFLAGS": "-tags=x"})
	return f
}

func (f *cliFixture) git(args ...string) string {
	f.t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = f.clone
	out, err := cmd.CombinedOutput()
	if err != nil {
		f.t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (f *cliFixture) commitAll() {
	f.git("add", ".")
	f.git("commit", "-q", "-m", "fixture")
	f.commit = f.git("rev-parse", "HEAD")
}

func (f *cliFixture) link(name, target string) {
	f.t.Helper()
	if err := os.Symlink(target, filepath.Join(f.clone, filepath.FromSlash(name))); err != nil {
		f.t.Fatal(err)
	}
	f.commitAll()
}

func (f *cliFixture) setRepo(dir, config string, env map[string]string) {
	f.t.Helper()
	f.repo = Repo{Repo: "o/n", Commit: f.commit, Dir: dir, Config: config, ConfigV: "2", Env: env}
	b, err := json.Marshal(f.repo)
	if err != nil {
		f.t.Fatal(err)
	}
	writeFile(f.t, filepath.Join(f.root, "accept", "repos.jsonl"), string(b)+"\n")
}

func (f *cliFixture) path() string {
	return strings.Join([]string{filepath.Join(f.goroot, "bin"), f.utils, f.binutils}, string(os.PathListSeparator))
}

func (f *cliFixture) main(flags ...string) cliRun {
	f.t.Helper()
	return f.run("one", "", append(flags, "o/n")...)
}

func (f *cliFixture) run(command, side string, args ...string) cliRun {
	f.t.Helper()
	env := map[string]string{
		"ACCEPT_CACHE": f.cache, "ACCEPT_VXC_BIN": f.bin, "ACCEPT_VXC_COMMIT": "abc123",
		"ACCEPT_GOLANGCI": f.golangci, "ACCEPT_SIDE": side, "PATH": f.path(),
	}
	var out, errb bytes.Buffer
	args = append([]string{command, "-root", f.root}, args...)
	code := Main(context.Background(), args, Env{
		Getenv: func(k string) string { return env[k] }, Now: time.Now, Out: &out, Err: &errb, Executable: f.self,
	})
	return cliRun{stdout: out.String(), stderr: errb.String(), code: code, sides: map[string]string{}}
}

func (f *cliFixture) one(flags ...string) cliRun {
	f.t.Helper()
	r := f.main(flags...)
	if r.code == 2 {
		f.t.Fatalf("vxaccept one %v exited 2: %s", flags, r.stderr)
	}
	for _, side := range allSides {
		s, err := readSide(filepath.Join(f.cache, "out", slug("o/n"), side+".json"))
		if err != nil {
			f.t.Fatal(err)
		}
		for i := range s.Steps {
			s.Steps[i].WallMs, s.Steps[i].CPUMs, s.Steps[i].MaxRSSKiB, s.Steps[i].TreeRSSKiB = 0, 0, 0, 0
		}
		b, err := json.MarshalIndent(s, "", " ")
		if err != nil {
			f.t.Fatal(err)
		}
		r.sides[side] = string(b)
	}
	return r
}

func ran(r cliRun) []string {
	var out []string
	for _, side := range allSides {
		if strings.Contains(r.stderr, ": running "+side+"\n") {
			out = append(out, side)
		}
	}
	return out
}

func sameResult(t *testing.T, reused, forced cliRun) {
	t.Helper()
	if reused.stdout != forced.stdout || reused.code != forced.code {
		t.Errorf("reused stdout %q exit %d, forced stdout %q exit %d", reused.stdout, reused.code, forced.stdout, forced.code)
	}
	for side, want := range forced.sides {
		if got := reused.sides[side]; got != want {
			t.Errorf("reused %s differs from a forced run: %s", side, lineDiff(got, want))
		}
	}
}

func lineDiff(got, want string) string {
	g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
	var b strings.Builder
	for i := range max(len(g), len(w)) {
		gl, wl := "", ""
		if i < len(g) {
			gl = g[i]
		}
		if i < len(w) {
			wl = w[i]
		}
		if gl != wl {
			b.WriteString("\n-" + gl + "\n+" + wl)
		}
	}
	return b.String()
}

func withoutRuns(stderr string) string {
	var b strings.Builder
	for l := range strings.Lines(stderr) {
		if !strings.Contains(l, ": running ") {
			b.WriteString(l)
		}
	}
	return b.String()
}

var allSides = []string{SideGolangci, SideReadthrough, SideMigrate}

func lintMessage(t *testing.T, r cliRun, side string) string {
	t.Helper()
	var s Side
	if err := json.Unmarshal([]byte(r.sides[side]), &s); err != nil {
		t.Fatal(err)
	}
	if len(s.Lint.Findings) != 1 {
		t.Fatalf("%s findings %+v, want the one the fixture tool reports", side, s.Lint.Findings)
	}
	return s.Lint.Findings[0].Message
}

func field(msg, name string) string {
	_, after, ok := strings.Cut(msg, name+"=[")
	if !ok {
		return "<absent>"
	}
	v, _, _ := strings.Cut(after, "]")
	return v
}

func TestReuseOfUnchangedInputsEqualsAForcedRun(t *testing.T) {
	f := newCLIFixture(t)
	forced := f.one()
	if got := ran(forced); !slices.Equal(got, allSides) {
		t.Fatalf("a forced run ran %v: %s", got, forced.stderr)
	}
	reused := f.one("-reuse")
	if want := withoutRuns(forced.stderr); reused.stderr != want {
		t.Fatalf("-reuse of unchanged inputs wrote %q, want %q", reused.stderr, want)
	}
	sameResult(t, reused, forced)
}

func TestReuseRunsAgainWhenAnInputChanges(t *testing.T) {
	rewrite := func(f *cliFixture, path string) {
		b, err := os.ReadFile(path)
		if err != nil {
			f.t.Fatal(err)
		}
		writeExec(f.t, path, strings.TrimPrefix(string(b), "#!/bin/sh\n")+"# rebuilt\n")
	}
	cases := []struct {
		name   string
		change func(f *cliFixture)
		rerun  []string
	}{
		{"harness binary", func(f *cliFixture) { writeFile(f.t, f.self, "harness 2\n") }, allSides},
		{"go launcher", func(f *cliFixture) { rewrite(f, filepath.Join(f.goroot, "bin", "go")) }, allSides},
		{"toolchain go.env", func(f *cliFixture) { writeFile(f.t, filepath.Join(f.goroot, "go.env"), "GOTOOLCHAIN=local\n") }, allSides},
		{"compiler", func(f *cliFixture) { rewrite(f, filepath.Join(f.goroot, "pkg", "tool", "compile")) }, allSides},
		{"directory and config", func(f *cliFixture) {
			f.setRepo("b", NoConfig, map[string]string{"GOFLAGS": "-tags=x"})
		}, allSides},
		{"vxlint binary", func(f *cliFixture) { rewrite(f, filepath.Join(f.bin, "vxlint")) }, []string{SideReadthrough, SideMigrate}},
		{"host GOPROXY", func(f *cliFixture) { f.t.Setenv("GOPROXY", "https://proxy.invalid,direct") }, allSides},
		{"host CGO_ENABLED", func(f *cliFixture) { f.t.Setenv("CGO_ENABLED", "0") }, allSides},
		{"C compiler", func(f *cliFixture) { rewrite(f, filepath.Join(f.utils, "gcc")) }, allSides},
		{"C++ compiler", func(f *cliFixture) { rewrite(f, filepath.Join(f.utils, "g++")) }, allSides},
		{"assembler", func(f *cliFixture) { rewrite(f, filepath.Join(f.binutils, "as")) }, allSides},
		{"linker", func(f *cliFixture) { rewrite(f, filepath.Join(f.binutils, "ld")) }, allSides},
		{"manifest CGO_CFLAGS", func(f *cliFixture) {
			f.setRepo("a", ".golangci.yml", map[string]string{"GOFLAGS": "-tags=x", "CGO_CFLAGS": "-O1"})
		}, allSides},
		{"git binary", func(f *cliFixture) { rewrite(f, filepath.Join(f.utils, "git")) }, allSides},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newCLIFixture(t)
			f.one()
			c.change(f)
			reused := f.one("-reuse")
			if got := ran(reused); !slices.Equal(got, c.rerun) {
				t.Errorf("after the change -reuse ran %v, want %v: %s", got, c.rerun, reused.stderr)
			}
			sameResult(t, reused, f.one())
		})
	}
}

func TestReuseIgnoresTheInheritedEnvironment(t *testing.T) {
	cases := []struct {
		name   string
		change func(f *cliFixture)
	}{
		{"user GOENV file", func(f *cliFixture) {
			writeFile(f.t, f.goenv, "GOFLAGS=-modfile="+filepath.Join(f.cache, "alt.mod")+" -tags=reviewtag\nGOEXPERIMENT=jsonv2\n")
		}},
		{"CGO_CFLAGS", func(f *cliFixture) { f.t.Setenv("CGO_CFLAGS", "-O0") }},
		{"harness GOMAXPROCS", func(f *cliFixture) {
			prev := runtime.GOMAXPROCS(1)
			f.t.Cleanup(func() { runtime.GOMAXPROCS(prev) })
		}},
		{"GOFLAGS", func(f *cliFixture) { f.t.Setenv("GOFLAGS", "-tags=inherited") }},
		{"GOFUMPT_SPLIT_LONG_LINES", func(f *cliFixture) { f.t.Setenv("GOFUMPT_SPLIT_LONG_LINES", "on") }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newCLIFixture(t)
			f.one()
			c.change(f)
			reused := f.one("-reuse")
			if got := ran(reused); len(got) != 0 {
				t.Errorf("an inherited variable the steps never see made -reuse run %v: %s", got, reused.stderr)
			}
			sameResult(t, reused, f.one())
		})
	}
}

func TestStepEnvHoldsOnlyTheAllowlist(t *testing.T) {
	f := newCLIFixture(t)
	t.Setenv("GOFUMPT_SPLIT_LONG_LINES", "on")
	r := f.one()
	common := "CC,CGO_ENABLED,CXX,GOCACHE,GOENV,GOFLAGS,%sGOMAXPROCS,GOMODCACHE,GOPATH,GOPROXY,GOSUMDB,GOTOOLCHAIN,GOWORK,HOME,PATH,TMPDIR,"
	for side, cache := range map[string]string{SideGolangci: "GOLANGCI_LINT_CACHE,", SideReadthrough: "GOLANGCI_LINT_CACHE,", SideMigrate: ""} {
		msg := lintMessage(t, r, side)
		if got, want := field(msg, "keys"), strings.Replace(common, "%s", cache, 1); got != want {
			t.Errorf("%s lint ran with env %s, want only %s", side, got, want)
		}
		if got := field(msg, "fumpt"); got != "" {
			t.Errorf("%s lint saw the inherited GOFUMPT_SPLIT_LONG_LINES=%s", side, got)
		}
		if got := field(msg, "procs"); got != stepGOMAXPROCS {
			t.Errorf("%s lint ran with GOMAXPROCS=%s, want the policy value %s", side, got, stepGOMAXPROCS)
		}
		if got, want := field(msg, "gitroot"), filepath.Join(f.cache, "work", slug("o/n"), side, "tree")+" "; got != want {
			t.Errorf("%s lint: git rev-parse --show-toplevel gave %q, want %q", side, got, want)
		}
	}
}

func TestRuleguardRulesInsideTheTreeAreReused(t *testing.T) {
	f := newCLIFixture(t)
	f.setRepo("n", ".golangci.yml", nil)
	f.one()
	if got := ran(f.one("-reuse")); len(got) != 0 {
		t.Fatalf("-reuse with ruleguard rules inside the pinned tree ran %v", got)
	}
}

func TestManifestGOMAXPROCSWins(t *testing.T) {
	f := newCLIFixture(t)
	f.setRepo("a", ".golangci.yml", map[string]string{"GOFLAGS": "-tags=x", "GOMAXPROCS": "3"})
	r := f.one()
	for _, side := range allSides {
		if got := field(lintMessage(t, r, side), "procs"); got != "3" {
			t.Errorf("%s lint ran with GOMAXPROCS=%s, want the manifest value 3", side, got)
		}
	}
}

func TestCgoFilesAreLintedOnEverySide(t *testing.T) {
	f := newCLIFixture(t)
	f.setRepo("c", ".golangci.yml", nil)
	r := f.one()
	for _, side := range allSides {
		msg := lintMessage(t, r, side)
		if got := field(msg, "go"); !strings.HasSuffix(got, " 1 ") {
			t.Errorf("%s lint: go env GOFLAGS GOEXPERIMENT CGO_ENABLED read %q, want cgo enabled as on the host", side, got)
		}
		if got := field(msg, "vet"); !strings.Contains(got, "cgo.go:6:2: declared and not used: unused") {
			t.Errorf("%s lint: go vet of the cgo package found %q, want the finding in cgo.go: %s", side, got, msg)
		}
	}
	if got := ran(f.one("-reuse")); len(got) != 0 {
		t.Fatalf("-reuse of an unchanged cgo package ran %v", got)
	}
}

func TestDelegatedGolangciIsThePinnedBinary(t *testing.T) {
	f := newCLIFixture(t)
	pinned := filepath.Join(f.peer, "other-basename")
	if err := os.Rename(f.golangci, pinned); err != nil {
		t.Fatal(err)
	}
	f.golangci = pinned
	writeExec(t, filepath.Join(f.utils, "golangci-lint"), "echo decoy\n")
	r := f.one()
	if got := field(lintMessage(t, r, SideReadthrough), "delegate"); !strings.Contains(got, "from pinned") {
		t.Fatalf("vxlint delegated to %q, want the pinned golangci-lint", got)
	}
}

func TestManifestCannotSetTheHarnessEnv(t *testing.T) {
	for _, k := range reservedEnv {
		t.Run(k, func(t *testing.T) {
			f := newCLIFixture(t)
			f.setRepo("a", ".golangci.yml", map[string]string{k: "/elsewhere"})
			r := f.main()
			if r.code != 2 || !strings.Contains(r.stderr, "sets env "+k+", which the harness sets for every step") {
				t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
			}
		})
	}
}

func TestReuseRunsWhenAnInputCannotBeIdentified(t *testing.T) {
	cases := []struct {
		name  string
		setup func(f *cliFixture)
	}{
		{"ignored file in the clone", func(f *cliFixture) {
			writeFile(f.t, filepath.Join(f.clone, "a", "vendor", "v", "v.go"), "package v\n")
		}},
		{"external go.work", func(f *cliFixture) {
			f.setRepo("a", ".golangci.yml", map[string]string{"GOWORK": filepath.Join(f.outside, "go.work")})
		}},
		{"relative plugin outside the tree", func(f *cliFixture) { f.setRepo("q", ".golangci.yml", nil) }},
		{"absolute plugin outside the tree", func(f *cliFixture) { f.setRepo("p", ".golangci.yml", nil) }},
		{"plugin that cannot be read", func(f *cliFixture) { f.setRepo("m", ".golangci.yml", nil) }},
		{"plugin symlinked outside the tree", func(f *cliFixture) {
			f.link("s/plugin.so", filepath.Join(f.outside, "plugin.so"))
			f.setRepo("s", ".golangci.yml", nil)
		}},
		{"goheader template outside the tree", func(f *cliFixture) { f.setRepo("g", ".golangci.yml", nil) }},
		{"goheader base-path template outside the tree", func(f *cliFixture) { f.setRepo("h", ".golangci.yml", nil) }},
		{"goheader gitroot base-path template outside the tree", func(f *cliFixture) { f.setRepo("i", ".golangci.yml", nil) }},
		{"goheader template with an unknown placeholder", func(f *cliFixture) { f.setRepo("j", ".golangci.yml", nil) }},
		{"ruleguard rules outside the tree", func(f *cliFixture) { f.setRepo("k", ".golangci.yml", nil) }},
		{"ruleguard second rules pattern outside the tree", func(f *cliFixture) { f.setRepo("l", ".golangci.yml", nil) }},
		{"ruleguard rules glob outside the tree", func(f *cliFixture) { f.setRepo("o", ".golangci.yml", nil) }},
		{"local replace outside the tree", func(f *cliFixture) { f.setRepo("r", ".golangci.yml", nil) }},
		{"go.work use outside the tree", func(f *cliFixture) { f.setRepo("u", ".golangci.yml", map[string]string{"GOWORK": ""}) }},
		{"go.work symlinked outside the tree", func(f *cliFixture) {
			f.link("v/go.work", filepath.Join(f.outside, "go.work"))
			f.setRepo("v", ".golangci.yml", map[string]string{"GOWORK": ""})
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newCLIFixture(t)
			c.setup(f)
			f.one()
			reused := f.one("-reuse")
			if got := ran(reused); !slices.Equal(got, allSides) {
				t.Fatalf("-reuse ran %v with an input it cannot identify, want every side: %s", got, reused.stderr)
			}
			if strings.Count(reused.stderr, "inputs not identified, not reused") != len(allSides) {
				t.Fatalf("stderr does not say why each side ran: %s", reused.stderr)
			}
		})
	}
}

func TestReuseFailedReplaysAFailedSideWithItsLabel(t *testing.T) {
	f := newCLIFixture(t)
	writeFile(t, f.failMark, "")
	forced := f.one()
	again := f.one("-reuse")
	if got := ran(again); !slices.Equal(got, []string{SideGolangci}) {
		t.Fatalf("-reuse ran %v, want only the failed golangci side: %s", got, again.stderr)
	}
	replay := f.one("-reuse", "-reuse-failed")
	if got := ran(replay); len(got) != 0 {
		t.Fatalf("-reuse-failed ran %v: %s", got, replay.stderr)
	}
	want := "vxaccept: o/n: replaying the failed golangci result of the same inputs (-reuse-failed): "
	var replays []string
	for l := range strings.Lines(replay.stderr) {
		if strings.Contains(l, "replaying") {
			replays = append(replays, l)
		}
	}
	if len(replays) != 1 || !strings.HasPrefix(replays[0], want) {
		t.Fatalf("stderr %q, want one line starting %q", replay.stderr, want)
	}
	sameResult(t, replay, forced)
}

const (
	syntheticPassword = "synthetic-placeholder-7f3a"
	syntheticToken    = "synthetic-token-91c2"
)

func TestCredentialsNeverReachAnOutputFile(t *testing.T) {
	f := newCLIFixture(t)
	t.Setenv("GOPROXY", "https://fixture-user:"+syntheticPassword+"@proxy.invalid,direct")
	f.setRepo("a", ".golangci.yml", map[string]string{"GOFLAGS": "-tags=x", "ACCESS_TOKEN": syntheticToken})
	forced := f.one()
	if got := field(lintMessage(t, forced, SideGolangci), "proxy"); !strings.Contains(got, "hmac-sha256:") {
		t.Fatalf("the lint process did not get the raw GOPROXY, redacted on output: %q", got)
	}
	reused := f.one("-reuse")
	if got := ran(reused); len(got) != 0 {
		t.Fatalf("-reuse of unchanged credentials ran %v: %s", got, reused.stderr)
	}
	t.Setenv("GOPROXY", "https://fixture-user:"+syntheticPassword+"-2@proxy.invalid,direct")
	changed := f.one("-reuse")
	if got := ran(changed); !slices.Equal(got, allSides) {
		t.Fatalf("-reuse after the GOPROXY credential changed ran %v", got)
	}
	for _, r := range []cliRun{forced, reused, changed} {
		for _, s := range []string{r.stdout, r.stderr} {
			if strings.Contains(s, syntheticPassword) || strings.Contains(s, syntheticToken) {
				t.Fatalf("a credential reached the CLI output: %s", s)
			}
		}
	}
	err := filepath.WalkDir(f.cache, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if bytes.Contains(b, []byte(syntheticPassword)) || bytes.Contains(b, []byte(syntheticToken)) {
			t.Errorf("%s holds a credential", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestLintGOFLAGSAddsTheConfigModeTheWayGoDoes(t *testing.T) {
	quoted := `'-modfile=/m/a  b.mod' -tags=x`
	cases := []struct {
		name, file string
		env        map[string]string
		want       string
	}{
		{"manifest text kept", "", map[string]string{"GOFLAGS": quoted}, quoted + " -mod=vendor"},
		{"quoted mode overridden", "", map[string]string{"GOFLAGS": `'-mod=mod' -tags=x`}, `'-mod=mod' -tags=x -mod=vendor`},
		{"user GOENV file ignored", "GOFLAGS=-modfile=/abs/alt.mod -tags=filetag\n", nil, "-mod=vendor"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newCLIFixture(t)
			writeFile(t, f.goenv, c.file)
			f.setRepo("a", ".golangci.yml", c.env)
			msg := lintMessage(t, f.one(), SideMigrate)
			if got := field(msg, "GOFLAGS"); got != strings.ReplaceAll(c.want, `"`, "_") {
				t.Fatalf("vxlint ran with GOFLAGS=[%s], want [%s]", got, c.want)
			}
			if got, want := field(msg, "go"), strings.ReplaceAll(c.want, `"`, "_")+"  1 "; got != want {
				t.Fatalf("go env inside vxlint read %q, want %q", got, want)
			}
		})
	}
}

func TestMergedGOFLAGSIsReadByGo(t *testing.T) {
	realGo, err := exec.LookPath("go")
	if err != nil {
		t.Fatal("no go on PATH")
	}
	dir := t.TempDir()
	modfile := filepath.Join(dir, "a  b.mod")
	writeFile(t, modfile, "module example.com/spaced\n\ngo 1.21\n")
	writeFile(t, filepath.Join(dir, "go.mod"), "module example.com/other\n\ngo 1.21\n")
	writeFile(t, filepath.Join(dir, "x.go"), "package x\n")
	flags := withModulesMode(`'-modfile=`+modfile+`' -mod=vendor`, "mod")
	cmd := exec.Command(realGo, "list", "-m")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOFLAGS="+flags, "GOWORK=off", "GOTOOLCHAIN=local")
	out, err := cmd.CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != "example.com/spaced" {
		t.Fatalf("go list -m with GOFLAGS %q: %v: %s", flags, err, out)
	}
}

func TestLookPathSkipsAFileItCannotExecute(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	writeExec(t, filepath.Join(first, "go"), "echo FIRST\n")
	if err := os.Chmod(filepath.Join(first, "go"), 0o455); err != nil {
		t.Fatal(err)
	}
	writeExec(t, filepath.Join(second, "go"), "echo SECOND\n")
	got, err := lookPath("go", []string{"PATH=" + first + string(os.PathListSeparator) + second}, "")
	if err != nil || got != filepath.Join(second, "go") {
		t.Fatalf("lookPath = %q, %v; want %s, the one exec runs", got, err, filepath.Join(second, "go"))
	}
}
