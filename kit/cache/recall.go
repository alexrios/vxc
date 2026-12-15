package cache

import (
	"os"
	"path/filepath"
	"time"
)

// Recall returns what remember stored in file about the file at path while its size, times, inode and device are the same;
// remember skips a file that changed since Recall ran or shortly before now, or whose change time is not kept.
func Recall(file, path string) (v []byte, ok bool, remember func(v []byte, now time.Time) error) {
	st, exact, err := statOf(path)
	if err != nil || !exact {
		return nil, false, func([]byte, time.Time) error { return nil }
	}
	if b, err := os.ReadFile(filepath.Clean(file)); err == nil {
		if rec, ok := decodeIndex(b)[path]; ok && rec.trusted && rec.hasVal && rec.st == st {
			return rec.val, true, nil
		}
	}
	return nil, false, func(v []byte, now time.Time) error {
		again, _, err := statOf(path)
		cut := now.Add(-racyWindow).UnixNano()
		if err != nil || again != st || st.mtime >= cut || st.ctime >= cut {
			return err
		}
		return writeFile(file, encodeIndex(map[string]record{path: {st: st, val: v, hasVal: true, trusted: true}}))
	}
}
