package fixes

import (
	"bytes"
	"testing"
)

func TestPlain(t *testing.T) {
	var w bytes.Buffer
	_, _ = w.Write([]byte("test"))
	_ = bytes.Compare([]byte("a"), []byte("b"))
}
