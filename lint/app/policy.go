package app

import (
	"bytes"
	"errors"
	"fmt"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/vxc/kit/config"
	"github.com/versatile-sh/vxc/kit/debug"
	"github.com/versatile-sh/vxc/kit/golangcisettings"
	"github.com/versatile-sh/vxc/kit/memory"
	"github.com/versatile-sh/vxc/kit/nolint"
	"github.com/versatile-sh/vxc/kit/port"
	"github.com/versatile-sh/vxc/lint/migrate"
	"github.com/versatile-sh/vxc/lint/rules"
	"github.com/versatile-sh/vxc/lint/service"
)

// DefaultMemory is vxlint's collector target and soft limit (auto, 2 GiB when the machine reports none) when neither the environment nor a memory: section sets them.
var DefaultMemory = memory.Config{GCPercent: 400, Limit: "auto", Fallback: "2GiB"}

func applyMemory(cfg *rules.Config) error {
	var own memory.Config
	if cfg != nil {
		own = cfg.Memory
	}
	_, err := memory.Apply(os.Getenv, own, DefaultMemory)
	return err
}

type configFlags struct {
	path     string
	none     bool
	explain  bool
	explicit bool
	native   Reproduced
}

func (t Tool) loadConfig(f configFlags, root, modRoot string, warn io.Writer, getenv func(string) string) (*rules.Config, *delegation, error) {
	cfg, d, used, err := t.chooseConfig(f, root, modRoot, warn, getenv)
	if err == nil && f.explain {
		fmt.Fprintln(warn, "vxlint: config "+used)
	}
	return cfg, d, err
}

func (t Tool) chooseConfig(f configFlags, root, modRoot string, warn io.Writer, getenv func(string) string) (*rules.Config, *delegation, string, error) {
	switch {
	case f.none && f.path != "":
		return nil, nil, "", errors.New("-config and -no-config cannot be used together")
	case f.none && f.explicit:
		return nil, nil, "none (-no-config): built-in defaults", nil
	case f.none:
		return t.golangciDefaults(root, modRoot, "none (-no-config)", f.native, warn)
	case f.path != "" && migrate.UnsupportedType(f.path) != "":
		err := fmt.Errorf("can't load config: can't read viper config: Unsupported Config Type %q", migrate.UnsupportedType(f.path))
		return nil, nil, "", asConfigError(err)
	case f.path != "" && t.ReviveSettings != nil && migrate.IsRevive(f.path):
		return t.reviveFile(f.path, warn)
	case f.path != "" && migrate.IsGolangci(f.path):
		return t.golangci(root, modRoot, f.path, f.native, warn, getenv)
	case f.path != "":
		sec, err := config.Open(f.path, "lint", warn)
		if err != nil {
			return nil, nil, "", err
		}
		return parseSection(sec, warn)
	}
	src, err := config.Resolve(root, modRoot, "lint", func() (string, error) { return rules.Find(root, modRoot) }, warn)
	switch {
	case err != nil:
		return nil, nil, "", err
	case src.Found:
		return parseSection(src.Section, warn)
	case f.explicit:
		return nil, nil, "none: -rules or -typed names what runs, so no .golangci.yml is read", nil
	}
	return t.golangci(root, modRoot, "", f.native, warn, getenv)
}

func (t Tool) reviveFile(path string, warn io.Writer) (*rules.Config, *delegation, string, error) {
	s, err := t.ReviveSettings(path)
	if err != nil {
		return nil, nil, "", asConfigError(fmt.Errorf("%s: %w", path, err))
	}
	res, err := migrate.ReviveFile(path, s)
	if err != nil {
		return nil, nil, "", asConfigError(err)
	}
	cfg, err := rules.Parse(path, []byte(res.Config))
	return cfg, nil, path + " (revive configuration, run with the native revive)", err
}

func parseSection(sec config.Section, warn io.Writer) (*rules.Config, *delegation, string, error) {
	if filepath.Base(sec.Path) == rules.LegacyFileName {
		fmt.Fprintf(warn, "warning: %s is deprecated; rename it to %s\n", sec.Path, rules.FileName)
	}
	cfg, err := rules.ParseSection(sec)
	return cfg, nil, sec.String(), err
}

func (t Tool) golangci(dir, modRoot, file string, native Reproduced, warn io.Writer, getenv func(string) string) (*rules.Config, *delegation, string, error) {
	cfg, d, err := readThrough(dir, modRoot, file, native, warn)
	err = asConfigError(err)
	if d == nil {
		if p := reviveDefaultPath(getenv); t.ReviveSettings != nil && file == "" && p != "" && err == nil {
			return t.reviveFile(p, warn)
		}
		if err == nil && file == "" {
			return t.golangciDefaults(dir, modRoot, "none", native, warn)
		}
		return cfg, nil, "none: built-in defaults", err
	}
	return cfg, d, d.config + " (golangci-lint config, read through)", err
}

func readThrough(dir, modRoot, file string, native Reproduced, warn io.Writer) (*rules.Config, *delegation, error) {
	res, ok, err := migrate.GolangciFile(dir, modRoot, file)
	if err != nil || !ok {
		return nil, nil, err
	}
	return throughResult(dir, res, native, false, warn)
}

func (t Tool) golangciDefaults(dir, modRoot, used string, native Reproduced, warn io.Writer) (*rules.Config, *delegation, string, error) {
	res, err := migrate.GolangciDefaults(dir, modRoot)
	if err != nil {
		return nil, nil, "", asConfigError(err)
	}
	cfg, d, err := throughResult(dir, res, native, true, nil)
	if d != nil {
		d.defaults = true
	}
	return cfg, d, used + ": golangci-lint defaults (errcheck, govet, ineffassign, staticcheck, unused)", asConfigError(err)
}

func throughResult(dir string, res *migrate.Result, native Reproduced, defaults bool, warn io.Writer) (*rules.Config, *delegation, error) {
	src := filepath.Join(dir, res.Sources[0].Path)
	if debug.Enabled() {
		if u := res.Uncovered(); len(u) > 0 {
			debug.Event("lint.uncovered", strings.Join(u, ", "), "not covered in full by vxlint in "+src)
		}
	}
	delegate, formatters := res.Delegate, []string(nil)
	if native != nil {
		delegate, formatters = splitFormatters(res.Delegate, native(dir, src))
	}
	if debug.Enabled() {
		for _, l := range delegate {
			debug.Event("lint.delegate", l, "enabled in "+src+" and not run by vxlint")
		}
		for _, u := range res.Uncovered() {
			debug.Event("lint.uncovered", u, "not covered in full by vxlint")
		}
	}
	if warn != nil {
		for _, w := range res.Deprecations {
			fmt.Fprintln(warn, w)
		}
		reportNotApplied(warn, src, res.Items)
	}
	cfg, err := rules.Parse(res.Path(), []byte(res.Config))
	if err == nil && !defaults {
		err = migrate.WatchUnused(cfg, src, res)
		if err == nil && cfg != nil && (slices.Contains(cfg.Typed, "revive") || slices.Contains(cfg.Typed, "gocritic")) {
			err = applyRunGo(cfg, src)
		}
	}
	setup := res.Setup
	setup.GofumptExtraRules = setup.GofumptExtraRules && slices.Contains(formatters, "gofumpt")
	return cfg, &delegation{
		config: src, linters: delegate, formatters: formatters, generated: res.Generated,
		exitCode: res.ExitCode, timeout: res.Timeout, concurrency: res.Concurrency,
		output: res.Output, peerLinters: itemLinters(res.Items), base: res.Base, mod: res.Mod, setup: setup,
	}, err
}

func reportNotApplied(w io.Writer, src string, items []migrate.Item) {
	for _, it := range items {
		if it.Status == migrate.Migrated || !strings.Contains(it.Linter, ".") {
			continue
		}
		fmt.Fprintf(w, "vxlint: %s is not applied, from %s: %s\n", it.Linter, src, it.Note)
	}
}

func itemLinters(items []migrate.Item) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, it.Linter)
	}
	return out
}

func selectRules(spec string, cfg *rules.Config) ([]port.SyntaxRule, *rules.Config, error) {
	if cfg != nil && cfg.Options.ImportPolicy.GoRoot == "" {
		cfg.Options.ImportPolicy.GoRoot = os.Getenv("GOROOT")
	}
	all, err := rules.BuildFor(cfg)
	if err != nil {
		return nil, nil, err
	}
	names := splitList(spec)
	if slices.Equal(names, []string{"none"}) {
		return nil, cfg, nil
	}
	for _, n := range names {
		if n != nolint.Unused && !slices.ContainsFunc(all, func(r port.SyntaxRule) bool { return r.Name() == n }) {
			return nil, nil, fmt.Errorf("unknown rule %q; known rules: %s, %s", n, ruleNames(all), nolint.Unused)
		}
	}
	if cfg == nil && slices.Contains(names, nolint.Unused) {
		cfg = &rules.Config{}
	}
	if len(names) > 0 {
		cfg = cfg.Force(names)
	}
	off := rules.Off()
	return slices.DeleteFunc(all, func(r port.SyntaxRule) bool {
		if len(names) > 0 {
			return !slices.Contains(names, r.Name())
		}
		return !cfg.Enabled(r.Name()) || cfg == nil && slices.Contains(off, r.Name())
	}), cfg, nil
}

func excludedBy(cfg *rules.Config) func(path string) bool {
	if cfg == nil || len(cfg.Exclude) == 0 && len(cfg.ExcludeRE) == 0 {
		return func(string) bool { return false }
	}
	w, _ := cfg.Watcher.(*migrate.Watch)
	return func(path string) bool {
		rel := cfg.Rel(path)
		if w != nil {
			w.SawFile(rel)
		}
		return cfg.Excluded(rel)
	}
}

func countErrors(found []port.Finding, d *delegation) int {
	if d != nil {
		return len(found)
	}
	n := 0
	for _, f := range found {
		if f.Severity == port.Error {
			n++
		}
	}
	return n
}

func levelled(cfg *rules.Config, rel string, in []port.Finding) []port.Finding {
	if cfg == nil {
		return in
	}
	out := in[:0]
	for _, k := range in {
		switch cfg.Level(k.Rule, rel) {
		case config.Warn:
			k.Severity = port.Warn
			out = append(out, k)
		case config.Error:
			out = append(out, k)
		}
	}
	return out
}

func newFilter(cfg *rules.Config, chosen []port.SyntaxRule, ignoreNolint bool, led *ledger) (service.Filter, func(src []byte) bool) {
	running := make([]string, len(chosen))
	for i, r := range chosen {
		running[i] = r.Name()
	}
	isRunning := func(rule string) bool { return slices.Contains(running, rule) }
	judged := judging(cfg)
	relevant := func(src []byte) bool {
		if judged || led.scans(src) {
			return bytes.Contains(src, []byte("nolint"))
		}
		return nolint.Relevant(src, isRunning)
	}
	return func(f port.File, fset *token.FileSet, found []port.Finding) []port.Finding {
		rel := cfg.Rel(f.Path)
		found = severities(cfg, rel, f.Path, f.Src, levelled(cfg, rel, dropExcluded(cfg, rel, f.Path, f.Src, found)))
		if ignoreNolint || f.Src != nil && !relevant(f.Src) {
			return found
		}
		idx := nolint.ParseSource(fset, f.AST, f.Src)
		led.restrict(idx)
		led.put(f.Path, f.Path, f.Src, idx)
		return withUnknown(idx.Suppress(found), idx, f.Path, len(found) > 0)
	}, relevant
}

func sourceLines(file string, src []byte) func(n int) func() string {
	var lines []string
	loaded := false
	return func(n int) func() string {
		return func() string {
			if !loaded {
				loaded = true
				if src == nil {
					src, _ = os.ReadFile(filepath.Clean(file))
				}
				lines = strings.Split(string(src), "\n")
			}
			if n < 1 || n > len(lines) {
				return ""
			}
			return strings.TrimSuffix(lines[n-1], "\r")
		}
	}
}

func dropExcluded(cfg *rules.Config, rel, file string, src []byte, in []port.Finding) []port.Finding {
	if cfg == nil || len(cfg.Exclusions) == 0 || len(in) == 0 {
		return in
	}
	lineAt := sourceLines(file, src)
	out := in[:0]
	for _, k := range in {
		if !cfg.Excluding(k.Rule, rel, k.Message, lineAt(k.Pos.Line)) {
			out = append(out, k)
		}
	}
	return out
}

func severities(cfg *rules.Config, rel, file string, src []byte, in []port.Finding) []port.Finding {
	if cfg == nil || len(cfg.Severities) == 0 {
		return in
	}
	lineAt := sourceLines(file, src)
	for i := range in {
		if lv, ok := cfg.SeverityOf(in[i].Rule, rel, in[i].Message, lineAt(in[i].Pos.Line)); ok {
			in[i].Severity = port.Error
			if lv == config.Warn {
				in[i].Severity = port.Warn
			}
		}
	}
	return in
}

func (t Tool) pinYear(cfg *rules.Config) {
	if cfg == nil {
		return
	}
	now := t.Clock
	if now == nil {
		now = time.Now
	}
	cfg.Options.FileHeader.Year = now().Year()
}

func resultCache(noCache bool, cfg *rules.Config) bool {
	return !noCache && (cfg == nil || cfg.Watcher == nil)
}

func warnUnused(w io.Writer, cfg *rules.Config) {
	if cfg == nil {
		return
	}
	if u, ok := cfg.Watcher.(*migrate.Watch); ok {
		for _, l := range u.Warnings() {
			fmt.Fprintln(w, l)
		}
	}
}

var goVersionSuffix = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(`(\d\.\d+)(?:\.\d+|[a-z]+\d)`)
})

func applyRunGo(cfg *rules.Config, src string) error {
	raw, err := migrate.Read(src)
	if err != nil {
		return err
	}
	run, _ := golangcisettings.Viper(raw)["run"].(map[string]any)
	if run["go"] == nil || run["go"] == "" {
		return nil
	}
	target := fmt.Sprint(run["go"])
	if match := goVersionSuffix().FindStringSubmatch(target); match != nil {
		target = match[1]
	}
	if cfg.TypedOpts == nil {
		cfg.TypedOpts = map[string]map[string]any{}
	}
	for _, name := range []string{"revive", "gocritic"} {
		if !slices.Contains(cfg.Typed, name) {
			continue
		}
		if cfg.TypedOpts[name] == nil {
			cfg.TypedOpts[name] = map[string]any{}
		}
		cfg.TypedOpts[name]["vxc-go-version"] = target
	}
	return nil
}

func reviveDefaultPath(getenv func(string) string) string {
	const name = "revive.toml"
	if p := filepath.Join(getenv("XDG_CONFIG_HOME"), name); fileExists(p) {
		return p
	}
	if home, err := os.UserHomeDir(); err == nil {
		if p := filepath.Join(home, name); fileExists(p) {
			return p
		}
	}
	return ""
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
