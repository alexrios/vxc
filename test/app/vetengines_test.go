package app_test

import (
	"os"
	"path/filepath"
	"testing"
)

func eachVetEngine(t *testing.T, body func(t *testing.T, engine string)) {
	t.Helper()
	exe, err := vxlintBinary()
	if err != nil {
		t.Fatal(err)
	}
	for _, engine := range []string{"go", "vxlint"} {
		t.Run("vet-"+engine, func(t *testing.T) {
			if engine == "go" {
				t.Setenv("VXTEST_VET_ENGINE", "go")
			} else {
				t.Setenv("VXTEST_VET_ENGINE", "")
				t.Setenv("VXTEST_VXLINT", "")
				t.Setenv("PATH", filepath.Dir(exe)+string(os.PathListSeparator)+os.Getenv("PATH"))
			}
			body(t, engine)
		})
	}
}
