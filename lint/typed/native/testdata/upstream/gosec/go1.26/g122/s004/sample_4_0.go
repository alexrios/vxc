package main

import (
	"io/fs"
	"os"
	"path/filepath"
)

func main() {
	root, err := os.OpenRoot("/tmp")
	if err != nil {
		return
	}
	defer root.Close()

	_ = filepath.WalkDir("/tmp", func(path string, d fs.DirEntry, err error) error {
		_ = d
		_ = err
		_, openErr := root.Open(path)
		return openErr
	})
}
