package mutate

import (
	"io"

	"github.com/versatile-sh/vxc/audit/internal/covprofile"
)

type block struct {
	File      string
	StartLine int
	StartCol  int
	EndLine   int
	EndCol    int
	Stmts     int
	Count     int
}

func parseProfile(r io.Reader) ([]block, error) {
	var blocks []block
	var file string
	err := covprofile.Read(r, func(b covprofile.Block) {
		if string(b.File) != file {
			file = string(b.File)
		}
		blocks = append(blocks, block{File: file, StartLine: b.StartLine, StartCol: b.StartCol, EndLine: b.EndLine, EndCol: b.EndCol, Stmts: b.Stmts, Count: b.Count})
	})
	return blocks, err
}
