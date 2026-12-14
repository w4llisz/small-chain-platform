package telemetry

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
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
