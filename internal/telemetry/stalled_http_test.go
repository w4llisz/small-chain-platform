package telemetry

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

func TestHTTPExporterStalledResponse(t *testing.T) {
	for _, cancelFlush := range []bool{false, true} {
		name := "export_timeout"
		if cancelFlush {
			name = "caller_cancellation"
		}
		t.Run(name, func(t *testing.T) {
			started := make(chan struct{})
			disconnected := make(chan struct{})
			release := make(chan struct{})
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				// Read the complete body so net/http can observe the peer disconnect.
				if _, err := io.Copy(io.Discard, r.Body); err != nil {
					return
				}
				if requests.Add(1) == 1 {
					close(started)
					select {
					case <-r.Context().Done():
						close(disconnected)
					case <-release:
					}
					return
				}
				w.Header().Set("Content-Type", "application/x-protobuf")
				w.WriteHeader(http.StatusOK)
			}))
			defer server.Close()
			defer close(release) // Never strand the server if an assertion fails.
			budget, stop := context.WithTimeout(context.Background(), 8*time.Second)
			defer stop()
			provider, err := New(budget, Config{Endpoint: server.URL + "/v1/traces", ServiceName: "stalled-test", SampleRatio: 1})
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = provider.Shutdown(budget) }()
			sdk := provider.tracerProvider.(*sdktrace.TracerProvider)
			_, span := provider.Tracer().Start(budget, "stalled-export")
			span.End()
			flushCtx, cancel := context.WithCancel(budget)
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- sdk.ForceFlush(flushCtx) }()
			select {
			case <-started:
			case <-budget.Done():
				t.Fatal("HTTP export never started")
			}
			if cancelFlush {
				cancel()
			}
			select {
			case err := <-done:
				// The SDK processor and HTTP exporter share the same timeout.
				// Either can win and return its own cause; don't bind this
				// contract to an SDK-private timeout sentinel or error string.
				if err == nil {
					t.Fatal("stalled export unexpectedly succeeded")
				}
				if cancelFlush && !errors.Is(err, context.Canceled) {
					t.Fatalf("flush error = %v, want cancellation", err)
				}
			case <-budget.Done():
				t.Fatal("flush exceeded independent watchdog")
			}
			if budget.Err() != nil {
				t.Fatal("watchdog, rather than export policy, ended flush")
			}
			select {
			case <-disconnected:
			case <-budget.Done():
				t.Fatal("HTTP transport did not release stalled request")
			}
			if got := requests.Load(); got != 1 {
				t.Fatalf("stalled export requests = %d, want 1", got)
			}
			// A transport failure must not poison later batches in the same provider.
			_, next := provider.Tracer().Start(budget, "after-stall")
			next.End()
			if err := sdk.ForceFlush(budget); err != nil {
				t.Fatalf("recovery flush: %v", err)
			}
			if got := requests.Load(); got != 2 {
				t.Fatalf("total requests = %d, want 2", got)
			}
			if err := provider.Shutdown(budget); err != nil {
				t.Fatal(err)
			}
		})
	}
}
