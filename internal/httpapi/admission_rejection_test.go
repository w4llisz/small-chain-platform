package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestAdmissionRejectionTraceMatchesResponse(t *testing.T) {
	for _, tc := range []struct {
		name, key, body string
		status          int
		outcome         string
	}{
		{"oversized first value", "private-key", `{"kind":"demo.checksum","payload":"` + strings.Repeat("x", 17<<10) + `"}`, 413, "body_too_large"},
		{"oversized trailing whitespace", "private-key", `{"kind":"demo.checksum"}` + strings.Repeat(" ", 17<<10), 413, "body_too_large"},
		{"malformed", "private-key", `{"private-payload":`, 400, "invalid_json"},
		{"unknown field", "private-key", `{"kind":"demo.checksum","private-payload":true}`, 400, "invalid_json"},
		{"second value", "private-key", `{"kind":"demo.checksum"} {}`, 400, "invalid_json"},
		{"trailing garbage", "private-key", `{"kind":"demo.checksum"} !`, 400, "invalid_json"},
		{"missing key", "", `{"kind":"demo.checksum"}`, 400, "invalid_request"},
		{"invalid spec", "private-key", `{"kind":"private-payload"}`, 400, "invalid_request"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			engine, _ := fixture(t)
			exporter := tracetest.NewInMemoryExporter()
			provider := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter), sdktrace.WithSampler(sdktrace.AlwaysSample()))
			defer func() {
				ctx, cancel := context.WithTimeout(context.Background(), time.Second)
				defer cancel()
				_ = provider.Shutdown(ctx)
			}()
			api := New(engine, slog.New(slog.NewTextHandler(io.Discard, nil)), WithTracing(provider.Tracer("rejection-test"), propagation.TraceContext{}))
			w := request(api, "POST", "/v1/jobs", tc.key, tc.body)
			var response struct {
				Error struct {
					Code string `json:"code"`
				} `json:"error"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			if w.Code != tc.status || response.Error.Code != tc.outcome {
				t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
			}
			spans := exporter.GetSpans()
			if len(spans) != 1 {
				t.Fatalf("span count=%d", len(spans))
			}
			attrs := traceAttributes(spans[0].Attributes)
			if attrs["small_chain.admission.outcome"] != tc.outcome || attrs["http.response.status_code"] != strconv.Itoa(tc.status) {
				t.Errorf("trace classification=%v", attrs)
			}
			for key, value := range attrs {
				if key == "small_chain.job.id" || key == "small_chain.idempotency.replayed" || strings.Contains(value, "private-") {
					t.Errorf("rejection leaked identity/input: %s=%s", key, value)
				}
			}
			// Rejected input must not reserve its key or create an accepted record.
			key := tc.key
			if key == "" {
				key = "private-key"
			}
			retry := request(api, "POST", "/v1/jobs", key, `{"kind":"demo.checksum"}`)
			if retry.Code != 202 || retry.Header().Get("Idempotency-Replayed") != "false" {
				t.Fatalf("rejection consumed key: %d %s", retry.Code, retry.Body.String())
			}
		})
	}
}
