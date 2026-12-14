package app_test

import (
	"strings"
	"testing"

	fmtapp "github.com/versatile-sh/vxc/fmt/app"
	"github.com/versatile-sh/vxc/lint/app"
	"github.com/versatile-sh/vxc/lint/app/typedhost"
)

func TestNativeLinterSetupMessages(t *testing.T) {
	t.Setenv("GL_TEST_RUN", "")
	const deprecated = `level=warning msg="The linter 'exhaustruct' is deprecated (since v2.13.0) due to: new major version. Replaced by exhaustruct_v5."` + "\n"
	const checker = "testifylint: build checkers: all checkers were disabled, but no one checker was enabled: at least one must be enabled"
	for _, tc := range []struct {
		name, config, stderr string
		code                 int
	}{
		{"exhaustruct", "  enable: [exhaustruct]\n", deprecated, 0},
		{"ordered advice", `  enable: [wsl, exhaustruct]
  settings:
    wsl:
      allow-multiline-assign: false
      force-short-decl-cuddling: true
      force-err-cuddling: true
      strict-append: false
      allow-cuddle-declarations: true
`, deprecated + `level=warning msg="The linter 'wsl' is deprecated (since v2.2.0) due to: new major version. Replaced by wsl_v5."
level=warning msg="Suggested new configuration:\nlinters:\n  enable:\n    - wsl_v5\n  settings:\n    wsl_v5:\n      allow-first-in-block: true\n      allow-whole-block: false\n      branch-max-lines: 2\n      enable:\n        - assign-exclusive\n        - err\n      disable:\n        - append\n        - decl\n"
`, 0},
		{"importas", `  enable: [importas]
  settings:
    importas:
      alias: [{alias: other}]
`, `level=error msg="[linters_context] invalid configuration, empty package: pkg= alias=other"
`, 7},
		{"gomodguard suggestion", `  enable: [gomodguard]
  settings:
    gomodguard:
      allowed: {domains: [example.org]}
      blocked:
        modules:
          - example.org/a: {recommendations: [example.org/b], reason: 'use: b'}
        local-replace-directives: true
`, `level=warning msg="The linter 'gomodguard' is deprecated (since v2.12.0) due to: new major version. Replaced by gomodguard_v2."
level=warning msg="Suggested new configuration:\nlinters:\n  enable:\n    - gomodguard_v2\n  settings:\n    gomodguard_v2:\n      allowed:\n        - module: example.org/.*\n          match-type: regex\n      blocked:\n        - module: example.org/a\n          recommendations:\n            - example.org/b\n          reason: 'use: b'\n      local-replace-directives: true\n"
`, 0},
		{"testifylint", `  enable: [testifylint]
  settings:
    testifylint: {disable-all: true}
`, `level=warning msg="[runner] Can't run linter goanalysis_metalinter: ` + checker + `"
level=error msg="Running error: can't run linter goanalysis_metalinter\n` + checker + `"
`, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(fixture(t, map[string]string{
				"a.go":          "package p\n",
				".golangci.yml": "version: \"2\"\nlinters:\n  default: none\n" + tc.config,
			}))
			var out, stderr strings.Builder
			tool := app.Tool{Host: typedhost.Host{}, Format: fmtapp.Check}
			code := tool.Main("vxlint", []string{"-no-cache", "."}, &out, &stderr)
			want := ""
			if tc.code != 3 {
				want = "0 issues.\n"
			}
			if code != tc.code || out.String() != want || stderr.String() != tc.stderr {
				t.Fatalf("exit %d, stdout %q, stderr %q, want %d, %q, %q", code, out.String(), stderr.String(), tc.code, want, tc.stderr)
			}
		})
	}
}
