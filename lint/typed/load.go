package typed

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/versatile-sh/vxc/kit/cache"
	"github.com/versatile-sh/vxc/kit/proc"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

// Module is the module a package belongs to, as the go command reports it.
type Module struct {
	Path      string
	Version   string
	Dir       string
	GoVersion string
	Main      bool
	Replace   *Module
}

// Package is one node of the import graph: ID is unique (a test variant carries " [p.test]"), Imports holds IDs.
type Package struct {
	ID           string `json:"ImportPath"`
	Name         string
	Dir          string
	GoFiles      []string
	CgoFiles     []string
	SFiles       []string
	SysoFiles    []string
	TestGoFiles  []string
	XTestGoFiles []string
	Imports      []string
	ImportMap    map[string]string
	ForTest      string
	DepOnly      bool
	Standard     bool
	Module       *Module
	Error        *struct{ Err string }
	Sums         []cache.Key `json:"-"`
	Compiled     []string    `json:"-"`
}

// Path returns the import path without the test-variant suffix.
func (p *Package) Path() string {
	path, _, _ := strings.Cut(p.ID, " ")
	return path
}

// Env is the build environment a load ran under; every field is part of every cache key.
type Env struct {
	GoVersion  string `json:"GOVERSION"`
	GOOS       string `json:"GOOS"`
	GOARCH     string `json:"GOARCH"`
	CgoEnabled string `json:"CGO_ENABLED"`
	GoFlags    string `json:"GOFLAGS"`
	Experiment string `json:"GOEXPERIMENT"`
	GOROOT     string `json:"GOROOT"`
	ModCache   string `json:"GOMODCACHE"`
	GoMod      string `json:"GOMOD"`
	GoWork     string `json:"GOWORK"`
	Tags       []string
}

// Loader turns patterns into the packages they match plus every dependency, in any order, with test variants.
type Loader interface {
	Load(ctx context.Context, dir string, patterns []string) (Env, []*Package, error)
}

// GoList is the Loader that runs the go command: one go env and one go list -e -deps -test -json.
type GoList struct {
	Tags    []string
	Environ []string
}

const listFields = "ImportPath,Name,Dir,GoFiles,CgoFiles,SFiles,SysoFiles,TestGoFiles,XTestGoFiles,Imports,ImportMap,ForTest,DepOnly,Standard,Module,Error"

// Load runs go env and go list in dir.
func (g GoList) Load(ctx context.Context, dir string, patterns []string) (Env, []*Package, error) {
	env, err := g.Env(ctx, dir)
	if err != nil {
		return env, nil, err
	}
	pkgs, err := g.List(ctx, dir, patterns)
	return env, pkgs, err
}

// Env runs go env in dir.
func (g GoList) Env(ctx context.Context, dir string) (Env, error) {
	var env Env
	raw, err := goCmd(ctx, dir, g.Environ, "env", "-json", "GOVERSION", "GOOS", "GOARCH", "CGO_ENABLED", "GOFLAGS", "GOEXPERIMENT", "GOROOT", "GOMODCACHE", "GOMOD", "GOWORK")
	if err != nil {
		return env, err
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return env, fmt.Errorf("go env: %w", err)
	}
	env.Tags = g.Tags
	return env, nil
}

// Compiler runs the cgo preprocessor for packages: Compile returns, per package ID, the absolute paths of the Go files
// the compiler sees, with //line directives back to the cgo sources.
type Compiler interface {
	Compile(ctx context.Context, dir string, paths []string) (map[string][]string, error)
}

type compilerWithoutTests interface {
	CompileWithoutTests(ctx context.Context, dir string, paths []string) (map[string][]string, error)
}

type importExporter interface {
	ExportImports(ctx context.Context, dir string, paths []string) error
}

type standardCgoCompiler interface {
	CompileStandard(ctx context.Context, dir string, paths []string, tests bool) (map[string][]string, error)
}

func unwrapList(loader Loader) Loader {
	switch c := loader.(type) {
	case CachedList:
		return c.List
	case *CachedList:
		return c.List
	default:
		return loader
	}
}

func plainCgoCompiler(loader Loader) (compilerWithoutTests, bool) {
	cc, ok := unwrapList(loader).(compilerWithoutTests)
	return cc, ok
}

func standardCompiler(loader Loader) (standardCgoCompiler, bool) {
	cc, ok := unwrapList(loader).(standardCgoCompiler)
	return cc, ok
}

// Compile returns the CompiledGoFiles of each package and test variant, without asking Go for export data.
// Export data compiles the whole import graph of a cgo package, which the typed engine never reads.
func (g GoList) Compile(ctx context.Context, dir string, paths []string) (map[string][]string, error) {
	return g.compileMode(ctx, dir, paths, true)
}

// CompileWithoutTests only preprocesses the requested packages, not their tests, and never asks for export data.
func (g GoList) CompileWithoutTests(ctx context.Context, dir string, paths []string) (map[string][]string, error) {
	return g.compileMode(ctx, dir, paths, false)
}

// ExportImports builds the archives of paths, the imports of the cgo packages about to be preprocessed, so the cgo
// output Go caches is keyed on archives that a later build of the same packages leaves unchanged.
func (g GoList) ExportImports(ctx context.Context, dir string, paths []string) error {
	args := []string{"list", "-e", "-export", "-json=ImportPath"}
	if len(g.Tags) > 0 {
		args = append(args, "-tags="+strings.Join(g.Tags, ","))
	}
	_, err := goCmd(ctx, dir, g.Environ, append(args, paths...)...)
	return err
}

// CompileStandard preprocesses standard-library cgo packages without -export.
// These packages are preprocessed only after a typed-cache miss.
func (g GoList) CompileStandard(ctx context.Context, dir string, paths []string, tests bool) (map[string][]string, error) {
	return g.compileMode(ctx, dir, paths, tests)
}

func (g GoList) compileMode(ctx context.Context, dir string, paths []string, tests bool) (map[string][]string, error) {
	args := []string{"list", "-e", "-compiled", "-json=ImportPath,Dir,CompiledGoFiles,Error"}
	if tests {
		args = append(args, "-test")
	}
	if len(g.Tags) > 0 {
		args = append(args, "-tags="+strings.Join(g.Tags, ","))
	}
	raw, err := goCmd(ctx, dir, g.Environ, append(args, paths...)...)
	if err != nil {
		return nil, err
	}
	pkgs, err := decodeCompiled(raw)
	if err != nil {
		return nil, err
	}
	out := map[string][]string{}
	var failed *CompileError
	for _, p := range pkgs {
		if p.Error != nil {
			if failed == nil {
				failed = &CompileError{Packages: map[string]string{}}
			}
			failed.Packages[p.ImportPath] = strings.TrimSpace(p.Error.Err)
			continue
		}
		for _, f := range p.CompiledGoFiles {
			if !filepath.IsAbs(f) {
				f = filepath.Join(p.Dir, f)
			}
			out[p.ImportPath] = append(out[p.ImportPath], f)
		}
	}
	if failed != nil {
		for path := range failed.Packages {
			delete(out, path)
		}
		return out, failed
	}
	return out, nil
}

// CompileError reports the packages whose cgo preprocessing failed; Compile still returns the packages that succeeded.
// A dependency that fails keeps the C-less fallback, an analyzed package must succeed.
type CompileError struct{ Packages map[string]string }

// Error names every package whose cgo preprocessing failed, with the first failure's text.
func (e *CompileError) Error() string {
	var first string
	for _, p := range slices.Sorted(maps.Keys(e.Packages)) {
		first = p + ": " + e.Packages[p]
		break
	}
	return fmt.Sprintf("cgo preprocessing failed for %d package(s), first %s", len(e.Packages), first)
}

type compiled struct {
	ImportPath, Dir string
	CompiledGoFiles []string
	Error           *struct{ Err string }
}

func decodeCompiled(raw []byte) ([]compiled, error) {
	var out []compiled
	dec := json.NewDecoder(bytes.NewReader(raw))
	for {
		var c compiled
		if err := dec.Decode(&c); errors.Is(err, io.EOF) {
			return out, nil
		} else if err != nil {
			return nil, fmt.Errorf("go list output: %w", err)
		}
		out = append(out, c)
	}
}

// List runs go list -e -deps -test in dir.
func (g GoList) List(ctx context.Context, dir string, patterns []string) ([]*Package, error) {
	args := []string{"list", "-e", "-deps", "-test", "-json=" + listFields}
	if len(g.Tags) > 0 {
		args = append(args, "-tags="+strings.Join(g.Tags, ","))
	}
	raw, err := goCmd(ctx, dir, g.Environ, append(args, patterns...)...)
	if err != nil {
		return nil, err
	}
	return decode(raw)
}

func decode(raw []byte) ([]*Package, error) {
	var out []*Package
	dec := json.NewDecoder(bytes.NewReader(raw))
	for {
		p := new(Package)
		if err := dec.Decode(p); errors.Is(err, io.EOF) {
			return out, nil
		} else if err != nil {
			return nil, fmt.Errorf("go list output: %w", err)
		}
		out = append(out, p)
	}
}

func goCmd(ctx context.Context, dir string, environ []string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir, cmd.Env = dir, environ
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := proc.Run(cmd); err != nil {
		return nil, &goFailureError{verb: args[0], status: err, stderr: stderr.String()}
	}
	return stdout.Bytes(), nil
}

type goFailureError struct {
	verb   string
	status error
	stderr string
}

func (e *goFailureError) Error() string {
	return fmt.Sprintf("go %s: %v: %s", e.verb, e.status, strings.TrimSpace(e.stderr))
}

func (e *goFailureError) Unwrap() error { return e.status }

func compileFailure(err error) error {
	if _, ok := errors.AsType[*goFailureError](err); !ok {
		return nil
	}
	return &typedapi.ExitError{Code: 5, Err: errors.New("level=error msg=" + strconv.Quote("Running error: context loading failed: no go files to analyze: running `go mod tidy` may solve the problem"))}
}

func loadFailure(err error) error {
	gf, ok := errors.AsType[*goFailureError](err)
	if !ok {
		return err
	}
	msg := "Running error: context loading failed: failed to load packages: failed to load packages: failed to load with go/packages: err: " + gf.status.Error() + ": stderr: " + gf.stderr
	return &typedapi.ExitError{Code: 3, Err: errors.New("level=error msg=" + strconv.Quote(msg))}
}

// GoExports runs go list -export -deps -test over patterns in dir and returns the export data file of every package that has one.
// It builds what the build cache lacks, so call it only when the cache is warm.
func (g GoList) GoExports(ctx context.Context, dir string, patterns []string) (ExportFiles, error) {
	args := []string{"list", "-e", "-export", "-deps", "-test", "-json=ImportPath,Export"}
	if len(g.Tags) > 0 {
		args = append(args, "-tags="+strings.Join(g.Tags, ","))
	}
	raw, err := goCmd(ctx, dir, g.Environ, append(args, patterns...)...)
	if err != nil {
		return nil, err
	}
	out := ExportFiles{}
	dec := json.NewDecoder(bytes.NewReader(raw))
	for {
		var p struct{ ImportPath, Export string }
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			return out, nil
		} else if err != nil {
			return nil, fmt.Errorf("go list output: %w", err)
		}
		if p.Export != "" {
			out[p.ImportPath] = p.Export
		}
	}
}
