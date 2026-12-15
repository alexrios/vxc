package app

import (
	"io"
	"io/fs"

	"github.com/versatile-sh/vxc/kit/atomicfile"
)

type outFile = atomicfile.OutFile

var openOut func(name string, perm fs.FileMode) (outFile, error)

func writeFile(filename string, orig, formatted []byte, perm fs.FileMode, errOut io.Writer) error {
	if openOut != nil {
		return atomicfile.WriteWith(filename, orig, formatted, perm, errOut, openOut)
	}
	return atomicfile.Write(filename, orig, formatted, perm, errOut)
}
