//go:build parity

package paritytest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/build"
	goformat "go/format"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/daixiang0/gci/pkg/parse"
	"github.com/daixiang0/gci/pkg/section"
	"github.com/daixiang0/gci/pkg/specificity"

	"github.com/versatile-sh/vxc/fmt/app"
	"github.com/versatile-sh/vxc/fmt/gomod"
)

type profile struct {
	name   string
	enable string
}

var profiles = []profile{
	{"gofmt", "gofmt"},
	{"gofumpt", "gofumpt"},
	{"goimports", "goimports"},
	{"gci", "gci"},
	{"all", "gofmt, gofumpt, goimports, gci"},
	{"golines", "golines"},
	{"all-golines", "gofmt, gofumpt, goimports, gci, golines"},
	{"swaggo", "swaggo"},
	{"swaggo-goimports", "goimports, swaggo"},
	{"swaggo-gofmt-goimports", "gofmt, goimports, swaggo"},
}

type row struct {
	Corpus     string `json:"corpus"`
	Input      string `json:"input"`
	Profile    string `json:"profile"`
	Files      int    `json:"files"`
	RefChanged int    `json:"ref_changed"`
	Diffs      int    `json:"diffs"`
	Divergent  int    `json:"divergent"`
	First      string `json:"first_diff,omitempty"`
}

var keep = regexp.MustCompile(`(\.go|\.go\.txt|/go\.mod|/go\.sum|/go\.work|/go\.work\.sum|/modules\.txt)$`)

var rxGenerated = regexp.MustCompile(`(?m)^// Code generated .* DO NOT EDIT\.$`)

func copyTree(t *testing.T, from, to string, mutate bool) {
	t.Helper()
	err := filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !keep.MatchString(path) {
			return nil
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if mutate && strings.HasSuffix(path, ".go") {
			data = noise(data)
		}
		dst := filepath.Join(to, strings.TrimSuffix(rel, ".txt"))
		if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
			return err
		}
		return os.WriteFile(dst, data, 0o600)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func parses(src []byte) bool {
	_, err := parser.ParseFile(token.NewFileSet(), "x.go", src, parser.ParseComments)
	return err == nil
}

func noise(src []byte) []byte {
	if !parses(src) {
		return src
	}
	lines := bytes.Split(src, []byte("\n"))
	inImports := false
	var out [][]byte
	for i, l := range lines {
		trimmed := bytes.TrimSpace(l)
		switch {
		case bytes.Equal(trimmed, []byte("import (")):
			inImports = true
		case inImports && bytes.Equal(trimmed, []byte(")")):
			inImports = false
		case inImports && i+1 < len(lines) && len(trimmed) > 0 && len(bytes.TrimSpace(lines[i+1])) > 0 && !bytes.Equal(bytes.TrimSpace(lines[i+1]), []byte(")")) && i%3 == 0:
			lines[i], lines[i+1] = lines[i+1], lines[i]
			l = lines[i]
		}
		out = append(out, bytes.TrimLeft(l, "\t"))
		if bytes.HasSuffix(trimmed, []byte("{")) && i%2 == 0 {
			out = append(out, nil)
		}
	}
	mutated := bytes.Join(out, []byte("\n"))
	mutated = bytes.ReplaceAll(mutated, []byte("for range "), []byte("for _ = range "))
	if !parses(mutated) {
		return src
	}
	return mutated
}

func writeHuge(t *testing.T, path string, mutate bool) {
	t.Helper()
	var b strings.Builder
	b.WriteString("package breaking\n\nvar table = map[string]int{\n")
	for i := range 60000 {
		fmt.Fprintf(&b, "\t%q: %d,\n", fmt.Sprintf("key%d", i), i)
	}
	b.WriteString("}\n\nfunc lookup(k string) int {\n\tif v, ok := table[k]; ok {\n\t\treturn v\n\t}\n\treturn -1\n}\n")
	data := []byte(b.String())
	if mutate {
		data = noise(data)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func listFiles(t *testing.T, root string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			n := d.Name()
			if path != root && (n == "vendor" || n == "testdata" || n == "node_modules" || strings.HasPrefix(n, ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(d.Name(), ".go") && !strings.HasPrefix(d.Name(), ".") {
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			files = append(files, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func generated(t *testing.T, root, rel string) bool {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	head := data
	if i := bytes.Index(data, []byte("\npackage ")); i >= 0 {
		head = data[:i]
	}
	return rxGenerated.Match(head)
}

func batch(t *testing.T, dir string, files []string, name string, args ...string) (listed []string) {
	t.Helper()
	for len(files) > 0 {
		n := min(len(files), 500)
		cmd := exec.Command(name, append(slices.Clone(args), files[:n]...)...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOPROXY=off", "GOTOOLCHAIN=local")
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil && testing.Verbose() {
			t.Logf("%s: %v: %s", name, err, firstLines(stderr.String(), 3))
		}
		listed = append(listed, strings.Fields(stdout.String())...)
		files = files[n:]
	}
	return listed
}

func firstLines(s string, n int) string {
	lines := strings.SplitN(s, "\n", n+1)
	return strings.Join(lines[:min(n, len(lines))], "\n")
}

func fixedPoint() bool { return os.Getenv("VX_FMT_FIXED_POINT") == "1" }

func fumptPasses() int {
	if fixedPoint() {
		return 3
	}
	return 1
}

func reference(t *testing.T, tools, dir string, files []string, enable string) {
	t.Helper()
	tool := func(n string) string { return filepath.Join(tools, n) }
	on := func(n string) bool { return strings.Contains(enable, n) }
	if on("swaggo") {
		cfg := filepath.Join(t.TempDir(), "golangci.yml")
		if err := os.WriteFile(cfg, []byte("version: \"2\"\nformatters:\n  enable: ["+enable+"]\n  exclusions:\n    generated: disable\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		batch(t, dir, files, "golangci-lint", "fmt", "-c", cfg)
		return
	}
	if on("gofmt") {
		batch(t, dir, files, "gofmt", "-s", "-w")
	}
	if on("gofumpt") {
		var gen, rest []string
		for _, f := range files {
			if generated(t, dir, f) {
				gen = append(gen, f)
			} else {
				rest = append(rest, f)
			}
		}
		for range fumptPasses() {
			if rest = batch(t, dir, rest, tool("gofumpt"), "-l", "-w"); len(rest) == 0 {
				break
			}
		}
		batch(t, dir, gen, "gofmt", "-w")
	}
	if on("goimports") {
		batch(t, dir, files, tool("goimports"), "-w")
	}
	if on("gci") {
		batch(t, dir, files, tool("gci"), "write")
	}
	if on("golines") {
		batch(t, dir, files, tool("golines"), "-w", "--no-ignore-generated", "--base-formatter=gofmt")
	}
}

func vxfmt(t *testing.T, dir, enable string) {
	t.Helper()
	cfg := filepath.Join(t.TempDir(), "vxfmt.yml")
	if err := os.WriteFile(cfg, []byte("enable: ["+enable+"]\nsettings:\n  gofumpt:\n    fixed-point: "+strconv.FormatBool(fixedPoint())+"\nexclusions:\n  generated: disable\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	var out, errOut bytes.Buffer
	err := app.Main([]string{"-config", cfg, "-no-cache", "-w", "."}, nil, &out, &errOut, os.Getenv)
	if err != nil && testing.Verbose() {
		t.Logf("vxfmt: %v: %s", err, firstLines(errOut.String(), 3))
	}
}

var toolchainStd = gomod.StdPackages(build.Default.GOROOT)

func gciDivergent(path string) bool {
	f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
	if err != nil {
		return false
	}
	for _, is := range f.Imports {
		p, _ := strconv.Unquote(is.Path.Value)
		if toolchainStd[p] && (section.Standard{}).MatchSpecificity(&parse.GciImports{Path: p}).Equal(specificity.MisMatch{}) {
			return true
		}
	}
	return false
}

func gciFewImports(orig, vx []byte) bool {
	f, err := parser.ParseFile(token.NewFileSet(), "x.go", orig, parser.ImportsOnly)
	if err != nil {
		return false
	}
	n := 0
	for _, is := range f.Imports {
		if is.Path.Value != `"C"` {
			n++
		}
	}
	want, err := goformat.Source(orig)
	return n <= 1 && err == nil && bytes.Equal(vx, want)
}

func compare(t *testing.T, orig, ref, vx string, files []string, r *row, gci bool) {
	t.Helper()
	for _, f := range files {
		o, _ := os.ReadFile(filepath.Join(orig, f))
		a, _ := os.ReadFile(filepath.Join(ref, f))
		b, _ := os.ReadFile(filepath.Join(vx, f))
		if !bytes.Equal(o, a) {
			r.RefChanged++
		}
		if !bytes.Equal(a, b) && gci && (gciDivergent(filepath.Join(orig, f)) || gciFewImports(o, b)) {
			r.Divergent++
			continue
		}
		if !bytes.Equal(a, b) {
			r.Diffs++
			if r.First == "" {
				r.First = f
			}
		}
	}
}

func corpora(t *testing.T) []string {
	t.Helper()
	root := os.Getenv("VX_FMT_CORPUS")
	if root == "" {
		t.Fatal("set VX_FMT_CORPUS to a directory of corpora, VX_FMT_TOOLS to the gofumpt, goimports and gci binaries")
	}
	names := strings.Fields(os.Getenv("VX_FMT_CORPORA"))
	if len(names) == 0 {
		names = []string{"cobra", "etcd", "prometheus", "hugo", "kubernetes"}
	}
	var out []string
	for _, n := range names {
		out = append(out, filepath.Join(root, n))
	}
	return out
}

func TestDifferential(t *testing.T) {
	tools := os.Getenv("VX_FMT_TOOLS")
	work := os.Getenv("VX_FMT_WORK")
	if work == "" {
		work = t.TempDir()
	}
	only := os.Getenv("VX_FMT_PROFILES")
	inputs := []string{"original", "noise"}
	if s := os.Getenv("VX_FMT_INPUTS"); s != "" {
		inputs = strings.Fields(s)
	}
	breaking, err := filepath.Abs("testdata/breaking")
	if err != nil {
		t.Fatal(err)
	}
	var rows []row
	for _, corpus := range append(corpora(t), breaking) {
		name := filepath.Base(corpus)
		for _, input := range inputs {
			base := filepath.Join(work, name, input)
			if err := os.RemoveAll(base); err != nil {
				t.Fatal(err)
			}
			orig := filepath.Join(base, "orig")
			copyTree(t, corpus, orig, input == "noise")
			if name == "breaking" {
				writeHuge(t, filepath.Join(orig, "huge.go"), input == "noise")
			}
			files := listFiles(t, orig)
			for _, p := range profiles {
				if only != "" && !slices.Contains(strings.Fields(only), p.name) {
					continue
				}
				t.Run(name+"/"+input+"/"+p.name, func(t *testing.T) {
					ref := filepath.Join(base, p.name, "ref")
					vx := filepath.Join(base, p.name, "vx")
					copyTree(t, orig, ref, false)
					copyTree(t, orig, vx, false)
					reference(t, tools, ref, files, p.enable)
					vxfmt(t, vx, p.enable)
					r := row{Corpus: name, Input: input, Profile: p.name, Files: len(files)}
					compare(t, orig, ref, vx, files, &r, strings.Contains(p.enable, "gci"))
					rows = append(rows, r)
					t.Logf("files=%d ref_changed=%d diffs=%d divergent=%d %s", r.Files, r.RefChanged, r.Diffs, r.Divergent, r.First)
					if r.Diffs > 0 {
						t.Errorf("%d files differ from the reference, first %s", r.Diffs, r.First)
					}
					if os.Getenv("VX_FMT_KEEP") == "" {
						_ = os.RemoveAll(filepath.Join(base, p.name))
					}
				})
			}
		}
	}
	data, err := json.MarshalIndent(rows, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "parity.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	fmt.Fprintf(os.Stderr, "parity rows written to %s\n", filepath.Join(work, "parity.json"))
}
