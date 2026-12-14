package selecttest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

type graph map[string][]string

func loadReverse(ctx context.Context, dir string, patterns []string) (graph, error) {
	args := append([]string{"list", "-e", "-deps", "-test", "-json=ImportPath,Imports"}, patterns...)
	out, err := run(ctx, dir, "go", args...)
	if err != nil {
		return nil, err
	}
	return ParseReverse(out)
}

// Reverse maps an import path to the packages that import it.
type Reverse = graph

// ParseReverse reads the output of go list -e -deps -test with at least the ImportPath and Imports fields.
func ParseReverse(out []byte) (Reverse, error) {
	reverse := graph{}
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var p struct {
			ImportPath string
			Imports    []string
		}
		err := dec.Decode(&p)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("go list deps output: %w", err)
		}
		from := plainPath(p.ImportPath)
		for _, imp := range p.Imports {
			to := plainPath(imp)
			reverse[to] = append(reverse[to], from)
		}
	}
	return reverse, nil
}

func plainPath(importPath string) string {
	if i := strings.Index(importPath, " ["); i >= 0 {
		return importPath[:i]
	}
	return importPath
}

func reachable(reverse graph, target string) map[string]bool {
	set := map[string]bool{target: true}
	queue := []string{target}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, from := range reverse[cur] {
			if !set[from] {
				set[from] = true
				queue = append(queue, from)
			}
		}
	}
	return set
}
