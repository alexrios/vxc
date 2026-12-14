// Package golist lists the packages of a pattern with the go command: their directory, sources and test sources.
package golist

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
)

// Package is one package of the module under analysis, as go list reports it.
type Package struct {
	ImportPath      string
	Name            string
	Dir             string
	GoFiles         []string
	TestGoFiles     []string
	XTestGoFiles    []string
	CgoFiles        []string
	CFiles          []string
	SFiles          []string
	SysoFiles       []string
	Module          *struct{ Path, GoVersion string }
	EmbedFiles      []string
	TestEmbedFiles  []string
	XTestEmbedFiles []string
	Standard        bool
	Incomplete      bool
	Error           *struct{ Err string }
}

// Load runs go list in dir for patterns and returns the packages that are not standard library.
func Load(ctx context.Context, dir string, patterns []string) ([]Package, error) {
	return LoadTags(ctx, dir, "", patterns)
}

// LoadTags is Load with a comma-separated build tag list passed to go list.
func LoadTags(ctx context.Context, dir, tags string, patterns []string) ([]Package, error) {
	return load(ctx, dir, tags, patterns, []string{"-json"})
}

// LoadFiles is LoadTags without resolving imports or staleness: only names, directories and file lists, several times faster.
func LoadFiles(ctx context.Context, dir, tags string, patterns []string) ([]Package, error) {
	return load(ctx, dir, tags, patterns, []string{"-find", "-json=ImportPath,Name,Dir,GoFiles,TestGoFiles,XTestGoFiles,CgoFiles,CFiles,SFiles,SysoFiles,Module,Standard,Error"})
}

func load(ctx context.Context, dir, tags string, patterns, mode []string) ([]Package, error) {
	args := append([]string{"list", "-e"}, mode...)
	if tags != "" {
		args = append(args, "-tags", tags)
	}
	args = append(args, patterns...)
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %w: %s", err, stderr.String())
	}
	var pkgs []Package
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var p Package
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, fmt.Errorf("go list output: %w", err)
		}
		if !p.Standard {
			pkgs = append(pkgs, p)
		}
	}
	return pkgs, nil
}
