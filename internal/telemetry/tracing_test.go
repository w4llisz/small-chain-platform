package telemetry

import (
	"context"
	"math"
	"testing"
	"time"
)

func TestDisabledProviderIsUsable(t *testing.T) {
	provider, err := New(context.Background(), Config{})
	if err != nil {
		t.Fatal(err)
	}
	_, span := provider.Tracer().Start(context.Background(), "disabled")
	span.End()
	if err := provider.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestEnabledProviderValidatesBoundedConfiguration(t *testing.T) {
	for _, test := range []struct {
		name   string
		config Config
	}{
		{name: "service", config: Config{Endpoint: "http://collector:4318/v1/traces", SampleRatio: 1}},
		{name: "zero ratio", config: Config{Endpoint: "http://collector:4318/v1/traces", ServiceName: "api"}},
		{name: "ratio above one", config: Config{Endpoint: "http://collector:4318/v1/traces", ServiceName: "api", SampleRatio: 1.01}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := New(context.Background(), test.config); err == nil {
				t.Fatal("invalid tracing configuration was accepted")
			}
		})
	}
}

func TestMalformedEndpointRejected(t *testing.T) {
	for _, endpoint := range []string{
		"http://localhost/%synthetic_private_value",
		"synthetic_private_value/v1/traces",
		"ftp://localhost/synthetic_private_value",
		"http:///synthetic_private_value",
		"http://:4318/synthetic_private_value",
	} {
		provider, err := New(context.Background(), Config{Endpoint: endpoint, ServiceName: "api", SampleRatio: 1})
		if provider != nil {
			_ = provider.Shutdown(context.Background())
			t.Fatal("invalid endpoint created provider")
		}
		if err == nil || err.Error() != "trace endpoint must be an absolute HTTP(S) URL with a host" {
			t.Fatal("expected fixed endpoint diagnostic")
		}
	}
}

func TestValidEndpointCreatesProviderWithoutExport(t *testing.T) {
	for _, endpoint := range []string{"http://127.0.0.1:4318/v1/traces", "https://localhost/custom", "http://[::1]:4318/v1/traces"} {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		provider, err := New(ctx, Config{Endpoint: endpoint, ServiceName: "api", SampleRatio: 1})
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		// No spans: this tests construction/shutdown without contacting a collector.
		err = provider.Shutdown(ctx)
		cancel()
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestSampleRatioBoundaries(t *testing.T) {
	for _, test := range []struct {
		name  string
		ratio float64
		valid bool
	}{
		{"nan", math.NaN(), false}, {"positive infinity", math.Inf(1), false},
		{"negative infinity", math.Inf(-1), false}, {"negative", -0.1, false},
		{"zero", 0, false}, {"above one", math.Nextafter(1, 2), false},
		{"small positive", math.SmallestNonzeroFloat64, true},
		{"fraction", 0.5, true}, {"one", 1, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			provider, err := New(ctx, Config{Endpoint: "http://127.0.0.1:4318/v1/traces", ServiceName: "api", SampleRatio: test.ratio})
			if provider != nil {
				defer provider.Shutdown(ctx)
			}
			if test.valid {
				if err != nil || provider == nil {
					t.Fatalf("valid ratio rejected: %v", err)
				}
			} else if provider != nil || err == nil || err.Error() != "trace sample ratio must be greater than 0 and at most 1" {
				t.Fatalf("invalid ratio accepted or unexpected diagnostic: %v", err)
			}
		})
	}
}

func TestDisabledProviderIgnoresSampleRatio(t *testing.T) {
	for _, ratio := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), 0, -1, 2} {
		provider, err := New(context.Background(), Config{SampleRatio: ratio})
		if err != nil {
			t.Fatal(err)
		}
		_, span := provider.Tracer().Start(context.Background(), "disabled")
		if span.IsRecording() {
			t.Fatal("disabled tracing recorded a span")
		}
		span.End()
		if err := provider.Shutdown(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
}
