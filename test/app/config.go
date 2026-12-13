package app

import (
	"flag"
	"fmt"
	"io"
	"slices"

	"go.yaml.in/yaml/v3"

	"github.com/versatile-sh/vxc/kit/config"
)

// FileNames are the two spellings of vxtest's own configuration file; its keys are the flag names.
var FileNames = []string{".vxtest.yml", ".vxtest.yaml"}

var (
	envOf     = map[string]string{"remote": "VXTEST_REMOTE", "cache": "VXTEST_CACHE", "vet-engine": "VXTEST_VET_ENGINE"}
	notInFile = []string{"config", "no-config", "explain-config", "learn"}
)

type configFlags struct {
	path    string
	none    bool
	explain bool
}

func (c *configFlags) register(fs *flag.FlagSet) {
	fs.StringVar(&c.path, "config", "", "path of the .vxtest.yml, or of a vxc.yml whose test: section to use (default: the test: section of the nearest vxc.yml, else the nearest .vxtest.yml, up to the repository root)")
	fs.BoolVar(&c.none, "no-config", false, "ignore vxc.yml and .vxtest.yml")
	fs.BoolVar(&c.explain, "explain-config", false, "print which configuration file the run uses, and any it ignores, to stderr")
}

func applyConfig(fs *flag.FlagSet, env environment, dir string, c configFlags, warn io.Writer) error {
	sec, used, err := testSection(dir, c, warn)
	if err != nil {
		return err
	}
	if c.explain {
		fmt.Fprintln(warn, "vxtest: config "+used)
	}
	if sec.Node == nil {
		return nil
	}
	if sec.Node.Kind != yaml.MappingNode && sec.Node.Tag != "!!null" {
		return fmt.Errorf("%s:%d: test: takes a mapping of flag names to values", sec.Path, sec.Node.Line)
	}
	var known []string
	fs.VisitAll(func(f *flag.Flag) {
		if !slices.Contains(notInFile, f.Name) {
			known = append(known, f.Name)
		}
	})
	if err := sec.CheckKeys(known); err != nil {
		return err
	}
	for i := 0; i+1 < len(sec.Node.Content); i += 2 {
		k, v := sec.Node.Content[i], sec.Node.Content[i+1]
		if !slices.Contains(known, k.Value) || isSet(fs, k.Value) || env.get(envOf[k.Value]) != "" {
			continue
		}
		values := []*yaml.Node{v}
		if v.Kind == yaml.SequenceNode {
			values = v.Content
		}
		for _, x := range values {
			if x.Kind != yaml.ScalarNode {
				return fmt.Errorf("%s:%d: test: %s takes a value or a list of values", sec.Path, x.Line, k.Value)
			}
			if err := fs.Set(k.Value, x.Value); err != nil {
				return fmt.Errorf("%s:%d: test: %s: %w", sec.Path, x.Line, k.Value, err)
			}
		}
	}
	return nil
}

func testSection(dir string, c configFlags, warn io.Writer) (config.Section, string, error) {
	switch {
	case c.none && c.path != "":
		return config.Section{}, "", fmt.Errorf("-config and -no-config cannot be used together")
	case c.none:
		return config.Section{}, "none (-no-config): built-in defaults", nil
	case c.path != "":
		sec, err := config.Open(c.path, "test", warn)
		return sec, sec.String(), err
	}
	src, err := config.Resolve(dir, "", "test", func() (string, error) { return config.Nearest(dir, "", FileNames) }, warn)
	if err != nil || !src.Found {
		return config.Section{}, "none: built-in defaults", err
	}
	return src.Section, src.Section.String(), nil
}

func configValue(dir, key string) (string, bool) {
	sec, _, err := testSection(dir, configFlags{}, io.Discard)
	if err != nil || sec.Node == nil {
		return "", false
	}
	for i := 0; i+1 < len(sec.Node.Content); i += 2 {
		if k, v := sec.Node.Content[i], sec.Node.Content[i+1]; k.Value == key && v.Kind == yaml.ScalarNode {
			return v.Value, true
		}
	}
	return "", false
}

func isSet(fs *flag.FlagSet, name string) bool {
	set := false
	fs.Visit(func(f *flag.Flag) { set = set || f.Name == name })
	return set
}
