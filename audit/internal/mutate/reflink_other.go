//go:build !linux

package mutate

import (
	"errors"
	"os"
)

func reflink(dst, src *os.File) error {
	return errors.New("reflink unsupported")
}
