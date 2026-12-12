package build

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func archive(t *testing.T, header string, data []byte, tail int) (string, string) {
	t.Helper()
	member := append([]byte(header+"\n$$B\n"), data...)
	var b strings.Builder
	b.WriteString("!<arch>\n")
	fmt.Fprintf(&b, "%-16s%-12s%-6s%-6s%-8s%-10d`\n", "__.PKGDEF/", "0", "0", "0", "644", len(member))
	b.Write(member)
	b.WriteString(strings.Repeat("x", tail))
	path := filepath.Join(t.TempDir(), "pkg.a")
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(member[len(header):])
	return path, hex.EncodeToString(sum[:])
}

func TestTheExportSumHashesTheExportDataWhateverItsSizeAndWhatFollowsIt(t *testing.T) {
	for name, size := range map[string]int{"empty": 0, "inside the first read": 100, "across reads": 200 << 10, "many reads": 3 << 20} {
		path, want := archive(t, "go object linux amd64\nbuild id \"x/y\"", []byte(strings.Repeat("e", size)), 1<<20)
		got, err := exportData(path)
		if err != nil || got != want {
			t.Errorf("%s: got %s, %v; want %s", name, got, err, want)
		}
	}
}

func TestTheExportSumIgnoresTheBuildIDButNotTheExportData(t *testing.T) {
	a, sumA := archive(t, "build id \"one\"", []byte("data"), 0)
	b, sumB := archive(t, "build id \"two\"", []byte("data"), 0)
	c, sumC := archive(t, "build id \"one\"", []byte("other"), 0)
	got := map[string]string{}
	for name, p := range map[string]string{"a": a, "b": b, "c": c} {
		s, err := exportData(p)
		if err != nil {
			t.Fatal(err)
		}
		got[name] = s
	}
	if got["a"] != sumA || got["b"] != sumB || got["c"] != sumC || got["a"] != got["b"] || got["a"] == got["c"] {
		t.Fatalf("sums %v", got)
	}
}

func TestAnArchiveWithoutExportDataOrCutShortIsAnError(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "plain.a")
	if err := os.WriteFile(plain, []byte("not an archive at all, but longer than one header of sixty-eight bytes....."), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := exportData(plain); !errors.Is(err, errNoExport) {
		t.Errorf("not an archive: %v", err)
	}
	whole, _ := archive(t, "h", []byte(strings.Repeat("e", 300<<10)), 0)
	raw, err := os.ReadFile(whole)
	if err != nil {
		t.Fatal(err)
	}
	cut := filepath.Join(dir, "cut.a")
	if err := os.WriteFile(cut, raw[:len(raw)-1000], 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := exportData(cut); err == nil {
		t.Error("an archive cut short was hashed")
	}
}

func TestTheSharedExportSumReadsAnArchiveOnce(t *testing.T) {
	path, want := archive(t, "h", []byte("data"), 0)
	first, err := sharedExportSum(path)
	if err != nil || first != want {
		t.Fatalf("got %s, %v; want %s", first, err, want)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if again, err := sharedExportSum(path); err != nil || again != want {
		t.Fatalf("a second sum read the archive again: %s, %v", again, err)
	}
}

func TestPrefetchedSumsAreTheOnesTheKeysRead(t *testing.T) {
	var paths []string
	want := map[string]string{}
	for i := range 40 {
		p, sum := archive(t, "h", []byte(strings.Repeat("e", i*1000)), 0)
		paths, want[p] = append(paths, p), sum
	}
	prefetchExportSums(t.Context(), paths)
	for _, p := range paths {
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
		if got, err := sharedExportSum(p); err != nil || got != want[p] {
			t.Fatalf("%s: got %s, %v; want %s", filepath.Base(p), got, err, want[p])
		}
	}
}

func TestAnExportSumIgnoresWhatIsOutsideTheExportData(t *testing.T) {
	a, _ := archive(t, "h", []byte("data"), 0)
	b, _ := archive(t, "a much longer header\nwith more lines\n", []byte("data"), 100)
	sa, errA := sharedExportSum(a)
	sb, errB := sharedExportSum(b)
	if errA != nil || errB != nil || sa != sb {
		t.Fatalf("a body-only change moves the sum: %s %s %v %v", sa, sb, errA, errB)
	}
}

func TestFileSumsAreTheSumsOfEachFileInOrderWhateverTheirNumber(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []int{0, 3, 40} {
		var files, want []string
		for i := range n {
			p := filepath.Join(dir, fmt.Sprintf("f%d-%d.go", n, i))
			if err := os.WriteFile(p, []byte(strings.Repeat("x", i)), 0o600); err != nil {
				t.Fatal(err)
			}
			sum := sha256.Sum256([]byte(strings.Repeat("x", i)))
			files, want = append(files, p), append(want, hex.EncodeToString(sum[:]))
		}
		got, err := fileSums(files)
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("%d files: %v, %v", n, got, err)
		}
	}
	if _, err := fileSums([]string{filepath.Join(dir, "missing.go")}); err == nil {
		t.Error("a missing file was summed")
	}
}

func TestHashingAnArchiveDoesNotBufferItsExportData(t *testing.T) {
	path, _ := archive(t, "h", []byte(strings.Repeat("e", 16<<20)), 0)
	file := filepath.Join(t.TempDir(), "big.go")
	if err := os.WriteFile(file, []byte(strings.Repeat("g", 16<<20)), 0o600); err != nil {
		t.Fatal(err)
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for range 4 {
		if _, err := exportData(path); err != nil {
			t.Fatal(err)
		}
		if _, err := fileSum(file); err != nil {
			t.Fatal(err)
		}
	}
	runtime.ReadMemStats(&after)
	if got := after.TotalAlloc - before.TotalAlloc; got > 4<<20 {
		t.Fatalf("hashing 128 MiB allocated %d bytes, want under 4 MiB", got)
	}
}
