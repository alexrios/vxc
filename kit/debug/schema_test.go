package debug

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

type schemaDoc struct {
	Title      string                `json:"title"`
	Required   []string              `json:"required"`
	Properties map[string]schemaProp `json:"properties"`
}

type schemaProp struct {
	Const string          `json:"const"`
	Type  json.RawMessage `json:"type"`
	Items *schemaDoc      `json:"items"`
}

func readSchema(t *testing.T, name string) schemaDoc {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("schema", name))
	if err != nil {
		t.Fatal(err)
	}
	var d schemaDoc
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return d
}

func jsonTags(t reflect.Type) []string {
	var out []string
	for i := range t.NumField() {
		out = append(out, strings.Split(t.Field(i).Tag.Get("json"), ",")[0])
	}
	slices.Sort(out)
	return out
}

func sortedKeys(m map[string]schemaProp) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func sameKeys(t *testing.T, what string, d schemaDoc, st reflect.Type) {
	t.Helper()
	want := jsonTags(st)
	if got := sortedKeys(d.Properties); !slices.Equal(got, want) {
		t.Errorf("%s: schema properties %v, struct %v", what, got, want)
	}
	req := slices.Clone(d.Required)
	slices.Sort(req)
	if !slices.Equal(req, want) {
		t.Errorf("%s: schema required %v, struct %v", what, req, want)
	}
}

func TestReportSchemaMatchesTheReportStruct(t *testing.T) {
	d := readSchema(t, "report.schema.json")
	if d.Title != ReportSchema || d.Properties["schema"].Const != ReportSchema {
		t.Fatalf("title %q, const %q, want %q", d.Title, d.Properties["schema"].Const, ReportSchema)
	}
	sameKeys(t, "report", d, reflect.TypeFor[Report]())
	sameKeys(t, "counter row", *d.Properties["counters"].Items, reflect.TypeFor[CounterRow]())
	sameKeys(t, "span row", *d.Properties["spans"].Items, reflect.TypeFor[SpanRow]())
}

func TestEventSchemaMatchesTheEventStruct(t *testing.T) {
	d := readSchema(t, "event.schema.json")
	if d.Title != EventSchema || d.Properties["schema"].Const != EventSchema {
		t.Fatalf("title %q, const %q, want %q", d.Title, d.Properties["schema"].Const, EventSchema)
	}
	sameKeys(t, "event", d, reflect.TypeFor[EventRow]())
}

func TestSnapshotAndEventsCarryTheirSchema(t *testing.T) {
	if got := snapshot().Schema; got != ReportSchema {
		t.Fatalf("report schema %q", got)
	}
	on.Store(true)
	t.Cleanup(func() { on.Store(false); reset() })
	Event("test.kind", "s", "r")
	mu.Lock()
	defer mu.Unlock()
	if len(events) != 1 || events[0].Schema != EventSchema {
		t.Fatalf("events %+v", events)
	}
}
