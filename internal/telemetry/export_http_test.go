package telemetry

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	collectortrace "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	"google.golang.org/protobuf/proto"
)

func TestHTTPExporterDoesNotRetryUnavailableCollector(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Method != http.MethodPost || r.URL.Path != "/v1/traces" {
			t.Errorf("unexpected export request: %s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	provider, err := New(ctx, Config{
		Endpoint: server.URL + "/v1/traces", ServiceName: "retry-test", SampleRatio: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := provider.Shutdown(ctx); err != nil {
			t.Errorf("shutdown: %v", err)
		}
	}()
	_, span := provider.Tracer().Start(ctx, "one-export")
	span.End()
	// ForceFlush waits for this batch's export; no sleeps or Collector needed.
	if err := provider.tracerProvider.(*sdktrace.TracerProvider).ForceFlush(ctx); err == nil {
		t.Fatal("503 export unexpectedly succeeded")
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("export requests = %d, want exactly one with retry disabled", got)
	}
}

// Exercise the public constructor and wire format, rather than substituting
// an in-memory exporter. Shutdown must flush the ended span to the configured
// endpoint even when deployment environment variables name another collector.
func TestHTTPExporterShutdownFlushesToExplicitEndpoint(t *testing.T) {
	var wrongEndpointRequests atomic.Int32
	wrong := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wrongEndpointRequests.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer wrong.Close()
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", wrong.URL)
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", wrong.URL+"/wrong")

	var mu sync.Mutex
	var exported []*collectortrace.ExportTraceServiceRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/custom/traces" || r.Header.Get("Content-Type") != "application/x-protobuf" {
			t.Errorf("unexpected export: %s %s %s", r.Method, r.URL.Path, r.Header.Get("Content-Type"))
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, 64<<10))
		if err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		request := new(collectortrace.ExportTraceServiceRequest)
		if err := proto.Unmarshal(body, request); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		mu.Lock()
		exported = append(exported, request)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/x-protobuf")
		w.WriteHeader(http.StatusOK) // Empty protobuf ExportTraceServiceResponse.
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	provider, err := New(ctx, Config{Endpoint: server.URL + "/custom/traces", ServiceName: "wire-test", SampleRatio: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = provider.Shutdown(ctx) }()
	_, span := provider.Tracer().Start(ctx, "shutdown-wire-span")
	spanContext := span.SpanContext()
	span.End()
	if err := provider.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	if got := wrongEndpointRequests.Load(); got != 0 {
		t.Fatalf("environment endpoint received %d requests", got)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(exported) != 1 || len(exported[0].ResourceSpans) != 1 {
		t.Fatalf("expected one export with one resource: %v", exported)
	}
	resource := exported[0].ResourceSpans[0]
	serviceName := ""
	for _, attr := range resource.GetResource().GetAttributes() {
		if attr.Key == "service.name" {
			serviceName = attr.Value.GetStringValue()
		}
	}
	if serviceName != "wire-test" {
		t.Fatalf("service.name = %q", serviceName)
	}
	if len(resource.ScopeSpans) != 1 || len(resource.ScopeSpans[0].Spans) != 1 {
		t.Fatalf("expected one scope and span: %v", resource)
	}
	scope := resource.ScopeSpans[0]
	got := scope.Spans[0]
	traceID, spanID := spanContext.TraceID(), spanContext.SpanID()
	if scope.GetScope().GetName() != instrumentationName || got.Name != "shutdown-wire-span" ||
		!bytes.Equal(got.TraceId, traceID[:]) || !bytes.Equal(got.SpanId, spanID[:]) {
		t.Fatalf("exported identity differs from ended span: %v", scope)
	}
}
