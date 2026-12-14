package typedhost

import (
	"os"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

func TestGosecUsesTheGoVersionOfEachRequest(t *testing.T) {
	dir := t.TempDir()
	writeAll(t, dir, map[string][]byte{
		"go.mod": []byte("module example.com/p\n\ngo 1.22\n"),
		"a.go":   []byte("package p\nvar ptr *int\nfunc f(s []int) { for _, v := range s { ptr = &v } }\n"),
	})
	req := typedapi.Request{
		Root: dir, Cwd: dir, Names: []string{"gosec"}, Loader: "go-list", CacheDir: t.TempDir(),
		Settings: map[string]map[string]any{"gosec": {"includes": []any{"G601"}}},
	}
	for _, version := range []string{"go1.21", "go1.22", "go1.21"} {
		req.Environ = append(os.Environ(), "GOSECGOVERSION="+version)
		result, err := (Host{}).Run(t.Context(), req)
		if err != nil || len(result.Errors) != 0 {
			t.Fatalf("%s: %v, %v", version, err, result.Errors)
		}
		got := len(result.Findings) == 1 && strings.HasPrefix(result.Findings[0].Message, "G601:")
		if got != (version == "go1.21") {
			t.Errorf("%s: unexpected findings %v", version, result.Findings)
		}
	}
}
