package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/versatile-sh/vxc/audit/report"
)

func TestExportTelemetryIsOffWithoutEndpoint(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	if err := exportTelemetry(context.Background(), &report.Report{}); err != nil {
		t.Fatalf("exportTelemetry without endpoint: %v", err)
	}
}

func TestExportTelemetryPostsToEnvEndpoint(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		_, _ = io.Copy(io.Discard, req.Body)
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", srv.URL)
	t.Setenv("OTEL_EXPORTER_OTLP_HEADERS", "x-token=abc")
	if err := exportTelemetry(context.Background(), &report.Report{Summary: report.Summary{}}); err != nil {
		t.Fatalf("exportTelemetry: %v", err)
	}
	if got := hits.Load(); got != 2 {
		t.Fatalf("requests = %d, want 2 (traces and metrics)", got)
	}
}
