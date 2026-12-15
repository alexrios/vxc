package hostedsettings_test

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/lint/app"
	"github.com/versatile-sh/vxc/lint/app/typedhost"
)

var ifaceSettingsMarker = regexp.MustCompile(`(?m)^-- (.+) --\n`)

var ifaceFindingLine = regexp.MustCompile(`^\S+:\d+:\d+: `)

func writeIfaceModule(t *testing.T, dir string) {
	t.Helper()
	src, err := os.ReadFile(filepath.Join("..", "testdata", "iface", "module.txtar"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	idx := ifaceSettingsMarker.FindAllStringSubmatchIndex(s, -1)
	for i, m := range idx {
		end := len(s)
		if i+1 < len(idx) {
			end = idx[i+1][0]
		}
		full := filepath.Join(dir, s[m[2]:m[3]])
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(s[m[1]:end]), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func ifaceFindings(t *testing.T, dir, settings string) string {
	t.Helper()
	cfg := "version: \"2\"\nlinters:\n  default: none\n  enable: [iface]\n  settings:\n    iface:\n" + settings + "\nissues:\n  max-issues-per-linter: 0\n  max-same-issues: 0\n  uniq-by-line: false\n"
	if err := os.WriteFile(filepath.Join(dir, ".golangci.yml"), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	t.Chdir(dir)
	err := app.Tool{Host: typedhost.Host{}}.Lint([]string{"-delegate=false", "-no-cache", "."}, &out, &errOut)
	if err != nil && !strings.Contains(err.Error(), "findings") {
		t.Fatalf("vxlint: %v\n%s", err, errOut.String())
	}
	var lines []string
	for _, l := range strings.Split(out.String(), "\n") {
		if !ifaceFindingLine.MatchString(l) {
			continue
		}
		lines = append(lines, l)
	}
	slices.Sort(lines)
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}

func TestEveryIfaceSettingChangesTheFindings(t *testing.T) {
	if testing.Short() {
		t.Skip("runs the typed host on a module per case")
	}
	cases, err := filepath.Glob(filepath.Join("..", "testdata", "iface", "*.peer"))
	if err != nil || len(cases) == 0 {
		t.Fatalf("no iface peer goldens: %v", err)
	}
	def, err := os.ReadFile(filepath.Join("..", "testdata", "iface", "default.peer"))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range cases {
		name := strings.TrimSuffix(filepath.Base(p), ".peer")
		t.Run(name, func(t *testing.T) {
			want, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			if name != "default" && name != "unknown-name" && string(want) == string(def) {
				t.Errorf("case %s finds what the default finds: it proves no setting", name)
			}
			settings, err := os.ReadFile(strings.TrimSuffix(p, ".peer") + ".yml")
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			writeIfaceModule(t, dir)
			got := ifaceFindings(t, dir, strings.TrimSuffix(string(settings), "\n"))
			if got != string(want) {
				t.Fatalf("differs from golangci-lint 2.15.0 (-golangci-lint +vxlint):\n%s\n---\n%s", want, got)
			}
		})
	}
}
