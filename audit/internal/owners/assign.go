package owners

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/versatile-sh/vxc/audit/report"
)

var locations = []string{
	filepath.Join(".github", "CODEOWNERS"),
	"CODEOWNERS",
	filepath.Join("docs", "CODEOWNERS"),
}

// Load reads the CODEOWNERS file of the repository at root, trying .github/, the root and docs/ in that order.
// It returns nil Rules and a nil error when none exists.
func Load(root string) (*Rules, error) {
	for _, loc := range locations {
		f, err := os.Open(filepath.Join(root, loc))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("owners: open %s: %w", loc, err)
		}
		rules, perr := Parse(f)
		_ = f.Close()
		return rules, perr
	}
	return nil, nil
}

// Assign fills Owners on every finding and mutant of r from the CODEOWNERS file under root; no file leaves r unchanged.
func Assign(root string, r *report.Report) error {
	rules, err := Load(root)
	if err != nil || rules == nil || r == nil {
		return err
	}
	byFile := map[string][]string{}
	ownersOf := func(file string) []string {
		names, known := byFile[file]
		if !known {
			names = rules.Owners(relative(root, file))
			byFile[file] = names
		}
		return append([]string(nil), names...)
	}
	for i := range r.Findings {
		r.Findings[i].Owners = ownersOf(r.Findings[i].File)
	}
	if r.Mutation == nil {
		return nil
	}
	for i := range r.Mutation.Mutants {
		r.Mutation.Mutants[i].Owners = ownersOf(r.Mutation.Mutants[i].File)
	}
	return nil
}

func relative(root, file string) string {
	if filepath.IsAbs(file) {
		if rel, err := filepath.Rel(root, file); err == nil && !strings.HasPrefix(rel, "..") {
			return filepath.ToSlash(rel)
		}
	}
	return filepath.ToSlash(file)
}
