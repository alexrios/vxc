package selecttest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type hashedPackage struct {
	ImportPath string
	Dir        string
	Standard   bool
	GoFiles    []string
	TestFiles  []string `json:"TestGoFiles"`
	XTestFiles []string `json:"XTestGoFiles"`
	Imports    []string
	Module     *struct {
		Main    bool
		Path    string
		Version string
	}
}

// PackageHashes hashes each tested package with its test sources, its main-module imports and the versions of its other imports.
// Equal hashes mean equal code under test, so two outcomes on one hash show a flaky test.
func PackageHashes(ctx context.Context, dir string, patterns []string) (map[string]string, error) {
	args := append([]string{"list", "-e", "-deps", "-test", "-json=ImportPath,Dir,Standard,GoFiles,TestGoFiles,XTestGoFiles,Imports,Module"}, patterns...)
	out, err := run(ctx, dir, "go", args...)
	if err != nil {
		return nil, err
	}
	own, edges := map[string]string{}, map[string][]string{}
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var p hashedPackage
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, fmt.Errorf("go list hash output: %w", err)
		}
		if p.Standard || strings.HasSuffix(p.ImportPath, ".test") {
			continue
		}
		path := testedPath(p.ImportPath)
		d, err := ownDigest(p)
		if err != nil {
			return nil, err
		}
		own[path] = own[path] + d
		for _, imp := range p.Imports {
			edges[path] = append(edges[path], plainPath(imp))
		}
	}
	gomod, err := goModDigest(dir)
	if err != nil {
		return nil, err
	}
	hashes := map[string]string{}
	for path := range own {
		hashes[path] = closureHash(path, own, edges, gomod)
	}
	return hashes, nil
}

func testedPath(importPath string) string {
	plain := plainPath(importPath)
	if plain != importPath {
		if base, ok := strings.CutSuffix(plain, "_test"); ok {
			return base
		}
	}
	return plain
}

func ownDigest(p hashedPackage) (string, error) {
	h := sha256.New()
	if p.Module != nil && !p.Module.Main {
		fmt.Fprintf(h, "%s@%s", p.Module.Path, p.Module.Version)
		return hex.EncodeToString(h.Sum(nil)), nil
	}
	files := slices.Concat(p.GoFiles, p.TestFiles, p.XTestFiles)
	slices.Sort(files)
	for _, f := range files {
		if filepath.IsAbs(f) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(p.Dir, f))
		if err != nil {
			return "", fmt.Errorf("hash %s: %w", f, err)
		}
		fmt.Fprintf(h, "%s\x00%d\x00", f, len(data))
		h.Write(data)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func goModDigest(dir string) (string, error) {
	h := sha256.New()
	for _, f := range []string{"go.mod", "go.sum"} {
		data, err := os.ReadFile(filepath.Join(dir, f))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("hash %s: %w", f, err)
		}
		h.Write(data)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func closureHash(root string, own map[string]string, edges map[string][]string, gomod string) string {
	seen := map[string]bool{root: true}
	queue := []string{root}
	var digests []string
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		digests = append(digests, cur+"="+own[cur])
		for _, next := range edges[cur] {
			if _, ok := own[next]; ok && !seen[next] {
				seen[next] = true
				queue = append(queue, next)
			}
		}
	}
	slices.Sort(digests)
	sum := sha256.Sum256([]byte(gomod + strings.Join(digests, "\n")))
	return hex.EncodeToString(sum[:8])
}
