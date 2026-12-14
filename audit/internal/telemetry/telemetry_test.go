package telemetry

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/versatile-sh/vxc/audit/report"
)

const (
	markerRoot    = "/srv/private-tree"
	markerPattern = "./internal/secretpkg/..."
	markerFile    = "/srv/private-tree/internal/secretpkg/x_test.go"
	markerTest    = "TestSecretCustomerName"
	markerFunc    = "secretFunction"
	markerPkg     = "example.com/private/secretpkg"
)

type received struct {
	path    string
	headers http.Header
	body    string
}

type recorder struct {
	mu   sync.Mutex
	reqs []received
}

func (rec *recorder) handler(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		data, err := io.ReadAll(req.Body)
		if err != nil {
			t.Errorf("read body: %v", err)
		}
		rec.mu.Lock()
		rec.reqs = append(rec.reqs, received{path: req.URL.Path, headers: req.Header.Clone(), body: string(data)})
		rec.mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}
}

func (rec *recorder) byPath(path string) received {
	for _, r := range rec.reqs {
		if r.path == path {
			return r
		}
	}
	return received{}
}

func sensitiveReport() *report.Report {
	return &report.Report{
		Root:     markerRoot,
		Patterns: []string{markerPattern},
		Passes:   []report.Pass{{Name: "list", WallMS: 40, CPUMS: 30, ChildCPUMS: 10, MaxRSSKiB: 4096, Items: 3}, {Name: "mutate", WallMS: 900, CPUMS: 800, MaxRSSKiB: 8192}},
		Findings: []report.Finding{{Rule: "VXA001", File: markerFile, Line: 4, Test: markerTest, Message: markerFunc}},
		Mutation: &report.Mutation{
			Mutants: []report.Mutant{{Function: markerFunc, Package: markerPkg, File: markerFile, Status: report.Killed, Covering: []string{markerTest}}},
		},
		Summary: report.Summary{Findings: 1, Mutants: 1, Killed: 1, MutationScore: 1, SavedPerRunMS: 120, CoverageInflation: 0.25},
	}
}

func TestExportPostsOTLPShapeToBothPaths(t *testing.T) {
	rec := &recorder{}
	srv := httptest.NewServer(rec.handler(t))
	defer srv.Close()
	err := Export(context.Background(), srv.URL+"/", map[string]string{"Authorization": "Bearer t"}, sensitiveReport())
	if err != nil {
		t.Fatal(err)
	}
	traces := rec.byPath("/v1/traces")
	metrics := rec.byPath("/v1/metrics")
	if traces.path == "" || metrics.path == "" {
		t.Fatalf("paths received: %+v", rec.reqs)
	}
	if got := traces.headers.Get("Content-Type"); got != "application/json" {
		t.Fatalf("content type = %q", got)
	}
	if got := traces.headers.Get("Authorization"); got != "Bearer t" {
		t.Fatalf("authorization header = %q", got)
	}
	checkTraces(t, traces.body)
	checkMetrics(t, metrics.body)
}

func checkTraces(t *testing.T, body string) {
	t.Helper()
	var req tracesRequest
	if err := json.Unmarshal([]byte(body), &req); err != nil {
		t.Fatalf("traces do not decode: %v", err)
	}
	spans := req.ResourceSpans[0].ScopeSpans[0].Spans
	if len(spans) != 2 || spans[0].Name != "list" || spans[1].Name != "mutate" {
		t.Fatalf("spans = %+v, want one per pass", spans)
	}
	if !regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(spans[0].TraceID) || !regexp.MustCompile(`^[0-9a-f]{16}$`).MatchString(spans[0].SpanID) {
		t.Fatalf("ids are not hex: %q %q", spans[0].TraceID, spans[0].SpanID)
	}
	if spans[0].TraceID != spans[1].TraceID {
		t.Fatal("passes of one run must share a trace id")
	}
	if !strings.Contains(body, `"startTimeUnixNano":"`) || !strings.Contains(body, `"intValue":"900"`) {
		t.Fatalf("int64 fields must be decimal strings: %s", body)
	}
}

func checkMetrics(t *testing.T, body string) {
	t.Helper()
	for _, want := range []string{
		`"name":"vxaudit.mutants"`, `{"key":"status","value":{"stringValue":"killed"}}`,
		`"name":"vxaudit.mutation_score"`, `"name":"vxaudit.saved_per_run_ms"`,
		`"name":"vxaudit.coverage_inflation"`, `"name":"vxaudit.findings"`, `"asDouble":0.25`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("metrics lack %s:\n%s", want, body)
		}
	}
	var req metricsRequest
	if err := json.Unmarshal([]byte(body), &req); err != nil {
		t.Fatalf("metrics do not decode: %v", err)
	}
	if n := len(req.ResourceMetrics[0].ScopeMetrics[0].Metrics); n != 5 {
		t.Fatalf("metrics = %d, want 5", n)
	}
}

func TestExportKeepsNamesOutByDefault(t *testing.T) {
	rec := &recorder{}
	srv := httptest.NewServer(rec.handler(t))
	defer srv.Close()
	if err := Export(context.Background(), srv.URL, nil, sensitiveReport()); err != nil {
		t.Fatal(err)
	}
	for _, r := range rec.reqs {
		for _, marker := range []string{markerRoot, markerPattern, markerFile, markerTest, markerFunc, markerPkg, "secret"} {
			if strings.Contains(r.body, marker) {
				t.Fatalf("%s payload leaks %q", r.path, marker)
			}
		}
	}
}

func TestExportWithNamesAddsRootAndPatterns(t *testing.T) {
	rec := &recorder{}
	srv := httptest.NewServer(rec.handler(t))
	defer srv.Close()
	err := ExportWith(context.Background(), Options{Endpoint: srv.URL, IncludeNames: true}, sensitiveReport())
	if err != nil {
		t.Fatal(err)
	}
	body := rec.byPath("/v1/traces").body
	if !strings.Contains(body, markerRoot) || !strings.Contains(body, markerPattern) {
		t.Fatalf("names requested but absent: %s", body)
	}
}

func TestExportReportsNon2xxStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "nope", http.StatusBadRequest)
	}))
	defer srv.Close()
	if err := Export(context.Background(), srv.URL, nil, sensitiveReport()); err == nil {
		t.Fatal("expected an error for status 400")
	}
}

func TestExportRejectsEmptyEndpoint(t *testing.T) {
	if err := Export(context.Background(), "", nil, sensitiveReport()); err == nil {
		t.Fatal("expected an error for an empty endpoint")
	}
}

func TestFromEnvReadsEndpointAndHeaders(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "https://otel.example.test")
	t.Setenv("OTEL_EXPORTER_OTLP_HEADERS", "x-api-key=a%20b, team=blue ,,bad")
	endpoint, headers := FromEnv(os.Getenv)
	if endpoint != "https://otel.example.test" {
		t.Fatalf("endpoint = %q", endpoint)
	}
	if headers["x-api-key"] != "a b" || headers["team"] != "blue" || len(headers) != 2 {
		t.Fatalf("headers = %v", headers)
	}
}

func TestFromEnvEmptyMeansOff(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	if endpoint, _ := FromEnv(os.Getenv); endpoint != "" {
		t.Fatalf("endpoint = %q, want empty", endpoint)
	}
}
