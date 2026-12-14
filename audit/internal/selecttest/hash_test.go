package selecttest

import "testing"

func TestPackageHashesFollowTheCodeUnderTest(t *testing.T) {
	r := newRepo(t)
	hash := func() map[string]string {
		h, err := PackageHashes(t.Context(), r.dir, []string{"./..."})
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	base := hash()
	if base["example.com/fx/app"] == "" || base["example.com/fx/core"] == "" {
		t.Fatalf("missing hashes: %v", base)
	}
	if again := hash(); again["example.com/fx/app"] != base["example.com/fx/app"] {
		t.Fatal("hash is not stable")
	}
	r.replace("core/core.go", "n * 3", "n * 3 // changed")
	changed := hash()
	if changed["example.com/fx/core"] == base["example.com/fx/core"] {
		t.Fatal("core hash did not change with its source")
	}
	if changed["example.com/fx/app"] == base["example.com/fx/app"] {
		t.Fatal("app imports core, its hash must change too")
	}
	r.replace("app/app.go", "Offset = 1", "Offset = 1 // changed")
	again := hash()
	if again["example.com/fx/core"] != changed["example.com/fx/core"] {
		t.Fatal("core hash changed with its importer")
	}
}
