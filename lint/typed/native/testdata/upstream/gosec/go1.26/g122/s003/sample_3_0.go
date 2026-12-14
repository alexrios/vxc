package main

import (
	"os"
	"path/filepath"
)

func main() {
	_ = filepath.Walk("/tmp", func(path string, info os.FileInfo, err error) error {
		_ = path
		_ = info
		_ = err
		return os.Remove("/tmp/fixed-file")
	})
}
