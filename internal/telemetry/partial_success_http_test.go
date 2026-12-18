package telemetry

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	collectortrace "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// HTTP 200 is not enough to establish trace acceptance. Exercise the response
// body through the production exporter, including the warning-only case.
func TestHTTPExporterPartialSuccess(t *testing.T) {
	for _, format := range []string{"application/x-protobuf", "application/json"} {
		for _, tc := range []struct {
			name     string
			rejected int64
			message  string
		}{
			{name: "empty"},
			{name: "rejected", rejected: 1},
			{name: "rejected_with_message", rejected: 1, message: "synthetic span rejection"},
			{name: "warning_only", message: "synthetic receiver warning"},
		} {
			t.Run(format+"/"+tc.name, func(t *testing.T) {
				response := &collectortrace.ExportTraceServiceResponse{
					PartialSuccess: &collectortrace.ExportTracePartialSuccess{
						RejectedSpans: tc.rejected, ErrorMessage: tc.message,
					},
				}
				marshal := proto.Marshal
				if format == "application/json" {
					marshal = protojson.Marshal
				}
				body, err := marshal(response)
				if err != nil {
					t.Fatal(err)
				}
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
					wantSpan := "partial-export"
					if n > 1 {
						wantSpan = "after-partial"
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
						w.Header().Set("Content-Type", format)
						_, _ = w.Write(body)
						return
					}
					w.Header().Set("Content-Type", "application/x-protobuf")
					w.WriteHeader(http.StatusOK) // Later batches are fully accepted.
				}))
				defer server.Close()
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				provider, err := New(ctx, Config{Endpoint: server.URL + "/v1/traces", ServiceName: "partial-test", SampleRatio: 1})
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = provider.Shutdown(ctx) }()
				sdk := provider.tracerProvider.(*sdktrace.TracerProvider)
				_, span := provider.Tracer().Start(ctx, "partial-export")
				span.End()
				err = sdk.ForceFlush(ctx)
				wantError := tc.rejected != 0 || tc.message != ""
				if (err != nil) != wantError {
					t.Fatalf("flush error = %v, want error: %t", err, wantError)
				}
				if tc.message != "" && !strings.Contains(err.Error(), tc.message) {
					t.Fatalf("flush error does not report receiver diagnostic: %v", err)
				}
				if got := requests.Load(); got != 1 {
					t.Fatalf("partial export requests = %d, want 1 without retry", got)
				}
				_, next := provider.Tracer().Start(ctx, "after-partial")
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
}
