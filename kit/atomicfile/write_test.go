package atomicfile_test

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/kit/atomicfile"
)

type shortDisk struct {
	*os.File
	room       int
	failRepair bool
	err        error
}

func (s *shortDisk) Write(b []byte) (int, error) {
	if len(b) > s.room {
		n, _ := s.File.Write(b[:s.room])
		return n, s.err
	}
	return s.File.Write(b)
}

func (s *shortDisk) WriteAt(b []byte, off int64) (int, error) {
	if s.failRepair {
		return 0, s.err
	}
	return s.File.WriteAt(b, off)
}

func TestWriteReplacesContentAndCleansBackup(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.go")
	orig := []byte("package p\nvar x = 1\n")
	updated := []byte("package p\nvar x = 2\n")
	if err := os.WriteFile(path, orig, 0o640); err != nil {
		t.Fatal(err)
	}
	var errOut bytes.Buffer
	if err := atomicfile.Write(path, orig, updated, 0o640, &errOut); err != nil {
		t.Fatalf("Write: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, updated) {
		t.Fatalf("got %q, want %q", got, updated)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || errOut.Len() != 0 {
		t.Fatalf("leftovers %d, stderr %q", len(entries), errOut.String())
	}
}

func TestWriteCheckedAbortsOnSHA256Mismatch(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.go")
	orig := []byte("package p\nvar x = 1\n")
	external := []byte("package p\nvar x = 999\n")
	updated := []byte("package p\nvar x = 2\n")
	if err := os.WriteFile(path, orig, 0o644); err != nil {
		t.Fatal(err)
	}
	expected := sha256.Sum256(orig)
	if err := os.WriteFile(path, external, 0o644); err != nil {
		t.Fatal(err)
	}
	err := atomicfile.WriteChecked(path, orig, updated, expected, 0o644, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "sha256 mismatch") {
		t.Fatalf("err = %v, want sha256 mismatch", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, external) {
		t.Fatalf("external edit overwritten: got %q, want %q", got, external)
	}
}

func TestWriteCheckedSucceedsWhenHashMatches(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.go")
	orig := []byte("package p\nvar x = 1\n")
	updated := []byte("package p\nvar x = 2\n")
	if err := os.WriteFile(path, orig, 0o644); err != nil {
		t.Fatal(err)
	}
	expected := sha256.Sum256(orig)
	if err := atomicfile.WriteChecked(path, orig, updated, expected, 0, nil); err != nil {
		t.Fatalf("WriteChecked: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, updated) {
		t.Fatalf("got %q, want %q", got, updated)
	}
}

func TestWriteWithRestoresOriginalOnPartialFailure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.go")
	orig := []byte("package p\nvar x = 1\n")
	if err := os.WriteFile(path, orig, 0o644); err != nil {
		t.Fatal(err)
	}
	errDisk := errors.New("disk full")
	open := func(name string, perm fs.FileMode) (atomicfile.OutFile, error) {
		f, err := os.OpenFile(name, os.O_WRONLY, perm)
		if err != nil {
			return nil, err
		}
		return &shortDisk{File: f, room: 4, err: errDisk}, nil
	}
	var errOut bytes.Buffer
	err := atomicfile.WriteWith(path, orig, []byte("package p\nvar x = 123456\n"), 0o644, &errOut, open)
	if !errors.Is(err, errDisk) {
		t.Fatalf("err = %v, want %v", err, errDisk)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, orig) {
		t.Fatalf("not restored: got %q, want %q", got, orig)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || errOut.Len() != 0 {
		t.Fatalf("leftovers %d, stderr %q", len(entries), errOut.String())
	}
}

func TestWriteCheckedRejectsSymlink(t *testing.T) {
	outside := t.TempDir()
	inside := t.TempDir()
	target := filepath.Join(outside, "target.go")
	link := filepath.Join(inside, "link.go")
	orig := []byte("package p\nvar x = 1\n")
	updated := []byte("package p\nvar x = 2\n")
	if err := os.WriteFile(target, orig, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	err := atomicfile.WriteChecked(link, orig, updated, sha256.Sum256(orig), 0o644, &bytes.Buffer{})
	if !errors.Is(err, atomicfile.ErrSymlink) {
		t.Fatalf("err = %v, want %v", err, atomicfile.ErrSymlink)
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, orig) {
		t.Fatalf("symlink target modified: got %q, want %q", got, orig)
	}
	entries, err := os.ReadDir(inside)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("leftover files in %s: %d", inside, len(entries))
	}

	localTarget := filepath.Join(inside, "real.go")
	localLink := filepath.Join(inside, "same_dir_link.go")
	if err := os.WriteFile(localTarget, orig, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real.go", localLink); err != nil {
		t.Fatal(err)
	}
	if err := atomicfile.WriteChecked(localLink, orig, updated, sha256.Sum256(orig), 0, nil); !errors.Is(err, atomicfile.ErrSymlink) {
		t.Fatalf("same-dir symlink err = %v, want %v", err, atomicfile.ErrSymlink)
	}
}
