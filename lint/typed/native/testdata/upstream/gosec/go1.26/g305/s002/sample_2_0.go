package zip

import (
	"archive/zip"
	"io"
	"os"
	"path"
)

func extractFile(f *zip.File, destPath string) error {
	filePath := path.Join(destPath, f.Name)      //@ diag("G305: File traversal when extracting zip/tar archive")
	os.MkdirAll(path.Dir(filePath), os.ModePerm) //@ diag("G104: Errors unhandled"), diag("G301: Expect directory permissions to be 0750 or less")

	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()

	fw, err := os.Create(filePath) //@ diag("G304: Potential file inclusion via variable")
	if err != nil {
		return err
	}
	defer fw.Close()

	if _, err = io.Copy(fw, rc); err != nil { //@ diag("G110: Potential DoS vulnerability via decompression bomb")
		return err
	}

	if f.FileInfo().Mode()&os.ModeSymlink != 0 {
		return nil
	}

	if err = os.Chtimes(filePath, f.ModTime(), f.ModTime()); err != nil {
		return err
	}
	return os.Chmod(filePath, f.FileInfo().Mode())
}
