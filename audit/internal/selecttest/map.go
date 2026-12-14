package selecttest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// MapVersion is the schema version of Map; it changes only when a field changes meaning or is removed.
const MapVersion = 1

// Block is one covered coverage block: the inclusive line range it spans in a file of the module.
type Block struct {
	File      string `json:"file"`
	StartLine int    `json:"start"`
	EndLine   int    `json:"end"`
}

// Test is one top-level test of a package and the blocks it covers when it runs alone.
type Test struct {
	Name   string  `json:"name"`
	Blocks []Block `json:"blocks"`
	WallMS int64   `json:"wall_ms,omitempty"`
}

// Package is one package of the module that has tests; Dir is relative to the module root.
type Package struct {
	Path      string `json:"path"`
	Dir       string `json:"dir"`
	Tests     []Test `json:"tests"`
	BuildMS   int64  `json:"build_ms,omitempty"`
	StartupMS int64  `json:"startup_ms,omitempty"`
}

// Map is the test impact map: per-test coverage, the git state it was recorded at and digests of the module sources.
type Map struct {
	Version  int               `json:"version"`
	Base     string            `json:"base"`
	Clean    bool              `json:"clean"`
	Digests  map[string]string `json:"digests"`
	Packages []Package         `json:"packages"`
	Dead     []Block           `json:"dead,omitempty"`
}

// Load reads a map written by Save and rejects a map of another schema version.
func Load(path string) (Map, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Map{}, fmt.Errorf("read map: %w", err)
	}
	var m Map
	if err := json.Unmarshal(data, &m); err != nil {
		return Map{}, fmt.Errorf("decode map %s: %w", path, err)
	}
	if m.Version != MapVersion {
		return Map{}, fmt.Errorf("map %s has version %d, want %d: record again", path, m.Version, MapVersion)
	}
	return m, nil
}

// Save writes m as indented JSON to path.
func Save(path string, m Map) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("encode map: %w", err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("write map: %w", err)
	}
	return nil
}

func digestFiles(dir string) (map[string]string, error) {
	digests := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if !trackedSource(rel) {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		digests[rel] = hex.EncodeToString(sum[:])
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("digest module sources: %w", err)
	}
	return digests, nil
}

func trackedSource(rel string) bool {
	base := filepath.Base(rel)
	if base == "go.mod" || base == "go.sum" {
		return true
	}
	return strings.HasSuffix(rel, ".go") && !strings.HasSuffix(rel, "_test.go")
}
