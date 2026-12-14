package solo

import (
	"os"
	"path/filepath"
)

func Walk(root string) error {
	return filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		return err
	})
}
