package telemetry

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

func TestFullTraceQueueDropsWithoutBlockingProducer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		exporter := &gatedExporter{started: make(chan struct{}), release: make(chan struct{})}
		provider := newEnabledProvider(Config{ServiceName: "overload-test", SampleRatio: 1}, exporter)
		var release sync.Once
		unblock := func() { release.Do(func() { close(exporter.release) }) }
		defer func() {
			unblock()
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			_ = provider.Shutdown(ctx)
		}()
		endSpan := func(name string) {
			_, span := provider.Tracer().Start(context.Background(), name)
			span.End()
		}
		for i := 0; i < maxExportBatchSize; i++ {
			endSpan(fmt.Sprintf("batch-%d", i))
		}
		synctest.Wait()
		select {
		case <-exporter.started:
		default:
			t.Fatal("full batch did not start exporting")
		}

		// The only consumer is now blocked in ExportSpans. Wait observes
		// quiescence without advancing fake time to the export deadline.
		started := time.Now()
		produced := make(chan struct{})
		go func() {
			for i := 0; i < maxQueueSize; i++ {
				endSpan(fmt.Sprintf("queued-%d", i))
			}
			for i := 0; i < maxExportBatchSize; i++ {
				endSpan(fmt.Sprintf("overflow-%d", i))
			}
			close(produced)
		}()
		synctest.Wait()
		select {
		case <-produced:
		default:
			t.Fatal("span producer blocked on the saturated trace queue")
		}
		if !time.Now().Equal(started) {
			t.Fatal("producer required a timer or export timeout to make progress")
		}

		unblock()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := provider.Shutdown(ctx); err != nil {
			t.Fatal(err)
		}
		exporter.mu.Lock()
		defer exporter.mu.Unlock()
		if !exporter.closed || len(exporter.names) != maxExportBatchSize+maxQueueSize {
			t.Fatalf("closed=%t, exported=%d; want %d", exporter.closed, len(exporter.names), maxExportBatchSize+maxQueueSize)
		}
		for i, name := range exporter.names {
			want := fmt.Sprintf("batch-%d", i)
			if i >= maxExportBatchSize {
				want = fmt.Sprintf("queued-%d", i-maxExportBatchSize)
			}
			if name != want {
				t.Fatalf("exported[%d]=%q, want %q (overflow must be dropped)", i, name, want)
			}
		}
	})
}
