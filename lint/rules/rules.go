// Package rules builds every syntax rule of vxlint in its fixed order from the per-rule options of the configuration file.
package rules

import (
	"errors"
	"slices"

	"github.com/versatile-sh/vxc/kit/config"
	"github.com/versatile-sh/vxc/kit/nolint"
	"github.com/versatile-sh/vxc/kit/port"
	"github.com/versatile-sh/vxc/lint/rules/adrref"
	"github.com/versatile-sh/vxc/lint/rules/blankassign"
	"github.com/versatile-sh/vxc/lint/rules/clockseam"
	"github.com/versatile-sh/vxc/lint/rules/declgroups"
	"github.com/versatile-sh/vxc/lint/rules/denyimport"
	"github.com/versatile-sh/vxc/lint/rules/doccomment"
	"github.com/versatile-sh/vxc/lint/rules/envroot"
	"github.com/versatile-sh/vxc/lint/rules/fileheader"
	"github.com/versatile-sh/vxc/lint/rules/forbidcall"
	"github.com/versatile-sh/vxc/lint/rules/hotfmt"
	"github.com/versatile-sh/vxc/lint/rules/hotregexp"
	"github.com/versatile-sh/vxc/lint/rules/importpolicy"
	"github.com/versatile-sh/vxc/lint/rules/layout"
	"github.com/versatile-sh/vxc/lint/rules/maxlinelength"
	"github.com/versatile-sh/vxc/lint/rules/namedresult"
	"github.com/versatile-sh/vxc/lint/rules/noinit"
	"github.com/versatile-sh/vxc/lint/rules/silentskip"
	"github.com/versatile-sh/vxc/lint/rules/sliceremove"
)

// Options holds the per-rule options of the file, one field per configurable rule.
type Options struct {
	ClockSeam     clockseam.Options     `yaml:"clock-seam"`
	EnvRoot       envroot.Options       `yaml:"env-root"`
	Layout        layout.Options        `yaml:"layout"`
	ForbidCall    forbidcall.Options    `yaml:"forbid-call"`
	DenyImport    denyimport.Options    `yaml:"deny-import"`
	HotRegexp     hotregexp.Options     `yaml:"regexp-on-hot-path"`
	HotFmt        hotfmt.Options        `yaml:"fmt-on-hot-path"`
	MaxLineLength maxlinelength.Options `yaml:"max-line-length"`
	FileHeader    fileheader.Options    `yaml:"file-header"`
	Nolint        nolint.Options        `yaml:"nolint-unused"`
	ImportPolicy  importpolicy.Options  `yaml:"import-policy"`
	BlankAssign   blankassign.Options   `yaml:"blank-assign"`
	NamedResult   namedresult.Options   `yaml:"named-result"`
	DeclGroups    declgroups.Options    `yaml:"decl-groups"`
}

// Build returns every syntax rule in its fixed order, configured with the options; the zero Options give the shared defaults.
func Build(o Options) ([]port.SyntaxRule, error) {
	forbid, err1 := forbidcall.Rule{}.Configure(o.ForbidCall)
	deny, err2 := denyimport.Rule{}.Configure(o.DenyImport)
	re, err3 := hotregexp.Rule{}.Configure(o.HotRegexp)
	format, err4 := hotfmt.Rule{}.Configure(o.HotFmt)
	header, err7 := fileheader.Rule{}.Configure(o.FileHeader)
	policy, err6 := importpolicy.Rule{}.Configure(o.ImportPolicy)
	long, err5 := maxlinelength.Rule{}.Configure(o.MaxLineLength)
	rules := []port.SyntaxRule{doccomment.Rule{}, adrref.Rule{}, clockseam.Rule{}.Configure(o.ClockSeam), envroot.Rule{}.Configure(o.EnvRoot),
		layout.Rule{}.Configure(o.Layout), noinit.Rule{}, forbid, deny, sliceremove.Rule{}, re, format, long, blankassign.Rule{}.Configure(o.BlankAssign), namedresult.Rule{}.Configure(o.NamedResult), policy, header, declgroups.Rule{}.Configure(o.DeclGroups), silentskip.Rule{}}
	var errs []error
	for _, e := range []*config.OptionError{{Rule: forbidcall.Name, Err: err1}, {Rule: denyimport.Name, Err: err2}, {Rule: hotregexp.Name, Err: err3}, {Rule: hotfmt.Name, Err: err4}, {Rule: maxlinelength.Name, Err: err5}, {Rule: importpolicy.Name, Err: err6}, {Rule: fileheader.Name, Err: err7}} {
		if e.Err != nil {
			errs = append(errs, e)
		}
	}
	return rules, errors.Join(errs...)
}

// Names returns the id of every syntax rule in Build order.
func Names() []string {
	rules, _ := Build(Options{})
	names := make([]string, len(rules))
	for i, r := range rules {
		names[i] = r.Name()
	}
	return names
}

// Schema is the rule ids, categories, presets, settings and the options check that kit/config parses a .vxlint.yml against.
func Schema() config.Schema[Options] {
	return config.Schema[Options]{
		Rules:      Names(),
		Categories: Categories,
		Off:        Off(),
		Presets:    Presets,
		Settings:   Settings,
		Check:      func(o Options) error { _, err := Build(o); return err },
	}
}

// Default returns every syntax rule with the default options, in the fixed order.
func Default() []port.SyntaxRule {
	rules, _ := Build(Options{})
	return rules
}

// OptIn are the rules outside perf that run only when a configuration file or -rules turns them on, as golangci-lint
// leaves them out of its default set.
var OptIn = []string{maxlinelength.Name, blankassign.Name, namedresult.Name, importpolicy.Name, fileheader.Name, declgroups.Name}

// Off returns the ids of the rules that run only when a configuration file or -rules turns them on: the perf rules and OptIn.
func Off() []string {
	var ids []string
	for _, name := range Names() {
		if Categories[name] == "perf" || slices.Contains(OptIn, name) {
			ids = append(ids, name)
		}
	}
	return ids
}

// Unconfigured returns the syntax rules a run with no configuration file uses: Default without the Off rules.
func Unconfigured() []port.SyntaxRule {
	off := Off()
	return slices.DeleteFunc(Default(), func(r port.SyntaxRule) bool { return slices.Contains(off, r.Name()) })
}

// DefaultRun returns Default without the OptIn rules: the set whose cost a default run is held to.
func DefaultRun() []port.SyntaxRule {
	return slices.DeleteFunc(Default(), func(r port.SyntaxRule) bool { return slices.Contains(OptIn, r.Name()) })
}

// OptInRules returns only the OptIn rules, with the default options.
func OptInRules() []port.SyntaxRule {
	return slices.DeleteFunc(Default(), func(r port.SyntaxRule) bool { return !slices.Contains(OptIn, r.Name()) })
}
