// Package config reads .vxfmt.yml, which has the shape of the formatters section of a golangci-lint v2 config: the
// formatters to enable, their settings, and the files to leave alone.
package config

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"

	"go.yaml.in/yaml/v3"

	kitconfig "github.com/versatile-sh/vxc/kit/config"
	"github.com/versatile-sh/vxc/kit/debug"
	"github.com/versatile-sh/vxc/kit/memory"
)

// FileName is the configuration file vxfmt looks for, from the run directory up to the filesystem root.
const FileName = ".vxfmt.yml"

// FileNames are the two spellings of the per-tool file; a folder holding both is an error.
var FileNames = []string{FileName, ".vxfmt.yaml"}

// Formatter names, in the order a run applies them.
const (
	GoFmt     = "gofmt"
	GoFumpt   = "gofumpt"
	GoImports = "goimports"
	Swaggo    = "swaggo"
	Gci       = "gci"
	Golines   = "golines"
)

// Order is every formatter vxfmt runs, in the order it applies them, which is golangci-lint's.
var Order = []string{GoFmt, GoFumpt, GoImports, Swaggo, Gci, Golines}

// Generated-file modes of exclusions.generated, with golangci-lint's meanings.
const (
	GeneratedLax     = "lax"
	GeneratedStrict  = "strict"
	GeneratedDisable = "disable"
)

// Rewrite is one gofmt -r rule.
type Rewrite struct {
	Pattern     string `yaml:"pattern,omitempty"`
	Replacement string `yaml:"replacement,omitempty"`
}

// GoFmtSettings holds the gofmt settings.
type GoFmtSettings struct {
	Simplify     *bool     `yaml:"simplify,omitempty"`
	RewriteRules []Rewrite `yaml:"rewrite-rules,omitempty"`
	TokenCheck   *bool     `yaml:"token-check,omitempty"`
}

// Extra holds gofumpt's opt-in rules.
type Extra struct {
	GroupParams   bool `yaml:"group-params,omitempty"`
	ClotheReturns bool `yaml:"clothe-returns,omitempty"`
	BalanceCalls  bool `yaml:"balance-calls,omitempty"`
}

// GoFumptSettings holds the gofumpt settings; empty values come from each file's go.mod, unless ignore-go-mod is set: then lang-version falls back to the run directory's go.mod (toolchain line first, go1.17 without one), as golangci-lint passes it.
type GoFumptSettings struct {
	ModulePath  string `yaml:"module-path,omitempty"`
	LangVersion string `yaml:"lang-version,omitempty"`
	IgnoreGoMod bool   `yaml:"ignore-go-mod,omitempty"`
	ExtraRules  bool   `yaml:"extra-rules,omitempty"`
	Extra       Extra  `yaml:"extra,omitempty"`
	FixedPoint  bool   `yaml:"fixed-point,omitempty"`
}

// GoImportsSettings holds the goimports settings.
type GoImportsSettings struct {
	LocalPrefixes []string `yaml:"local-prefixes,omitempty"`
}

// GciSettings holds the gci settings. GolangciStandard takes golangci-lint 2.15.0's table of standard packages; a
// golangci-lint config, read or migrated, sets it, and LocalModule, set when one is read, is the module localmodule matches.
type GciSettings struct {
	Sections         []string `yaml:"sections,omitempty"`
	NoInlineComments bool     `yaml:"no-inline-comments,omitempty"`
	NoPrefixComments bool     `yaml:"no-prefix-comments,omitempty"`
	CustomOrder      bool     `yaml:"custom-order,omitempty"`
	NoLexOrder       bool     `yaml:"no-lex-order,omitempty"`
	LocalModule      string   `yaml:"-" json:",omitempty"`
	GolangciStandard bool     `yaml:"golangci-standard,omitempty"`
}

// GolinesSettings holds the golines settings; unset values take golines' defaults (100, 4, tags aligned, chains split),
// and a set value is passed to golines as it is.
type GolinesSettings struct {
	MaxLen          *int  `yaml:"max-len,omitempty"`
	TabLen          *int  `yaml:"tab-len,omitempty"`
	ShortenComments bool  `yaml:"shorten-comments,omitempty"`
	ReformatTags    *bool `yaml:"reformat-tags,omitempty"`
	ChainSplitDots  *bool `yaml:"chain-split-dots,omitempty"`
}

// Settings holds the settings of each formatter.
type Settings struct {
	GoFmt     GoFmtSettings     `yaml:"gofmt,omitempty"`
	GoFumpt   GoFumptSettings   `yaml:"gofumpt,omitempty"`
	GoImports GoImportsSettings `yaml:"goimports,omitempty"`
	Gci       GciSettings       `yaml:"gci,omitempty"`
	Golines   GolinesSettings   `yaml:"golines,omitempty"`
}

// Exclusions lists the files no formatter touches: generated files by mode, and paths by regular expression.
type Exclusions struct {
	Generated  string   `yaml:"generated,omitempty"`
	Paths      []string `yaml:"paths,omitempty"`
	WarnUnused bool     `yaml:"warn-unused,omitempty"`
}

// Config is a parsed .vxfmt.yml.
type Config struct {
	Enable     []string      `yaml:"enable,omitempty"`
	Settings   Settings      `yaml:"settings,omitempty"`
	Exclusions Exclusions    `yaml:"exclusions,omitempty"`
	Memory     memory.Config `yaml:"memory,omitempty"`
	Path       string        `yaml:"-,omitempty"`
	Origin     string        `yaml:"-"`
	paths      []*regexp.Regexp
	used       []atomic.Bool
}

// Default is the configuration without a file: plain gofmt, without -s as golangci-lint fmt runs it with no config, generated files left alone as golangci-lint does.
func Default() *Config {
	c := &Config{}
	_ = c.validate()
	return c
}

// Load reads and validates the file at path.
func Load(path string) (*Config, error) {
	sec, err := kitconfig.ReadSection(path)
	if err != nil {
		return nil, err
	}
	return ParseSection(sec)
}

// ParseSection decodes and validates a per-tool file or the fmt: section of a vxc.yml; unknown keys fail when it is strict.
func ParseSection(s kitconfig.Section) (*Config, error) {
	if err := s.Check(reflect.TypeFor[Config]()); err != nil {
		return nil, err
	}
	c := &Config{}
	if err := s.Decode(c); err != nil {
		return nil, fmt.Errorf("%s: %w", s, err)
	}
	c.Memory = c.Memory.Over(s.Memory)
	if err := errors.Join(c.validate(), c.Memory.Validate()); err != nil {
		return nil, fmt.Errorf("%s: %w", s, err)
	}
	c.Path = s.Path
	debug.RecordConfig(s.Path, c)
	return c, nil
}

// Parse decodes and validates a configuration, rejecting unknown keys.
func Parse(data []byte) (*Config, error) {
	var n yaml.Node
	if err := yaml.Unmarshal(data, &n); err != nil {
		return nil, err
	}
	c, err := ParseSection(kitconfig.Section{Path: FileName, Node: &n, Strict: true})
	if c != nil {
		c.Path = ""
	}
	return c, err
}

func (c *Config) validate() error {
	for _, f := range c.Enable {
		if !slices.Contains(Order, f) {
			return fmt.Errorf("enable: unknown formatter %q; known formatters: %s", f, strings.Join(Order, ", "))
		}
	}
	if len(c.Enable) == 0 {
		c.Enable = []string{GoFmt}
		if c.Settings.GoFmt.Simplify == nil {
			off := false
			c.Settings.GoFmt.Simplify = &off
		}
	}
	switch c.Exclusions.Generated {
	case "":
		c.Exclusions.Generated = GeneratedLax
	case GeneratedLax, GeneratedStrict, GeneratedDisable:
	default:
		return fmt.Errorf("exclusions.generated: %q is not one of lax, strict, disable", c.Exclusions.Generated)
	}
	c.paths = nil
	c.used = nil
	for _, p := range c.Exclusions.Paths {
		re, err := regexp.Compile(p)
		if err != nil {
			return fmt.Errorf("exclusions.paths: %w", err)
		}
		c.paths = append(c.paths, re)
	}
	c.used = make([]atomic.Bool, len(c.paths))
	if c.Settings.GoFmt.Simplify == nil {
		t := true
		c.Settings.GoFmt.Simplify = &t
	}
	if c.Settings.GoFmt.TokenCheck == nil {
		t := true
		c.Settings.GoFmt.TokenCheck = &t
	}
	if c.Settings.GoFumpt.ExtraRules {
		c.Settings.GoFumpt.Extra = Extra{GroupParams: true, ClotheReturns: true, BalanceCalls: true}
	}
	return nil
}

// Enabled reports whether the formatter name is enabled.
func (c *Config) Enabled(name string) bool { return slices.Contains(c.Enable, name) }

// HasPaths reports whether exclusions.paths lists any pattern.
func (c *Config) HasPaths() bool { return len(c.paths) > 0 }

// Excluded reports whether rel, a slash-separated path relative to the directory of the configuration file, matches
// exclusions.paths; with warn-unused it records every pattern that matches.
func (c *Config) Excluded(rel string) bool {
	hit := false
	for i, re := range c.paths {
		if re.MatchString(rel) {
			if !c.Exclusions.WarnUnused {
				return true
			}
			c.used[i].Store(true)
			hit = true
		}
	}
	return hit
}

// UnusedPaths lists the exclusions.paths patterns that matched no file, when warn-unused is set.
func (c *Config) UnusedPaths() []string {
	var out []string
	if !c.Exclusions.WarnUnused {
		return out
	}
	for i, p := range c.Exclusions.Paths {
		if !c.used[i].Load() {
			out = append(out, p)
		}
	}
	return out
}

// Hash identifies the configuration's effect on output, for the cache key.
func (c *Config) Hash() string {
	norm := *c
	norm.Path, norm.Origin = "", ""
	norm.Enable = slices.Clone(c.Enable)
	slices.Sort(norm.Enable)
	data, err := json.Marshal(&norm)
	if err != nil {
		data = []byte(fmt.Sprint(norm))
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
