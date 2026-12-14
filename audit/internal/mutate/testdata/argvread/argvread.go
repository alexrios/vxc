package argvread

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

func Execute() error {
	var args []string
	if filepath.Base(os.Args[0]) != "argvread.test" {
		args = os.Args[1:]
	}
	for _, a := range args {
		if !strings.HasPrefix(a, "-") {
			return errors.New("unknown command " + a)
		}
	}
	return nil
}
