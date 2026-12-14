package app

import (
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

func (d *delegation) setupLinters(as []typedapi.Entry, settings map[string]map[string]any, errOut io.Writer) ([]typedapi.Entry, int) {
	logged := 0
	as = slices.DeleteFunc(as, func(a typedapi.Entry) bool {
		switch a.Name {
		case "exhaustruct":
			if os.Getenv("GL_TEST_RUN") != "1" {
				fmt.Fprintln(errOut, `level=warning msg="The linter 'exhaustruct' is deprecated (since v2.13.0) due to: new major version. Replaced by exhaustruct_v5."`)
			}
		case "gomodguard":
			if s, err := typedapi.DecodeLoose[typedapi.GomodguardSettings](a.Name, settings[a.Name]); err == nil && os.Getenv("GL_TEST_RUN") != "1" {
				warnGomodguard(errOut, s)
			}
		case "wsl":
			if s, err := typedapi.DecodeSettings[typedapi.WslSettings](a.Name, settings[a.Name]); err == nil && os.Getenv("GL_TEST_RUN") != "1" {
				warnWSL(errOut, s)
			}
		case "importas":
			s, err := typedapi.DecodeSettings[typedapi.ImportasSettings](a.Name, settings[a.Name])
			if err == nil {
				for _, alias := range s.Alias {
					if alias.Pkg == "" {
						fmt.Fprintf(errOut, "level=error msg=%q\n", "[linters_context] invalid configuration, empty package: pkg= alias="+alias.Alias)
						logged++
					}
				}
			}
		case "revive":
			s, err := typedapi.DecodeSettings[typedapi.ReviveSettings](a.Name, settings[a.Name])
			d.reviveSeverity = reviveSeverity(s)
			if err == nil && slices.ContainsFunc(s.Rules, func(r typedapi.ReviveRule) bool { return r.Name == "" }) {
				fmt.Fprintln(errOut, `level=error msg="[linters_context] setup revive: cannot find rule: "`)
				logged++
				return true
			}
		}
		return false
	})
	return as, logged
}

func warnWSL(w io.Writer, s typedapi.WslSettings) {
	fmt.Fprintln(w, `level=warning msg="The linter 'wsl' is deprecated (since v2.2.0) due to: new major version. Replaced by wsl_v5."`)
	for _, opt := range []struct {
		name    string
		enabled bool
	}{
		{"allow-multiline-assign", s.AllowMultilineAssign.Or(true)},
		{"allow-trailing-comment", bool(s.AllowTrailingComment)},
		{"allow-separated-leading-comment", bool(s.AllowSeparatedLeadingComment)},
	} {
		if opt.enabled {
			fmt.Fprintf(w, "level=warning msg=\"[linter] `%s` is deprecated and always allowed in wsl >= v5\"\n", opt.name)
		}
	}
	var enable, disable []string
	if s.ForceShortDeclCuddling {
		enable = append(enable, "assign-exclusive")
	}
	if !s.AllowAssignAndCall.Or(true) {
		enable = append(enable, "assign-expr")
	}
	if s.ForceErrCuddling {
		enable = append(enable, "err")
	}
	if !s.StrictAppend.Or(true) {
		disable = append(disable, "append")
	}
	if s.AllowAssignAndAnything {
		disable = append(disable, "assign")
	}
	if s.AllowCuddleDeclarations {
		disable = append(disable, "decl")
	}
	var msg strings.Builder
	msg.WriteString(`Suggested new configuration:
linters:
  enable:
    - wsl_v5
  settings:
    wsl_v5:
      allow-first-in-block: true
      allow-whole-block: false
      branch-max-lines: 2
`)
	if s.ForceCaseTrailingWhitespace != 0 {
		fmt.Fprintf(&msg, "      case-max-lines: %d\n", s.ForceCaseTrailingWhitespace)
	}
	if len(enable) > 0 {
		fmt.Fprintf(&msg, "      enable:\n        - %s\n", strings.Join(enable, "\n        - "))
	}
	if len(disable) > 0 {
		fmt.Fprintf(&msg, "      disable:\n        - %s\n", strings.Join(disable, "\n        - "))
	}
	fmt.Fprintf(w, "level=warning msg=%q\n", msg.String())
}

func warnGomodguard(w io.Writer, s typedapi.GomodguardSettings) {
	fmt.Fprintln(w, `level=warning msg="The linter 'gomodguard' is deprecated (since v2.12.0) due to: new major version. Replaced by gomodguard_v2."`)
	type module struct {
		Module          string   `yaml:"module,omitempty"`
		MatchType       string   `yaml:"match-type,omitempty"`
		Recommendations []string `yaml:"recommendations,omitempty"`
		Reason          string   `yaml:"reason,omitempty"`
	}
	var next struct {
		Allowed                []module `yaml:"allowed,omitempty"`
		Blocked                []module `yaml:"blocked,omitempty"`
		LocalReplaceDirectives bool     `yaml:"local-replace-directives,omitempty"`
	}
	for _, name := range s.Allowed.Modules {
		next.Allowed = append(next.Allowed, module{Module: name})
	}
	for _, domain := range s.Allowed.Domains {
		next.Allowed = append(next.Allowed, module{Module: domain + "/.*", MatchType: "regex"})
	}
	for _, blocked := range s.Blocked.Modules {
		for _, name := range slices.Sorted(maps.Keys(blocked)) {
			rule := blocked[name]
			next.Blocked = append(next.Blocked, module{Module: name, Recommendations: rule.Recommendations, Reason: rule.Reason})
		}
	}
	next.LocalReplaceDirectives = s.Blocked.LocalReplaceDirectives
	linters := map[string]any{"enable": []string{"gomodguard_v2"}}
	if len(next.Allowed)+len(s.Blocked.Modules) > 0 || next.LocalReplaceDirectives {
		linters["settings"] = map[string]any{"gomodguard_v2": next}
	}
	var msg strings.Builder
	msg.WriteString("Suggested new configuration:\n")
	enc := yaml.NewEncoder(&msg)
	enc.SetIndent(2)
	if err := enc.Encode(map[string]any{"linters": linters}); err != nil {
		fmt.Fprintf(w, "level=error msg=%q\n", "New configuration suggestion error: "+err.Error())
		return
	}
	fmt.Fprintf(w, "level=warning msg=%q\n", msg.String())
}
