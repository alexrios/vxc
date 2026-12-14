package migrate

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strings"

	"golang.org/x/mod/modfile"

	"github.com/versatile-sh/vxc/kit/nolint"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

func (p *plan) useTyped(source, linter string, names []string, st Status, note string) {
	if len(names) == 0 {
		return
	}
	p.add(source, linter, "typed: "+strings.Join(names, ", "), st, note)
	for _, n := range names {
		if !slices.Contains(p.typed, n) {
			p.typed = append(p.typed, n)
		}
	}
	slices.Sort(p.typed)
}

func (p *plan) govet(d *doc, s map[string]any, source, goVersion string) bool {
	settings := d.obj(s, "settings")
	if goVersion == "" && p.delegateGaps && len(settings) != 0 {
		goVersion = govetModuleVersion(p.modRoot)
	}
	supported := typedapi.Members()["govet"]
	enable, disable := d.strs(s, "enable"), d.strs(s, "disable")
	var on []string
	for _, n := range supported {
		switch {
		case n == "loopclosure" && goAtLeast(goVersion, "1.22"):
		case d.flag(s, "enable-all"):
			if !slices.Contains(disable, n) {
				on = append(on, n)
			}
		case slices.Contains(enable, n):
			on = append(on, n)
		case slices.Contains(disable, n), d.flag(s, "disable-all"):
		case slices.Contains(typedapi.Groups()["govet"], n):
			on = append(on, n)
		}
	}
	names := slices.Sorted(maps.Keys(settings))
	for _, name := range names {
		if !slices.Contains(on, name) {
			if p.delegateGaps && d.err == nil {
				d.err = govetConfigError(fmt.Sprintf("settings key %q must be valid analyzer name, valid analyzers: %v", name, on))
			}
			return false
		}
	}
	var notes []string
	bad := slices.DeleteFunc(slices.Clone(enable), func(n string) bool { return n == "" || slices.Contains(supported, n) })
	if len(bad) > 0 && !p.delegateGaps {
		notes = append(notes, "unknown analyzers "+strings.Join(bad, ", "))
	}
	notes = append(notes, p.govetSettings(d, settings, names)...)
	st := Migrated
	if len(notes) > 0 {
		st = Partial
	}
	if slices.Equal(on, typedapi.Groups()["govet"]) {
		on = []string{"govet"}
	}
	if len(on) == 0 {
		p.add(source, "govet", "typecheck", st, strings.Join(notes, "; "))
	} else {
		p.useTyped(source, "govet", on, st, strings.Join(notes, "; "))
	}
	return true
}

func govetModuleVersion(root string) string {
	data, err := fs.ReadFile(os.DirFS(root), "go.mod")
	if err != nil {
		return ""
	}
	m, err := modfile.ParseLax("go.mod", data, nil)
	if err != nil {
		return ""
	}
	if m.Toolchain != nil {
		return m.Toolchain.Name
	}
	if m.Go != nil {
		return m.Go.Version
	}
	return ""
}

func govetConfigError(reason string) error {
	msg := "failed to pre-run govet: failed to configure analyzers: " + reason
	warning := logWarning("runner", "Can't run linter goanalysis_metalinter: "+msg)
	return fmt.Errorf("%s\nlevel=error msg=%q", warning, "Running error: can't run linter goanalysis_metalinter\n"+msg)
}

func govetFlagError(name string, opts map[string]any) error {
	valid := typedapi.GovetSettings[name]
	reason := "analyzer doesn't have settings"
	for _, key := range slices.Sorted(maps.Keys(opts)) {
		if len(valid) > 0 && !slices.Contains(valid, key) {
			reason = fmt.Sprintf("analyzer doesn't have setting %q, valid settings: %v", key, valid)
			break
		}
	}
	return govetConfigError("failed to configure analyzer " + name + ": " + reason)
}

func (p *plan) govetSettings(d *doc, settings map[string]any, names []string) []string {
	var notes []string
	for _, name := range names {
		opts := d.obj(settings, name)
		if _, err := typedapi.GovetFlags(name, opts); err != nil {
			if p.delegateGaps && d.err == nil {
				d.err = govetFlagError(name, opts)
				return nil
			}
			notes = append(notes, err.Error()+"; the analyzer runs with its defaults")
			continue
		}
		if len(opts) == 0 {
			continue
		}
		if p.typedOpts == nil {
			p.typedOpts = map[string]map[string]any{}
		}
		p.typedOpts[name] = opts
	}
	return notes
}

func staticcheckSettingsIgnored(s map[string]any) bool {
	for _, k := range []string{"checks", "initialisms", "dot-import-whitelist", "http-status-code-whitelist"} {
		if s[k] == nil {
			return false
		}
	}
	return true
}

func staticcheckListed(d *doc, s map[string]any) []string {
	if s["checks"] == nil || staticcheckSettingsIgnored(s) {
		return nil
	}
	if checks := d.strs(s, "checks"); checks != nil {
		return checks
	}
	return []string{}
}

func (p *plan) staticcheckSettings(s map[string]any) {
	p.ignoreStaticcheckConf()
	if staticcheckSettingsIgnored(s) {
		return
	}
	for _, k := range []string{"initialisms", "dot-import-whitelist", "http-status-code-whitelist"} {
		if v, ok := s[k]; ok {
			p.typedOpts["staticcheck"][k] = v
		}
	}
}

func (p *plan) ignoreStaticcheckConf() {
	if p.typedOpts == nil {
		p.typedOpts = map[string]map[string]any{}
	}
	if p.typedOpts["staticcheck"] == nil {
		p.typedOpts["staticcheck"] = map[string]any{}
	}
}

func matchCheck(c, n string) bool {
	prefix, glob := strings.CutSuffix(c, "*")
	switch {
	case c == "all" || c == "*":
		return true
	case !glob:
		return c == n
	case !strings.ContainsAny(prefix, "0123456789"):
		return strings.TrimRight(n, "0123456789") == prefix
	}
	return strings.HasPrefix(n, prefix)
}

func staticcheckChecks(checks []string) []string {
	all := typedapi.Members()["staticcheck"]
	if checks == nil {
		checks = []string{"all", "-ST1000", "-ST1003", "-ST1016", "-ST1020", "-ST1021", "-ST1022"}
	}
	on := map[string]bool{}
	for _, c := range checks {
		neg := strings.HasPrefix(c, "-")
		c = strings.TrimPrefix(c, "-")
		for _, n := range all {
			if matchCheck(c, n) {
				on[n] = !neg
			}
		}
	}
	var out []string
	for _, n := range all {
		if on[n] {
			out = append(out, n)
		}
	}
	if slices.Equal(out, typedapi.Groups()["staticcheck"]) {
		return []string{"staticcheck"}
	}
	return out
}

func (p *plan) nolintlint(d *doc, s map[string]any, use func(string, string, Status, string)) {
	o := nolint.Options{AllowUnused: d.flag(s, "allow-unused"), RequireExplanation: d.flag(s, "require-explanation"), RequireSpecific: d.flag(s, "require-specific")}
	o.AllowNoExplanation = d.weakStrs(s, "allow-no-explanation")
	if o.AllowUnused || o.Style() || len(o.AllowNoExplanation) > 0 {
		p.nolint = &o
	}
	use("nolintlint", "nolint-unused", Migrated, "")
}
