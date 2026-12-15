package gitdiff

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Ignored digests the path, mode, size and time of every git-ignored file of the work tree at root, outside the
// directories except. ok is false when there are more than limit of them: it stops there, so a large one costs no more.
func Ignored(ctx context.Context, root string, limit int, except ...string) (digest string, ok bool, err error) {
	out, err := git(ctx, root, "ls-files", "--others", "--ignored", "--exclude-standard", "--directory", "-z")
	if err != nil {
		return "", false, err
	}
	h := sha256.New()
	n := 0
	errLimit := fmt.Errorf("more than %d ignored files", limit)
	for rel := range strings.SplitSeq(out, "\x00") {
		if rel == "" {
			continue
		}
		err := filepath.WalkDir(filepath.Join(root, filepath.FromSlash(rel)), func(p string, d fs.DirEntry, err error) error {
			switch {
			case os.IsNotExist(err):
				return nil
			case err != nil:
				return err
			case d.IsDir() && slices.Contains(except, p):
				return filepath.SkipDir
			}
			if n++; n > limit {
				return errLimit
			}
			info, err := d.Info()
			if os.IsNotExist(err) {
				return nil
			}
			if err != nil {
				return err
			}
			stamp := int64(0)
			if !d.IsDir() {
				stamp = info.ModTime().UnixNano()
			}
			fmt.Fprintf(h, "%s\x00%s %d %d\x00", p, info.Mode(), info.Size(), stamp)
			return nil
		})
		if errors.Is(err, errLimit) {
			return "", false, nil
		}
		if err != nil {
			return "", false, err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), true, nil
}
