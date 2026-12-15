package app

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/kit/cache"
)

const binPkg = "example.com/m/pkg"

func linkFake(t *testing.T, b binaries, k cache.Key, body string) {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "pkg.test")
	if err := os.WriteFile(bin, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := b.keep(binPkg, k, bin, false); err != nil {
		t.Fatal(err)
	}
}

func taken(t *testing.T, b binaries, k cache.Key) bool {
	t.Helper()
	return b.take(binPkg, k, filepath.Join(t.TempDir(), "run", "pkg.test"))
}

func age(t *testing.T, b binaries, k cache.Key, ago time.Duration) {
	t.Helper()
	at := time.Now().Add(-ago)
	if err := os.Chtimes(filepath.Join(b.dir(binPkg), k.String()), at, at); err != nil {
		t.Fatal(err)
	}
}

func TestKeptBinarySurvivesSwitchBack(t *testing.T) {
	b := binaries(t.TempDir())
	a, other := cache.Key{1}, cache.Key{2}
	linkFake(t, b, a, "version A")
	if !taken(t, b, a) {
		t.Fatal("A must be kept after it is linked")
	}
	linkFake(t, b, other, "version B")
	if !taken(t, b, other) {
		t.Fatal("B must be kept after it is linked")
	}
	if !taken(t, b, a) {
		t.Fatal("switching back to A must reuse its kept binary, not link it again")
	}
}

func TestKeptBinariesEvictLeastRecentlyUsed(t *testing.T) {
	b := binaries(t.TempDir())
	keys := make([]cache.Key, keptVersions)
	for i := range keys {
		keys[i] = cache.Key{byte(i + 1)}
		linkFake(t, b, keys[i], "version "+strconv.Itoa(i))
		age(t, b, keys[i], time.Duration(keptVersions-i)*time.Hour)
	}
	if !taken(t, b, keys[0]) {
		t.Fatal("the oldest kept version must still be there before the bound is reached")
	}
	linkFake(t, b, cache.Key{0xff}, "newest")
	if taken(t, b, keys[1]) {
		t.Fatalf("past %d versions, the least recently used one must be evicted", keptVersions)
	}
	for _, k := range []cache.Key{keys[0], keys[2], keys[3], {0xff}} {
		if !taken(t, b, k) {
			t.Fatalf("version %x was used more recently and must be kept", k[0])
		}
	}
}

func TestKeptBinariesTrimToByteCap(t *testing.T) {
	b := binaries(t.TempDir())
	old, recent, newest := cache.Key{1}, cache.Key{2}, cache.Key{3}
	linkFake(t, b, old, "0123456789")
	age(t, b, old, 3*time.Hour)
	linkFake(t, b, recent, "0123456789")
	age(t, b, recent, 2*time.Hour)
	linkFake(t, b, newest, "0123456789")
	b.trim(20)
	if taken(t, b, old) {
		t.Fatal("over the byte cap, the least recently used version must be evicted")
	}
	if !taken(t, b, recent) || !taken(t, b, newest) {
		t.Fatal("trimming must stop once the store fits the cap")
	}
	age(t, b, recent, 2*time.Hour)
	b.trim(0)
	if n := len(versions(b.dir(binPkg), "")); n != 1 {
		t.Fatalf("a zero cap must leave the most recently used version of the package, %d left", n)
	}
}

func TestEvictedVersionDropsItsInertMark(t *testing.T) {
	b := binaries(t.TempDir())
	first := cache.Key{1}
	bin := filepath.Join(t.TempDir(), "pkg.test")
	if err := os.WriteFile(bin, []byte("first"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := b.keep(binPkg, first, bin, true); err != nil {
		t.Fatal(err)
	}
	if !b.inert(binPkg, first) {
		t.Fatal("a kept inert binary must carry its mark")
	}
	age(t, b, first, time.Hour)
	for i := 0; i < keptVersions; i++ {
		linkFake(t, b, cache.Key{byte(0x10 + i)}, "later "+strconv.Itoa(i))
	}
	if b.inert(binPkg, first) {
		t.Fatal("an evicted version must not leave its inert mark behind")
	}
}

func TestTrimIgnoresInertMarksAndDotEntries(t *testing.T) {
	b := binaries(t.TempDir())
	old, newest := cache.Key{1}, cache.Key{2}
	linkFake(t, b, old, "0123456789")
	age(t, b, old, 2*time.Hour)
	linkFake(t, b, newest, "0123456789")
	dir := b.dir(binPkg)
	mark := filepath.Join(dir, newest.String()+inertSuffix)
	hidden := filepath.Join(dir, ".tmp-leftover")
	for _, p := range []string{mark, hidden} {
		if err := os.WriteFile(p, []byte("0123456789"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	scratch := filepath.Join(string(b), ".tmp-run-1")
	if err := os.MkdirAll(scratch, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(scratch, "pkg.test"), []byte("0123456789"), 0o700); err != nil {
		t.Fatal(err)
	}
	b.trim(10)
	if taken(t, b, old) {
		t.Fatal("marks and dot entries must not count towards the cap, so the older binary alone must go")
	}
	if !taken(t, b, newest) {
		t.Fatal("the latest binary must stay")
	}
	for _, p := range []string{mark, hidden, filepath.Join(scratch, "pkg.test")} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("trim must leave %s alone: %v", filepath.Base(p), err)
		}
	}
}

func TestTouchRefreshesTheModTimeAndToleratesAMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "kept")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-time.Hour)
	if err := os.Chtimes(path, past, past); err != nil {
		t.Fatal(err)
	}
	touch(path)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().After(past.Add(time.Minute)) {
		t.Fatalf("touch left the mod time at %v", info.ModTime())
	}
	gone := filepath.Join(t.TempDir(), "gone")
	touch(gone)
	if _, err := os.Stat(gone); err == nil {
		t.Fatal("touch must never create the file")
	}
}

func TestTakeRefreshesTheModTimeOfTheKeptBinary(t *testing.T) {
	b := binaries(t.TempDir())
	k := cache.Key{7}
	linkFake(t, b, k, "bin")
	age(t, b, k, 5*time.Hour)
	if !taken(t, b, k) {
		t.Fatal("kept binary must be taken")
	}
	info, err := os.Stat(filepath.Join(b.dir(binPkg), k.String()))
	if err != nil {
		t.Fatal(err)
	}
	if time.Since(info.ModTime()) > time.Hour {
		t.Fatalf("take must refresh the mod time, got %v", info.ModTime())
	}
}

func TestDropNeverRemovesOutsideTheCacheDir(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "bin")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	victim := filepath.Join(base, "victim")
	inner := filepath.Join(dir, "kept")
	for _, p := range []string{victim, victim + inertSuffix, inner, inner + inertSuffix} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	drop(dir, "../victim")
	for _, p := range []string{victim, victim + inertSuffix} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("drop removed %s outside the cache dir: %v", p, err)
		}
	}
	drop(dir, "kept")
	for _, p := range []string{inner, inner + inertSuffix} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("drop kept %s: %v", p, err)
		}
	}
}

func TestTheByteCapCoversTheWholeSharedDirectory(t *testing.T) {
	root := filepath.Join(t.TempDir(), "vxtest")
	b := binaries(filepath.Join(root, "bin"))
	old, newest := cache.Key{1}, cache.Key{2}
	linkFake(t, b, old, "0123456789")
	age(t, b, old, 2*time.Hour)
	linkFake(t, b, newest, "0123456789")
	if err := os.MkdirAll(filepath.Join(root, "obj", "slot"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "obj", "slot", "x.a"), []byte("0123456789"), 0o600); err != nil {
		t.Fatal(err)
	}
	b.trim(25)
	if taken(t, b, old) {
		t.Fatal("the objects next to the binaries count against the cap: the old version must go")
	}
	if !taken(t, b, newest) {
		t.Fatal("the newest version must stay")
	}
}

func TestOverCapObjectsAndVetFactsAreEvictedOldestFirst(t *testing.T) {
	root := filepath.Join(t.TempDir(), "vxtest")
	b := binaries(filepath.Join(root, "bin"))
	if err := os.MkdirAll(string(b), 0o750); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	files := map[string]time.Duration{
		filepath.Join(root, "obj", "slot", "old.a"):    3 * time.Hour,
		filepath.Join(root, "vet", "older.vetx"):       4 * time.Hour,
		filepath.Join(root, "obj", "slot", "recent.a"): time.Hour,
		filepath.Join(root, "vet", "recent.vetx"):      time.Minute,
	}
	for p, ago := range files {
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("0123456789"), 0o600); err != nil {
			t.Fatal(err)
		}
		at := now.Add(-ago)
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
	}
	b.trim(20)
	for p, ago := range files {
		_, err := os.Stat(p)
		gone := err != nil
		if want := ago >= 3*time.Hour; gone != want {
			t.Errorf("%s: gone = %v, want %v", filepath.Base(p), gone, want)
		}
	}
	entries, _ := os.ReadDir(filepath.Join(root, "vet"))
	for _, e := range entries {
		if e.Name()[0] == '.' {
			t.Errorf("an eviction left %s behind", e.Name())
		}
	}
}

func TestNothingUsedWithinTheLastHourIsEvictedEvenOverTheCap(t *testing.T) {
	root := filepath.Join(t.TempDir(), "vxtest")
	b := binaries(filepath.Join(root, "bin"))
	first, second := cache.Key{1}, cache.Key{2}
	linkFake(t, b, first, "0123456789")
	age(t, b, first, 30*time.Minute)
	linkFake(t, b, second, "0123456789")
	vet := filepath.Join(root, "vet", "fact.vetx")
	if err := os.MkdirAll(filepath.Dir(vet), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(vet, []byte("0123456789"), 0o600); err != nil {
		t.Fatal(err)
	}
	at := time.Now().Add(-59 * time.Minute)
	if err := os.Chtimes(vet, at, at); err != nil {
		t.Fatal(err)
	}
	b.trim(0)
	if !taken(t, b, first) || !taken(t, b, second) {
		t.Fatal("a binary used within the hour must survive a cap of zero")
	}
	if _, err := os.Stat(vet); err != nil {
		t.Fatal("a vet fact used within the hour must survive a cap of zero")
	}
}

func TestTheByteCapCoversTheRememberedStandardArchivesAndEvictsASetWhole(t *testing.T) {
	root := filepath.Join(t.TempDir(), "vxtest")
	b := binaries(filepath.Join(root, "bin"))
	kept := cache.Key{1}
	linkFake(t, b, kept, "0123456789")
	set := func(name string, idle time.Duration) string {
		t.Helper()
		dir := filepath.Join(root, "obj", "std", name)
		if err := os.MkdirAll(dir, 0o750); err != nil {
			t.Fatal(err)
		}
		for _, f := range []string{"0.a", "1.a", "archives.json"} {
			path := filepath.Join(dir, f)
			if err := os.WriteFile(path, []byte("0123456789"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Chtimes(path, time.Now(), time.Now().Add(-idle)); err != nil {
				t.Fatal(err)
			}
		}
		return dir
	}
	idle, used := set("idle", 3*time.Hour), set("used", time.Minute)
	b.trim(70)
	if _, err := os.Stat(idle); err != nil {
		t.Fatalf("70 bytes fit the cap: %v", err)
	}
	b.trim(69)
	if _, err := os.Stat(idle); err == nil {
		t.Fatal("the sets count against the cap: the idle one must go")
	}
	b.trim(0)
	if left, err := os.ReadDir(used); err != nil || len(left) != 3 {
		t.Fatalf("a set used within the hour must stay whole, got %d files, %v", len(left), err)
	}
	if left, err := os.ReadDir(filepath.Dir(used)); err != nil || len(left) != 1 {
		t.Fatalf("the evicted set left something behind: %v, %v", left, err)
	}
}

func TestAFileWithSeveralNamesCountsOnceAndFreesItsBytesWithTheLast(t *testing.T) {
	root := filepath.Join(t.TempDir(), "vxtest")
	b := binaries(filepath.Join(root, "bin"))
	linkFake(t, b, cache.Key{1}, "0123456789")
	slot := filepath.Join(root, "obj", "slot")
	if err := os.MkdirAll(slot, 0o750); err != nil {
		t.Fatal(err)
	}
	put := func(name, from string, idle time.Duration) string {
		t.Helper()
		path := filepath.Join(slot, name)
		err := os.WriteFile(path, []byte("0123456789"), 0o600)
		if from != "" {
			err = errors.Join(os.Remove(path), os.Link(from, path))
		}
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, time.Now(), time.Now().Add(-idle)); err != nil {
			t.Fatal(err)
		}
		return path
	}
	shared := put("a.a", "", 4*time.Hour)
	also := put("b.a", shared, 4*time.Hour)
	single := put("c.a", "", 3*time.Hour)
	if b.trim(30); !fileExists(shared) || !fileExists(also) {
		t.Fatal("three files of ten bytes fit into 30: one of them has two names")
	}
	if b.trim(20); fileExists(shared) || fileExists(also) || !fileExists(single) {
		t.Fatal("both names of the oldest file have to go before its bytes are free, and then no other file")
	}
}
