package migrate_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/fmt/config"
	"github.com/versatile-sh/vxc/fmt/migrate"
)

func write(t *testing.T, dir, name, data string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestMigrateV2KeepsEverySupportedSetting(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, ".golangci.yml", `version: "2"
run:
  go: "1.22"
formatters:
  enable: [gofmt, gofumpt, goimports, gci, golines]
  settings:
    gofmt:
      simplify: false
      rewrite-rules:
        - pattern: 'interface{}'
          replacement: 'any'
    gofumpt:
      extra-rules: true
    goimports:
      local-prefixes: [example.com/x]
    gci:
      sections: [standard, default, prefix(example.com)]
      custom-order: true
  exclusions:
    generated: strict
    paths: ['^gen/']
`)
	res, err := migrate.Migrate(migrate.Find(dir))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Parse([]byte(res.Config))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(cfg.Enable, ","); got != "gofmt,gofumpt,goimports,gci,golines" {
		t.Errorf("enable = %s", got)
	}
	s := cfg.Settings
	switch {
	case *s.GoFmt.Simplify, len(s.GoFmt.RewriteRules) != 1, !s.GoFumpt.Extra.BalanceCalls, s.GoFumpt.LangVersion != "go1.22",
		s.GoImports.LocalPrefixes[0] != "example.com/x", !s.Gci.CustomOrder, len(s.Gci.Sections) != 3:
		t.Errorf("settings lost: %+v", s)
	}
	if cfg.Exclusions.Generated != "strict" || !cfg.Excluded("gen/a.go") {
		t.Errorf("exclusions lost: %+v", cfg.Exclusions)
	}
	var unsupported []string
	for _, n := range res.Notes {
		if n.Status == "unsupported" {
			unsupported = append(unsupported, n.Setting)
		}
	}
	if len(unsupported) != 0 {
		t.Errorf("unsupported = %v", unsupported)
	}
}

func TestMigrateV1ReadsFormatterLinters(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, ".golangci.toml", `[linters]
enable = ["gofumpt", "goimports", "errcheck"]
[linters-settings.goimports]
local-prefixes = "a.com,b.com"
`)
	res, err := migrate.Migrate(migrate.Find(dir))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Parse([]byte(res.Config))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(cfg.Enable, ",") != "gofumpt,goimports" || strings.Join(cfg.Settings.GoImports.LocalPrefixes, ",") != "a.com,b.com" {
		t.Errorf("got %+v", cfg)
	}
}

func TestRunIsADryRunAndRefusesToOverwrite(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, ".golangci.json", `{"version": "2", "formatters": {"enable": ["gofmt"]}}`)
	var out, errOut bytes.Buffer
	if err := migrate.Run([]string{dir}, &out, &errOut); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, config.FileName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("a dry run wrote the file")
	}
	if err := migrate.Run([]string{"-write", dir}, &out, &errOut); err != nil {
		t.Fatal(err)
	}
	if err := migrate.Run([]string{"-write", dir}, &out, &errOut); err == nil {
		t.Fatal("overwrote without -force")
	}
	if err := migrate.Run([]string{"-write", "-force", dir}, &out, &errOut); err != nil {
		t.Fatal(err)
	}
}

func TestNothingToMigrate(t *testing.T) {
	dir := t.TempDir()
	var out, errOut bytes.Buffer
	if err := migrate.Run([]string{dir}, &out, &errOut); !errors.Is(err, migrate.ErrNothing) {
		t.Fatalf("no config: %v", err)
	}
	if !strings.Contains(errOut.String(), "no golangci-lint configuration") {
		t.Fatalf("exit 1 without a reason on stderr: %q", errOut.String())
	}
}

func TestMigrateKeepsWarnUnusedAndFlagsAWorkingDirectoryPathBase(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, ".golangci.yml", "version: \"2\"\nrun:\n  relative-path-mode: wd\nformatters:\n  enable: [gofmt]\n  exclusions:\n    warn-unused: true\n    paths: ['^gen/']\n")
	res, err := migrate.Migrate(migrate.Find(dir))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Parse([]byte(res.Config))
	if err != nil || !cfg.Exclusions.WarnUnused {
		t.Fatalf("warn-unused lost: %+v %v", cfg, err)
	}
	var unsupported []string
	for _, n := range res.Notes {
		if n.Status == "unsupported" {
			unsupported = append(unsupported, n.Setting)
		}
	}
	if strings.Join(unsupported, ",") != "run.relative-path-mode" {
		t.Errorf("unsupported = %v", unsupported)
	}
}

func TestConfigsWithoutFormattersMigrateToPlainGofmt(t *testing.T) {
	cases := map[string]string{
		"no formatters":   "version: \"2\"\nlinters:\n  enable: [errcheck]\n",
		"photoprism":      "version: \"2\"\nlinters:\n  default: standard\n  enable: [revive, gosec, gocritic, misspell]\n  disable: [funlen, errcheck]\n  settings:\n    misspell:\n      locale: US\n",
		"dive":            "version: \"2\"\nlinters:\n  settings:\n    funlen:\n      lines: 110\n  exclusions:\n    generated: lax\n    paths:\n      - third_party$\nformatters:\n  exclusions:\n    generated: lax\n    paths:\n      - third_party$\n      - builtin$\n",
		"settings only":   "version: \"2\"\nformatters:\n  settings:\n    gofmt:\n      simplify: true\n      rewrite-rules:\n        - pattern: 'interface{}'\n          replacement: 'any'\n",
		"v1 no formatter": "linters:\n  enable: [errcheck]\n",
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			write(t, dir, ".golangci.yml", src)
			var out, errOut bytes.Buffer
			if err := migrate.Run([]string{"-write", "-force", dir}, &out, &errOut); err != nil {
				t.Fatalf("got %v, want a migrated config; stderr %q", err, errOut.String())
			}
			cfg, err := config.Load(filepath.Join(dir, config.FileName))
			if err != nil {
				t.Fatal(err)
			}
			g := cfg.Settings.GoFmt
			if !slices.Equal(cfg.Enable, []string{config.GoFmt}) || g.Simplify == nil || *g.Simplify || len(g.RewriteRules) != 0 {
				t.Fatalf("golangci-lint fmt runs go/format alone here, got enable %v simplify %v rules %v", cfg.Enable, g.Simplify, g.RewriteRules)
			}
		})
	}
}

func TestPlainGofmtKeepsTheFormatterExclusions(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, ".golangci.yml", "version: \"2\"\nformatters:\n  exclusions:\n    generated: strict\n    paths: ['^gen/']\n")
	res, err := migrate.MigrateFmt(migrate.Find(dir))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Parse([]byte(res.Config))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Exclusions.Generated != config.GeneratedStrict || !slices.Equal(cfg.Exclusions.Paths, []string{"^gen/"}) {
		t.Fatalf("exclusions lost: %+v", cfg.Exclusions)
	}
}

func TestMigrateForRunEnablesNothingWithoutAFormatter(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, ".golangci.yml", "version: \"2\"\nlinters:\n  enable: [errcheck]\n")
	res, err := migrate.Migrate(migrate.Find(dir))
	if err != nil || res.Config != "" {
		t.Fatalf("golangci-lint run reports no formatter here, got %q %v", res.Config, err)
	}
}

func TestAnUnknownFormatterFailsToLoadNamingIt(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, ".golangci.yml", "version: \"2\"\nformatters:\n  enable: [madeup]\n")
	var out, errOut bytes.Buffer
	err := migrate.Run([]string{"-format", "json", dir}, &out, &errOut)
	if err == nil || errors.Is(err, migrate.ErrNothing) || !strings.Contains(err.Error(), "can't load config: madeup is not a formatter") {
		t.Fatalf("got %v, want the golangci-lint load error naming madeup", err)
	}
	if out.Len() != 0 {
		t.Fatalf("a config that fails to load proposed %q", out.String())
	}
}

func TestMigrateV1DerivesFormattersAsGolangciLintMigrate(t *testing.T) {
	cases := []struct {
		name, golangci string
		want           []string
	}{
		{"enable-all less disable", "linters:\n  enable-all: true\n  disable: [wsl, gci, gofmt]\n", []string{config.GoFumpt, config.GoImports}},
		{"preset import", "linters:\n  disable-all: true\n  presets: [import]\n", []string{config.Gci, config.GoImports}},
		{"preset format less disable", "linters:\n  presets: [format]\n  disable: [gci]\n", []string{config.GoFmt, config.GoFumpt, config.GoImports}},
		{"enable less unknown", "linters:\n  enable: [gofmt, golines, errcheck]\n", []string{config.GoFmt}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			write(t, dir, ".golangci.yml", c.golangci)
			res, err := migrate.Migrate(migrate.Find(dir))
			if err != nil {
				t.Fatal(err)
			}
			cfg, err := config.Parse([]byte(res.Config))
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(cfg.Enable, c.want) {
				t.Errorf("enable = %v, want %v as golangci-lint migrate 2.15.0 writes formatters.enable", cfg.Enable, c.want)
			}
		})
	}
}

func TestMigrateV1WritesTheFormatterExclusionsOfGolangciLintMigrate(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, ".golangci.yml", `linters:
  enable-all: true
issues:
  exclude-generated: strict
  exclude-dirs: [terst]
  exclude-files: [dbg/dbg.go]
  exclude-rules:
    - path: _test\.go
      text: fieldalignment
    - path: ^gen/
      linters: [gofumpt]
`)
	res, err := migrate.Migrate(migrate.Find(dir))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Parse([]byte(res.Config))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"dbg/dbg.go", "terst", "third_party$", "builtin$", "examples$", "^gen/"}
	if !slices.Equal(cfg.Exclusions.Paths, want) || cfg.Exclusions.Generated != config.GeneratedLax {
		t.Errorf("exclusions %+v, want paths %v and generated lax", cfg.Exclusions, want)
	}
	write(t, dir, ".golangci.yml", "linters:\n  enable: [gofmt]\nissues:\n  exclude-dirs-use-default: false\n  exclude-dirs: [terst]\n")
	if res, err = migrate.Migrate(migrate.Find(dir)); err != nil {
		t.Fatal(err)
	}
	if cfg, err = config.Parse([]byte(res.Config)); err != nil || !slices.Equal(cfg.Exclusions.Paths, []string{"terst"}) {
		t.Errorf("exclude-dirs-use-default false: paths %v %v, want only terst", cfg.Exclusions.Paths, err)
	}
}

func TestMigrateV1PlainGofmtKeepsOnlyTheDefaultDirs(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, ".golangci.yml", "linters:\n  enable: [errcheck]\nissues:\n  exclude-dirs: [terst]\n")
	res, err := migrate.MigrateFmt(migrate.Find(dir))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Parse([]byte(res.Config))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(cfg.Exclusions.Paths, []string{"third_party$", "builtin$", "examples$"}) {
		t.Errorf("paths %v: golangci-lint migrate writes exclude-dirs only when a formatter is enabled, the default dirs always", cfg.Exclusions.Paths)
	}
}

func TestMigrateDropsTheGciKeysGolangciLintV2DoesNotRead(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, ".golangci.yml", "version: \"2\"\nformatters:\n  enable: [gci]\n  settings:\n    gci:\n      skip-generated: false\n      sections: [standard, default]\n      custom-order: true\n")
	res, err := migrate.Migrate(migrate.Find(dir))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Parse([]byte(res.Config))
	if err != nil || !cfg.Settings.Gci.CustomOrder || len(cfg.Settings.Gci.Sections) != 2 {
		t.Fatalf("gci settings lost: %+v %v", cfg, err)
	}
	var notes []string
	for _, n := range res.Notes {
		if strings.HasPrefix(n.Setting, "settings.gci") {
			notes = append(notes, n.Status+" "+n.Setting)
		}
	}
	if want := []string{"migrated settings.gci.skip-generated", "migrated settings.gci", "migrated settings.gci.golangci-standard"}; !slices.Equal(notes, want) {
		t.Errorf("notes = %v, want %v", notes, want)
	}
}

func TestMigrateV1KeepsAnUnreadGciKeyPartial(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, ".golangci.yml", "linters:\n  enable: [gci]\nlinters-settings:\n  gci:\n    skip-generated: false\n")
	res, err := migrate.Migrate(migrate.Find(dir))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(res.Notes, func(n migrate.Note) bool { return n.Status == "partial" && n.Setting == "settings.gci" }) {
		t.Errorf("notes = %+v, want settings.gci partial", res.Notes)
	}
}

func migratedGciSections(t *testing.T, golangci string) ([]string, *migrate.Result) {
	t.Helper()
	dir := t.TempDir()
	write(t, dir, ".golangci.yml", golangci)
	res, err := migrate.Migrate(migrate.Find(dir))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Parse([]byte(res.Config))
	if err != nil {
		t.Fatal(err)
	}
	return cfg.Settings.Gci.Sections, res
}

const (
	v2GciSections = "version: \"2\"\nformatters:\n  enable: [gci]\n  settings:\n    gci:\n      sections: "
	v1GciSections = "linters:\n  enable: [gci]\nlinters-settings:\n  gci:\n    sections: "
)

func TestMigrateDecodesGciSectionsOntoTheDefaultListAsGolangciLintDoes(t *testing.T) {
	for in, want := range map[string][]string{
		"[default]":                         {"default", "default"},
		"[standard]":                        {"standard", "default"},
		"[prefix(example.com)]":             {"prefix(example.com)", "default"},
		"[default, standard]":               {"default", "standard"},
		"[standard, default, blank]":        {"standard", "default", "blank"},
		"[default, null]":                   {"default", "default"},
		"[null, default]":                   {"standard", "default"},
		"[null]":                            {"standard", "default"},
		"[default, null, standard]":         {"default", "default", "standard"},
		"[default, standard, null]":         nil,
		`[""]`:                              nil,
		`[bogus, ""]`:                       nil,
		"[]":                                {"standard", "default"},
		"~":                                 nil,
		"{}":                                nil,
		`""`:                                {"standard", "default"},
		"default":                           {"default", "default"},
		`"default,standard"`:                {"default", "standard"},
		`"prefix(example.com),default,dot"`: {"prefix(example.com)", "default", "dot"},
		`"default, standard"`:               {"default", " standard"},
		"[1]":                               {"1", "default"},
		"[true]":                            {"1", "default"},
		"[default, false]":                  {"default", "0"},
		"[1.5]":                             {"1.5", "default"},
		"7":                                 {"7", "default"},
		"true":                              {"1", "default"},
	} {
		got, res := migratedGciSections(t, v2GciSections+in+"\n")
		if !slices.Equal(got, want) {
			t.Errorf("sections %s migrated to %q, want %q", in, got, want)
		}
		if slices.ContainsFunc(res.Notes, func(n migrate.Note) bool { return n.Status == "partial" }) {
			t.Errorf("sections %s: notes = %+v, want none partial", in, res.Notes)
		}
	}
}

func TestMigrateV1DecodesGciSectionsAsGolangciLintMigrateThenRun(t *testing.T) {
	for in, want := range map[string][]string{
		"[default]":                  {"default", "default"},
		"[standard, default, blank]": {"standard", "default", "blank"},
		"[default, null]":            nil,
		"[null, default]":            nil,
		"[null]":                     nil,
		"default":                    {"default", "default"},
		`"default,standard"`:         {"default", "standard"},
		"[true]":                     {"1", "default"},
		"[]":                         nil,
	} {
		got, res := migratedGciSections(t, v1GciSections+in+"\n")
		if !slices.Equal(got, want) {
			t.Errorf("v1 sections %s migrated to %q, want %q", in, got, want)
		}
		if slices.ContainsFunc(res.Notes, func(n migrate.Note) bool { return n.Status == "partial" }) {
			t.Errorf("v1 sections %s: notes = %+v, want none partial", in, res.Notes)
		}
	}
}

func TestMigrateRefusesGciSectionsGolangciLintCannotLoad(t *testing.T) {
	const viper = "can't load config: can't unmarshal config by viper (flags, file): "
	const v1 = "decoding configuration file: decoding failed due to the following error(s):\n\n"
	for in, text := range map[string]string{
		v2GciSections + "[[default]]": viper + "1 error(s) decoding:\n\n* 'formatters.settings.gci.sections[0]' expected type 'string', got unconvertible type '[]interface {}', value: '[default]'",
		v2GciSections + "{a: b}":      viper + "1 error(s) decoding:\n\n* 'formatters.settings.gci.sections[0]' expected type 'string', got unconvertible type 'map[string]interface {}', value: 'map[a:b]'",
		v2GciSections + "[2020-01-02, {}]": viper + "2 error(s) decoding:\n\n" +
			"* 'formatters.settings.gci.sections[0]' expected type 'string', got unconvertible type 'time.Time', value: '2020-01-02 00:00:00 +0000 UTC'\n" +
			"* 'formatters.settings.gci.sections[1]' expected type 'string', got unconvertible type 'map[string]interface {}', value: 'map[]'",
		v1GciSections + "{a: null}":    v1 + "'linters-settings.gci.sections[0]' expected type 'string', got unconvertible type 'map[string]interface {}'",
		v1GciSections + "[2020-01-02]": v1 + "'linters-settings.gci.sections[0]' expected type 'string', got unconvertible type 'time.Time'",
		"version: \"2\"\nformatters:\n  enable: [gofmt]\n  settings:\n    gci:\n      sections: [2020-01-02]": viper + "1 error(s) decoding:\n\n* 'formatters.settings.gci.sections[0]' expected type 'string', got unconvertible type 'time.Time', value: '2020-01-02 00:00:00 +0000 UTC'",
		"version: \"2\"\nformatters:\n  enable: [gofmt]\n  settings: 5":                                       viper + "1 error(s) decoding:\n\n* 'formatters.settings' expected a map, got 'int'",
		"version: \"2\"\nformatters: 5":                                                         viper + "1 error(s) decoding:\n\n* 'formatters' expected a map, got 'int'",
		"version: \"2\"\nlinters: [a]\nformatters:\n  enable: [gofmt]":                          viper + "1 error(s) decoding:\n\n* 'linters' expected a map, got 'slice'",
		"version: \"2\"\nformatters.enable: [gofmt]\nformatters.settings.gofmt.simplify: maybe": viper + "1 error(s) decoding:\n\n* cannot parse 'formatters.settings.gofmt.simplify' as bool: strconv.ParseBool: parsing \"maybe\": invalid syntax",
		"version: \"2\"\nlinters:\n  settings:\n    dupl:\n      threshold: nope\nformatters:\n  enable: [gofmt]\n  settings:\n    golines:\n      max-len: wide": viper + "2 error(s) decoding:\n\n" +
			"* cannot parse 'formatters.settings.golines.max-len' as int: strconv.ParseInt: parsing \"wide\": invalid syntax\n" +
			"* cannot parse 'linters.settings.dupl.threshold' as int: strconv.ParseInt: parsing \"nope\": invalid syntax",
	} {
		dir := t.TempDir()
		write(t, dir, ".golangci.yml", in+"\n")
		_, err := migrate.Migrate(migrate.Find(dir))
		le := (*migrate.LoadError)(nil)
		if !errors.As(err, &le) || le.Text != text || le.Migrate != strings.HasPrefix(in, "linters") {
			t.Errorf("%s: golangci-lint refuses to load it with\n%s\ngot %#v", in, text, err)
		}
	}
}

func TestMigrateReadsGciSectionsOfNullLeavesAsViperOmitsThem(t *testing.T) {
	got, res := migratedGciSections(t, v2GciSections+"{a: null}\n")
	if got != nil || slices.ContainsFunc(res.Notes, func(n migrate.Note) bool { return n.Status != "migrated" }) {
		t.Errorf("sections {a: null} migrated to %q with notes %+v, want the defaults and every note migrated", got, res.Notes)
	}
}

func TestMigrateFoldsKeysAsViperDoes(t *testing.T) {
	for _, in := range []string{
		"Version: \"2\"\nFormatters:\n  Enable: [gci]\n  Settings:\n    GCI:\n      Sections: [prefix(github.com)]\n",
		"LINTERS:\n  ENABLE: [gci]\nLinters-Settings:\n  Gci:\n    SECTIONS: [prefix(github.com)]\n",
	} {
		got, _ := migratedGciSections(t, in)
		if want := []string{"prefix(github.com)", "default"}; !slices.Equal(got, want) {
			t.Errorf("%s: migrated to %q, want %q", in, got, want)
		}
	}
}

func TestMigrateCarriesGolangciLintsStandardTable(t *testing.T) {
	for _, in := range []string{v2GciSections + "[standard]\n", v1GciSections + "[standard]\n"} {
		dir := t.TempDir()
		write(t, dir, ".golangci.yml", in)
		res, err := migrate.Migrate(migrate.Find(dir))
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := config.Parse([]byte(res.Config))
		if err != nil || !cfg.Settings.Gci.GolangciStandard {
			t.Errorf("%s: the migrated config must keep golangci-lint's standard table:\n%s%v", in, res.Config, err)
		}
	}
}

func TestMigrateV1LoadsTheSettingsGolangciLintMigrateRewrites(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, ".golangci.yml", "linters:\n  disable-all: true\n  enable: [gofmt, forbidigo]\nlinters-settings:\n  forbidigo:\n    forbid:\n      - ^x$\n      - p: a\n        msg: b\n"+
		"  stylecheck:\n    checks: [ST1003]\n    initialisms: [ACL]\n  gosimple:\n    checks: [\"*\"]\n  staticcheck:\n    checks: [SA1000]\n  misspell:\n    ignore-words: [someword]\n"+
		"  goconst:\n    ignore-tests: true\n  tagliatelle:\n    case:\n      overrides:\n        - pkg: a\n          rules: {json: snake}\n")
	res, err := migrate.Migrate(migrate.Find(dir))
	if err != nil {
		t.Fatalf("golangci-lint migrate rewrites these version 1 settings and golangci-lint 2.15.0 loads the result: %v", err)
	}
	if !slices.Equal(res.Migrated(), []string{"gofmt"}) {
		t.Errorf("migrated %v, want gofmt", res.Migrated())
	}
}

func TestMigrateReadsFormattersEnableAsTheBoundFlagOfGolangciLintFmt(t *testing.T) {
	migrated := func(in string) (*migrate.Result, error) {
		dir, name := t.TempDir(), ".golangci.yml"
		if strings.HasPrefix(in, "{") {
			name = ".golangci.json"
		}
		write(t, dir, name, in)
		return migrate.MigrateFmt(migrate.Find(dir))
	}
	for in, same := range map[string]string{
		"version: \"2\"\nformatters:\n  enable: {}\n":                "version: \"2\"\nformatters:\n  enable: []\n",
		"version: \"2\"\nformatters:\n  enable: gofmt\n":             "version: \"2\"\nformatters:\n  enable: [gofmt]\n",
		"version: \"2\"\nformatters:\n  enable: \"gofmt,gofumpt\"\n": "version: \"2\"\nformatters:\n  enable: [gofmt, gofumpt]\n",
		"{\"version\": 2, \"formatters\": {\"enable\": [\"gofumpt\"], \"settings\": {\"gofumpt\": {\"extra-rules\": \"no\", \"extra-rules\": true}}}}\n": "version: \"2\"\nformatters:\n  enable: [gofumpt]\n  settings:\n    gofumpt:\n      extra-rules: true\n",
		"version: \"2\"\nformatters:\n  enable: [gofmt]\n  settings:\n    gofmt:\n      rewrite-rules: [{Pattern: \"interface{}\", Replacement: any}]\n": "version: \"2\"\nformatters:\n  enable: [gofmt]\n  settings:\n    gofmt:\n      rewrite-rules: [{pattern: \"interface{}\", replacement: any}]\n",
	} {
		got, err := migrated(in)
		if err != nil {
			t.Fatalf("%s: golangci-lint 2.15.0 fmt loads it, vxfmt refuses it: %v", in, err)
		}
		want, err := migrated(same)
		if err != nil {
			t.Fatal(err)
		}
		if got.Config != want.Config {
			t.Errorf("%s: golangci-lint 2.15.0 fmt reads it as\n%s\nvxfmt migrated\n%s\nwant\n%s", in, same, got.Config, want.Config)
		}
	}
}
