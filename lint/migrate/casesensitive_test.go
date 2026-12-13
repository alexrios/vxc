package migrate_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/lint/migrate"
)

func migrateV1Issues(t *testing.T, issues string) string {
	t.Helper()
	dir := t.TempDir()
	cfg := "linters:\n  disable-all: true\n  enable: [gochecknoinits]\nissues:\n" + issues
	if err := os.WriteFile(filepath.Join(dir, ".golangci.yml"), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	res, ok, err := migrate.Golangci(dir, dir)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("no golangci-lint config read")
	}
	return res.Config
}

func TestV1ExcludeRulesMatchTextAndSourceCaseInsensitively(t *testing.T) {
	tests := []struct {
		name, issues string
		folded       []string
		kept         []string
	}{
		{
			name:   "text is folded by default",
			issues: "  exclude-rules:\n    - linters: [gochecknoinits]\n      text: \"DON'T USE\"\n",
			folded: []string{"(?i)DON'T USE"},
		},
		{
			name:   "source is folded by default",
			issues: "  exclude-rules:\n    - linters: [gochecknoinits]\n      source: \"FUNC INIT\"\n",
			folded: []string{"(?i)FUNC INIT"},
		},
		{
			name:   "exclude-case-sensitive true keeps the case",
			issues: "  exclude-rules:\n    - linters: [gochecknoinits]\n      text: \"DON'T USE\"\n  exclude-case-sensitive: true\n",
			kept:   []string{"DON'T USE"},
		},
		{
			name:   "exclude-case-sensitive false folds the case",
			issues: "  exclude-rules:\n    - linters: [gochecknoinits]\n      text: \"DON'T USE\"\n  exclude-case-sensitive: false\n",
			folded: []string{"(?i)DON'T USE"},
		},
		{
			name:   "path is never folded",
			issues: "  exclude-rules:\n    - linters: [gochecknoinits]\n      path: \"^A/\"\n",
			kept:   []string{"^A/"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := migrateV1Issues(t, tc.issues)
			for _, want := range tc.folded {
				if !strings.Contains(got, want) {
					t.Errorf("migrated config lacks %q:\n%s", want, got)
				}
			}
			for _, want := range tc.kept {
				if !strings.Contains(got, want) {
					t.Errorf("migrated config lacks %q:\n%s", want, got)
				}
			}
			for _, k := range tc.kept {
				if len(tc.folded) == 0 && strings.Contains(got, "(?i)"+k) {
					t.Errorf("migrated config folds the case of %q, want it kept:\n%s", k, got)
				}
			}
		})
	}
}

func TestV1ExcludeMessageFiltersBecomeTextExclusions(t *testing.T) {
	for _, c := range []struct{ issues, want string }{
		{"  exclude: [\"DON'T USE\"]\n", "(?i)DON'T USE"},
		{"  exclude: [\"DON'T USE\"]\n  exclude-case-sensitive: true\n", "DON'T USE"},
	} {
		if got := migrateV1Issues(t, c.issues); !strings.Contains(got, c.want) {
			t.Errorf("issues %q: config lacks %q:\n%s", c.issues, c.want, got)
		}
	}
}
