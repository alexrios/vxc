package selecttest

import (
	"errors"
	"fmt"
	"os"

	"github.com/versatile-sh/vxc/audit/internal/covprofile"
)

type profileBlock struct {
	File      string
	StartLine int
	EndLine   int
	Count     int
}

func readProfile(path string) ([]profileBlock, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("coverage profile: %w", err)
	}
	defer f.Close()
	var blocks []profileBlock
	var file string
	err = covprofile.Read(f, func(b covprofile.Block) {
		if string(b.File) != file {
			file = string(b.File)
		}
		blocks = append(blocks, profileBlock{File: file, StartLine: b.StartLine, EndLine: b.EndLine, Count: b.Count})
	})
	if errors.Is(err, covprofile.ErrMissingMode) {
		return nil, fmt.Errorf("coverage profile %s: missing mode line", path)
	}
	if err != nil {
		return nil, err
	}
	return blocks, nil
}

func parseProfileBlock(line string) (profileBlock, error) {
	b, ok := covprofile.ParseLine([]byte(line))
	if !ok {
		return profileBlock{}, fmt.Errorf("coverage profile: bad line %q", line)
	}
	return profileBlock{File: string(b.File), StartLine: b.StartLine, EndLine: b.EndLine, Count: b.Count}, nil
}
