package app_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/versatile-sh/vxc/fmt/app"
)

var recordPeer = flag.Bool("record", false, "run golangci-lint 2.15.0 on every generated fixture of the test and rewrite its recording in testdata")

const gciSectionsGolden = "testdata/gcisections.json"

const gciSectionsSource = "package p\n\nimport (\n\t\"example.com/m/x\"\n\t\"fmt\"\n\t\"github.com/a/b\"\n\t\"os\"\n\t\"simd/archsimd\"\n)\n"

type gciKind struct {
	name string
	yaml string
	toml string
	json string
}

var gciKinds = []gciKind{
	{"str", "prefix(github.com)", `"prefix(github.com)"`, `"prefix(github.com)"`},
	{"str-quoted", `"default"`, `'default'`, `"default"`},
	{"str-empty", `""`, `""`, `""`},
	{"str-list", `"prefix(github.com),default"`, `"prefix(github.com),default"`, `"prefix(github.com),default"`},
	{"int", "1", "1", "1"},
	{"int-negative", "-7", "-7", "-7"},
	{"int-large", "9007199254740993", "9007199254740993", "9007199254740993"},
	{"int-huge", "18446744073709551616", "", "18446744073709551616"},
	{"int-hex", "0x1f", "0x1f", ""},
	{"float", "1.5", "1.5", "1.5"},
	{"float-negative-zero", "-0.0", "-0.0", "-0.0"},
	{"float-exponent", "1e3", "1e3", "1e3"},
	{"float-inf", ".inf", "inf", ""},
	{"float-nan", ".nan", "nan", ""},
	{"bool", "true", "true", "true"},
	{"bool-false", "false", "false", "false"},
	{"null", "null", "", "null"},
	{"null-tilde", "~", "", ""},
	{"timestamp", "2020-01-02T03:04:05Z", "2020-01-02T03:04:05Z", ""},
	{"datetime-local", "", "2020-01-02T03:04:05", ""},
	{"date", "2020-01-02", "2020-01-02", ""},
	{"time-local", "", "03:04:05", ""},
	{"binary", "!!binary aGVsbG8=", "", ""},
	{"alias", "*str", "", ""},
	{"merge", "{<<: *map}", "", ""},
	{"merge-null", "{<<: *nullmap}", "", ""},
	{"list", "[default]", `["default"]`, `["default"]`},
	{"list-empty", "[]", "[]", "[]"},
	{"map", "{a: b}", `{a = "b"}`, `{"a": "b"}`},
	{"map-empty", "{}", "{}", "{}"},
	{"map-null", "{a: null}", "", `{"a": null}`},
}

var gciFillers = []string{"standard", "default", "localmodule"}

type gciLayout struct {
	format  string
	version string
	keys    map[string]string
}

func (l gciLayout) key(k string) string {
	if v, ok := l.keys[k]; ok {
		return v
	}
	return k
}

func (l gciLayout) config(value string) string {
	k := l.key
	switch {
	case l.format == "yml" && l.version == "2":
		return fmt.Sprintf("%s: \"2\"\nanchors: [&str prefix(example.com), &map {a: b}, &nullmap {a: null}]\n%s:\n  %s: [gci]\n  %s:\n    %s:\n      %s: %s\n",
			k("version"), k("formatters"), k("enable"), k("settings"), k("gci"), k("sections"), value)
	case l.format == "yml":
		return fmt.Sprintf("anchors: [&str prefix(example.com), &map {a: b}, &nullmap {a: null}]\n%s:\n  disable-all: true\n  %s: [gci]\n%s:\n  %s:\n    %s: %s\n",
			k("linters"), k("enable"), k("linters-settings"), k("gci"), k("sections"), value)
	case l.format == "toml" && l.version == "2":
		return fmt.Sprintf("%s = \"2\"\n\n[%s]\n%s = [\"gci\"]\n\n[%s.%s.%s]\n%s = %s\n",
			k("version"), k("formatters"), k("enable"), k("formatters"), k("settings"), k("gci"), k("sections"), value)
	case l.format == "toml":
		return fmt.Sprintf("[%s]\ndisable-all = true\n%s = [\"gci\"]\n\n[%s.%s]\n%s = %s\n",
			k("linters"), k("enable"), k("linters-settings"), k("gci"), k("sections"), value)
	case l.version == "2":
		return fmt.Sprintf("{\"%s\": \"2\", \"%s\": {\"%s\": [\"gci\"], \"%s\": {\"%s\": {\"%s\": %s}}}}\n",
			k("version"), k("formatters"), k("enable"), k("settings"), k("gci"), k("sections"), value)
	}
	return fmt.Sprintf("{\"%s\": {\"disable-all\": true, \"%s\": [\"gci\"]}, \"%s\": {\"%s\": {\"%s\": %s}}}\n",
		k("linters"), k("enable"), k("linters-settings"), k("gci"), k("sections"), value)
}

func (k gciKind) literal(format string) string {
	return map[string]string{"yml": k.yaml, "toml": k.toml, "json": k.json}[format]
}

func gciFiller(format string, i int) string {
	if format == "yml" {
		return gciFillers[i]
	}
	return `"` + gciFillers[i] + `"`
}

type gciFixture struct {
	Name   string
	config string
	file   string
	source string
}

func (f gciFixture) key() string {
	if f.source == "" {
		return f.config
	}
	return f.config + "\x00" + f.source
}

func (f gciFixture) src() string {
	if f.source == "" {
		return gciSectionsSource
	}
	return f.source
}

func gciSectionsFixtures() []gciFixture {
	var out []gciFixture
	for _, format := range []string{"yml", "toml", "json"} {
		for _, version := range []string{"1", "2"} {
			l := gciLayout{format: format, version: version}
			prefix := fmt.Sprintf("v%s.%s.", version, format)
			for _, k := range gciKinds {
				lit := k.literal(format)
				if lit == "" {
					continue
				}
				out = append(out, gciFixture{Name: prefix + k.name + ".scalar", config: l.config(lit), file: ".golangci." + format})
				for n := 1; n <= 3; n++ {
					for i := range n {
						items := make([]string, n)
						for j := range n {
							items[j] = gciFiller(format, j)
						}
						items[i] = lit
						name := fmt.Sprintf("%s%s.list%d-at%d", prefix, k.name, n, i)
						out = append(out, gciFixture{Name: name, config: l.config("[" + strings.Join(items, ", ") + "]"), file: ".golangci." + format})
					}
				}
			}
			value := map[string]string{"yml": "[prefix(github.com)]", "toml": `["prefix(github.com)"]`, "json": `["prefix(github.com)"]`}[format]
			for _, key := range []string{"version", "formatters", "linters", "linters-settings", "settings", "enable", "gci", "sections"} {
				for _, spelling := range []string{strings.ToUpper(key), titleCase(key)} {
					kl := gciLayout{format: format, version: version, keys: map[string]string{key: spelling}}
					cfg := kl.config(value)
					if cfg == l.config(value) {
						continue
					}
					out = append(out, gciFixture{Name: prefix + "key-" + spelling, config: cfg, file: ".golangci." + format})
				}
			}
		}
	}
	return out
}

func titleCase(s string) string { return strings.ToUpper(s[:1]) + s[1:] }

type gciPeer struct {
	Name   string `json:"name"`
	Config string `json:"config"`
	Exit   int    `json:"exit"`
	Class  string `json:"class"`
	Stderr string `json:"stderr"`
	Output string `json:"output"`
}

type gciGolden struct {
	Peer  string            `json:"peer"`
	Texts map[string]string `json:"texts"`
	Cases []gciPeer         `json:"cases"`
}

func hashOf(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:6])
}

var peerNoise = regexp.MustCompile(`(?m)^level=.*\n?`)

func stderrClass(stderr string) string {
	switch {
	case strings.TrimSpace(stderr) == "":
		return "none"
	case strings.Contains(stderr, "can't load config"), strings.Contains(stderr, "decoding configuration file"):
		return "load"
	case strings.Contains(stderr, "invalid params"):
		return "params"
	}
	return "other"
}

func TestGciSectionsMatchGolangciLint(t *testing.T) {
	fixtures := gciSectionsFixtures()
	if *recordPeer {
		recordPeerGolden(t, fixtures, gciSectionsGolden, "golangci-lint 2.15.0: fmt for a version 2 config, migrate --skip-validation then fmt for a version 1 config")
	}
	matchPeerGolden(t, fixtures, gciSectionsGolden, "TestGciSectionsMatchGolangciLint")
}

func matchPeerGolden(t *testing.T, fixtures []gciFixture, path, test string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v: record it with go test ./app -run %s -record, golangci-lint 2.15.0 on PATH", err, test)
	}
	var golden gciGolden
	if err := json.Unmarshal(data, &golden); err != nil {
		t.Fatal(err)
	}
	peers := map[string]gciPeer{}
	for _, p := range golden.Cases {
		peers[p.Name] = p
	}
	for _, f := range fixtures {
		p, ok := peers[f.Name]
		if !ok || p.Config != hashOf(f.key()) {
			t.Fatalf("%s: the recording is stale; rerun with -record", f.Name)
		}
		tr := newTree(t, map[string]string{"p.go": f.src(), f.file: f.config})
		out, stderr, err := tr.run("", "p.go")
		exit := 0
		switch {
		case err == nil:
		case errors.Is(err, app.ErrFatal):
			exit = 3
		case errors.Is(err, app.ErrChanged):
			exit = 1
		case errors.Is(err, app.ErrFailed):
			exit = 2
		default:
			exit = 2
			stderr += err.Error() + "\n"
		}
		if exit != 0 {
			out = f.src()
		}
		stderr = peerNoise.ReplaceAllString(stderr, "")
		want, wantStderr := golden.Texts[p.Output], golden.Texts[p.Stderr]
		if exit != p.Exit || stderrClass(stderr) != p.Class || stderr != wantStderr || out != want {
			t.Errorf("%s: golangci-lint exits %d (%s) with\n%s\nvxfmt exits %d (%s) with\n%s\nconfig:\n%s\npeer stderr:\n%s\nvxfmt stderr:\n%s",
				f.Name, p.Exit, p.Class, want, exit, stderrClass(stderr), out, f.config, wantStderr, stderr)
		}
	}
}

func recordPeerGolden(t *testing.T, fixtures []gciFixture, path, peer string) {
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
	results := make([]gciPeer, len(fixtures))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	for i, f := range fixtures {
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			results[i] = gciPeerRun(t, bin, cache, f)
		})
	}
	wg.Wait()
	golden := gciGolden{Peer: peer, Texts: map[string]string{}}
	text := func(s string) string {
		key := hashOf(s)
		golden.Texts[key] = s
		return key
	}
	for _, r := range results {
		r.Output, r.Stderr = text(r.Output), text(r.Stderr)
		golden.Cases = append(golden.Cases, r)
	}
	slices.SortFunc(golden.Cases, func(a, b gciPeer) int { return strings.Compare(a.Name, b.Name) })
	var buf bytes.Buffer
	head, err := json.Marshal(struct {
		Peer  string            `json:"peer"`
		Texts map[string]string `json:"texts"`
	}{golden.Peer, golden.Texts})
	if err != nil {
		t.Fatal(err)
	}
	buf.Write(head[:len(head)-1])
	buf.WriteString(",\n\"cases\": [\n")
	for i, c := range golden.Cases {
		line, err := json.Marshal(c)
		if err != nil {
			t.Fatal(err)
		}
		buf.Write(line)
		if i < len(golden.Cases)-1 {
			buf.WriteByte(',')
		}
		buf.WriteByte('\n')
	}
	buf.WriteString("]}")
	data := buf.Bytes()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
}

func gciPeerRun(t *testing.T, bin, cache string, f gciFixture) gciPeer {
	t.Helper()
	dir := t.TempDir()
	for name, data := range map[string]string{"go.mod": "module example.com/m\n\ngo 1.22\n", "p.go": f.src(), f.file: f.config} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
			t.Error(err)
		}
	}
	run := func(args ...string) (int, string) {
		cmd := exec.Command(bin, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOLANGCI_LINT_CACHE="+cache, "NO_COLOR=1")
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		err := cmd.Run()
		code := 0
		if ee := (*exec.ExitError)(nil); errors.As(err, &ee) {
			code = ee.ExitCode()
		} else if err != nil {
			t.Error(err)
		}
		return code, peerNoise.ReplaceAllString(stderr.String(), "")
	}
	p := gciPeer{Name: f.Name, Config: hashOf(f.key())}
	if strings.HasPrefix(f.Name, "v1.") {
		p.Exit, p.Stderr = run("migrate", "--skip-validation")
	}
	if p.Exit == 0 {
		p.Exit, p.Stderr = run("fmt")
	}
	p.Class = stderrClass(p.Stderr)
	out, err := os.ReadFile(filepath.Join(dir, "p.go"))
	if err != nil {
		t.Error(err)
	}
	p.Output = string(out)
	return p
}
