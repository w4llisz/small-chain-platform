package telemetry

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

// Observe the SDK entering its cancellation select, avoiding a race where an
// already-canceled context makes provider Shutdown skip processor shutdown.
type observedDoneContext struct {
	context.Context
	observed chan struct{}
	once     sync.Once
}

func (c *observedDoneContext) Done() <-chan struct{} {
	c.once.Do(func() { close(c.observed) })
	return c.Context.Done()
}

type deadlineExporter struct {
	started  chan context.Context
	finished chan error
	closed   chan error
	release  chan struct{}
}

func (e *deadlineExporter) ExportSpans(ctx context.Context, _ []sdktrace.ReadOnlySpan) error {
	e.started <- ctx
	<-ctx.Done()
	e.finished <- ctx.Err()
	// Even an expired export cannot return until the caller observes Shutdown.
	<-e.release
	return ctx.Err()
}
func (e *deadlineExporter) Shutdown(ctx context.Context) error {
	e.closed <- ctx.Err()
	return ctx.Err()
}

func TestShutdownCancellationDoesNotCancelInflightExport(t *testing.T) {
	exporter := &deadlineExporter{started: make(chan context.Context, 1), finished: make(chan error, 1), closed: make(chan error, 1), release: make(chan struct{})}
	var release sync.Once
	unblock := func() { release.Do(func() { close(exporter.release) }) }
	provider := newEnabledProvider(Config{ServiceName: "cancel-test", SampleRatio: 1}, exporter)
	shutdownCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	observed := &observedDoneContext{Context: shutdownCtx, observed: make(chan struct{})}
	budget, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	t.Cleanup(func() {
		unblock()
		// Release the test gate; an already-started SDK shutdown may finish asynchronously.
		ctx, done := context.WithTimeout(context.Background(), 3*time.Second)
		defer done()
		_ = provider.Shutdown(ctx)
	})
	for i := 0; i < maxExportBatchSize; i++ {
		_, span := provider.Tracer().Start(context.Background(), "blocked-export")
		span.End()
	}
	var exportCtx context.Context
	select {
	case exportCtx = <-exporter.started:
	case <-budget.Done():
		t.Fatal("export did not start")
	}
	if deadline, ok := exportCtx.Deadline(); !ok || time.Until(deadline) > exportTimeout {
		t.Fatal("in-flight export has no bounded deadline")
	}
	result := make(chan error, 1)
	go func() { result <- provider.Shutdown(observed) }()
	select {
	case <-observed.observed:
	case <-budget.Done():
		t.Fatal("shutdown did not start waiting")
	}
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("shutdown error: %v", err)
		}
	case <-budget.Done():
		t.Fatal("caller cancellation did not release shutdown")
	}
	unblock()
	// The export has an independent context, not the canceled shutdown context.
	if errors.Is(exportCtx.Err(), context.Canceled) {
		t.Fatal("shutdown cancellation unexpectedly propagated to export")
	}
	select {
	case err := <-exporter.finished:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("export exit: %v", err)
		}
	case <-budget.Done():
		t.Fatal("export ignored its own deadline")
	}
	select {
	case err := <-exporter.closed:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("exporter shutdown context: %v", err)
		}
	case <-budget.Done():
		t.Fatal("exporter cleanup never ran")
	}
}
