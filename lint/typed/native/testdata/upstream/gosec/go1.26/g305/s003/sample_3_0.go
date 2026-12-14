package tz

import (
	"archive/tar"
	"io"
	"os"
	"path"
)

func extractFile(f *tar.Header, tr *tar.Reader, destPath string) error {
	filePath := path.Join(destPath, f.Name)      //@ diag("G305: File traversal when extracting zip/tar archive")
	os.MkdirAll(path.Dir(filePath), os.ModePerm) //@ diag("G104: Errors unhandled"), diag("G301: Expect directory permissions to be 0750 or less")

	fw, err := os.Create(filePath) //@ diag("G304: Potential file inclusion via variable")
	if err != nil {
		return err
	}
	defer fw.Close()

	if _, err = io.Copy(fw, tr); err != nil {
		return err
	}

	if f.FileInfo().Mode()&os.ModeSymlink != 0 {
		return nil
	}

	if err = os.Chtimes(filePath, f.FileInfo().ModTime(), f.FileInfo().ModTime()); err != nil {
		return err
	}
	return os.Chmod(filePath, f.FileInfo().Mode())
}
