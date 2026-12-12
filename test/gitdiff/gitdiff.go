// Package gitdiff lists the files that changed in a git work tree since a revision: committed, staged, unstaged
// and untracked, each path once, renames as a deletion and an addition.
package gitdiff

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/versatile-sh/vxc/test/envx"
	"github.com/versatile-sh/vxc/test/recovery"
	"github.com/versatile-sh/vxc/test/selection"
)

// Diff is the change set of a work tree: its top-level directory, the revision it is compared with and the files.
type Diff struct {
	Root    string
	Rev     string
	Changes []selection.Change
}

// Since compares the work tree of dir with rev; with merge set, with the merge base of rev and HEAD instead,
// so a branch is compared with the point where it left rev.
func Since(ctx context.Context, dir, rev string, merge bool) (Diff, error) {
	top, err := git(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return Diff{}, fmt.Errorf("not a git work tree: %w", err)
	}
	d := Diff{Root: filepath.Clean(strings.TrimSpace(top))}
	env, release := privateIndex(ctx, d.Root)
	defer release()
	type listing struct {
		out string
		err error
	}
	others := sync.OnceValue(func() listing {
		out, err := gitWith(ctx, d.Root, env, "ls-files", "--others", "--exclude-standard", "-z")
		return listing{out, err}
	})
	recovery.Go(ctx, func() { others() })
	defer others()
	if merge {
		base, err := git(ctx, d.Root, "merge-base", rev, "HEAD")
		if err != nil {
			return Diff{}, fmt.Errorf("no merge base with %s (shallow clone or missing ref): %w", rev, err)
		}
		rev = strings.TrimSpace(base)
	} else {
		full, err := git(ctx, d.Root, "rev-parse", "--verify", "--quiet", rev+"^{commit}")
		if err != nil {
			return Diff{}, fmt.Errorf("unknown revision %s: %w", rev, err)
		}
		rev = strings.TrimSpace(full)
	}
	d.Rev = rev
	diff, err := gitWith(ctx, d.Root, env, "diff", "--name-status", "--no-renames", "-z", rev, "--")
	if err != nil {
		return Diff{}, err
	}
	fields := strings.Split(strings.TrimSuffix(diff, "\x00"), "\x00")
	for i := 0; i+1 < len(fields); i += 2 {
		d.add(fields[i+1], strings.HasPrefix(fields[i], "D"))
	}
	untracked := others()
	if untracked.err != nil {
		return Diff{}, untracked.err
	}
	for f := range strings.SplitSeq(untracked.out, "\x00") {
		if f != "" {
			d.add(f, false)
		}
	}
	slices.SortFunc(d.Changes, func(a, b selection.Change) int { return strings.Compare(a.Path, b.Path) })
	d.Changes = slices.CompactFunc(d.Changes, func(a, b selection.Change) bool { return a.Path == b.Path })
	return d, nil
}

// File is one path of a work tree, slash-separated and relative to its top-level directory, with the digest of its
// content: the git object of a committed file, the SHA-256 of a changed one.
type File struct {
	Path string
	Sum  string
}

// Tree is the content of a work tree, git-ignored files apart: its top-level directory and every file sorted by path.
type Tree struct {
	Root  string
	Files []File
}

// Snapshot lists the files of the work tree of dir: those of HEAD with the content of every file that differs from
// it, untracked ones included. It fails outside git or before the first commit.
func Snapshot(ctx context.Context, dir string) (Tree, error) {
	type tracked struct {
		out string
		err error
	}
	head := sync.OnceValue(func() tracked {
		out, err := git(ctx, dir, "ls-tree", "-r", "-z", "--full-tree", "HEAD")
		return tracked{out, err}
	})
	recovery.Go(ctx, func() { head() })
	defer head()
	d, err := Since(ctx, dir, "HEAD", false)
	if err != nil {
		return Tree{}, err
	}
	t0 := head()
	if t0.err != nil {
		return Tree{}, t0.err
	}
	listing := t0.out
	files := map[string]string{}
	for entry := range strings.SplitSeq(listing, "\x00") {
		meta, path, ok := strings.Cut(entry, "\t")
		if !ok {
			continue
		}
		fields := strings.Fields(meta)
		if len(fields) != 3 {
			return Tree{}, fmt.Errorf("git ls-tree: bad entry %q", entry)
		}
		files[path] = "git:" + fields[2]
	}
	for _, c := range d.Changes {
		rel, err := filepath.Rel(d.Root, c.Path)
		if err != nil {
			return Tree{}, err
		}
		rel = filepath.ToSlash(rel)
		if c.Deleted {
			delete(files, rel)
			continue
		}
		b, err := os.ReadFile(c.Path)
		if err != nil {
			return Tree{}, err
		}
		files[rel] = fmt.Sprintf("%x", sha256.Sum256(b))
	}
	t := Tree{Root: d.Root, Files: make([]File, 0, len(files))}
	for path, sum := range files {
		t.Files = append(t.Files, File{Path: path, Sum: sum})
	}
	slices.SortFunc(t.Files, func(a, b File) int { return strings.Compare(a.Path, b.Path) })
	return t, nil
}

func (d *Diff) add(rel string, deleted bool) {
	d.Changes = append(d.Changes, selection.Change{Path: filepath.Join(d.Root, filepath.FromSlash(rel)), Deleted: deleted})
}

func git(ctx context.Context, dir string, args ...string) (string, error) {
	return gitWith(ctx, dir, nil, args...)
}

func privateIndex(ctx context.Context, root string) ([]string, func()) {
	none := func() {}
	path, err := git(ctx, root, "rev-parse", "--path-format=absolute", "--git-path", "index")
	if err != nil {
		return nil, none
	}
	src := strings.TrimSpace(path)
	info, err := os.Stat(src)
	if err != nil {
		return nil, none
	}
	b, err := os.ReadFile(src)
	if err != nil {
		return nil, none
	}
	f, err := os.CreateTemp(envx.TempDir(ctx), "vxtest-index-")
	if err != nil {
		return nil, none
	}
	_, err = f.Write(b)
	if cerr := f.Close(); err != nil || cerr != nil || os.Chtimes(f.Name(), info.ModTime(), info.ModTime()) != nil {
		os.Remove(f.Name())
		return nil, none
	}
	return []string{"GIT_INDEX_FILE=" + f.Name()}, func() { os.Remove(f.Name()) }
}

func gitWith(ctx context.Context, dir string, env []string, args ...string) (string, error) {
	scoped, isScoped := envx.From(ctx)
	path, err := envx.LookPath(scoped, isScoped, "git")
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, path, append([]string{"-c", "core.quotepath=off"}, args...)...)
	cmd.Dir = dir
	if isScoped {
		cmd.Env = slices.Clone(scoped)
	}
	cmd.Env = append(cmd.Environ(), env...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && stderr.Len() > 0 {
			return "", fmt.Errorf("git %s: %s", args[0], strings.TrimSpace(stderr.String()))
		}
		return "", fmt.Errorf("git %s: %w", args[0], err)
	}
	return string(out), nil
}

// Show returns the content of the file rel, relative to the top-level directory root, at revision rev.
func Show(ctx context.Context, root, rev, rel string) (string, error) {
	return git(ctx, root, "show", rev+":"+filepath.ToSlash(rel))
}
