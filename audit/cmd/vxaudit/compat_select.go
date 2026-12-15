package main

import (
	"bytes"
	"fmt"
	goast "go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/compat"
	"github.com/versatile-sh/vxc/audit/internal/migrate"
	"github.com/versatile-sh/vxc/audit/internal/mutate"
)

type selection struct {
	only      []string
	outside   map[string]bool
	ref       string
	empty     bool
	unmatched []string
	dropOut   bool
	extra     []compat.Mutant
}

func firstSetting(set map[string][]string, keys ...string) string {
	for _, k := range keys {
		if v := set[k]; len(v) > 0 && strings.TrimSpace(v[0]) != "" {
			return strings.TrimSpace(v[0])
		}
	}
	return ""
}

func gitChanges(root, ref string) (compat.Changes, error) {
	var patch []byte
	if st, err := os.Stat(ref); err == nil && st.Mode().IsRegular() {
		if patch, err = os.ReadFile(ref); err != nil {
			return nil, err
		}
	} else {
		cmd := exec.Command("git", "diff", "-U0", "--relative", "--no-prefix", "--no-color", ref)
		cmd.Dir = root
		var out, errb bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &errb
		if err := cmd.Run(); err != nil {
			return nil, &diffError{err: err, out: strings.TrimSpace(errb.String())}
		}
		patch = out.Bytes()
	}
	changes := compat.ParseUnifiedDiff(patch)
	un := exec.Command("git", "ls-files", "--others", "--exclude-standard")
	un.Dir = root
	if out, err := un.Output(); err == nil {
		changes.AddNewFiles(strings.Fields(string(out)))
	}
	return changes, nil
}

type diffError struct {
	err error
	out string
}

func (e *diffError) Error() string {
	return "an error occured while calling git diff: " + e.err.Error() + "\n\n" + e.out
}

func walkedGoFiles(root string, excluded func(string) bool) map[string]bool {
	walked := map[string]bool{}
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if n := d.Name(); n == ".git" || n == "vendor" || n == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(path, ".go") {
			rel, _ := filepath.Rel(root, path)
			if !excluded(rel) {
				walked[filepath.ToSlash(rel)] = true
			}
		}
		return nil
	})
	return walked
}

func mutantKey(m compat.Mutant) string {
	if m.Key != "" {
		return m.Key
	}
	return mutate.OnlyKey(m.File, m.Line, m.Column, m.Operator)
}

func selectGremlins(root string, inv *migrate.Invocation, list func() (*compat.Run, error)) (*selection, error) {
	g, err := compat.ParseGremlins(inv.Settings)
	if err != nil {
		return nil, err
	}
	if g.Diff == "" && len(g.MutantIDs) == 0 {
		return nil, nil
	}
	listed, err := list()
	if err != nil {
		return nil, err
	}
	view := *listed
	view.Mutants = append([]compat.Mutant(nil), listed.Mutants...)
	g.Prepare(&view)
	sel := &selection{outside: map[string]bool{}, ref: g.Diff}
	var changes compat.Changes
	if g.Diff != "" {
		if changes, err = gitChanges(root, g.Diff); err != nil {
			return nil, err
		}
		files := changes.GoFiles()
		if len(files) == 0 {
			sel.empty = true
		} else {
			walked := walkedGoFiles(root, g.Excluded)
			hit := false
			for _, f := range files {
				hit = hit || walked[f]
			}
			if !hit {
				sel.unmatched = files
			}
		}
	}
	ids := map[string]bool{}
	for _, id := range g.MutantIDs {
		ids[id] = true
	}
	for _, m := range view.Mutants {
		in := true
		if g.Diff != "" {
			in = changes.Touches(m.File, m.Line)
		}
		if len(ids) > 0 {
			in = in && ids[m.ID]
		}
		if in {
			sel.only = append(sel.only, mutantKey(m))
		} else {
			sel.outside[mutantKey(m)] = true
		}
	}
	return sel, nil
}

func selectGorgon(root string, inv *migrate.Invocation, list func() (*compat.Run, error)) (*selection, error) {
	g, err := compat.ParseGorgon(inv.Settings)
	if err != nil {
		return nil, err
	}
	for _, r := range inv.DirRules {
		g.DirRules = append(g.DirRules, compat.DirRule{Dir: r.Dir, Whitelist: r.Whitelist, Blacklist: r.Blacklist})
	}
	for _, e := range inv.Suppress {
		g.Suppress = append(g.Suppress, compat.SuppressEntry{Location: e.Location, Operators: e.Operators})
	}
	g.Root = root
	ref := firstSetting(inv.Settings, "diff")
	listed, err := list()
	if err != nil {
		return nil, err
	}
	var changes compat.Changes
	if ref != "" {
		if changes, err = gitChanges(root, ref); err != nil {
			return nil, err
		}
	}
	sel := &selection{outside: map[string]bool{}, ref: ref, dropOut: true}
	profile := compat.NewGorgonProfile(root, listed.Source)
	keeps := g.Filter()
	for _, m := range listed.Mutants {
		_, generated := profile.Name(m)
		if generated && keeps(m) && (ref == "" || changes.Touches(m.File, m.Line)) {
			if m.Status == compat.NotViable {
				sel.extra = append(sel.extra, m)
				continue
			}
			sel.only = append(sel.only, mutantKey(m))
		} else {
			sel.outside[mutantKey(m)] = true
		}
	}
	return sel, nil
}

func selectMutesting(root string, inv *migrate.Invocation, list func() (*compat.Run, error)) (*selection, error) {
	pattern := firstSetting(inv.Settings, "match")
	files := map[string]bool{}
	for _, a := range inv.Settings["arg"] {
		if strings.HasSuffix(a, ".go") {
			files[filepath.ToSlash(filepath.Clean(a))] = true
		}
	}
	if pattern == "" && len(files) == 0 {
		return nil, nil
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, err
	}
	listed, err := list()
	if err != nil {
		return nil, err
	}
	sel := &selection{outside: map[string]bool{}, dropOut: true}
	for _, m := range listed.Mutants {
		name := m.Function
		if _, short, ok := strings.Cut(name, "."); ok {
			name = short
		}
		if re.MatchString(name) && (len(files) == 0 || files[filepath.ToSlash(m.File)]) {
			if m.Status == compat.NotViable {
				sel.extra = append(sel.extra, m)
				continue
			}
			sel.only = append(sel.only, mutantKey(m))
		} else {
			sel.outside[mutantKey(m)] = true
		}
	}
	return sel, nil
}

func mutestingFiles(args []string, stdout, stderr io.Writer) (int, bool) {
	var list, ast bool
	var targets []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch strings.TrimLeft(a, "-") {
		case "list-files":
			list = strings.HasPrefix(a, "-")
		case "print-ast":
			ast = strings.HasPrefix(a, "-")
		default:
			if !strings.HasPrefix(a, "-") {
				targets = append(targets, a)
			}
		}
	}
	if !list && !ast {
		return 0, false
	}
	files := goSourceFiles(targets)
	if len(files) == 0 {
		fmt.Fprintln(stderr, "Could not find any suitable Go source files")
		return 1, true
	}
	for _, f := range files {
		fmt.Fprintln(stdout, f)
		if !list {
			node, err := parseForAST(f)
			if err != nil {
				fmt.Fprintf(stderr, "Could not open file %q: %v\n", f, err)
				return 1, true
			}
			goast.Walk(&astPrinter{out: stdout}, node)
			fmt.Fprintln(stdout)
		}
	}
	return 0, true
}

func goSourceFiles(targets []string) []string {
	if len(targets) == 0 {
		targets = []string{"."}
	}
	var out []string
	seen := map[string]bool{}
	add := func(p string) {
		p = filepath.ToSlash(filepath.Clean(p))
		if strings.HasSuffix(p, ".go") && !strings.HasSuffix(p, "_test.go") && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	for _, t := range targets {
		t = strings.TrimSuffix(t, "...")
		if t == "" {
			t = "."
		}
		st, err := os.Stat(t)
		if err != nil {
			continue
		}
		if !st.IsDir() {
			add(t)
			continue
		}
		_ = filepath.WalkDir(t, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() && (d.Name() == ".git" || d.Name() == "vendor") {
				return filepath.SkipDir
			}
			if !d.IsDir() {
				add(path)
			}
			return nil
		})
	}
	return out
}

func parseForAST(path string) (*goast.File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parser.ParseFile(token.NewFileSet(), "", data, parser.ParseComments|parser.AllErrors)
}

type astPrinter struct {
	out   io.Writer
	level int
}

func (p *astPrinter) Visit(node goast.Node) goast.Visitor {
	if node == nil {
		p.level--
		return p
	}
	p.level++
	fmt.Fprintf(p.out, "%s(%p)%#v\n", strings.Repeat("\t", p.level), node, node)
	return p
}
