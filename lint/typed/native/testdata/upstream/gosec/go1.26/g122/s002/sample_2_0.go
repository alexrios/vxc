package main

import (
	"io/fs"
	"path/filepath"
)

func main() {
	_ = filepath.WalkDir("/tmp", func(path string, d fs.DirEntry, err error) error {
		_ = path
		_ = d
		_ = err
		return nil
	})
}
