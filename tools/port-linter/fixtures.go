package main

import (
	"fmt"
	"go/format"
	"go/parser"
	"go/scanner"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

const fixtureModule = "example.com"

var wantNote = regexp.MustCompile(`//\s*want\s`)

type testPackage struct {
	path    string
	wants   int
	imports []string
}

func diag(pattern string) string {
	if strings.Contains(pattern, "`") {
		return "diag(re" + strconv.Quote(pattern) + ")"
	}
	return "diag(re`" + pattern + "`)"
}

func patterns(note string) ([]string, error) {
	var s scanner.Scanner
	fset := token.NewFileSet()
	s.Init(fset.AddFile("", fset.Base(), len(note)), []byte(note), nil, 0)
	var out []string
	fact := 0
	for {
		_, tok, lit := s.Scan()
		switch {
		case tok == token.EOF || tok == token.SEMICOLON:
			return out, nil
		case tok == token.STRING && fact == 2:
			fact = 0
		case tok == token.STRING && fact == 0:
			p, err := strconv.Unquote(lit)
			if err != nil {
				return nil, err
			}
			out = append(out, p)
		case tok == token.IDENT && fact == 0:
			fact = 1
		case tok == token.COLON && fact == 1:
			fact = 2
		case len(out) == 0:
			return nil, nil
		default:
			return nil, fmt.Errorf("a want note with %s %q, which the oracle has no form for", tok, lit)
		}
	}
}

func converted(src string) (string, int, error) {
	lines := strings.Split(src, "\n")
	wants := 0
	for i, line := range lines {
		loc := wantNote.FindAllStringIndex(line, -1)
		if loc == nil {
			continue
		}
		at := loc[len(loc)-1]
		ps, err := patterns(line[at[1]:])
		if err != nil {
			return "", 0, fmt.Errorf("line %d: %w", i+1, err)
		}
		if len(ps) == 0 {
			continue
		}
		notes := make([]string, len(ps))
		for j, p := range ps {
			notes[j] = diag(p)
		}
		lines[i] = line[:at[0]] + "//@ " + strings.Join(notes, ", ")
		wants += len(ps)
	}
	return strings.Join(lines, "\n"), wants, nil
}

func siblings(src []byte, known map[string]bool) ([]string, []byte, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", src, parser.ImportsOnly)
	if err != nil {
		return nil, src, err
	}
	var found []string
	out := slices.Clone(src)
	for i := len(f.Imports) - 1; i >= 0; i-- {
		spec := f.Imports[i]
		p, _ := strconv.Unquote(spec.Path.Value)
		if !known[p] {
			continue
		}
		found = append(found, p)
		from, to := fset.Position(spec.Path.Pos()).Offset, fset.Position(spec.Path.End()).Offset
		out = append(out[:from:from], append([]byte(strconv.Quote(fixtureModule+"/"+p)), out[to:]...)...)
	}
	return found, out, nil
}

func (p *port) testPackages(src string) (map[string]*testPackage, error) {
	pkgs := map[string]*testPackage{}
	known := map[string]bool{}
	err := filepath.WalkDir(src, func(name string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(name) != ".go" {
			return err
		}
		rel, err := filepath.Rel(src, filepath.Dir(name))
		if err != nil {
			return err
		}
		known[filepath.ToSlash(rel)] = true
		return nil
	})
	if err != nil {
		return nil, err
	}
	for rel := range known {
		tp := &testPackage{path: rel}
		entries, err := os.ReadDir(filepath.Join(src, filepath.FromSlash(rel)))
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if e.IsDir() || filepath.Ext(e.Name()) != ".go" {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(src, filepath.FromSlash(rel), e.Name()))
			if err != nil {
				return nil, err
			}
			tp.wants += len(wantNote.FindAllIndex(raw, -1))
			if deps, _, err := siblings(raw, known); err == nil {
				tp.imports = append(tp.imports, deps...)
			}
		}
		pkgs[rel] = tp
	}
	return pkgs, nil
}

func closure(pkgs map[string]*testPackage, roots []string) []string {
	seen := map[string]bool{}
	var add func(string)
	add = func(name string) {
		if seen[name] || pkgs[name] == nil {
			return
		}
		seen[name] = true
		for _, dep := range pkgs[name].imports {
			add(dep)
		}
	}
	for _, r := range roots {
		add(r)
	}
	return sortedKeys(seen)
}

func (p *port) fixtures() error {
	src := filepath.Join(p.upstream.dir, "testdata", "src")
	if _, err := os.Stat(src); err != nil {
		p.left("the upstream package has no testdata/src: write the oracle fixtures under lint/typed/native/testdata/upstream/%s by hand", p.name)
		return nil
	}
	pkgs, err := p.testPackages(src)
	if err != nil {
		return err
	}
	claimed := map[string]bool{}
	for _, s := range p.skip {
		if pkgs[s] == nil {
			return fmt.Errorf("-skip %s: the upstream testdata/src has no such package", s)
		}
		claimed[s] = true
	}
	for _, o := range p.upstream.others {
		if pkgs[o] != nil && !claimed[o] {
			claimed[o] = true
			p.note("the upstream test runs %s with an analyzer of its own: left out of the fixtures", o)
		}
	}
	for _, v := range p.variants {
		for _, name := range v.packages {
			if pkgs[name] == nil {
				return fmt.Errorf("-variant %s: the upstream testdata/src has no package %s", v.name, name)
			}
			claimed[name] = true
		}
	}
	var def []string
	for name, tp := range pkgs {
		if tp.wants > 0 && !claimed[name] {
			def = append(def, name)
		}
	}
	sort.Strings(def)
	known := map[string]bool{}
	for name := range pkgs {
		known[name] = true
	}
	base := p.native("testdata", "upstream", p.name)
	version := "go" + p.upstream.goVersion
	if len(def) > 0 {
		if err := p.writeFixture(src, filepath.Join(base, version), closure(pkgs, def), known); err != nil {
			return err
		}
		p.note("oracle fixture %s with the upstream test packages %s", version, strings.Join(def, ", "))
	}
	for _, v := range p.variants {
		if err := p.writeFixture(src, filepath.Join(base, v.name, version), closure(pkgs, v.packages), known); err != nil {
			return err
		}
		p.note("oracle fixture %s/%s with the upstream test packages %s", v.name, version, strings.Join(v.packages, ", "))
	}
	if len(p.variants) > 0 {
		return p.oracleVariants(len(def) == 0)
	}
	if len(def) == 0 {
		p.left("no upstream test package has a want note: write the oracle fixtures by hand")
	}
	return nil
}

func (p *port) writeFixture(src, dst string, pkgs []string, known map[string]bool) error {
	for _, pkg := range pkgs {
		from := filepath.Join(src, filepath.FromSlash(pkg))
		entries, err := os.ReadDir(from)
		if err != nil {
			return err
		}
		to := filepath.Join(dst, filepath.FromSlash(pkg))
		if err := os.MkdirAll(to, 0o755); err != nil {
			return err
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(from, e.Name()))
			if err != nil {
				return err
			}
			if filepath.Ext(e.Name()) == ".go" {
				if raw, err = p.fixtureFile(raw, known); err != nil {
					p.left("fixture %s/%s: %v", pkg, e.Name(), err)
				}
			}
			if err := os.WriteFile(filepath.Join(to, e.Name()), raw, 0o644); err != nil {
				return err
			}
		}
	}
	return nil
}

func (p *port) fixtureFile(raw []byte, known map[string]bool) ([]byte, error) {
	_, moved, err := siblings(raw, known)
	if err != nil {
		return raw, err
	}
	text, _, err := converted(string(moved))
	if err != nil {
		return raw, err
	}
	if out, err := format.Source([]byte(text)); err == nil {
		return out, nil
	}
	return []byte(text), nil
}

func (p *port) oracleTables() string {
	return p.lint("typed", "internal", "oracletest", "oracle.go")
}

func (p *port) oracleVariants(flagsetOnly bool) error {
	name := p.oracleTables()
	raw, err := os.ReadFile(name)
	if err != nil {
		return err
	}
	src := string(raw)
	var entries strings.Builder
	for _, v := range p.variants {
		lit, err := goLiteral(v.settings)
		if err != nil {
			return fmt.Errorf("-variant %s: %w", v.name, err)
		}
		fmt.Fprintf(&entries, "\t{%q, map[string]map[string]any{%q: %s}},\n", v.name, p.name, lit)
	}
	src, err = insertBefore(src, "var FlagsetVariants = []Variant{\n", "\n}\n", entries.String())
	if err != nil {
		return err
	}
	if flagsetOnly {
		const decl = "var FlagsetChecks = map[string]bool{"
		i := strings.Index(src, decl)
		if i < 0 {
			return fmt.Errorf("oracle.go has no %q", decl)
		}
		end := i + strings.Index(src[i:], "}")
		src = src[:end] + fmt.Sprintf(", %q: true", p.name) + src[end:]
	}
	out, err := format.Source([]byte(src))
	if err != nil {
		return err
	}
	return os.WriteFile(name, out, 0o644)
}

func insertBefore(src, open, closing, text string) (string, error) {
	i := strings.Index(src, open)
	if i < 0 {
		return "", fmt.Errorf("no %q to add to", strings.TrimSpace(open))
	}
	j := strings.Index(src[i:], closing)
	if j < 0 {
		return "", fmt.Errorf("%q is not closed", strings.TrimSpace(open))
	}
	at := i + j + 1
	return src[:at] + text + src[at:], nil
}
