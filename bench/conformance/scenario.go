// Package conformance runs a vxc tool and its peers on the same small scenarios and compares what they observably do.
package conformance

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/tools/txtar"
)

// Categories a scenario declares; the runner checks that both sides really are in that category.
const (
	Success = "success"
	Finding = "finding"
	Failure = "failure"
	Edge    = "edge"
)

// Scenario is one directory stored as a txtar archive: its header holds the metadata, its files are materialised as is.
type Scenario struct {
	Name     string
	Tool     string
	Peers    []string
	Category string
	Tags     []string
	Summary  string
	Rules    []string
	Args     []string
	Env      []string
	Diverge  map[string]string
	Class    map[string]string
	// Expect maps a side to a required substring of its diagnostic. An empty value requires silence.
	Expect map[string]string
	Files  []txtar.File

	NoFinalNewline []string
	// Unreadable lists directories created empty and made unreadable (mode 0), which a txtar archive cannot express.
	Unreadable []string
	// UnreadableFiles lists files written and then made unreadable.
	UnreadableFiles []string
	// Symlinks lists link=target pairs created after the files; a target may be a loop.
	Symlinks []string
	// Huge is the size in bytes the huge-padding marker line of each file expands to.
	Huge int
	// Target replaces the default path the lint tools are run on, to name a file or a directory explicitly.
	Target string
}

// HugeMarker is the line of a scenario file that Materialise expands to Huge bytes of comment lines.
const HugeMarker = "//huge-padding\n"

// Load reads every *.txtar under root; the scenario name is its path relative to root without the extension.
func Load(root string) ([]*Scenario, error) {
	var out []*Scenario
	seen := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".txtar" {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		a, err := txtar.ParseFile(path)
		if err != nil {
			return err
		}
		s, err := parse(strings.TrimSuffix(filepath.ToSlash(rel), ".txtar"), a)
		if err != nil {
			return err
		}
		key := s.Tool + " " + s.fingerprint()
		if prev, dup := seen[key]; dup {
			return fmt.Errorf("%s: same files, settings and environment as %s", s.Name, prev)
		}
		seen[key] = s.Name
		out = append(out, s)
		return nil
	})
	return out, err
}

func parse(name string, a *txtar.Archive) (*Scenario, error) {
	s := &Scenario{Name: name, Diverge: map[string]string{}, Class: map[string]string{}, Expect: map[string]string{}, Files: a.Files}
	for i, line := range strings.Split(string(a.Comment), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			return nil, fmt.Errorf("%s:%d: header line is not key: value", name, i+1)
		}
		value = strings.TrimSpace(value)
		switch key {
		case "tool":
			s.Tool = value
		case "peers":
			s.Peers = strings.Fields(value)
		case "category":
			s.Category = value
		case "tags":
			s.Tags = strings.Fields(value)
		case "summary":
			s.Summary = value
		case "rules":
			s.Rules = strings.Fields(value)
		case "args":
			s.Args = strings.Fields(value)
		case "env":
			s.Env = strings.Fields(value)
		case "unreadable":
			s.Unreadable = strings.Fields(value)
		case "unreadablefile":
			s.UnreadableFiles = strings.Fields(value)
		case "symlink":
			s.Symlinks = strings.Fields(value)
		case "huge":
			if _, err := fmt.Sscanf(value, "%d", &s.Huge); err != nil {
				return nil, fmt.Errorf("%s:%d: huge takes a size in bytes", name, i+1)
			}
		case "target":
			s.Target = value
		case "nofinalnewline":
			s.NoFinalNewline = strings.Fields(value)
		case "diverge", "class":
			for _, pair := range strings.Fields(value) {
				side, v, ok := strings.Cut(pair, "=")
				if !ok || v == "" {
					return nil, fmt.Errorf("%s:%d: %s takes side=value pairs", name, i+1, key)
				}
				map[string]map[string]string{"diverge": s.Diverge, "class": s.Class}[key][side] = v
			}
		default:
			if side, ok := strings.CutPrefix(key, "expect."); ok && side != "" {
				s.Expect[side] = value
				continue
			}
			return nil, fmt.Errorf("%s:%d: unknown header key %q", name, i+1, key)
		}
	}
	switch {
	case s.Tool == "":
		return nil, fmt.Errorf("%s: no tool", name)
	case len(s.Peers) == 0:
		return nil, fmt.Errorf("%s: no peers", name)
	case !slices.Contains([]string{Success, Finding, Failure, Edge}, s.Category):
		return nil, fmt.Errorf("%s: category %q is not success, finding, failure or edge", name, s.Category)
	case s.Summary == "":
		return nil, fmt.Errorf("%s: no summary", name)
	}
	noFinalNewline(s.Files, s.NoFinalNewline)
	for peer := range s.Diverge {
		if !slices.Contains(s.Peers, peer) {
			return nil, fmt.Errorf("%s: diverge names %s, which is not a peer", name, peer)
		}
	}
	return s, nil
}

func (s *Scenario) fingerprint() string {
	h := sha256.New()
	fmt.Fprintf(h, "%q %q %q %q %q %q %q %d %q\n", s.Rules, s.Args, s.Env, s.NoFinalNewline, s.Unreadable, s.UnreadableFiles, s.Symlinks, s.Huge, s.Target)
	for _, f := range s.Files {
		fmt.Fprintf(h, "%s\n%d\n", f.Name, len(f.Data))
		h.Write(f.Data)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Materialise writes the scenario files under dir.
func (s *Scenario) Materialise(dir string) error {
	for _, f := range s.Files {
		path := filepath.Join(dir, filepath.FromSlash(f.Name))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			return err
		}
		if err := os.WriteFile(path, s.expand(f.Data), 0o600); err != nil {
			return err
		}
	}
	for _, l := range s.Symlinks {
		name, target, ok := strings.Cut(l, "=")
		if !ok {
			return fmt.Errorf("%s: symlink %q is not link=target", s.Name, l)
		}
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			return err
		}
		_ = os.Remove(path)
		if err := os.Symlink(target, path); err != nil {
			return err
		}
	}
	for _, f := range s.UnreadableFiles {
		if err := os.Chmod(filepath.Join(dir, filepath.FromSlash(f)), 0); err != nil {
			return err
		}
	}
	for _, d := range s.Unreadable {
		p := filepath.Join(dir, filepath.FromSlash(d))
		if err := os.MkdirAll(p, 0o750); err != nil {
			return err
		}
		if err := os.Chmod(p, 0); err != nil {
			return err
		}
	}
	return nil
}

func (s *Scenario) expand(data []byte) []byte {
	if s.Huge == 0 {
		return data
	}
	line := "// padding padding padding padding padding padding padding padding padding padding padding\n"
	pad := strings.Repeat(line, s.Huge/len(line)+1)
	return []byte(strings.ReplaceAll(string(data), HugeMarker, pad))
}

// Restore makes the unreadable files and directories removable again.
func (s *Scenario) Restore(dir string) {
	for _, f := range s.UnreadableFiles {
		_ = os.Chmod(filepath.Join(dir, filepath.FromSlash(f)), 0o600)
	}
	for _, d := range s.Unreadable {
		_ = os.Chmod(filepath.Join(dir, filepath.FromSlash(d)), 0o750)
	}
}

// Has reports whether the scenario holds a file with that slash path.
func (s *Scenario) Has(name string) bool {
	return slices.ContainsFunc(s.Files, func(f txtar.File) bool { return f.Name == name })
}
