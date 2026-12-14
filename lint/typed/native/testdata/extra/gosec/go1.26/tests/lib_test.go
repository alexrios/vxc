package tests

import (
	"crypto/md5"
	"os"
	"testing"
)

func TestOpen(t *testing.T) {
	name := os.Getenv("NAME")
	f, err := os.Open(name)
	if err != nil {
		t.Skip(err)
	}
	f.Close()
	_ = md5.Sum(nil)
}
