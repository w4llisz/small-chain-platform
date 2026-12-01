package telemetry

import (
	"context"
	"fmt"
	"math"
	"testing"
	"time"

	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

func TestProviderSamplingAndExport(t *testing.T) {
	for _, test := range []struct {
		name    string
		parent  bool
		remote  bool
		sampled bool
		ratio   float64
		want    bool
	}{
		{name: "root ratio one", ratio: 1, want: true},
		{name: "remote unsampled overrides ratio one", parent: true, remote: true, ratio: 1},
		{name: "local unsampled overrides ratio one", parent: true, ratio: 1},
		{name: "remote sampled overrides tiny ratio", parent: true, remote: true, sampled: true, ratio: math.SmallestNonzeroFloat64, want: true},
		{name: "local sampled overrides tiny ratio", parent: true, sampled: true, ratio: math.SmallestNonzeroFloat64, want: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			exporter := tracetest.NewInMemoryExporter()
			provider := newEnabledProvider(Config{ServiceName: "sampling-test", SampleRatio: test.ratio}, exporter)
			t.Cleanup(func() {
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				defer cancel()
				if err := provider.Shutdown(ctx); err != nil {
					t.Error(err)
				}
			})
			ctx := context.Background()
			var parent trace.SpanContext
			if test.parent {
				flags := trace.TraceFlags(0)
				if test.sampled {
					flags = trace.FlagsSampled
				}
				parent = trace.NewSpanContext(trace.SpanContextConfig{
					TraceID: trace.TraceID{1, 2, 3, 4, 5, 6, 7, 8, 255, 255, 255, 255, 255, 255, 255, 255},
					SpanID:  trace.SpanID{1, 2, 3, 4, 5, 6, 7, 8}, TraceFlags: flags, Remote: test.remote,
				})
				if test.remote {
					ctx = provider.Propagator().Extract(ctx, propagation.MapCarrier{
						"traceparent": fmt.Sprintf("00-%s-%s-%02x", parent.TraceID(), parent.SpanID(), byte(flags)),
					})
					if !trace.SpanContextFromContext(ctx).Equal(parent) {
						t.Fatal("remote context was not extracted")
					}
				} else {
					ctx = trace.ContextWithSpanContext(ctx, parent)
				}
			}
			_, span := provider.Tracer().Start(ctx, "sampling-contract")
			if span.IsRecording() != test.want || span.SpanContext().IsSampled() != test.want {
				t.Fatal("unexpected recording or sampling decision")
			}
			child := span.SpanContext()
			span.End()
			flushCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			if err := provider.tracerProvider.(*sdktrace.TracerProvider).ForceFlush(flushCtx); err != nil {
				t.Fatal(err)
			}
			spans := exporter.GetSpans()
			if !test.want {
				if len(spans) != 0 {
					t.Fatalf("unsampled child exported: %d", len(spans))
				}
				return
			}
			if len(spans) != 1 {
				t.Fatalf("exported %d spans, want 1", len(spans))
			}
			got := spans[0]
			if got.Name != "sampling-contract" || !got.SpanContext.Equal(child) {
				t.Fatal("exported wrong span")
			}
			if test.parent {
				if !got.Parent.Equal(parent) || got.SpanContext.TraceID() != parent.TraceID() {
					t.Fatal("lost parent identity")
				}
			} else if got.Parent.IsValid() {
				t.Fatal("root acquired a parent")
			}
		})
	}
}
