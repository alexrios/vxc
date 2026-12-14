// Package migrate reads the configuration of other Go linters and writes the equivalent .vxlint.yml, with a report of what it could not carry over.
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
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/versatile-sh/vxc/kit/config"
	"github.com/versatile-sh/vxc/lint/golang"
	"github.com/versatile-sh/vxc/lint/rules"
)

// ErrNothing is returned when no source config exists or none of its settings maps to a vxlint rule, so main exits with status 1.
var ErrNothing = errors.New("nothing to migrate")

// Source is a config file that was read.
type Source struct {
	Path string `json:"path"`
	Kind string `json:"kind"`
}

// Result is the proposed config and the report; Delegate names the enabled golangci-lint linters vxlint has nothing for,
// ExitCode run.issues-exit-code, Timeout run.timeout (0 for none) and Concurrency run.concurrency (0 for unset).
type Result struct {
	Sources     []Source      `json:"sources"`
	Items       []Item        `json:"items"`
	Counts      Counts        `json:"counts"`
	Target      string        `json:"target"`
	Delegate    []string      `json:"-"`
	ExitCode    int           `json:"-"`
	Timeout     time.Duration `json:"-"`
	Concurrency int           `json:"-"`
	Output      Output        `json:"-"`
	Config      string        `json:"config"`
	Written     bool          `json:"written"`
	abs         string

	// Generated is the exclusions.generated mode a golangci-lint v2 config applies (strict when unset), else empty.
	Generated string `json:"-"`
	// Base is the folder golangci-lint names files relative to (run.relative-path-mode), else empty.
	Base string `json:"-"`
	// Mod is the -mod that run.modules-download-mode sets for the packages vxlint loads, else empty.
	Mod string `json:"-"`
	// Deprecations are the config_reader warnings golangci-lint prints for the deprecated options the config sets.
	Deprecations []string `json:"-"`

	Setup LinterSetup `json:"-"`
}

// LinterSetup holds settings that golangci-lint reads while building its linter registry, before linter selection.
type LinterSetup struct {
	Exhaustive        map[string]any
	Misspell          map[string]any
	GofumptExtraRules bool
}

// Counts totals the report by status.
type Counts struct {
	Migrated    int `json:"migrated"`
	Partial     int `json:"partial"`
	Unsupported int `json:"unsupported"`
}

// GolangciNames are the golangci-lint config file names, in the order golangci-lint looks for them in one folder.
var GolangciNames = []string{".golangci.json", ".golangci.toml", ".golangci.yaml", ".golangci.yml"}

var vxlintNames = []string{".vxlint.yml", ".gvlint.yml"}

// IsGolangci reports whether the file at path is a golangci-lint config: one named as golangci-lint names it, a TOML or JSON file,
// or a YAML file with a top-level key vxlint's own files do not have.
func IsGolangci(path string) bool {
	if slices.Contains(GolangciNames, filepath.Base(path)) {
		return true
	}
	switch filepath.Ext(path) {
	case ".yml", ".yaml":
	case ".toml", ".json":
		return true
	default:
		return false
	}
	native := slices.Contains(vxlintNames, filepath.Base(path))
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return !native
	}
	var top map[string]any
	if yaml.Unmarshal(data, &top) != nil {
		return !native
	}
	for _, k := range []string{"version", "linters", "formatters", "issues"} {
		if _, ok := top[k]; ok {
			return true
		}
	}
	return false
}

// IsRevive reports whether path is a revive configuration file, which vxlint reads as revive reads it.
func IsRevive(path string) bool {
	return slices.Contains([]string{"revive.toml", ".revive.toml"}, filepath.Base(path))
}

// UnsupportedType is the extension, without its dot, of a -config file golangci-lint cannot read, or "" when it can or the file is not one of its own.
func UnsupportedType(path string) string {
	ext := strings.TrimPrefix(filepath.Ext(path), ".")
	if slices.Contains([]string{"", "yml", "yaml", "toml", "json"}, ext) {
		return ""
	}
	return ext
}

func inDir(d string, names []string) string {
	for _, n := range names {
		p := filepath.Join(d, n)
		if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
			return p
		}
	}
	return ""
}

func searchGolangci(dir, modRoot string) string {
	if abs, err := filepath.Abs(dir); err == nil {
		for d := abs; ; d = filepath.Dir(d) {
			if g := inDir(d, GolangciNames); g != "" {
				return g
			}
			if filepath.Dir(d) == d {
				break
			}
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		if g := inDir(home, GolangciNames); g != "" {
			return g
		}
	}
	return firstFile(dirsOf(dir, modRoot), GolangciNames...)
}

func firstFile(dirs []string, names ...string) string {
	for _, d := range dirs {
		for _, sub := range []string{"", filepath.Join(".config", "lint")} {
			if p := inDir(filepath.Join(d, sub), names); p != "" {
				return p
			}
		}
	}
	return ""
}

// Migrate reads the configs found in dir and in modRoot and builds the proposal; paths in the result are relative to dir.
func Migrate(dir, modRoot string) (*Result, error) { return migrate(dir, modRoot, false) }

// Golangci translates the golangci-lint config found from dir, as Migrate does, for vxlint to run on it directly: the
// config enables only what it maps, even when that is nothing; ok is false when no golangci-lint config exists.
func Golangci(dir, modRoot string) (res *Result, ok bool, err error) {
	return GolangciFile(dir, modRoot, "")
}

// GolangciFile is Golangci reading file, as golangci-lint's -c, when file is not empty.
func GolangciFile(dir, modRoot, file string) (res *Result, ok bool, err error) {
	res, err = migrateAt(dir, modRoot, true, file, false)
	if err != nil || len(res.Sources) == 0 || !strings.HasPrefix(res.Sources[0].Kind, "golangci-lint") {
		return nil, false, err
	}
	return res, true, nil
}

// Path is the absolute path of the .vxlint.yml the result proposes, which relative globs in its config resolve against.
func (r *Result) Path() string { return r.abs }

// Uncovered lists the linters and settings of the sources vxlint neither runs in full nor delegates, each once, in report order.
func (r *Result) Uncovered() []string {
	var out []string
	for _, it := range r.Items {
		if it.Status != Migrated && !slices.Contains(out, it.Linter) && !slices.Contains(r.Delegate, it.Linter) {
			out = append(out, it.Linter)
		}
	}
	return out
}

func dirsOf(dir, modRoot string) []string {
	if modRoot == dir {
		return []string{dir}
	}
	return []string{dir, modRoot}
}

// GolangciDefaults is GolangciFile for a tree with no configuration: the result golangci-lint's own defaults give, as an empty version 2 .golangci.yml would.
func GolangciDefaults(dir, modRoot string) (*Result, error) {
	res, err := migrateAt(dir, modRoot, true, "", true)
	if err != nil {
		return nil, err
	}
	res.Sources[0].Kind = "golangci-lint defaults"
	return res, nil
}

func migrate(dir, modRoot string, always bool) (*Result, error) {
	return migrateAt(dir, modRoot, always, "", false)
}

func migrateAt(dir, modRoot string, always bool, file string, builtin bool) (*Result, error) {
	dirs := dirsOf(dir, modRoot)
	dirAbs, _ := filepath.Abs(dir)
	rel := func(p string) string {
		if ap, err := filepath.Abs(p); err == nil {
			p = ap
		}
		if r, err := filepath.Rel(dirAbs, p); err == nil {
			return filepath.ToSlash(r)
		}
		return p
	}
	p := plan{delegateGaps: always}
	res := &Result{}
	rootDir := dir
	var builtinPath string
	read := func(path, kind string, apply func(*doc, map[string]any, string) (string, error)) error {
		var data []byte
		var err error
		if builtinPath != "" && path == builtinPath {
			data = []byte("version: \"2\"\n")
		} else {
			data, err = os.ReadFile(filepath.Clean(path))
		}
		if err != nil {
			return err
		}
		m, err := decode(rel(path), data)
		if err != nil {
			return err
		}
		d := &doc{path: rel(path), data: data}
		k, err := apply(d, m, rel(path))
		if err == nil {
			err = d.err
		}
		if err != nil {
			return err
		}
		if k != "" {
			kind = k
		}
		if bytes.Contains(data, []byte("Code generated by vlint golangci")) {
			kind += ", generated by go-lint"
			p.goLint(rel(path))
		}
		res.Sources = append(res.Sources, Source{rel(path), kind})
		return nil
	}
	g := file
	if builtin {
		g = filepath.Join(dir, ".golangci.yml")
		builtinPath = g
	} else if g == "" {
		g = searchGolangci(dir, modRoot)
	} else if abs, err := filepath.Abs(g); err == nil {
		g = abs
	}
	if g != "" {
		rootDir = filepath.Dir(g)
		p.cfgDir, p.modRoot = absDir(rootDir), absDir(modRoot)
		p.configDir, p.baseDir = rootDir, dir
		if filepath.Base(rootDir) == "lint" && filepath.Base(filepath.Dir(rootDir)) == ".config" {
			rootDir = filepath.Dir(filepath.Dir(rootDir))
		}
		err := read(g, "golangci-lint", func(d *doc, m map[string]any, s string) (string, error) {
			m = d.load(m)
			kind := p.golangci(d, m, s)
			res.Generated = p.generatedMode(d, m, s)
			res.ExitCode = p.run(d, m, s)
			res.Timeout = p.timeout
			res.Concurrency = p.concurrency
			res.Mod = p.mod
			res.Output = p.output(d, m, s)
			res.Deprecations = deprecations(m)
			if !p.v1 {
				settings := d.obj(d.obj(m, "linters"), "settings")
				res.Setup.Exhaustive = d.obj(settings, "exhaustive")
				res.Setup.Misspell = d.obj(settings, "misspell")
				formatters := d.obj(d.obj(m, "formatters"), "settings")
				res.Setup.GofumptExtraRules = d.flag(d.obj(formatters, "gofumpt"), "extra-rules")
			}
			return kind, nil
		})
		if err != nil {
			return nil, err
		}
		res.Base = p.basePath()
		var overlay string
		if !builtin {
			overlay = firstFile([]string{rootDir, filepath.Join(rootDir, "lint")}, "golangci.local.yml")
		}
		if overlay != "" {
			err := read(overlay, "go-lint overlay", func(d *doc, m map[string]any, s string) (string, error) {
				ex, ok := m["exclusions"].(map[string]any)
				if !ok {
					return "", nil
				}
				wrap := map[string]any{"linters": map[string]any{"exclusions": map[string]any{"rules": ex["rules"]}}}
				p.exclusions(d, wrap, true, s, p.applied)
				return "", nil
			})
			if err != nil {
				return nil, err
			}
		}
	}
	dropIn := always && len(res.Sources) > 0 && strings.HasPrefix(res.Sources[0].Kind, "golangci-lint")
	if s := firstFile(dirs, "staticcheck.conf"); s != "" && !dropIn {
		if err := read(s, "staticcheck", func(d *doc, m map[string]any, s string) (string, error) { p.staticcheck(s); return "", nil }); err != nil {
			return nil, err
		}
	}
	res.Items, res.Delegate = p.items, p.delegate
	for _, it := range p.items {
		switch it.Status {
		case Migrated:
			res.Counts.Migrated++
		case Partial:
			res.Counts.Partial++
		default:
			res.Counts.Unsupported++
		}
	}
	res.abs = filepath.Join(rootDir, rules.FileName)
	res.Target = rel(res.abs)
	if !p.mapped() && !always {
		return res, nil
	}
	cfg, err := p.render()
	if err != nil {
		return nil, err
	}
	if _, err := rules.Parse(rules.FileName, []byte(cfg)); err != nil {
		return nil, fmt.Errorf("internal error: the generated config is invalid: %w", err)
	}
	res.Config = cfg
	return res, nil
}

// Run is the vxlint migrate command; out receives the report, errOut the diagnostics.
func Run(args []string, out, errOut io.Writer) error {
	fs := flag.NewFlagSet("vxlint migrate", flag.ContinueOnError)
	fs.SetOutput(errOut)
	write := fs.Bool("write", false, "write "+rules.FileName+" next to the migrated config (default: print it)")
	force := fs.Bool("force", false, "with -write, replace an existing "+rules.FileName)
	format := fs.String("format", "text", "text or json")
	suite := fs.Bool("vxc", false, "with -write, write the config as the lint: section of vxc.yml instead of "+rules.FileName+"; -force replaces an existing section")
	fs.Usage = func() {
		fmt.Fprintln(errOut, "usage: vxlint migrate [flags] [dir]")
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
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	modRoot, _, err := golang.Locate(abs)
	if err != nil {
		return err
	}
	res, err := Migrate(abs, modRoot)
	if err != nil {
		return err
	}
	if res.Config == "" {
		if err := report(out, *format, res); err != nil {
			return err
		}
		fmt.Fprintf(errOut, "vxlint migrate: nothing to migrate in %s: no source config, or none of its settings maps to a vxlint rule\n", dir)
		return ErrNothing
	}
	if *write && *suite {
		target, err := config.SuitePath(filepath.Dir(res.abs))
		if err == nil {
			err = config.SetSection(target, "lint", res.Config, *force)
		}
		if err != nil {
			return err
		}
		res.Target, res.Written = target, true
		return report(out, *format, res)
	}
	if *write {
		flags := os.O_WRONLY | os.O_CREATE | os.O_EXCL
		if *force {
			flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
		}
		f, err := os.OpenFile(res.abs, flags, 0o644)
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("%s exists; use -force to replace it", res.Target)
		}
		if err != nil {
			return err
		}
		_, werr := f.WriteString(res.Config)
		if err := errors.Join(werr, f.Close()); err != nil {
			return err
		}
		res.Written = true
	}
	return report(out, *format, res)
}

func report(out io.Writer, format string, r *Result) error {
	if format == "json" {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(r)
	}
	Report(out, r.Sources, r.Items)
	fmt.Fprintln(out, "//nolint directives keep working: vxlint reads them with the golangci-lint semantics.")
	switch {
	case r.Config == "":
		fmt.Fprintln(out, "\nNothing to migrate.")
	case r.Written:
		fmt.Fprintf(out, "\nWrote %s. The original configs are untouched.\n", r.Target)
	default:
		fmt.Fprintf(out, "\nProposed %s (dry run, add -write to create it):\n\n%s", r.Target, r.Config)
	}
	return nil
}

func absDir(d string) string {
	if a, err := filepath.Abs(d); err == nil {
		return a
	}
	return d
}
