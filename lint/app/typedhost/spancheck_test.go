package typedhost

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"testing"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

func TestGolangciSpancheckWarnsOncePerRun(t *testing.T) {
	dir := t.TempDir()
	for name, src := range map[string]string{
		"go.mod": "module example.com/m\n\ngo 1.22\n",
		"a/a.go": "package a\n",
		"b/b.go": "package b\n",
	} {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var buf bytes.Buffer
	flags, out := log.Flags(), log.Writer()
	log.SetFlags(0)
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetFlags(flags); log.SetOutput(out) })

	r := typedapi.Request{
		Root: dir, Names: []string{"spancheck"}, Loader: "go-list", NoCache: true, Golangci: true,
		Settings: map[string]map[string]any{"spancheck": {"extra-start-span-signatures": []any{"invalid"}}},
	}
	for range 2 {
		buf.Reset()
		got, err := (Host{}).Run(t.Context(), r)
		if err != nil || len(got.Errors) != 0 || got.Stats.Roots != 2 {
			t.Fatalf("run = %+v, err = %v", got, err)
		}
		const want = "[WARN] invalid start span signature \"invalid\". expected regex:telemetry-type\n"
		if buf.String() != want {
			t.Fatalf("warning = %q, want %q", buf.String(), want)
		}
	}
}
