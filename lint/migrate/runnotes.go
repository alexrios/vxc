package migrate

import (
	"slices"
	"sort"

	"github.com/versatile-sh/vxc/kit/output"
)

func (d *doc) strictBool(m map[string]any, path, key string) bool {
	v, err := looseBool(m[key])
	if err != nil {
		d.failf(key, "cannot parse '%s' as bool: %v", path, err)
	}
	return v
}

func (p *plan) keyNotes(d *doc, m map[string]any, source string) {
	run, issues := d.obj(m, "run"), d.obj(m, "issues")
	for _, k := range []struct{ key, msg string }{
		{"allow-parallel-runners", "vxlint takes no lock and runs beside any other run"},
		{"allow-serial-runners", "vxlint takes no lock and runs beside any other run"},
		{"enable-build-vcs", "vxlint does not build the packages it loads, so the flag changes nothing"},
	} {
		if run[k.key] != nil && d.strictBool(run, "run."+k.key, k.key) {
			p.add(source, "run."+k.key, "", Migrated, k.msg)
		}
	}
	if run["concurrency"] != nil {
		p.add(source, "run.concurrency", "", Migrated, "vxlint sizes its own workers; the value changes speed, never the findings")
	}
	if run["modules-download-mode"] != nil {
		p.add(source, "run.modules-download-mode", "", Partial, "vxc.yml has no modules setting: vxlint applies it when it reads this golangci-lint config, else export GOFLAGS=-mod=<mode>")
	}
	if issues["fix"] != nil && d.strictBool(issues, "issues.fix", "fix") {
		p.add(source, "issues.fix", "", Unsupported, "vxlint never rewrites files from a config; golangci-lint would apply the fixes")
	}
	if run["timeout"] != nil {
		p.add(source, "run.timeout", "", Migrated, "the run stops with exit status 4 when it takes longer, as golangci-lint does; -timeout beats it")
	}
	if d.str(m, "version") == "2" {
		p.formatNotes(d, d.obj(d.obj(m, "output"), "formats"), source)
		return
	}
	p.v1KeyNotes(d, m, source)
	p.formatNotes(d, d.obj(v1Output(d, d.obj(m, "output")), "formats"), source)
}

func (p *plan) v1KeyNotes(d *doc, m map[string]any, source string) {
	issues, exclusions := d.obj(m, "issues"), d.obj(d.obj(m, "linters"), "exclusions")
	settings := d.obj(m, "linters-settings")
	const generated = "vxlint does not apply the golangci-lint 1.64 generated-file exclusions; its own rules skip only files with the go/ast generated marker"
	const presets = "vxlint does not apply the golangci-lint 1.64 predefined exclusions"
	for _, k := range []struct {
		key, note string
		set       bool
	}{
		{"issues.exclude-generated-strict", generated, issues["exclude-generated-strict"] != nil},
		{"linters.exclusions.generated", generated, exclusions["generated"] != nil},
		{"linters.exclusions.default", presets, exclusions["default"] != nil},
		{"linters-settings.gosimple.go", "vxlint does not read this golangci-lint 1.64 setting", d.obj(settings, "gosimple")["go"] != nil},
		{"linters-settings.staticcheck.go", "vxlint does not read this golangci-lint 1.64 setting", d.obj(settings, "staticcheck")["go"] != nil},
		{"linters-settings.stylecheck.go", "vxlint does not read this golangci-lint 1.64 setting", d.obj(settings, "stylecheck")["go"] != nil},
		{"linters-settings.gomnd", "golangci-lint migrate drops the settings written under the old name gomnd, so mnd runs with its defaults; write them under mnd", settings["gomnd"] != nil},
		{"linters-settings.tenv", "tenv is deprecated: golangci-lint migrate drops it and its settings; usetesting replaces it", settings["tenv"] != nil},
		{"linters-settings.gosmopolitan.ignore-tests", "vxlint does not read it; golangci-lint 2.15.0 ignores it too and lints test files either way", d.obj(settings, "gosmopolitan")["ignore-tests"] != nil},
	} {
		if k.set {
			p.add(source, k.key, "", Unsupported, k.note)
		}
	}
}

func (p *plan) formatNotes(d *doc, formats map[string]any, source string) {
	names := make([]string, 0, len(formats))
	for n := range formats {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		f := d.obj(formats, n)
		if !slices.Contains(append(output.GolangciFormats, "text"), n) {
			p.add(source, "output.formats."+n, "", Unsupported, "vxlint has no "+n+" format")
			continue
		}
		if n == "junit-xml" && f["extended"] != nil {
			d.strictBool(f, "output.formats.junit-xml.extended", "extended")
		}
	}
}
