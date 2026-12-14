package tempcall

import "testing"

func scratch(t *testing.T) string {
	return t.TempDir()
}
