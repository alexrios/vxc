package destroy

import "os"

func Wipe(dir, mode string) error {
	if mode != "keep" {
		return os.RemoveAll(dir)
	}
	return nil
}

func Lock(dir, mode string) error {
	if mode != "keep" {
		return os.Chmod(dir, 0)
	}
	return nil
}
