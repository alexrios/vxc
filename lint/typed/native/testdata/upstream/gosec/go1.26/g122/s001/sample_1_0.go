package main

import (
	"io/fs"
	"os"
	"path/filepath"
)

func main() {
	_ = filepath.WalkDir("/var/data", func(path string, d fs.DirEntry, err error) error {
		_ = d
		_ = err
		target := path + ".bak"
		_, openErr := os.OpenFile(target, os.O_RDWR|os.O_CREATE, 0o600) //@ diag("G304: Potential file inclusion via variable"), diag("G122: Filesystem operation in filepath.Walk/WalkDir callback uses race-prone path; consider root-scoped APIs (e.g. os.Root) to prevent symlink TOCTOU traversal")
		return openErr
	})
}
