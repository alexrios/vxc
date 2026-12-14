// Package migrate turns the formatter settings of a golangci-lint configuration, v2 formatters or v1 linters, into a
// .vxfmt.yml; it is a dry run unless asked to write, and never edits the original.
package migrate

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
	"go.yaml.in/yaml/v3"
	"golang.org/x/mod/modfile"

	"github.com/versatile-sh/vxc/fmt/config"
	kitconfig "github.com/versatile-sh/vxc/kit/config"
	"github.com/versatile-sh/vxc/kit/golangcisettings"
)

// ErrNothing is returned when no golangci-lint configuration with formatters is found.
var ErrNothing = errors.New("nothing to migrate")

// Names are the golangci-lint configuration files migrate looks for, in golangci-lint's order, in dir and .config/lint.
var Names = []string{".golangci.yml", ".golangci.yaml", ".golangci.toml", ".golangci.json"}

// Note is one line of the report: a migrated, partial or unsupported setting.
type Note struct {
	Status  string `json:"status"`
	Setting string `json:"setting"`
	Detail  string `json:"detail,omitempty"`
}

// Result is the outcome of a migration: the source, the .vxfmt.yml text and the report.
type Result struct {
	Source  string `json:"source"`
	Version string `json:"version"`
	Config  string `json:"config"`
	Notes   []Note `json:"notes"`
	Written string `json:"written,omitempty"`
	RunGo   string `json:"-"`

	BuildTags        []string `json:"-"`
	RelativePathMode string   `json:"-"`
	NoTests          bool     `json:"-"`
}

type v2File struct {
	Version    string     `yaml:"version"`
	Run        runSection `yaml:"run"`
	Formatters struct {
		Enable     []string       `yaml:"enable"`
		Settings   map[string]any `yaml:"settings"`
		Exclusions map[string]any `yaml:"exclusions"`
	} `yaml:"formatters"`
	Linters struct {
		Enable     []string `yaml:"enable"`
		Disable    []string `yaml:"disable"`
		Presets    []string `yaml:"presets"`
		EnableAll  bool     `yaml:"enable-all"`
		DisableAll bool     `yaml:"disable-all"`
		Fast       bool     `yaml:"fast"`
	} `yaml:"linters"`
	LintersSettings map[string]any `yaml:"linters-settings"`
	Issues          map[string]any `yaml:"issues"`
}

type runSection struct {
	Go               string   `yaml:"go"`
	Tests            *bool    `yaml:"tests"`
	BuildTags        []string `yaml:"build-tags"`
	RelativePathMode string   `yaml:"relative-path-mode"`
}

// Find returns the golangci-lint configuration in dir or dir/.config/lint, or "".
func Find(dir string) string {
	for _, d := range []string{dir, filepath.Join(dir, ".config", "lint")} {
		for _, n := range Names {
			p := filepath.Join(d, n)
			if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
				return p
			}
		}
	}
	return ""
}

// Migrate reads the golangci-lint configuration at path and builds the .vxfmt.yml of the formatters it enables, as
// golangci-lint run reports them; a configuration that enables none yields no config.
func Migrate(path string) (*Result, error) { return migrate(path, false) }

// MigrateFmt is Migrate for golangci-lint fmt: a configuration that enables no formatter becomes gofmt without
// simplification and without its settings, as golangci-lint fmt then formats with go/format alone.
func MigrateFmt(path string) (*Result, error) { return migrate(path, true) }

func migrate(path string, fallback bool) (*Result, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	f, err := decode(path, data)
	if err != nil {
		return nil, err
	}
	r := &Result{Source: path, Version: "1", RunGo: f.Run.Go, BuildTags: f.Run.BuildTags, RelativePathMode: f.Run.RelativePathMode, NoTests: f.Run.Tests != nil && !*f.Run.Tests}
	cfg := &config.Config{}
	settings := f.Formatters.Settings
	v2 := strings.HasPrefix(f.Version, "2")
	if !v2 {
		settings = f.LintersSettings
	}
	settings = r.golangciSettings(settings, !v2)
	if v2 {
		r.Version = "2"
		for _, name := range f.Formatters.Enable {
			r.enable(cfg, name)
		}
		r.exclusions(cfg, f.Formatters.Exclusions)
		r.pathMode(f.Formatters.Exclusions, f.Run.RelativePathMode)
	} else {
		l := f.Linters
		enabled := kitconfig.MigrateV1Linters(kitconfig.V1Linters{EnableAll: l.EnableAll, DisableAll: l.DisableAll, Fast: l.Fast, Enable: l.Enable, Disable: l.Disable, Presets: l.Presets}).Formatters
		for _, name := range enabled {
			r.enable(cfg, name)
		}
		r.v1Exclusions(cfg, f, len(enabled) > 0)
	}
	if len(cfg.Enable) == 0 && fallback && !r.lostFormatters() {
		off := false
		cfg.Enable = []string{config.GoFmt}
		cfg.Settings.GoFmt.Simplify = &off
		settings = nil
		r.note("migrated", config.GoFmt, "no formatter is enabled, so golangci-lint fmt runs gofmt without -s and ignores formatters.settings")
	}
	if len(cfg.Enable) == 0 {
		return r, nil
	}
	r.settings(cfg, settings, filepath.Dir(path), f.Run.Go)
	out, err := render(cfg)
	if err != nil {
		return nil, err
	}
	if _, err := config.Parse([]byte(out)); err != nil {
		return nil, fmt.Errorf("migrated config does not validate: %w", err)
	}
	r.Config = out
	return r, nil
}

const ignored = "golangci-lint 2.15.0 ignores it; so does vxfmt"

func (r *Result) golangciSettings(settings map[string]any, v1 bool) map[string]any {
	out := map[string]any{}
	for _, name := range sortedKeys(settings) {
		m, ok := settings[name].(map[string]any)
		if !ok || !golangcisettings.Formatter(name) {
			out[name] = settings[name]
			continue
		}
		var unknown []string
		old := map[string]any{}
		if v1 {
			m, unknown = golangcisettings.Declared(golangcisettings.V1, name, m)
			old = m
		}
		kept, dropped := golangcisettings.Declared(golangcisettings.Formatters, name, m)
		for _, k := range dropped {
			switch {
			case !v1:
				unknown = append(unknown, k)
			case name == config.GoFumpt && k == "lang-version":
				r.note("migrated", "settings."+name+"."+k, "golangci-lint migrate drops it and golangci-lint 2.15.0 formats for run.go; so does vxfmt")
			default:
				kept[k] = old[k]
			}
		}
		slices.Sort(unknown)
		for _, k := range unknown {
			r.note("migrated", "settings."+name+"."+k, ignored)
		}
		out[name] = kept
	}
	return out
}

func loadError(err error) error {
	if de := (*golangcisettings.Error)(nil); errors.As(err, &de) {
		return &LoadError{Text: de.Error(), Migrate: de.Section == golangcisettings.V1}
	}
	return err
}

func decode(path string, data []byte) (*v2File, error) {
	var m map[string]any
	var err error
	switch {
	case strings.HasSuffix(path, ".toml"):
		_, err = toml.NewDecoder(bytes.NewReader(data)).Decode(&m)
		m = golangcisettings.TOML(m, data)
	case strings.HasSuffix(path, ".json"):
		err = json.Unmarshal(data, &m)
		if err == nil && !golangcisettings.HasVersion(m) {
			m = nil
			err = yaml.Unmarshal(data, &m)
		}
	default:
		err = yaml.Unmarshal(data, &m)
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	doc, err := golangcisettings.DecodeConfig(m, golangcisettings.Fmt)
	if err != nil {
		return nil, loadError(err)
	}
	m = foldKeys(doc)
	m["version"] = golangcisettings.Version(doc)
	norm, err := yaml.Marshal(m)
	if err != nil {
		return nil, err
	}
	f := &v2File{}
	if err := yaml.Unmarshal(norm, f); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if formatters, ok := m["formatters"].(map[string]any); ok {
		f.Formatters.Settings, _ = formatters["settings"].(map[string]any)
	}
	f.LintersSettings, _ = m["linters-settings"].(map[string]any)
	return f, nil
}

func foldKeys(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	out := make(map[string]any, len(m))
	for _, k := range sortedKeys(m) {
		v := m[k]
		if sub, ok := v.(map[string]any); ok {
			v = foldKeys(sub)
		}
		out[strings.ToLower(k)] = v
	}
	return out
}

func (r *Result) note(status, setting, detail string) {
	r.Notes = append(r.Notes, Note{Status: status, Setting: setting, Detail: detail})
}

func (r *Result) enable(cfg *config.Config, name string) {
	if slices.Contains(config.Order, name) {
		if !slices.Contains(cfg.Enable, name) {
			cfg.Enable = append(cfg.Enable, name)
		}
		r.note("migrated", name, "")
		return
	}
	r.note("unsupported", name, "not in vxfmt v1; keep running it with golangci-lint fmt")
}

func (r *Result) exclusions(cfg *config.Config, ex map[string]any) {
	for _, k := range sortedKeys(ex) {
		v := ex[k]
		switch k {
		case "generated":
			s, _ := v.(string)
			cfg.Exclusions.Generated = s
			r.note("migrated", "exclusions.generated", s)
		case "paths":
			cfg.Exclusions.Paths = append(cfg.Exclusions.Paths, asStrings(v)...)
			r.note("migrated", "exclusions.paths", "")
		case "warn-unused":
			cfg.Exclusions.WarnUnused, _ = v.(bool)
			r.note("migrated", "exclusions.warn-unused", "")
		default:
			r.note("unsupported", "exclusions."+k, "")
		}
	}
}

func (r *Result) v1Exclusions(cfg *config.Config, f *v2File, enabled bool) {
	ex := map[string]any{}
	switch v, _ := f.Issues["exclude-generated"].(string); v {
	case "":
	case config.GeneratedStrict:
		r.note("migrated", "issues.exclude-generated", "golangci-lint migrate leaves strict out of formatters.exclusions.generated, so golangci-lint fmt reads it as lax")
	default:
		ex["generated"] = v
	}
	var paths []any
	if enabled {
		for _, k := range []string{"exclude-files", "exclude-dirs"} {
			for _, p := range asStrings(f.Issues[k]) {
				paths = append(paths, p)
			}
		}
	}
	if use, ok := f.Issues["exclude-dirs-use-default"].(bool); !ok || use {
		for _, p := range kitconfig.V1DefaultExcludeDirs {
			paths = append(paths, p)
		}
	}
	rules, _ := f.Issues["exclude-rules"].([]any)
	for _, rule := range rules {
		m, _ := rule.(map[string]any)
		p, _ := m["path"].(string)
		if p != "" && slices.ContainsFunc(asStrings(m["linters"]), func(n string) bool { return slices.Contains(kitconfig.V1Formatters, n) }) {
			paths = append(paths, p)
		}
	}
	if len(paths) > 0 {
		ex["paths"] = paths
	}
	r.exclusions(cfg, ex)
	r.pathMode(ex, f.Run.RelativePathMode)
}

func (r *Result) pathMode(ex map[string]any, mode string) {
	if _, ok := ex["paths"]; ok && mode != "" && mode != "cfg" {
		r.note("unsupported", "run.relative-path-mode", "exclusions.paths is read relative to the directory of the configuration file (cfg)")
	}
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func asStrings(v any) []string {
	var out []string
	switch x := v.(type) {
	case []any:
		for _, e := range x {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
	case string:
		out = append(out, x)
	}
	return out
}

// LoadError is a configuration golangci-lint 2.15.0 refuses to load. Text is its message; Migrate says golangci-lint
// migrate reports it, for a version 1 configuration, rather than golangci-lint fmt or run.
type LoadError struct {
	Text    string
	Migrate bool
}

// Error returns Text.
func (e *LoadError) Error() string { return e.Text }

func gciSettings(v any) any {
	m, ok := v.(map[string]any)
	if !ok {
		return v
	}
	kept := map[string]any{}
	for k, e := range m {
		if k != "sections" {
			kept[k] = e
		} else if sections := gciSections(e); sections != nil {
			kept[k] = sections
		}
	}
	return kept
}

func gciSections(v any) []string {
	items, _ := v.([]any)
	out := make([]string, 0, len(items))
	for _, e := range items {
		s, _ := e.(string)
		out = append(out, s)
	}
	if len(out) == 0 || slices.Contains(out, "") {
		return nil
	}
	return out
}

func remarshal(in, out any) error {
	data, err := yaml.Marshal(in)
	if err != nil {
		return err
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(out); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

func (r *Result) settings(cfg *config.Config, s map[string]any, dir, goVersion string) {
	for _, name := range sortedKeys(s) {
		v := s[name]
		if !cfg.Enabled(name) {
			continue
		}
		var err error
		switch name {
		case config.GoFmt:
			err = remarshal(v, &cfg.Settings.GoFmt)
		case config.GoFumpt:
			err = remarshal(v, &cfg.Settings.GoFumpt)
		case config.GoImports:
			err = remarshal(v, &cfg.Settings.GoImports)
		case config.Gci:
			err = remarshal(gciSettings(v), &cfg.Settings.Gci)
		case config.Golines:
			err = remarshal(v, &cfg.Settings.Golines)
		}
		if err != nil {
			r.note("partial", "settings."+name, err.Error())
			continue
		}
		r.note("migrated", "settings."+name, "")
	}
	if cfg.Enabled(config.Gci) {
		cfg.Settings.Gci.GolangciStandard = true
		r.note("migrated", "settings.gci.golangci-standard", "golangci-lint 2.15.0 matches the standard section against its own table of standard packages")
	}
	if cfg.Enabled(config.GoFumpt) {
		cfg.Settings.GoFumpt.IgnoreGoMod = true
		r.note("migrated", "settings.gofumpt.ignore-go-mod", "golangci-lint passes an empty module path and one Go version for every file")
		if goVersion == "" {
			goVersion = rootGoVersion(dir)
		}
		if goVersion != "" && cfg.Settings.GoFumpt.LangVersion == "" {
			cfg.Settings.GoFumpt.LangVersion = "go" + strings.TrimPrefix(goVersion, "go")
			r.note("migrated", "run.go", "as settings.gofumpt.lang-version")
		}
	}
}

func rootGoVersion(dir string) string {
	for d, prev := dir, ""; d != prev; d, prev = filepath.Dir(d), d {
		data, err := os.ReadFile(filepath.Join(d, "go.mod"))
		if err != nil {
			continue
		}
		if mf, err := modfile.ParseLax("go.mod", data, nil); err == nil && mf.Go != nil {
			return mf.Go.Version
		}
		return ""
	}
	return ""
}

func render(cfg *config.Config) (string, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(cfg); err != nil {
		return "", err
	}
	return "# Migrated by vxfmt migrate from a golangci-lint configuration.\n" + buf.String(), nil
}

// Run is the vxfmt migrate command: it prints the .vxfmt.yml and the report, or writes the file with -write.
func Run(args []string, out, errOut io.Writer) error {
	fs := flag.NewFlagSet("vxfmt migrate", flag.ContinueOnError)
	fs.SetOutput(errOut)
	write := fs.Bool("write", false, "write "+config.FileName+" into the directory (default: print it)")
	force := fs.Bool("force", false, "with -write, replace an existing "+config.FileName)
	format := fs.String("format", "text", "text or json")
	suite := fs.Bool("vxc", false, "with -write, write the config as the fmt: section of vxc.yml instead of "+config.FileName+"; -force replaces an existing section")
	fs.Usage = func() {
		fmt.Fprintln(errOut, "usage: vxfmt migrate [flags] [dir]")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() > 1 {
		return fmt.Errorf("expected at most one directory, got %d arguments", fs.NArg())
	}
	if *format != "text" && *format != "json" {
		return fmt.Errorf("unknown format %q; known formats: text, json", *format)
	}
	dir := "."
	if fs.NArg() == 1 {
		dir = fs.Arg(0)
	}
	src := Find(dir)
	if src == "" {
		fmt.Fprintf(errOut, "no golangci-lint configuration in %s\n", dir)
		return ErrNothing
	}
	res, err := MigrateFmt(src)
	if err != nil {
		return err
	}
	if res.Config == "" {
		_ = report(out, *format, res)
		fmt.Fprintf(errOut, "vxfmt migrate: nothing to migrate: %s enables only formatters vxfmt does not run: %s\n", src, strings.Join(res.Lost(), ", "))
		return ErrNothing
	}
	if *write && *suite {
		target, err := kitconfig.SuitePath(dir)
		if err == nil {
			err = kitconfig.SetSection(target, "fmt", res.Config, *force)
		}
		if err != nil {
			return err
		}
		res.Written = target
		return report(out, *format, res)
	}
	if *write {
		target := filepath.Join(dir, config.FileName)
		flags := os.O_WRONLY | os.O_CREATE | os.O_EXCL
		if *force {
			flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
		}
		f, err := os.OpenFile(target, flags, 0o644)
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("%s exists; use -force to replace it", target)
		}
		if err != nil {
			return err
		}
		_, werr := f.WriteString(res.Config)
		if err := errors.Join(werr, f.Close()); err != nil {
			return err
		}
		res.Written = target
	}
	return report(out, *format, res)
}

func report(out io.Writer, format string, r *Result) error {
	if format == "json" {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(r)
	}
	r.Report(out)
	if r.Written != "" {
		fmt.Fprintf(out, "Wrote %s\n", r.Written)
		return nil
	}
	if r.Config != "" {
		fmt.Fprintf(out, "\n%s", r.Config)
	}
	return nil
}

// Report writes the text report of the migration to out: the source and one line per note.
func (r *Result) Report(out io.Writer) {
	fmt.Fprintf(out, "Source: %s (golangci-lint v%s)\n", r.Source, r.Version)
	for _, n := range r.Notes {
		line := "  " + n.Status + "  " + n.Setting
		if n.Detail != "" {
			line += ": " + n.Detail
		}
		fmt.Fprintln(out, line)
	}
}

// Migrated lists the formatters the proposed config enables.
func (r *Result) Migrated() []string {
	var out []string
	for _, n := range r.Notes {
		if n.Status == "migrated" && slices.Contains(config.Order, n.Setting) {
			out = append(out, n.Setting)
		}
	}
	return out
}

// Lost lists what the proposed config does not carry in full: the enabled formatters it cannot run and the unsupported or
// partial settings, with "(partial)" after a partial one.
func (r *Result) Lost() []string {
	var out []string
	for _, n := range r.Notes {
		switch n.Status {
		case "unsupported":
			out = append(out, n.Setting)
		case "partial":
			out = append(out, n.Setting+" (partial)")
		}
	}
	return out
}

func (r *Result) lostFormatters() bool {
	return slices.ContainsFunc(r.Notes, func(n Note) bool { return n.Status == "unsupported" && !strings.Contains(n.Setting, ".") })
}
