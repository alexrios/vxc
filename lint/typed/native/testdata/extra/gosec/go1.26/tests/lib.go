package tests

import "os"

func Open(name string) (*os.File, error) {
	return os.Open(name)
}
