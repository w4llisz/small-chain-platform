package telemetry

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/w4llisz/small-chain-platform/internal/httpapi"
	"github.com/w4llisz/small-chain-platform/internal/jobs"
)

// Keep this test beside the private production provider constructor so it
// exercises the actual queue policy without exposing a test-only public API.
func TestAdmissionSurvivesSaturatedTraceQueue(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		exporter := &gatedExporter{started: make(chan struct{}), release: make(chan struct{})}
		provider := newEnabledProvider(Config{ServiceName: "http-overload-test", SampleRatio: 1}, exporter)
		var release sync.Once
		unblock := func() { release.Do(func() { close(exporter.release) }) }
		defer func() {
			unblock()
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			_ = provider.Shutdown(ctx)
		}()
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		engine, err := jobs.New(jobs.Config{Workers: 1, QueueCapacity: 8, MaxJobs: 10, RetryBase: time.Millisecond, RetryMax: time.Millisecond}, jobs.Checksum, logger)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			if err := engine.Shutdown(ctx); err != nil {
				t.Error(err)
			}
		}()
		api := httpapi.New(engine, logger, httpapi.WithTracing(provider.Tracer(), provider.Propagator()))
		endSpan := func() { _, span := provider.Tracer().Start(context.Background(), "queue-filler"); span.End() }
		for i := 0; i < maxExportBatchSize; i++ {
			endSpan()
		}
		synctest.Wait()
		select {
		case <-exporter.started:
		default:
			t.Fatal("export did not start")
		}
		for i := 0; i < maxQueueSize; i++ {
			endSpan()
		}

		started := time.Now()
		done := make(chan struct{})
		var responses []*httptest.ResponseRecorder
		go func() {
			defer close(done)
			for _, body := range []string{`{"kind":"demo.checksum","payload":"hello"}`, `{"kind":"demo.checksum","payload":"hello"}`, `{"kind":"demo.checksum","payload":"changed"}`} {
				r := httptest.NewRequest("POST", "/v1/jobs", strings.NewReader(body))
				r.Header.Set("Idempotency-Key", "overload-key")
				w := httptest.NewRecorder()
				api.ServeHTTP(w, r)
				responses = append(responses, w)
			}
		}()
		synctest.Wait()
		select {
		case <-done:
		default:
			unblock()
			t.Fatal("HTTP handler blocked behind trace export")
		}
		if !time.Now().Equal(started) {
			t.Fatal("HTTP completion required an export timeout")
		}
		for i, w := range responses {
			if w.Code != []int{202, 200, 409}[i] {
				t.Fatalf("response %d: %d %s", i, w.Code, w.Body.String())
			}
		}
		location := responses[0].Header().Get("Location")
		if location == "" || responses[1].Header().Get("Location") != location || responses[1].Header().Get("Idempotency-Replayed") != "true" {
			t.Fatal("replay changed identity or omitted replay header")
		}
		var accepted, replayed jobs.Job
		if err := json.Unmarshal(responses[0].Body.Bytes(), &accepted); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(responses[1].Body.Bytes(), &replayed); err != nil {
			t.Fatal(err)
		}
		if accepted.ID == "" || accepted.ID != replayed.ID {
			t.Fatal("replay created another job")
		}
		w := httptest.NewRecorder()
		api.ServeHTTP(w, httptest.NewRequest("GET", location, nil))
		var result jobs.Job
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if w.Code != 200 || result.State != jobs.Succeeded || result.Attempts != 1 || result.Result != "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824" {
			t.Fatalf("task outcome changed: status=%d job=%+v", w.Code, result)
		}
		unblock()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := provider.Shutdown(ctx); err != nil {
			t.Fatal(err)
		}
		exporter.mu.Lock()
		defer exporter.mu.Unlock()
		if len(exporter.names) != maxExportBatchSize+maxQueueSize {
			t.Fatalf("unexpected exported count: %d", len(exporter.names))
		}
		for _, name := range exporter.names {
			if name != "queue-filler" {
				t.Fatalf("full queue unexpectedly retained %q", name)
			}
		}
	})
}
