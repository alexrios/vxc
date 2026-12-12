package build

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func cachedToolID(ctx context.Context, dir, tool string, env []string) ([]byte, error) {
	info, err := os.Stat(tool)
	if err != nil || dir == "" {
		return toolOutput(ctx, tool, env, "-V=full")
	}
	h := sha256.New()
	fmt.Fprintf(h, "vxtest tool id 1\x00%s\x00%d\x00%d\x00", tool, info.Size(), info.ModTime().UnixNano())
	for _, e := range env {
		if name, _, _ := strings.Cut(e, "="); slices.Contains(compileEnv, name) {
			fmt.Fprintf(h, "%s\x00", e)
		}
	}
	file := filepath.Join(dir, hex.EncodeToString(h.Sum(nil))+".id")
	if data, err := readFile(file); err == nil && len(data) > 0 {
		return data, nil
	}
	out, err := toolOutput(ctx, tool, env, "-V=full")
	if err != nil {
		return nil, err
	}
	if os.MkdirAll(dir, 0o750) == nil {
		if tmp, err := os.CreateTemp(dir, ".tmp-"); err == nil {
			_, werr := tmp.Write(out)
			cerr := tmp.Close()
			if werr == nil && cerr == nil && os.Rename(tmp.Name(), file) == nil {
				return out, nil
			}
			_ = os.Remove(tmp.Name())
		}
	}
	return out, nil
}
