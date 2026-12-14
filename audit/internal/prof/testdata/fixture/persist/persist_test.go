package persist

import (
	"os"
	"path/filepath"
	"testing"
)

var sink []byte

func TestAllocationFollowsAFileInTheCacheDir(t *testing.T) {
	base, err := os.UserCacheDir()
	if err != nil {
		t.Skip(err)
	}
	dir := filepath.Join(base, "vxfix-persist")
	marker := filepath.Join(dir, "seen")
	if _, err := os.Stat(marker); err == nil {
		sink = make([]byte, 400000)
		return
	}
	_ = os.MkdirAll(dir, 0o700)
	_ = os.WriteFile(marker, nil, 0o600)
	sink = make([]byte, 40000)
}
