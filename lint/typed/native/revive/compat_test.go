package revive_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestLocalImports(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	for file, source := range map[string]string{
		"go.mod": "module example.org/pkg\n\ngo 1.24\n",
		"sub/sub.go": `package sub
type Thing struct{}
func (Thing) Run() error {return nil}
func Do() error {return nil}
func New() Thing {return Thing{}}
`,
		"p.go": `package p
import (
 "example.org/pkg/sub"
 "fmt"
)
type object struct{}
func (object) Run() error {return nil}
func f(){
 var x sub.Thing = sub.New()
 x.Run()
 sub.Do()
 object{}.Run()
 fmt.Println("ok")
}
`,
	} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"imports-blacklist", "unhandled-error", "var-declaration"} {
		t.Run(name, func(t *testing.T) {
			rule := map[string]any{"name": name}
			if name == "imports-blacklist" {
				rule["arguments"] = []any{"fmt"}
			}
			config := map[string]any{"rules": []any{rule}}
			native := render(run(t, dir, config, nativeRevive, 0))
			hosted := render(run(t, dir, config, hostedRevive, 0))
			if !slices.Equal(native, hosted) {
				t.Errorf("native %v, hosted %v", native, hosted)
			}
		})
	}
}

func TestPartialTypes(t *testing.T) {
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(filepath.Join("testdata", "partialtypes"))); err != nil {
		t.Fatal(err)
	}
	config := map[string]any{"rules": []any{
		map[string]any{"name": "context-keys-type"},
		map[string]any{"name": "time-equal"},
		map[string]any{"name": "var-declaration"},
	}}
	hosted := render(run(t, dir, config, hostedRevive, 0))
	native := render(run(t, dir, config, nativeRevive, 0))
	if len(hosted) != 2 || !strings.Contains(hosted[0], "var-declaration: should omit type string from declaration of var localHeader") ||
		!strings.Contains(hosted[1], "time-equal: use prev.mod.Equal(cur.mod)") {
		t.Fatalf("unexpected hosted findings: %v", hosted)
	}
	if !slices.Equal(native, hosted) {
		t.Errorf("native %v, hosted %v", native, hosted)
	}
}

func TestGoVersionRules(t *testing.T) {
	for _, tc := range []struct {
		version string
		rules   []string
	}{
		{"1.21", []string{"range-val-in-closure", "range-val-address"}},
		{"1.25", []string{"use-waitgroup-go", "forbidden-call-in-wg-go"}},
	} {
		t.Run(tc.version, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.org/versions\n\ngo "+tc.version+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			var enabled []any
			for _, name := range tc.rules {
				sub := strings.ReplaceAll(name, "-", "_")
				src := filepath.Join("..", "testdata", "upstream", "revive", "go1.24", sub)
				if err := os.CopyFS(filepath.Join(dir, sub), os.DirFS(src)); err != nil {
					t.Fatal(err)
				}
				enabled = append(enabled, map[string]any{"name": name})
			}
			config := map[string]any{"rules": enabled}
			native := render(run(t, dir, config, nativeRevive, 0))
			hosted := render(run(t, dir, config, hostedRevive, 0))
			if !slices.Equal(native, hosted) {
				t.Errorf("native %v, hosted %v", native, hosted)
			}
			for _, name := range tc.rules {
				if !slices.ContainsFunc(hosted, func(line string) bool { return strings.Contains(line, "revive "+name+": ") }) {
					t.Errorf("no hosted finding for %s", name)
				}
			}
		})
	}
}
