//go:build unix

package atomicfile

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

func openNoFollow(name string, flag int, perm fs.FileMode) (*os.File, error) {
	f, err := os.OpenFile(filepath.Clean(name), flag|syscall.O_NOFOLLOW, perm)
	if err != nil {
		if errors.Is(err, syscall.ELOOP) {
			return nil, fmt.Errorf("%w: %s", ErrSymlink, name)
		}
		return nil, err
	}
	return f, nil
}

func readNoFollow(name string) ([]byte, error) {
	f, err := openNoFollow(name, os.O_RDONLY, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

func openWriteNoFollow(name string, perm fs.FileMode) (OutFile, error) {
	return openNoFollow(name, os.O_WRONLY, perm)
}
