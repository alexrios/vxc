package ci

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
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/internal/selecttest"
)

type listed struct {
	ImportPath string
	Dir        string
	Standard   bool
	DepOnly    bool
	Imports    []string
	Error      *struct{ Err string }
	Module     *struct {
		Path    string
		Version string
		Main    bool
		Replace *struct{ Dir string }
	}
	GoFiles, CgoFiles, CFiles, CXXFiles, HFiles, SFiles, SysoFiles, EmbedFiles []string
	TestGoFiles, XTestGoFiles, TestEmbedFiles, XTestEmbedFiles                 []string
}

func (l listed) files(withTests bool) []string {
	groups := [][]string{l.GoFiles, l.CgoFiles, l.CFiles, l.CXXFiles, l.HFiles, l.SFiles, l.SysoFiles, l.EmbedFiles}
	if withTests {
		groups = append(groups, l.TestGoFiles, l.XTestGoFiles, l.TestEmbedFiles, l.XTestEmbedFiles)
	}
	var all []string
	for _, group := range groups {
		all = append(all, group...)
	}
	sort.Strings(all)
	return all
}

func (l listed) local() bool {
	return l.Module != nil && (l.Module.Main || l.Module.Replace != nil && l.Module.Replace.Dir != "")
}

func (l *listing) keys(ctx context.Context, opts Options, paths []string) (map[string]string, error) {
	pkgs, err := l.keyGraph(ctx, paths)
	if err != nil {
		return nil, err
	}
	toolchain, err := goOutput(ctx, opts, "env", "GOVERSION", "GOOS", "GOARCH", "GOFLAGS", "CGO_ENABLED")
	if err != nil {
		return nil, err
	}
	fileSums := map[string]string{}
	out := map[string]string{}
	for _, path := range paths {
		h := sha256.New()
		h.Write(toolchain)
		for _, p := range closure(pkgs, path) {
			fmt.Fprintf(h, "%s\n", p.ImportPath)
			if !p.local() {
				if p.Module != nil {
					fmt.Fprintf(h, "%s@%s\n", p.Module.Path, p.Module.Version)
				}
				continue
			}
			for _, f := range p.files(p.ImportPath == path || p.ImportPath == path+"_test") {
				sum, err := fileSum(fileSums, filepath.Join(p.Dir, f))
				if err != nil {
					return nil, err
				}
				fmt.Fprintf(h, "%s %s\n", f, sum)
			}
		}
		out[path] = hex.EncodeToString(h.Sum(nil))[:24]
	}
	return out, nil
}

func fileSum(memo map[string]string, path string) (string, error) {
	if s, ok := memo[path]; ok {
		return s, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("hash source: %w", err)
	}
	sum := sha256.Sum256(data)
	memo[path] = hex.EncodeToString(sum[:8])
	return memo[path], nil
}

func closure(pkgs map[string][]listed, root string) []listed {
	seen := map[string]bool{}
	var out []listed
	queue := []string{root}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if seen[cur] {
			continue
		}
		seen[cur] = true
		for _, p := range pkgs[cur] {
			if p.Standard {
				continue
			}
			out = append(out, p)
			queue = append(queue, p.Imports...)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ImportPath < out[j].ImportPath })
	return out
}

type listing struct {
	opts    Options
	tested  []golist.Package
	once    sync.Once
	err     error
	byPath  map[string][]listed
	reverse selecttest.Reverse
}

const listFields = "-json=ImportPath,Dir,Standard,DepOnly,Imports,Error,Module,GoFiles,CgoFiles,CFiles,CXXFiles,HFiles,SFiles,SysoFiles,EmbedFiles,TestGoFiles,XTestGoFiles,TestEmbedFiles,XTestEmbedFiles"

func load(ctx context.Context, opts Options) (*listing, error) {
	all, err := golist.Load(ctx, opts.Dir, opts.Patterns)
	if err != nil {
		return nil, err
	}
	l := &listing{opts: opts}
	for _, p := range all {
		if p.Error != nil || p.Incomplete || p.Dir != "" && len(p.TestGoFiles)+len(p.XTestGoFiles) > 0 {
			l.tested = append(l.tested, p)
		}
	}
	return l, nil
}

func (l *listing) graph(ctx context.Context) error {
	l.once.Do(func() {
		args := append([]string{"list", "-e", "-deps", "-test", listFields}, l.opts.Patterns...)
		out, err := goOutput(ctx, l.opts, args...)
		if err != nil {
			l.err = err
			return
		}
		if l.reverse, err = selecttest.ParseReverse(out); err != nil {
			l.err = err
			return
		}
		l.byPath, l.err = indexListed(out)
	})
	return l.err
}

func indexListed(out []byte) (map[string][]listed, error) {
	byPath := map[string][]listed{}
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var p listed
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			return byPath, nil
		} else if err != nil {
			return nil, fmt.Errorf("go list deps output: %w", err)
		}
		plain, _, _ := strings.Cut(p.ImportPath, " [")
		p.ImportPath = plain
		byPath[plain] = append(byPath[plain], p)
		if base, ok := strings.CutSuffix(plain, "_test"); ok {
			byPath[base] = append(byPath[base], p)
		}
	}
}

func (l *listing) keyGraph(ctx context.Context, paths []string) (map[string][]listed, error) {
	args := append([]string{"list", "-e", "-deps", "-test", listFields}, paths...)
	out, err := goOutput(ctx, l.opts, args...)
	if err != nil {
		return nil, err
	}
	return indexListed(out)
}

func goOutput(ctx context.Context, opts Options, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = opts.Dir
	cmd.Env = opts.environ()
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}
