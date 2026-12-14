// Package telemetry exports a vxaudit report as OTLP/HTTP JSON spans and gauges, with no source, paths or test names unless asked.
package telemetry

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/versatile-sh/vxc/audit/internal/clock"
	"io"
	"maps"
	"math/rand/v2"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/vxc/audit/report"
)

const (
	serviceName      = "vxaudit"
	spanKindInternal = 1
	requestTimeout   = 10 * time.Second
)

// Options configures one export; IncludeNames adds the repository root and the patterns to the span attributes.
type Options struct {
	Endpoint     string
	Headers      map[string]string
	IncludeNames bool
	Client       *http.Client
	Clock        clock.Clock
}

// Export posts the spans and gauges of r to an OTLP/HTTP endpoint, leaving names out of the payload.
func Export(ctx context.Context, endpoint string, headers map[string]string, r *report.Report) error {
	return ExportWith(ctx, Options{Endpoint: endpoint, Headers: headers}, r)
}

// ExportWith is Export with the name option and an injectable HTTP client; it posts traces and metrics and joins their errors.
func ExportWith(ctx context.Context, o Options, r *report.Report) error {
	if o.Endpoint == "" {
		return errors.New("telemetry: endpoint is empty")
	}
	if o.Client == nil {
		o.Client = &http.Client{Timeout: requestTimeout}
	}
	now := o.Clock.Now()
	return errors.Join(
		post(ctx, o, "/v1/traces", buildTraces(r, o, now)),
		post(ctx, o, "/v1/metrics", buildMetrics(r, now)),
	)
}

// FromEnv reads OTEL_EXPORTER_OTLP_ENDPOINT and OTEL_EXPORTER_OTLP_HEADERS through getenv; an empty endpoint means telemetry is off.
func FromEnv(getenv func(string) string) (string, map[string]string) {
	return getenv("OTEL_EXPORTER_OTLP_ENDPOINT"), parseHeaders(getenv("OTEL_EXPORTER_OTLP_HEADERS"))
}

func parseHeaders(raw string) map[string]string {
	headers := map[string]string{}
	for pair := range strings.SplitSeq(raw, ",") {
		k, v, ok := strings.Cut(pair, "=")
		k = strings.TrimSpace(k)
		if !ok || k == "" {
			continue
		}
		if dec, err := url.QueryUnescape(strings.TrimSpace(v)); err == nil {
			v = dec
		}
		headers[k] = v
	}
	return headers
}

type kv struct {
	Key   string `json:"key"`
	Value value  `json:"value"`
}

type value struct {
	StringValue *string  `json:"stringValue,omitempty"`
	IntValue    *string  `json:"intValue,omitempty"`
	DoubleValue *float64 `json:"doubleValue,omitempty"`
}

type resource struct {
	Attributes []kv `json:"attributes"`
}

type scope struct {
	Name string `json:"name"`
}

type span struct {
	TraceID           string `json:"traceId"`
	SpanID            string `json:"spanId"`
	Name              string `json:"name"`
	Kind              int    `json:"kind"`
	StartTimeUnixNano string `json:"startTimeUnixNano"`
	EndTimeUnixNano   string `json:"endTimeUnixNano"`
	Attributes        []kv   `json:"attributes,omitempty"`
}

type scopeSpans struct {
	Scope scope  `json:"scope"`
	Spans []span `json:"spans"`
}

type resourceSpans struct {
	Resource   resource     `json:"resource"`
	ScopeSpans []scopeSpans `json:"scopeSpans"`
}

type tracesRequest struct {
	ResourceSpans []resourceSpans `json:"resourceSpans"`
}

type point struct {
	Attributes   []kv     `json:"attributes,omitempty"`
	TimeUnixNano string   `json:"timeUnixNano"`
	AsInt        *string  `json:"asInt,omitempty"`
	AsDouble     *float64 `json:"asDouble,omitempty"`
}

type gaugeBody struct {
	DataPoints []point `json:"dataPoints"`
}

type metric struct {
	Name  string    `json:"name"`
	Gauge gaugeBody `json:"gauge"`
}

type scopeMetrics struct {
	Scope   scope    `json:"scope"`
	Metrics []metric `json:"metrics"`
}

type resourceMetrics struct {
	Resource     resource       `json:"resource"`
	ScopeMetrics []scopeMetrics `json:"scopeMetrics"`
}

type metricsRequest struct {
	ResourceMetrics []resourceMetrics `json:"resourceMetrics"`
}

func buildTraces(r *report.Report, o Options, now time.Time) tracesRequest {
	start := now.Add(-time.Duration(totalWallMS(r.Passes)) * time.Millisecond)
	traceID := fmt.Sprintf("%016x%016x", rand.Uint64(), rand.Uint64())
	spans := make([]span, 0, len(r.Passes))
	for _, p := range r.Passes {
		end := start.Add(time.Duration(p.WallMS) * time.Millisecond)
		spans = append(spans, span{
			TraceID: traceID, SpanID: fmt.Sprintf("%016x", rand.Uint64()), Name: p.Name, Kind: spanKindInternal,
			StartTimeUnixNano: nanos(start), EndTimeUnixNano: nanos(end), Attributes: passAttributes(p, o, r),
		})
		start = end
	}
	return tracesRequest{ResourceSpans: []resourceSpans{{
		Resource:   resourceOf(),
		ScopeSpans: []scopeSpans{{Scope: scope{Name: serviceName}, Spans: spans}},
	}}}
}

func totalWallMS(passes []report.Pass) int64 {
	var total int64
	for _, p := range passes {
		total += p.WallMS
	}
	return total
}

func passAttributes(p report.Pass, o Options, r *report.Report) []kv {
	attrs := []kv{
		intAttr("vxaudit.wall_ms", p.WallMS),
		intAttr("vxaudit.cpu_ms", p.CPUMS+p.ChildCPUMS),
		intAttr("vxaudit.max_rss_kib", max(p.MaxRSSKiB, p.ChildRSSKiB)),
		intAttr("vxaudit.items", int64(p.Items)),
	}
	if o.IncludeNames {
		attrs = append(attrs, strAttr("vxaudit.root", r.Root), strAttr("vxaudit.patterns", strings.Join(r.Patterns, ",")))
	}
	return attrs
}

func buildMetrics(r *report.Report, now time.Time) metricsRequest {
	ts := nanos(now)
	s := r.Summary
	metrics := []metric{
		gauge("vxaudit.saved_per_run_ms", point{TimeUnixNano: ts, AsInt: int64Str(s.SavedPerRunMS)}),
		gauge("vxaudit.coverage_inflation", point{TimeUnixNano: ts, AsDouble: &s.CoverageInflation}),
		gauge("vxaudit.findings", countPoints(ruleCounts(r), "rule", ts)...),
	}
	if r.Mutation != nil {
		metrics = append(metrics,
			gauge("vxaudit.mutation_score", point{TimeUnixNano: ts, AsDouble: &s.MutationScore}),
			gauge("vxaudit.mutants", countPoints(statusCounts(r), "status", ts)...))
	}
	return metricsRequest{ResourceMetrics: []resourceMetrics{{
		Resource:     resourceOf(),
		ScopeMetrics: []scopeMetrics{{Scope: scope{Name: serviceName}, Metrics: metrics}},
	}}}
}

func gauge(name string, points ...point) metric {
	return metric{Name: name, Gauge: gaugeBody{DataPoints: points}}
}

func ruleCounts(r *report.Report) map[string]int64 {
	counts := map[string]int64{}
	for _, f := range r.Findings {
		counts[f.Rule]++
	}
	return counts
}

func statusCounts(r *report.Report) map[string]int64 {
	counts := map[string]int64{}
	for _, m := range r.Mutation.Mutants {
		counts[string(m.Status)]++
	}
	return counts
}

func countPoints(counts map[string]int64, attr, ts string) []point {
	points := make([]point, 0, len(counts))
	for _, k := range slices.Sorted(maps.Keys(counts)) {
		points = append(points, point{
			Attributes:   []kv{strAttr(attr, k)},
			TimeUnixNano: ts,
			AsInt:        int64Str(counts[k]),
		})
	}
	return points
}

func resourceOf() resource {
	return resource{Attributes: []kv{strAttr("service.name", serviceName)}}
}

func intAttr(key string, v int64) kv {
	return kv{Key: key, Value: value{IntValue: int64Str(v)}}
}

func strAttr(key, v string) kv {
	return kv{Key: key, Value: value{StringValue: &v}}
}

func int64Str(v int64) *string {
	s := strconv.FormatInt(v, 10)
	return &s
}

func nanos(t time.Time) string {
	return strconv.FormatInt(t.UnixNano(), 10)
}

func post(ctx context.Context, o Options, path string, body any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("telemetry: encode %s: %w", path, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(o.Endpoint, "/")+path, bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("telemetry: build %s request: %w", path, err)
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range o.Headers {
		req.Header.Set(k, v)
	}
	resp, err := o.Client.Do(req)
	if err != nil {
		return fmt.Errorf("telemetry: post %s: %w", path, err)
	}
	defer resp.Body.Close()
	_, drainErr := io.Copy(io.Discard, resp.Body)
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("telemetry: post %s: status %d", path, resp.StatusCode)
	}
	return drainErr
}
