package replay

import (
	"context"
	"errors"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

type work struct {
	repo     repo
	c        candidate
	wt       string
	goDir    string
	parent   string
	code     []string
	all      []string
	goCode   []string
	codeDirs map[string]bool
	dirs     map[string]bool
	pkgs     []string
}

func newWork(r repo, c candidate, wt string) work {
	w := work{
		repo:     r,
		c:        c,
		wt:       wt,
		goDir:    filepath.Join(wt, filepath.FromSlash(r.prefix)),
		parent:   c.SHA + "^",
		dirs:     map[string]bool{},
		codeDirs: map[string]bool{},
	}
	seen := map[string]bool{}
	for _, ch := range c.Changes {
		w.all = append(w.all, ch.Path)
		if isTestFile(ch.Path) {
			w.dirs[path.Dir(ch.Path)] = true
		} else {
			w.code = append(w.code, ch.Path)
		}
		rel, ok := inModule(r.prefix, path.Dir(ch.Path))
		if ok && !seen[rel] {
			seen[rel] = true
			w.pkgs = append(w.pkgs, packagePattern(rel))
		}
		if !isTestFile(ch.Path) && strings.HasSuffix(ch.Path, ".go") {
			w.goCode = append(w.goCode, ch.Path)
			if ok {
				w.codeDirs[rel] = true
			}
		}
	}
	slices.Sort(w.pkgs)
	return w
}

func evaluate(ctx context.Context, r repo, c candidate, s session) (bug *Bug, discard string, err error) {
	w := newWork(r, c, filepath.Join(s.tmp, c.SHA[:12]))
	if err := addWorktree(ctx, r, w.wt, c.SHA); err != nil {
		return nil, "", err
	}
	defer func() { err = errors.Join(err, removeWorktree(context.WithoutCancel(ctx), r, w.wt)) }()

	if err := setState(ctx, w.wt, w.parent, w.code); err != nil {
		return nil, "", err
	}
	bugged, err := runTests(ctx, w.goDir, w.pkgs)
	if err != nil {
		return nil, "", err
	}
	if bugged.BuildFailed {
		return nil, "build failed on the parent code with the fix's tests", nil
	}
	if len(bugged.Failed) == 0 {
		return nil, "no witness: no test fails on the parent code", nil
	}
	if err := setState(ctx, w.wt, c.SHA, w.code); err != nil {
		return nil, "", err
	}
	fixed, err := runTests(ctx, w.goDir, w.pkgs)
	if err != nil {
		return nil, "", err
	}
	if fixed.BuildFailed {
		return nil, "build failed on the fixed code", nil
	}
	witnesses := witnessKeys(bugged.Failed, fixed.Passed)
	if len(witnesses) == 0 {
		return nil, "no witness: the failing tests also fail on the fixed code", nil
	}
	bug, err = newBug(ctx, w, witnesses)
	if err != nil {
		return nil, "", err
	}
	if err := checkBug(ctx, w, s, bug, witnesses); err != nil {
		return nil, "", err
	}
	return bug, "", nil
}

func newBug(ctx context.Context, w work, witnesses []key) (*Bug, error) {
	declared, err := parentTestNames(ctx, w.repo, w.parent, w.dirs)
	if err != nil {
		return nil, err
	}
	bug := &Bug{
		Commit:    w.c.SHA,
		Subject:   w.c.Subject,
		Files:     goFiles(w.c.Changes),
		Witnesses: keyNames(witnesses),
	}
	for _, k := range witnesses {
		if declared[k.Name] {
			bug.OldWitnesses = append(bug.OldWitnesses, k.String())
		}
	}
	return bug, nil
}

func witnessKeys(failed, passed map[key]bool) []key {
	var out []key
	for k := range failed {
		if passed[k] {
			out = append(out, k)
		}
	}
	slices.SortFunc(out, func(a, b key) int { return strings.Compare(a.String(), b.String()) })
	return out
}

func keyNames(keys []key) []string {
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, k.String())
	}
	return out
}

func parentTestNames(ctx context.Context, r repo, parent string, dirs map[string]bool) (map[string]bool, error) {
	list, err := gitOut(ctx, r.dir, "ls-tree", "-r", "--name-only", parent)
	if err != nil {
		return nil, err
	}
	names := map[string]bool{}
	for _, p := range strings.Split(list, "\n") {
		if !isTestFile(p) || !dirs[path.Dir(p)] {
			continue
		}
		src, err := gitOut(ctx, r.dir, "show", parent+":"+p)
		if err != nil {
			return nil, err
		}
		decls, err := testDecls(p, []byte(src))
		if err != nil {
			return nil, err
		}
		for _, d := range decls {
			names[d] = true
		}
	}
	return names, nil
}
