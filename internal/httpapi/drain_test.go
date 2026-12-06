package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/w4llisz/small-chain-platform/internal/jobs"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestDrainPreservesAcceptedWorkAndClassifiesRejectedTraces(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	started, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	engine, err := jobs.New(jobs.Config{Workers: 1, QueueCapacity: 8, MaxJobs: 10, RetryBase: time.Millisecond, RetryMax: time.Millisecond}, func(ctx context.Context, spec jobs.Spec, attempt int) (string, error) {
		close(started)
		select {
		case <-release:
			return jobs.Checksum(ctx, spec, attempt)
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}, logger)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		unblock()
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if err := engine.Shutdown(ctx); err != nil {
			t.Error(err)
		}
	}()
	exporter := tracetest.NewInMemoryExporter()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter), sdktrace.WithSampler(sdktrace.AlwaysSample()))
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = provider.Shutdown(ctx)
	}()
	api := New(engine, logger, WithTracing(provider.Tracer("drain-test"), propagation.TraceContext{}))
	body := `{"kind":"demo.checksum","payload":"hello"}`
	w := request(api, "POST", "/v1/jobs", "accepted", body)
	if w.Code != 202 {
		t.Fatalf("admission: %d %s", w.Code, w.Body.String())
	}
	location := w.Header().Get("Location")
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("executor did not start")
	}
	read := func() jobs.Job {
		t.Helper()
		w := request(api, "GET", location, "", "")
		var j jobs.Job
		if w.Code != 200 {
			t.Fatalf("read status=%d", w.Code)
		}
		if err := json.Unmarshal(w.Body.Bytes(), &j); err != nil {
			t.Fatal(err)
		}
		return j
	}
	before := read()
	api.StopAdmission()
	api.StopAdmission()
	for _, tc := range []struct{ key, body string }{{"new", body}, {"accepted", body}, {"accepted", `{"kind":"demo.checksum","payload":"changed"}`}} {
		w := request(api, "POST", "/v1/jobs", tc.key, tc.body)
		if w.Code != 503 {
			t.Fatalf("drain status=%d body=%s", w.Code, w.Body.String())
		}
		var response struct {
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		if response.Error.Code != "draining" || w.Header().Get("Location") != "" || w.Header().Get("Idempotency-Replayed") != "" {
			t.Fatalf("incorrect rejection: %s", w.Body.String())
		}
	}
	if after := read(); !reflect.DeepEqual(before, after) {
		t.Fatalf("drain mutated running record: before=%+v after=%+v", before, after)
	}
	if request(api, "GET", "/readyz", "", "").Code != 503 || request(api, "GET", "/healthz", "", "").Code != 200 {
		t.Fatal("incorrect drain probes")
	}
	unblock()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := engine.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	result := read()
	if result.ID != before.ID || result.State != jobs.Succeeded || result.Attempts != 1 || result.Result != "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824" {
		t.Fatalf("accepted work did not drain successfully: %+v", result)
	}
	spans := exporter.GetSpans()
	if len(spans) != 4 {
		t.Fatalf("span count=%d", len(spans))
	}
	for _, span := range spans[1:] {
		attrs := traceAttributes(span.Attributes)
		if attrs["small_chain.admission.outcome"] != "draining" || attrs["http.response.status_code"] != "503" {
			t.Errorf("unclassified drain rejection: %v", attrs)
		}
		if _, ok := attrs["small_chain.job.id"]; ok {
			t.Error("rejected request attributed to a job")
		}
	}
}
