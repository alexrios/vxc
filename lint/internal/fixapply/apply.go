// Package fixapply merges and applies validated suggested fixes with import cleanup and backup-and-restore writes.
package fixapply

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/versatile-sh/vxc/kit/atomicfile"
	"github.com/versatile-sh/vxc/kit/diff"
	"github.com/versatile-sh/vxc/kit/port"
)

// Input configures a fix application pass over suggested fixes and their baseline metadata.
type Input struct {
	Fixes         []port.SuggestedFix
	PkgNames      map[string]map[string]string
	FileHashes    map[string][32]byte
	GeneratedMode string
	Diff          bool
	ErrOut        io.Writer
}

// Report summarizes fixes applied or skipped, updated files, post-fix hashes, and unified diff output.
type Report struct {
	Applied          int
	SkippedConflicts int
	SkippedGenerated int
	Changed          []string
	FileHashes       map[string][32]byte
	Diff             []byte
}

// Apply merges non-conflicting fixes atomically per SuggestedFix, post-processes Go files, and writes or diffs.
func Apply(in Input) (Report, error) {
	var rep Report
	fixes := DedupeFixes(in.Fixes)
	if len(fixes) == 0 {
		return rep, nil
	}

	baselines := make(map[string][]byte)
	perms := make(map[string]fs.FileMode)
	hashes := make(map[string][32]byte)
	generated := make(map[string]bool)

	loadBaseline := func(rawPath string) (string, []byte, bool, error) {
		path := filepath.Clean(rawPath)
		if data, ok := baselines[path]; ok {
			return path, data, generated[path], nil
		}
		info, err := os.Stat(path)
		if err != nil {
			return "", nil, false, err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return "", nil, false, err
		}
		sum := sha256.Sum256(data)
		if expected, ok := lookupHash(in.FileHashes, path, rawPath); ok && expected != sum {
			return "", nil, false, fmt.Errorf("concurrent file modification detected in %s: sha256 mismatch", path)
		}
		gen := isGenerated(in.GeneratedMode, path, data)
		baselines[path] = data
		perms[path] = info.Mode().Perm()
		hashes[path] = sum
		generated[path] = gen
		return path, data, gen, nil
	}

	accumulated := make(map[string][]Edit)
fixloop:
	for _, fix := range fixes {
		if len(fix.Edits) == 0 {
			continue
		}
		fileEdits := make(map[string][]Edit)
		for _, te := range fix.Edits {
			path, data, gen, err := loadBaseline(te.File)
			if err != nil {
				return rep, err
			}
			if gen {
				rep.SkippedGenerated++
				continue fixloop
			}
			if te.Start < 0 || te.Start > te.End || te.End > len(data) {
				rep.SkippedConflicts++
				continue fixloop
			}
			fileEdits[path] = append(fileEdits[path], Edit{
				Start: te.Start,
				End:   te.End,
				New:   string(te.NewText),
			})
		}

		touchedFiles := slices.Sorted(maps.Keys(fileEdits))
		after := make(map[string][]Edit, len(touchedFiles))
		for _, file := range touchedFiles {
			edits := fileEdits[file]
			SortEdits(edits)
			if _, _, err := validateEdits(len(baselines[file]), edits); err != nil {
				rep.SkippedConflicts++
				continue fixloop
			}
			if prev := accumulated[file]; len(prev) > 0 {
				merged, ok := Merge(prev, edits)
				if !ok {
					rep.SkippedConflicts++
					continue fixloop
				}
				edits = merged
			}
			after[file] = edits
		}
		maps.Copy(accumulated, after)
		rep.Applied++
	}

	files := slices.Sorted(maps.Keys(accumulated))
	var diffBuf bytes.Buffer
	for _, file := range files {
		edits := accumulated[file]
		if len(edits) == 0 {
			continue
		}
		baseline := baselines[file]
		final, err := ApplyBytes(baseline, edits)
		if err != nil {
			return rep, fmt.Errorf("apply edits to %s: %w", file, err)
		}
		if strings.HasSuffix(file, ".go") {
			pkgNames := lookupPkgNames(in.PkgNames, filepath.Dir(file))
			if formatted, err := FormatSourceRemoveImports(pkgNames, final); err == nil {
				final = formatted
			}
		}
		if bytes.Equal(baseline, final) {
			continue
		}
		if in.Diff {
			diffBuf.Write(diff.Unified(file+" (old)", baseline, file+" (new)", final))
		} else {
			if err := atomicfile.WriteChecked(file, baseline, final, hashes[file], perms[file], in.ErrOut); err != nil {
				return rep, err
			}
		}
		if rep.FileHashes == nil {
			rep.FileHashes = make(map[string][32]byte)
		}
		rep.FileHashes[file] = sha256.Sum256(final)
		rep.Changed = append(rep.Changed, file)
	}
	if diffBuf.Len() > 0 {
		rep.Diff = diffBuf.Bytes()
	}
	return rep, nil
}

func lookupHash(hashes map[string][32]byte, clean, raw string) ([32]byte, bool) {
	if len(hashes) == 0 {
		return [32]byte{}, false
	}
	if h, ok := hashes[clean]; ok {
		return h, true
	}
	if raw != clean {
		if h, ok := hashes[raw]; ok {
			return h, true
		}
	}
	return [32]byte{}, false
}

func lookupPkgNames(all map[string]map[string]string, dir string) map[string]string {
	if len(all) == 0 {
		return nil
	}
	return all[filepath.Clean(dir)]
}

func isGenerated(mode, path string, src []byte) bool {
	if mode == "disable" {
		return false
	}
	f, err := parser.ParseFile(token.NewFileSet(), path, src, parser.PackageClauseOnly|parser.ParseComments)
	if err != nil || f == nil {
		return false
	}
	if ast.IsGenerated(f) {
		return true
	}
	if mode == "strict" {
		return false
	}
	markers := [4]string{
		"code generated",
		"do not edit",
		"autogenerated file",
		"* generated by: swagger codegen ",
	}
	for _, cg := range f.Comments {
		text := strings.ToLower(cg.Text())
		for _, marker := range markers {
			if strings.Contains(text, marker) {
				return true
			}
		}
	}
	return false
}
