package telemetry

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"testing"
	"time"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

// The first batch blocks so the final span must remain queued until released.
// Keep exported names after Shutdown, unlike an exporter that resets on close.
type gatedExporter struct {
	started chan struct{}
	release chan struct{}
	once    sync.Once
	mu      sync.Mutex
	names   []string
	closed  bool
}

func (e *gatedExporter) ExportSpans(ctx context.Context, spans []sdktrace.ReadOnlySpan) error {
	e.once.Do(func() { close(e.started) })
	select {
	case <-e.release:
	case <-ctx.Done():
		return ctx.Err()
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return errors.New("export after shutdown")
	}
	for _, span := range spans {
		e.names = append(e.names, span.Name())
	}
	return nil
}
func (e *gatedExporter) Shutdown(context.Context) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.closed = true
	return nil
}

func TestShutdownDrainsQueuedSpans(t *testing.T) {
	exporter := &gatedExporter{started: make(chan struct{}), release: make(chan struct{})}
	provider := newEnabledProvider(Config{ServiceName: "shutdown-test", SampleRatio: 1}, exporter)
	var release sync.Once
	unblock := func() { release.Do(func() { close(exporter.release) }) }
	t.Cleanup(func() {
		unblock()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = provider.Shutdown(ctx)
	})
	for i := 0; i < maxExportBatchSize; i++ {
		_, span := provider.Tracer().Start(context.Background(), fmt.Sprintf("batch-%d", i))
		span.End()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	select {
	case <-exporter.started:
	case <-ctx.Done():
		t.Fatal("first export did not start")
	}
	_, tail := provider.Tracer().Start(context.Background(), "queued-tail")
	tail.End()
	done := make(chan error, 1)
	go func() { done <- provider.Shutdown(ctx) }()
	unblock()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("shutdown did not finish within budget")
	}
	exporter.mu.Lock()
	defer exporter.mu.Unlock()
	if !exporter.closed {
		t.Fatal("exporter was not closed")
	}
	if len(exporter.names) != maxExportBatchSize+1 {
		t.Fatalf("exported %d spans", len(exporter.names))
	}
	for i := 0; i < maxExportBatchSize; i++ {
		if exporter.names[i] != fmt.Sprintf("batch-%d", i) {
			t.Fatal("batch lost ordering or duplicated spans")
		}
	}
	if exporter.names[maxExportBatchSize] != "queued-tail" {
		t.Fatal("queued span was not drained")
	}
}

func TestShutdownNonFatalContract(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(fmt.Sprintf("failure=%t", fail), func(t *testing.T) {
			var output bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&output, nil))
			called := false
			var shutdownContext context.Context
			provider := &Provider{shutdown: func(ctx context.Context) error {
				called = true
				shutdownContext = ctx
				deadline, ok := ctx.Deadline()
				if !ok || time.Until(deadline) <= 0 || time.Until(deadline) > exportTimeout {
					t.Error("missing bounded shutdown deadline")
				}
				if fail {
					return errors.New("synthetic exporter failure")
				}
				return nil
			}}
			ShutdownNonFatal(provider, logger)
			if !called {
				t.Fatal("shutdown was skipped")
			}
			if shutdownContext.Err() != context.Canceled {
				t.Fatal("shutdown context was not released")
			}
			if !fail {
				if output.Len() != 0 {
					t.Fatal("successful shutdown logged warning")
				}
				return
			}
			var record map[string]any
			if err := json.Unmarshal(output.Bytes(), &record); err != nil {
				t.Fatal(err)
			}
			if record["level"] != "WARN" || record["msg"] != "telemetry.trace_shutdown_failed" || record["error"] != "synthetic exporter failure" {
				t.Fatalf("unexpected shutdown warning: %v", record)
			}
		})
	}
	// Nil is a supported no-op, even without a logger.
	ShutdownNonFatal(nil, nil)
}
