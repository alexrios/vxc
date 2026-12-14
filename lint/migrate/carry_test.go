package migrate

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/kit/config"
	"github.com/versatile-sh/vxc/lint/rules"
)

func migrated(t *testing.T, golangci string) (*Result, *rules.Config) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".golangci.yml"), []byte(golangci), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := Migrate(dir, dir)
	if err != nil {
		t.Fatalf("%q: %v", golangci, err)
	}
	if res.Config == "" {
		return res, nil
	}
	cfg, err := rules.Parse(res.Path(), []byte(res.Config))
	if err != nil {
		t.Fatalf("%q: %v", golangci, err)
	}
	return res, cfg
}

func item(res *Result, linter string) (Item, bool) {
	for _, it := range res.Items {
		if it.Linter == linter {
			return it, true
		}
	}
	return Item{}, false
}

func TestMigrateWritesGolangciLintsDefaultCaps(t *testing.T) {
	for _, c := range []struct {
		config          string
		maxSame, maxPer int
	}{
		{"version: \"2\"\nlinters:\n  default: none\n  enable: [gochecknoinits]\n", 3, 50},
		{"linters:\n  disable-all: true\n  enable: [gochecknoinits]\n", 3, 50},
		{"version: \"2\"\nlinters:\n  default: none\n  enable: [gochecknoinits]\nissues:\n  max-same-issues: 0\n  max-issues-per-linter: 7\n", 0, 7},
	} {
		_, cfg := migrated(t, c.config)
		if cfg.MaxSame != c.maxSame || cfg.MaxPerLinter != c.maxPer {
			t.Errorf("%q: max-same-issues %d, max-issues-per-linter %d, want %d and %d", c.config, cfg.MaxSame, cfg.MaxPerLinter, c.maxSame, c.maxPer)
		}
	}
}

func excludes(cfg *rules.Config, linter, text string) bool {
	return slices.ContainsFunc(cfg.Exclusions, func(e config.Exclusion) bool {
		return slices.Contains(e.Linters, linter) && e.Text != nil && strings.Contains(e.Text.String(), text)
	})
}

func TestMigrateCarriesTheV1DefaultExclusions(t *testing.T) {
	const base = "linters:\n  disable-all: true\n  enable: [errcheck, gosec]\n"
	for _, c := range []struct {
		issues         string
		errcheck, g104 bool
	}{
		{"", true, true},
		{"issues:\n  exclude-use-default: true\n", true, true},
		{"issues:\n  exclude-use-default: false\n", false, false},
		{"issues:\n  include: [EXC0001]\n", false, true},
		{"issues:\n  include: [EXC0008, EXC0002]\n", true, false},
	} {
		_, cfg := migrated(t, base+c.issues)
		if got := excludes(cfg, "errcheck", "Error return value of"); got != c.errcheck {
			t.Errorf("%q: std-error-handling exclusion %v, want %v", c.issues, got, c.errcheck)
		}
		if got := excludes(cfg, "gosec", "G104"); got != c.g104 {
			t.Errorf("%q: legacy exclusion %v, want %v", c.issues, got, c.g104)
		}
	}
	res, _, err := Golangci(writeDir(t, base), "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Config, "Error return value of") {
		t.Error("a read-through run of a v1 file applies the presets too: golangci-lint 2.15.0 runs a v1 file only through golangci-lint migrate, which writes them")
	}
}

func writeDir(t *testing.T, golangci string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".golangci.yml"), []byte(golangci), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestUnknownSettingsKeysAreDroppedNotTheSettings(t *testing.T) {
	res, cfg := migrated(t, "version: \"2\"\nlinters:\n  default: none\n  enable: [errcheck, forbidigo]\n  settings:\n    errcheck:\n      check-type-assertions: true\n      bogus-key: 1\n    forbidigo:\n      forbid:\n        - pattern: '^errors\\.As$'\n          message: use errors.AsType\n")
	if got := cfg.TypedOpts["errcheck"]; got["check-type-assertions"] != true || got["bogus-key"] != nil {
		t.Errorf("errcheck settings = %v, want check-type-assertions kept and bogus-key dropped", got)
	}
	forbid, _ := cfg.TypedOpts["forbidigo"]["forbid"].([]any)
	if len(forbid) != 1 || forbid[0].(map[string]any)["pattern"] != `^errors\.As$` || forbid[0].(map[string]any)["message"] != nil {
		t.Errorf("forbidigo settings = %v, want the pattern kept and message dropped", cfg.TypedOpts["forbidigo"])
	}
	for linter, key := range map[string]string{"errcheck": "bogus-key", "forbidigo": "forbid[0].message"} {
		it, _ := item(res, linter)
		if it.Status != Migrated || !strings.Contains(it.Note, key) {
			t.Errorf("%s: %+v, want migrated with a note naming %s", linter, it, key)
		}
	}
}

func TestMigrateCarriesTheNewCodeKeysAsGolangciLintRanksThem(t *testing.T) {
	for _, c := range []struct {
		issues string
		want   config.NewCode
	}{
		{"new: true\n", config.NewCode{New: true}},
		{"new-from-rev: HEAD~1\n", config.NewCode{FromRev: "HEAD~1"}},
		{"new: true\n  new-from-rev: HEAD~1\n  whole-files: true\n", config.NewCode{FromRev: "HEAD~1", WholeFiles: true}},
		{"new-from-rev: HEAD~1\n  new-from-merge-base: main\n", config.NewCode{FromMergeBase: "main"}},
		{"new-from-merge-base: main\n  new-from-patch: p.diff\n", config.NewCode{FromPatch: "p.diff"}},
		{"whole-files: true\n", config.NewCode{}},
		{"new: false\n  new-from-rev: \"\"\n", config.NewCode{}},
	} {
		res, cfg := migrated(t, "version: \"2\"\nlinters:\n  default: none\n  enable: [gochecknoinits]\nissues:\n  "+c.issues)
		if cfg.NewCode != c.want {
			t.Errorf("%q: %+v, want %+v", c.issues, cfg.NewCode, c.want)
		}
		if u := res.Uncovered(); slices.ContainsFunc(u, func(s string) bool { return strings.HasPrefix(s, "issues.") }) {
			t.Errorf("%q: uncovered %v", c.issues, u)
		}
	}
}

func TestDepguardWithoutSettingsAppliesTheMainList(t *testing.T) {
	for _, c := range []string{
		"version: \"2\"\nlinters:\n  default: none\n  enable: [depguard]\n",
		"linters:\n  disable-all: true\n  enable: [depguard]\n",
	} {
		res, cfg := migrated(t, c)
		if it, _ := item(res, "depguard"); it.Rule != "import-policy" || cfg.Level("import-policy", "a.go") != config.Error {
			t.Errorf("%q: depguard -> %q at %v, want import-policy on: golangci-lint 2.15.0 applies its default Main list", c, it.Rule, cfg.Level("import-policy", "a.go"))
		}
	}
	res, _ := migrated(t, "linters:\n  disable-all: true\n  enable: [depguard]\nlinters-settings:\n  depguard:\n    packages: [github.com/pkg/errors]\n")
	if it, _ := item(res, "depguard"); it.Rule != "deny-import" {
		t.Errorf("a v1 packages list stays a deny-import list, got %q", it.Rule)
	}
}

func TestTypecheckIsNotALinter(t *testing.T) {
	res, _ := migrated(t, "linters:\n  disable-all: true\n  enable: [typecheck, gochecknoinits]\n")
	if _, ok := item(res, "typecheck"); ok || slices.Contains(res.Delegate, "typecheck") {
		t.Errorf("v1 typecheck: items %+v delegate %v, want no note: vxlint reports type errors on every run", res.Items, res.Delegate)
	}
	dir := writeDir(t, "version: \"2\"\nlinters:\n  default: none\n  enable: [typecheck, gochecknoinits]\n")
	if _, err := Migrate(dir, dir); err == nil || !strings.Contains(err.Error(), "typecheck is not a linter, it cannot be enabled or disabled") {
		t.Errorf("v2 typecheck: err %v, want golangci-lint 2.15.0's config error", err)
	}
}

func TestStaticcheckChecksWithOnlyNegationsAreNoted(t *testing.T) {
	res, _ := migrated(t, "version: \"2\"\nlinters:\n  default: none\n  enable: [staticcheck, gochecknoinits]\n  settings:\n    staticcheck:\n      checks: [\"-SA1019\"]\n")
	it, ok := item(res, "staticcheck.checks")
	if !ok || !strings.Contains(it.Note, "only negations") {
		t.Errorf("items %+v, want a staticcheck.checks note", res.Items)
	}
	if slices.Contains(res.Lost(), "staticcheck.checks") {
		t.Errorf("the note is not lost coverage: %v", res.Lost())
	}
}

func TestLostListsTheLintersNotRunInFull(t *testing.T) {
	res, _ := migrated(t, "version: \"2\"\nlinters:\n  default: none\n  enable: [gochecknoinits, musttag]\n  exclusions:\n    generated: lax\nformatters:\n  enable: [gofmt, swaggo]\n")
	if got, want := res.Lost(), []string{"gofmt", "swaggo"}; !slices.Equal(got, want) {
		t.Errorf("Lost() = %v, want %v", got, want)
	}
}

func TestMigrateWriteCreatesAReadableFile(t *testing.T) {
	dir := writeDir(t, "version: \"2\"\nlinters:\n  default: none\n  enable: [gochecknoinits]\n")
	if _, err := run(t, "-write", dir); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(filepath.Join(dir, rules.FileName))
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm()&0o044 != 0o044 {
		t.Fatalf("%s mode %v, want 0644 before the umask", rules.FileName, st.Mode())
	}
}

func TestV1SettingsAreCarriedAsGolangciLintMigrateConvertsThem(t *testing.T) {
	res, cfg := migrated(t, "linters:\n  disable-all: true\n  enable: [misspell, errcheck, unused]\nlinters-settings:\n  misspell:\n    ignore-words: [foo]\n    locale: US\n  errcheck:\n    ignore: fmt:.*\n    check-blank: true\n  unused:\n    field-writes-are-uses: false\n    made-up-key: 1\n")
	if got := cfg.TypedOpts["misspell"]; got["ignore-words"] != nil || !slices.Equal(got["ignore-rules"].([]any), []any{"foo"}) || got["locale"] != "US" {
		t.Errorf("misspell settings %v, want ignore-words written as ignore-rules, as golangci-lint migrate does", got)
	}
	if it, _ := item(res, "errcheck"); it.Status != Migrated || cfg.TypedOpts["errcheck"]["check-blank"] != true || cfg.TypedOpts["errcheck"]["ignore"] != nil {
		t.Errorf("errcheck %+v %v, want ignore dropped as golangci-lint migrate drops it, and check-blank kept", it, cfg.TypedOpts["errcheck"])
	}
	if it, _ := item(res, "unused"); it.Status != Partial || !strings.Contains(it.Note, "made-up-key") {
		t.Errorf("unused %+v, want partial naming the v1 key that golangci-lint migrate is not known to drop", it)
	}
	if !slices.Contains(res.Lost(), "unused (partial)") {
		t.Errorf("Lost() = %v, want the partial unused", res.Lost())
	}
}

func TestDelegatedGovetLeavesNoTypedConfiguration(t *testing.T) {
	for _, settings := range []string{"shadow: {strict: true}", "printf: {funcs: [logf]}, shadow: {strict: true}"} {
		res, _ := migrated(t, "version: \"2\"\nlinters:\n  default: none\n  enable: [govet]\n  settings:\n    govet:\n      settings: {"+settings+"}\n")
		count := 0
		for _, it := range res.Items {
			if it.Linter == "govet" {
				count++
				if it.Status != Unsupported {
					t.Errorf("delegated govet also recorded as %s", it.Status)
				}
			}
		}
		if count != 1 || !slices.Equal(res.Delegate, []string{"govet"}) || strings.Contains(res.Config, "typed:") || strings.Contains(res.Config, "typed-options:") {
			t.Errorf("items %+v, delegate %v, config:\n%s", res.Items, res.Delegate, res.Config)
		}
	}
}

func TestGovetReadThroughValidatesSettingsAfterVersionSelection(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/m\n\ngo 1.22\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ run, settings, want string }{
		{"", "loopclosure: {unknown: true}", "must be valid analyzer name"},
		{"run: {go: \"1.21\"}\n", "loopclosure: {unknown: true}", "analyzer doesn't have settings"},
		{"", "printf: {funcs: [logf]}", ""},
		{"", "printf: {unknown: true}", "valid settings: [funcs]"},
		{"", "copylocks: {unknown: true}", "analyzer doesn't have settings"},
	} {
		cfg := "version: \"2\"\n" + tc.run + "linters:\n  default: none\n  enable: [govet]\n  settings:\n    govet:\n      settings: {" + tc.settings + "}\n"
		if err := os.WriteFile(filepath.Join(dir, ".golangci.yml"), []byte(cfg), 0o600); err != nil {
			t.Fatal(err)
		}
		_, ok, err := Golangci(dir, dir)
		if tc.want == "" {
			if err != nil || !ok {
				t.Errorf("%s: read-through failed: %v", cfg, err)
			}
		} else if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "failed to pre-run govet") {
			t.Errorf("%s: got %v, want a govet configuration error containing %q", cfg, err, tc.want)
		}
	}
}
