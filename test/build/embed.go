package build

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/versatile-sh/vxc/kit/load"
)

type embedConfig struct {
	Patterns map[string][]string
	Files    map[string]string
}

func resolveEmbed(dir string, patterns []string) (embedConfig, error) {
	byPattern, err := load.ResolveEmbedPatterns(dir, patterns)
	if err != nil {
		return embedConfig{}, fmt.Errorf("%w: //go:embed: %w", ErrUnsupported, err)
	}
	cfg := embedConfig{Patterns: byPattern, Files: map[string]string{}}
	for _, files := range byPattern {
		for _, rel := range files {
			cfg.Files[rel] = filepath.Join(dir, filepath.FromSlash(rel))
		}
	}
	return cfg, nil
}

func (c compiler) embedcfg(name string, cfg embedConfig) ([]string, error) {
	if len(cfg.Patterns) == 0 {
		return nil, nil
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		return nil, err
	}
	file := filepath.Join(c.work, name+".embedcfg")
	if err := os.WriteFile(file, data, 0o600); err != nil {
		return nil, err
	}
	return []string{"-embedcfg", file}, nil
}

func (s *schedBatch) embedded(n *Node, name string) (flags, key, files []string, err error) {
	if len(n.EmbedFiles) == 0 {
		return nil, nil, nil, nil
	}
	scan, err := scanDir(Package{ImportPath: n.ImportPath, Dir: n.Dir}, s.env, s.c.tags)
	if err != nil {
		return nil, nil, nil, err
	}
	ec, err := resolveEmbed(n.Dir, scan.EmbedPatterns)
	if err != nil {
		return nil, nil, nil, err
	}
	var found []string
	for rel, file := range ec.Files {
		found, files = append(found, rel), append(files, file)
	}
	if want := slices.Compact(sorted(slices.Clone(n.EmbedFiles))); !slices.Equal(sorted(found), want) {
		return nil, nil, nil, unsupported("the embedded files of %s differ from go list (%v, %v)", n.ImportPath, found, want)
	}
	patterns, err := json.Marshal(ec.Patterns)
	if err != nil {
		return nil, nil, nil, err
	}
	if flags, err = s.c.embedcfg("dep-"+name, ec); err != nil {
		return nil, nil, nil, err
	}
	return flags, []string{"embed=" + string(patterns)}, sorted(files), nil
}
