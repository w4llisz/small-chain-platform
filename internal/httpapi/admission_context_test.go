package httpapi

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/w4llisz/small-chain-platform/internal/jobs"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

type cancelAtEOF struct {
	io.Reader
	cancel context.CancelFunc
}

func (r cancelAtEOF) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	if err == io.EOF {
		r.cancel()
	}
	return n, err
}

func TestAdmissionRejectsEndedContextBeforeSubmit(t *testing.T) {
	for _, mode := range []string{"already canceled", "expired deadline", "canceled at EOF"} {
		t.Run(mode, func(t *testing.T) {
			_, api := fixture(t)
			counter := &admissionCounter{jobBackend: api.backend}
			api.backend = counter
			exporter := tracetest.NewInMemoryExporter()
			provider := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter), sdktrace.WithSampler(sdktrace.AlwaysSample()))
			defer func() {
				ctx, cancel := context.WithTimeout(context.Background(), time.Second)
				defer cancel()
				_ = provider.Shutdown(ctx)
			}()
			WithTracing(provider.Tracer("context-test"), propagation.TraceContext{})(api)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			outcome := "request_canceled"
			if mode == "expired deadline" {
				var stop context.CancelFunc
				ctx, stop = context.WithDeadline(context.Background(), time.Unix(0, 0))
				defer stop()
				outcome = "request_timeout"
			} else if mode == "already canceled" {
				cancel()
			}
			var body io.Reader = strings.NewReader(`{"kind":"demo.checksum"}`)
			if mode == "canceled at EOF" {
				body = cancelAtEOF{body, cancel}
			}
			r := httptest.NewRequest(http.MethodPost, "/v1/jobs", body).WithContext(ctx)
			r.Header.Set("Idempotency-Key", "context-key")
			w := httptest.NewRecorder()
			api.ServeHTTP(w, r)
			if w.Code != http.StatusRequestTimeout || !strings.Contains(w.Body.String(), `"code":"`+outcome+`"`) || counter.calls.Load() != 0 {
				t.Fatalf("status=%d calls=%d body=%s", w.Code, counter.calls.Load(), w.Body.String())
			}
			if w.Header().Get("Location") != "" || w.Header().Get("Idempotency-Replayed") != "" {
				t.Fatal("rejection has success headers")
			}
			spans := exporter.GetSpans()
			if len(spans) != 1 {
				t.Fatalf("spans=%d", len(spans))
			}
			attrs := traceAttributes(spans[0].Attributes)
			if attrs["small_chain.admission.outcome"] != outcome || attrs["http.response.status_code"] != "408" || attrs["small_chain.job.id"] != "" {
				t.Fatalf("attributes=%v", attrs)
			}
			retry := request(api, "POST", "/v1/jobs", "context-key", `{"kind":"demo.checksum"}`)
			if retry.Code != 202 || retry.Header().Get("Idempotency-Replayed") != "false" || counter.calls.Load() != 1 {
				t.Fatalf("retry=%d calls=%d", retry.Code, counter.calls.Load())
			}
		})
	}
}

type cancelAfterSubmit struct {
	jobBackend
	cancel context.CancelFunc
}

func (b cancelAfterSubmit) Submit(ctx context.Context, key string, spec jobs.Spec) (jobs.Job, bool, error) {
	job, replay, err := b.jobBackend.Submit(ctx, key, spec)
	b.cancel()
	return job, replay, err
}

func TestAdmissionCancellationAfterSubmitPreservesAcceptance(t *testing.T) {
	_, api := fixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	api.backend = cancelAfterSubmit{api.backend, cancel}
	r := httptest.NewRequest(http.MethodPost, "/v1/jobs", strings.NewReader(`{"kind":"demo.checksum"}`)).WithContext(ctx)
	r.Header.Set("Idempotency-Key", "accepted-key")
	w := httptest.NewRecorder()
	api.ServeHTTP(w, r)
	if ctx.Err() != context.Canceled || w.Code != 202 {
		t.Fatalf("context=%v status=%d", ctx.Err(), w.Code)
	}
	replay := request(api, "POST", "/v1/jobs", "accepted-key", `{"kind":"demo.checksum"}`)
	if replay.Code != 200 || replay.Header().Get("Location") != w.Header().Get("Location") || replay.Header().Get("Idempotency-Replayed") != "true" {
		t.Fatalf("replay=%d %s", replay.Code, replay.Body.String())
	}
}
