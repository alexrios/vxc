package accept

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var acceptRoot = filepath.Join("..", "..", "..", "accept")

func readAny(t *testing.T, path string) any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatal(err)
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return v
}

func conforms(schema map[string]any, v any, at string) []string {
	var out []string
	if c, ok := schema["const"]; ok && fmt.Sprint(c) != fmt.Sprint(v) {
		return []string{fmt.Sprintf("%s is %v, want %v", at, v, c)}
	}
	switch want, _ := schema["type"].(string); want {
	case "object":
		m, ok := v.(map[string]any)
		if !ok {
			return []string{at + " is not an object"}
		}
		props, _ := schema["properties"].(map[string]any)
		if req, ok := schema["required"].([]any); ok {
			for _, r := range req {
				if _, ok := m[r.(string)]; !ok {
					out = append(out, fmt.Sprintf("%s lacks %s", at, r))
				}
			}
		}
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			switch sub := props[k].(type) {
			case map[string]any:
				out = append(out, conforms(sub, m[k], at+"."+k)...)
			default:
				switch extra := schema["additionalProperties"].(type) {
				case map[string]any:
					out = append(out, conforms(extra, m[k], at+"."+k)...)
				case bool:
					if !extra {
						out = append(out, fmt.Sprintf("%s has the unknown field %s", at, k))
					}
				}
			}
		}
	case "array":
		xs, ok := v.([]any)
		if !ok {
			return []string{at + " is not an array"}
		}
		if items, ok := schema["items"].(map[string]any); ok {
			for i, x := range xs {
				out = append(out, conforms(items, x, fmt.Sprintf("%s[%d]", at, i))...)
			}
		}
	case "string":
		if _, ok := v.(string); !ok {
			out = append(out, at+" is not a string")
		}
	case "integer":
		if f, ok := v.(float64); !ok || f != float64(int64(f)) {
			out = append(out, at+" is not an integer")
		}
	case "number":
		if _, ok := v.(float64); !ok {
			out = append(out, at+" is not a number")
		}
	}
	return out
}

func TestVxtestBenchResultsConformToTheirSchemas(t *testing.T) {
	dirs, err := filepath.Glob(filepath.Join(acceptRoot, "results", "*-vxtest-bench"))
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no vxtest bench results: %v", err)
	}
	for _, dir := range dirs {
		for file, schema := range map[string]string{"results.json": "vxtest-bench.results.schema.json", "runs.json": "vxtest-bench.runs.schema.json"} {
			s, ok := readAny(t, filepath.Join(acceptRoot, "schema", schema)).(map[string]any)
			if !ok {
				t.Fatalf("%s is not an object", schema)
			}
			for _, p := range conforms(s, readAny(t, filepath.Join(dir, file)), filepath.Base(dir)+"/"+file) {
				t.Error(p)
			}
		}
	}
}

func TestSchemaCheckCatchesAnUnknownFieldAndAMissingOne(t *testing.T) {
	s := map[string]any{"type": "object", "additionalProperties": false, "required": []any{"a"}, "properties": map[string]any{"a": map[string]any{"type": "integer"}}}
	got := strings.Join(conforms(s, map[string]any{"b": 1.0}, "x"), "\n")
	if !strings.Contains(got, "lacks a") || !strings.Contains(got, "unknown field b") {
		t.Fatalf("got %q", got)
	}
	if got := conforms(s, map[string]any{"a": 1.5}, "x"); len(got) != 1 {
		t.Fatalf("got %v", got)
	}
}

func TestEveryBenchmarkAcceptanceRunLinksItsSourceInAcceptResults(t *testing.T) {
	readme, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "benchmarks", "acceptance", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	runs, err := filepath.Glob(filepath.Join("..", "..", "..", "docs", "benchmarks", "acceptance", "*", "bench-summary.json"))
	if err != nil || len(runs) == 0 {
		t.Fatalf("runs %v: %v", runs, err)
	}
	for _, r := range runs {
		day := filepath.Base(filepath.Dir(r))
		if !strings.Contains(string(readme), "docs/benchmarks/acceptance/"+day) && !strings.Contains(string(readme), "`"+day+"`") {
			t.Errorf("docs/benchmarks/acceptance/README.md does not name the run %s", day)
		}
	}
	for _, link := range regexpLinks(string(readme)) {
		if _, err := os.Stat(filepath.Join("..", "..", "..", link)); err != nil {
			t.Errorf("README links %s, which does not exist", link)
		}
	}
}

func regexpLinks(doc string) []string {
	var out []string
	for _, f := range strings.Fields(doc) {
		f = strings.Trim(f, "`,.;:()")
		if strings.HasPrefix(f, "accept/results/") && !strings.Contains(f, "<") {
			out = append(out, f)
		}
	}
	return out
}
