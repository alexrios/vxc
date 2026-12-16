//go:build !unix

package atomicfile

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

func rejectSymlink(name string) (string, error) {
	clean := filepath.Clean(name)
	info, err := os.Lstat(clean)
	if err != nil {
		return "", err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("%w: %s", ErrSymlink, name)
	}
	return clean, nil
}

func readNoFollow(name string) ([]byte, error) {
	clean, err := rejectSymlink(name)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(clean)
}

func openWriteNoFollow(name string, perm fs.FileMode) (OutFile, error) {
	clean, err := rejectSymlink(name)
	if err != nil {
		return nil, err
	}
	return os.OpenFile(clean, os.O_WRONLY, perm)
}
