package cache

import (
	"encoding/json"
	"hash"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/versatile-sh/vxc/audit/report"
)

// Version is bumped whenever a change of the tool can change a cached verdict.
const Version = 6

// Mutant is the cached outcome of one mutant.
type Mutant struct {
	Status   report.Status `json:"status"`
	Covering []string      `json:"covering,omitempty"`
	KilledBy []string      `json:"killed_by,omitempty"`
}

// Test is the cached timing of one test.
type Test struct {
	Name   string `json:"name"`
	WallMS int64  `json:"wall_ms"`
	ProcMS int64  `json:"proc_ms"`
	Failed bool   `json:"failed,omitempty"`
}

// File is the cache entry of one package.
type File struct {
	Version int               `json:"version"`
	Package string            `json:"package"`
	Digest  string            `json:"digest"`
	Ran     bool              `json:"ran,omitempty"`
	Tests   []Test            `json:"tests"`
	Mutants map[string]Mutant `json:"mutants"`
}

// Read returns the entry at path when it was written for importPath and digest by this version, else nil.
func Read(path, importPath, digest string) *File {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var c File
	if json.Unmarshal(data, &c) != nil || c.Version != Version || c.Package != importPath || c.Digest != digest {
		return nil
	}
	return &c
}

// Cacheable reports whether a mutant with this status may be stored: the verdict is a property of the code, not of the run.
func Cacheable(status report.Status) bool {
	return status == report.Killed || status == report.Survived || status == report.NotCovered || status == report.TimedOut
}

// Write stores file at path atomically, ignoring failures: a cache that cannot be written is only a slower run.
func Write(dir, path string, file File) {
	data, err := json.Marshal(file)
	if err != nil || os.MkdirAll(dir, 0o755) != nil {
		return
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return
	}
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if werr != nil || cerr != nil || os.Rename(tmp.Name(), path) != nil {
		os.Remove(tmp.Name())
	}
}

// WriteParts feeds parts, JSON encoded and NUL separated, to h.
func WriteParts(h hash.Hash, parts ...any) {
	for _, part := range parts {
		h.Write([]byte(toText(part)))
		h.Write([]byte{0})
	}
}

func toText(v any) string {
	data, _ := json.Marshal(v)
	return string(data)
}

// HashFile feeds the labelled file to h, reporting false when it cannot be read.
func HashFile(h hash.Hash, path, label string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	WriteParts(h, label, len(data))
	h.Write(data)
	return true
}

// HashTree feeds every file under root that accept admits, or all when accept is nil, to h.
func HashTree(h hash.Hash, root string, accept func(name string) bool) bool {
	if _, err := os.Stat(root); err != nil {
		return os.IsNotExist(err)
	}
	ok := true
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || (accept != nil && !accept(d.Name())) {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		ok = ok && HashFile(h, path, filepath.ToSlash(rel))
		return nil
	})
	return err == nil && ok
}
