package resultcache

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

const (
	seesChange = true
	seesNone   = false
)

var answerCases = []struct {
	name string
	edit func(t *testing.T, dir string)
	want map[Input]bool
}{
	{"other content of the same size", func(t *testing.T, dir string) {
		t.Helper()
		putAged(t, filepath.Join(dir, "d", "in.txt"), "bbbb\n", time.Hour)
	}, map[Input]bool{{Op: "stat", Name: "d/in.txt"}: seesChange, {Op: "open", Name: "d/in.txt"}: seesChange, {Op: opStatBody, Name: "d/in.txt"}: seesChange, {Op: opLstat, Name: "d/in.txt"}: seesChange, {Op: "open", Name: "d"}: seesChange, {Op: "stat", Name: "d/other.txt"}: seesNone}},
	{"a new time and nothing else", func(t *testing.T, dir string) {
		t.Helper()
		putAged(t, filepath.Join(dir, "d", "in.txt"), "aaaa\n", time.Hour)
	}, map[Input]bool{{Op: "stat", Name: "d/in.txt"}: seesChange, {Op: "open", Name: "d"}: seesChange, {Op: opRead, Name: "d"}: seesNone, {Op: "open", Name: "d/in.txt"}: seesNone, {Op: opStatBody, Name: "d/in.txt"}: seesNone, {Op: opLstat, Name: "d/in.txt"}: seesNone}},
	{"a file others may no longer read", func(t *testing.T, dir string) {
		t.Helper()
		must(t, os.Chmod(filepath.Join(dir, "d", "in.txt"), 0o600))
	}, map[Input]bool{{Op: "stat", Name: "d/in.txt"}: seesChange, {Op: "open", Name: "d/in.txt"}: seesChange, {Op: opStatBody, Name: "d/in.txt"}: seesChange, {Op: "open", Name: "d"}: seesChange}},
	{"a link to another file of the same content", func(t *testing.T, dir string) {
		t.Helper()
		must(t, os.Remove(filepath.Join(dir, "link")))
		must(t, os.Symlink("d/other.txt", filepath.Join(dir, "link")))
	}, map[Input]bool{{Op: "stat", Name: "link"}: seesChange, {Op: "open", Name: "link"}: seesChange, {Op: opLstat, Name: "link"}: seesChange, {Op: opLstat, Name: "d/in.txt"}: seesNone}},
	{"a file of the same content in place of a link", func(t *testing.T, dir string) {
		t.Helper()
		must(t, os.Remove(filepath.Join(dir, "link")))
		putAged(t, filepath.Join(dir, "link"), "aaaa\n", 2*time.Hour)
	}, map[Input]bool{{Op: "stat", Name: "link"}: seesChange, {Op: opLstat, Name: "link"}: seesChange}},
	{"a dangling link in place of nothing", func(t *testing.T, dir string) {
		t.Helper()
		must(t, os.Symlink("nowhere", filepath.Join(dir, "gone")))
	}, map[Input]bool{{Op: "stat", Name: "gone"}: seesChange, {Op: "open", Name: "gone"}: seesChange, {Op: opLstat, Name: "gone"}: seesChange}},
	{"a new file", func(t *testing.T, dir string) {
		t.Helper()
		putAged(t, filepath.Join(dir, "d", "new.txt"), "x\n", time.Hour)
	}, map[Input]bool{{Op: "open", Name: "d"}: seesChange, {Op: opRead, Name: "d"}: seesChange, {Op: "stat", Name: "d"}: seesChange, {Op: "chdir", Name: "d"}: seesNone, {Op: opStatBody, Name: "d"}: seesNone}},
	{"a git command that touched .git", func(t *testing.T, dir string) {
		t.Helper()
		must(t, os.WriteFile(filepath.Join(dir, ".git", "index"), []byte("x"), 0o600))
	}, map[Input]bool{{Op: "stat", Name: ".git"}: seesNone, {Op: "open", Name: "."}: seesNone}},
}

func TestTheKeyOfAnInputHoldsWhatItsOperationTells(t *testing.T) {
	for _, c := range answerCases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			must(t, os.Mkdir(filepath.Join(dir, ".git"), 0o700))
			must(t, os.Mkdir(filepath.Join(dir, "d"), 0o700))
			putAged(t, filepath.Join(dir, "d", "in.txt"), "aaaa\n", 2*time.Hour)
			putAged(t, filepath.Join(dir, "d", "other.txt"), "aaaa\n", 2*time.Hour)
			must(t, os.Symlink("d/in.txt", filepath.Join(dir, "link")))
			s := Results{Root: dir}
			before := map[Input]string{}
			for in := range c.want {
				before[in] = inputHash(t, s, in)
				if again := inputHash(t, s, in); again != before[in] {
					t.Fatalf("%s %s hashes to %s and then to %s", in.Op, in.Name, before[in], again)
				}
			}
			c.edit(t, dir)
			for in, want := range c.want {
				if got := inputHash(t, s, in) != before[in]; got != want {
					t.Errorf("%s %s: the key changed: %t, want %t", in.Op, in.Name, got, want)
				}
			}
		})
	}
}

func TestOnlyScratchFilesOfTheRunMayGoBetweenTwoViews(t *testing.T) {
	began := time.Now().Add(-time.Minute)
	ins := []Input{{Op: "open", Name: "d"}, {Op: "stat", Name: "d"}, {Op: "open", Name: "gone.txt"}}
	for _, c := range []struct {
		name string
		edit func(t *testing.T, dir string)
		want bool
	}{
		{"nothing", func(*testing.T, string) {}, true},
		{"a scratch file of the run goes", func(t *testing.T, dir string) { t.Helper(); must(t, os.Remove(filepath.Join(dir, "d", "scratch"))) }, true},
		{"an older file goes", func(t *testing.T, dir string) { t.Helper(); must(t, os.Remove(filepath.Join(dir, "d", "old.txt"))) }, false},
		{"a file comes", func(t *testing.T, dir string) {
			t.Helper()
			must(t, os.WriteFile(filepath.Join(dir, "d", "new"), nil, 0o600))
		}, false},
		{"a file changes", func(t *testing.T, dir string) {
			t.Helper()
			must(t, os.WriteFile(filepath.Join(dir, "d", "old.txt"), []byte("longer"), 0o600))
		}, false},
		{"a missing input comes", func(t *testing.T, dir string) {
			t.Helper()
			must(t, os.WriteFile(filepath.Join(dir, "gone.txt"), nil, 0o600))
		}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			must(t, os.Mkdir(filepath.Join(dir, "d"), 0o700))
			putAged(t, filepath.Join(dir, "d", "old.txt"), "x", time.Hour)
			must(t, os.WriteFile(filepath.Join(dir, "d", "scratch"), nil, 0o600))
			s := Results{Root: dir}
			was, err := s.View(ins)
			must(t, err)
			c.edit(t, dir)
			is, err := s.View(ins)
			must(t, err)
			if got := was.OnlyScratchGone(is, began); got != c.want {
				t.Errorf("got %t, want %t", got, c.want)
			}
		})
	}
}

func TestAnInputThatChangedDuringTheRunIsNamed(t *testing.T) {
	ins := []Input{{Op: "chdir", Name: "p"}, {Op: "open", Name: "p"}, {Op: "open", Name: "p/testdata/x/in.txt"}, {Op: "stat", Name: "p/scratch/f"}, {Op: "stat", Name: "p/never"}, {Op: "stat", Name: "far/never"}, {Op: opRead, Name: ".git/index.lock"}}
	for _, c := range []struct {
		name, want string
		during     func(t *testing.T, dir string)
	}{
		{"nothing", "", func(*testing.T, string) {}},
		{"a scratch file made and removed", "", func(t *testing.T, dir string) {
			t.Helper()
			must(t, os.Mkdir(filepath.Join(dir, "p", "scratch"), 0o700))
			must(t, os.WriteFile(filepath.Join(dir, "p", "scratch", "f"), nil, 0o600))
			must(t, os.RemoveAll(filepath.Join(dir, "p", "scratch")))
		}},
		{"the lock of git, made and removed", "", func(t *testing.T, dir string) {
			t.Helper()
			must(t, os.WriteFile(filepath.Join(dir, ".git", "index.lock"), nil, 0o600))
			must(t, os.Remove(filepath.Join(dir, ".git", "index.lock")))
		}},
		{"an input removed", "p/testdata/x/in.txt", func(t *testing.T, dir string) {
			t.Helper()
			must(t, os.Remove(filepath.Join(dir, "p", "testdata", "x", "in.txt")))
		}},
		{"an input renamed away with its directory", "p/testdata/x/in.txt", func(t *testing.T, dir string) {
			t.Helper()
			must(t, os.Rename(filepath.Join(dir, "p", "testdata", "x"), filepath.Join(dir, "elsewhere")))
		}},
		{"an input written", "p/testdata/x/in.txt", func(t *testing.T, dir string) {
			t.Helper()
			must(t, os.WriteFile(filepath.Join(dir, "p", "testdata", "x", "in.txt"), []byte("y"), 0o600))
		}},
		{"an old file moved in place of an input", "p/testdata/x/in.txt", func(t *testing.T, dir string) {
			t.Helper()
			must(t, os.Rename(filepath.Join(dir, "old.txt"), filepath.Join(dir, "p", "testdata", "x", "in.txt")))
		}},
		{"a new entry in a listed directory", "p", func(t *testing.T, dir string) {
			t.Helper()
			must(t, os.WriteFile(filepath.Join(dir, "p", "new"), nil, 0o600))
		}},
		{"a change beside a missing path far away", "far/never", func(t *testing.T, dir string) {
			t.Helper()
			must(t, os.WriteFile(filepath.Join(dir, "far", "new"), nil, 0o600))
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			must(t, os.MkdirAll(filepath.Join(dir, "p", "testdata", "x"), 0o700))
			must(t, os.Mkdir(filepath.Join(dir, "far"), 0o700))
			must(t, os.Mkdir(filepath.Join(dir, ".git"), 0o700))
			must(t, os.WriteFile(filepath.Join(dir, "p", "testdata", "x", "in.txt"), []byte("x"), 0o600))
			must(t, os.WriteFile(filepath.Join(dir, "old.txt"), []byte("z"), 0o600))
			time.Sleep(50 * time.Millisecond)
			s := Results{Root: dir}
			start := s.Begin(filepath.Join(dir, "p"), time.Now())
			c.during(t, dir)
			if got := s.changed(ins, start); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestWhatTheRunWroteItselfIsNoChange(t *testing.T) {
	dir := t.TempDir()
	must(t, os.MkdirAll(filepath.Join(dir, "p", "testdata"), 0o700))
	for _, f := range []string{"p/testdata/log", "p/testdata/in"} {
		must(t, os.WriteFile(filepath.Join(dir, filepath.FromSlash(f)), []byte("x"), 0o600))
	}
	time.Sleep(50 * time.Millisecond)
	s := Results{Root: dir}
	start := s.Begin(filepath.Join(dir, "p"), time.Now())
	must(t, os.WriteFile(filepath.Join(dir, "p", "testdata", "log"), []byte("xy"), 0o600))
	must(t, os.MkdirAll(filepath.Join(dir, "p", "data", "wal"), 0o700))
	must(t, os.WriteFile(filepath.Join(dir, "p", "data", "wal", "1"), nil, 0o600))
	ins := []Input{{Op: "open", Name: "p"}, {Op: opRead, Name: "p/data/wal/1"}, {Op: opRead, Name: "p/testdata/log"}, {Op: opRead, Name: "p/testdata/in"}}
	if got := s.changed(ins, start); got != "p" {
		t.Errorf("nobody said who wrote: %q", got)
	}
	start = start.Wrote([]string{"p/testdata/log", "p/data/wal/1"}, time.Now())
	if got := s.changed(ins, start); got != "" {
		t.Errorf("the run wrote %q itself", got)
	}
	for _, f := range []string{"in", "log"} {
		time.Sleep(50 * time.Millisecond)
		must(t, os.WriteFile(filepath.Join(dir, "p", "testdata", f), []byte("y"), 0o600))
		if got := s.changed(ins, start); got == "" {
			t.Errorf("%s was edited after the run ended", f)
		}
		start = start.Wrote([]string{"p/testdata/log", "p/testdata/in", "p/data/wal/1"}, time.Now())
	}
}

func inputHash(t *testing.T, s Results, in Input) string {
	t.Helper()
	v, err := s.hashInput(in)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func putAged(t *testing.T, path, body string, age time.Duration) {
	t.Helper()
	must(t, os.WriteFile(path, []byte(body), 0o600))
	must(t, os.Chmod(path, 0o644))
	at := time.Now().Add(-age).Truncate(time.Second)
	must(t, os.Chtimes(path, at, at))
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
