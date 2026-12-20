package telemetry

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	collectortrace "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	"google.golang.org/protobuf/proto"
)

// A successful HTTP status must not hide an undecodable OTLP response.
func TestHTTPExporterMalformedResponse(t *testing.T) {
	for _, tc := range []struct {
		name   string
		format string
		body   []byte
	}{
		{"protobuf_invalid_tag", "application/x-protobuf", []byte{0xff}},
		{"protobuf_truncated_message", "application/x-protobuf", []byte{0x0a, 0x02, 0x08}},
		{"json_truncated_object", "application/json", []byte(`{"partialSuccess":`)},
		{"json_invalid_rejection_count", "application/json", []byte(`{"partialSuccess":{"rejectedSpans":"not-a-number"}}`)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				payload, err := io.ReadAll(io.LimitReader(r.Body, 64<<10))
				if err != nil {
					t.Error(err)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				request := new(collectortrace.ExportTraceServiceRequest)
				if err := proto.Unmarshal(payload, request); err != nil {
					t.Error(err)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				n := requests.Add(1)
				wantSpan := "malformed-export"
				if n > 1 {
					wantSpan = "after-malformed"
				}
				var names []string
				for _, resource := range request.ResourceSpans {
					for _, scope := range resource.ScopeSpans {
						for _, span := range scope.Spans {
							names = append(names, span.Name)
						}
					}
				}
				if len(names) != 1 || names[0] != wantSpan {
					t.Errorf("request %d spans = %v, want only %q", n, names, wantSpan)
				}
				if n == 1 {
					w.Header().Set("Content-Type", tc.format)
					_, _ = w.Write(tc.body)
					return
				}
				w.Header().Set("Content-Type", "application/x-protobuf")
				w.WriteHeader(http.StatusOK) // Later batches are fully accepted.
			}))
			defer server.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			provider, err := New(ctx, Config{Endpoint: server.URL + "/v1/traces", ServiceName: "malformed-test", SampleRatio: 1})
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = provider.Shutdown(ctx) }()
			sdk := provider.tracerProvider.(*sdktrace.TracerProvider)
			_, span := provider.Tracer().Start(ctx, "malformed-export")
			span.End()
			err = sdk.ForceFlush(ctx)
			if err == nil {
				t.Fatal("malformed HTTP 200 response unexpectedly succeeded")
			}
			if ctx.Err() != nil {
				t.Fatalf("flush ended by test watchdog instead of response decoding: %v", ctx.Err())
			}
			if got := requests.Load(); got != 1 {
				t.Fatalf("malformed export requests = %d, want 1 without retry", got)
			}
			_, next := provider.Tracer().Start(ctx, "after-malformed")
			next.End()
			if err := sdk.ForceFlush(ctx); err != nil {
				t.Fatalf("next batch flush: %v", err)
			}
			if err := provider.Shutdown(ctx); err != nil {
				t.Fatalf("shutdown: %v", err)
			}
			if got := requests.Load(); got != 2 {
				t.Fatalf("total requests = %d, want exactly two batches", got)
			}
		})
	}
}
