package cache

import (
	"path/filepath"
	"testing"

	"github.com/versatile-sh/vxc/audit/report"
)

func TestReadReturnsWhatWriteStored(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.json")
	Write(dir, path, File{Version: Version, Package: "p", Digest: "d", Mutants: map[string]Mutant{"k": {Status: report.Killed}}})
	got := Read(path, "p", "d")
	if got == nil || got.Mutants["k"].Status != report.Killed {
		t.Fatalf("read = %+v", got)
	}
}

func TestReadRejectsOtherVersionPackageOrDigest(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.json")
	Write(dir, path, File{Version: Version - 1, Package: "p", Digest: "d"})
	if Read(path, "p", "d") != nil {
		t.Error("an entry of another version was served")
	}
	Write(dir, path, File{Version: Version, Package: "p", Digest: "d"})
	if Read(path, "q", "d") != nil || Read(path, "p", "e") != nil {
		t.Error("an entry for another package or digest was served")
	}
}

func TestCacheableCoversOnlyCodeDeterminedVerdicts(t *testing.T) {
	for status, want := range map[report.Status]bool{report.Killed: true, report.Survived: true, report.NotCovered: true, report.TimedOut: true, report.CompileError: false, report.Skipped: false} {
		if Cacheable(status) != want {
			t.Errorf("Cacheable(%s) = %v, want %v", status, !want, want)
		}
	}
}
