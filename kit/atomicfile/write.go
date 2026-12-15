// Package atomicfile writes files atomically with backup restoration and optional SHA-256 verification.
package atomicfile

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
)

// OutFile is the file handle contract used by WriteWith when writing updated bytes in place.
type OutFile interface {
	io.Writer
	io.WriterAt
	io.Closer
	Truncate(size int64) error
}

// Write replaces filename with updated using a backup of orig so partial writes restore cleanly.
func Write(filename string, orig, updated []byte, perm fs.FileMode, errOut io.Writer) error {
	return WriteWith(filename, orig, updated, perm, errOut, defaultOpen)
}

// WriteChecked verifies filename on disk matches expectedSHA256 before writing updated via Write.
func WriteChecked(filename string, orig, updated []byte, expectedSHA256 [32]byte, perm fs.FileMode, errOut io.Writer) error {
	clean := filepath.Clean(filename)
	disk, err := os.ReadFile(clean)
	if err != nil {
		return err
	}
	if sha256.Sum256(disk) != expectedSHA256 {
		return fmt.Errorf("concurrent file modification detected in %s: sha256 mismatch", filename)
	}
	if orig == nil {
		orig = disk
	}
	return Write(filename, orig, updated, perm, errOut)
}

// WriteWith is Write using open to open the destination handle, primarily for fault-injection tests.
func WriteWith(filename string, orig, updated []byte, perm fs.FileMode, errOut io.Writer, open func(name string, perm fs.FileMode) (OutFile, error)) error {
	if perm == 0 {
		if info, err := os.Stat(filepath.Clean(filename)); err == nil {
			perm = info.Mode().Perm()
		} else {
			perm = 0o644
		}
	}
	root, bakBase, bakname, err := backupFile(filename, orig, perm)
	if err != nil {
		return err
	}
	defer root.Close()
	removeBackup := func() { _ = root.Remove(bakBase) }

	fout, err := open(filename, perm)
	if err != nil {
		removeBackup()
		return err
	}
	defer fout.Close()

	restoreFail := func(err error) {
		if errOut != nil {
			fmt.Fprintf(errOut, "gofmt: %s: error restoring file to original: %v; backup in %s\n", filename, err, bakname)
		}
	}

	n, err := fout.Write(updated)
	if err == nil {
		err = fout.Truncate(int64(n))
	}
	if err != nil {
		if n == 0 {
			removeBackup()
			return err
		}
		no, erro := fout.WriteAt(orig, 0)
		if erro != nil {
			restoreFail(erro)
			return err
		}
		if no < n {
			if erro = fout.Truncate(int64(no)); erro != nil {
				restoreFail(erro)
				return err
			}
		}
		if erro := fout.Close(); erro != nil {
			restoreFail(erro)
			return err
		}
		removeBackup()
		return err
	}
	if err := fout.Close(); err != nil {
		restoreFail(err)
		return err
	}
	removeBackup()
	return nil
}

func defaultOpen(name string, perm fs.FileMode) (OutFile, error) {
	return os.OpenFile(filepath.Clean(name), os.O_WRONLY, perm)
}

func backupFile(filename string, data []byte, perm fs.FileMode) (*os.Root, string, string, error) {
	dir, base := filepath.Split(filename)
	rootDir := dir
	if rootDir == "" {
		rootDir = "."
	}
	root, err := os.OpenRoot(filepath.Clean(rootDir))
	if err != nil {
		return nil, "", "", err
	}
	var (
		bakBase string
		f       *os.File
	)
	for {
		bakBase = base + "." + randomSuffix()
		f, err = root.OpenFile(bakBase, os.O_RDWR|os.O_CREATE|os.O_EXCL, perm)
		if err == nil {
			break
		}
		if !os.IsExist(err) {
			_ = root.Close()
			return nil, "", "", &fs.PathError{Op: "open", Path: filepath.Join(dir, bakBase), Err: errors.Unwrap(err)}
		}
	}
	_, err = f.Write(data)
	if err1 := f.Close(); err == nil {
		err = err1
	}
	if err != nil {
		_ = root.Remove(bakBase)
		_ = root.Close()
		return nil, "", "", err
	}
	return root, bakBase, filepath.Join(dir, bakBase), nil
}

func randomSuffix() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return strconv.FormatUint(binary.LittleEndian.Uint64(b[:])>>1, 10)
}
