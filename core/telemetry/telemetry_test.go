package telemetry

import (
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/trace"

	"github.com/vincentchyu/sonic-lens/config"
)

func TestResolveSampler(t *testing.T) {
	tests := []struct {
		name  string
		input float64
		want  float64
	}{
		{name: "zero disables sampling", input: 0, want: 0},
		{name: "negative clamps to zero", input: -0.5, want: 0},
		{name: "ratio preserved", input: 0.05, want: 0.05},
		{name: "one preserved", input: 1.0, want: 1.0},
		{name: "above one clamps to one", input: 2.0, want: 1.0},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := resolveSampler(tc.input); got != tc.want {
				t.Fatalf("resolveSampler(%v) = %v, want %v", tc.input, got, tc.want)
			}
		})
	}
}

func TestBuildExportersNoopWhenEndpointEmpty(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "")
	t.Setenv("OTEL_EXPORTER_OTLP_METRICS_ENDPOINT", "")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")

	cfg := config.TelemetryConfig{}
	traceExp, metricExp, err := buildExporters(cfg)
	if err != nil {
		t.Fatalf("buildExporters returned unexpected error: %v", err)
	}
	if traceExp != nil {
		t.Fatalf("expected nil trace exporter when endpoint is empty, got %T", traceExp)
	}
	if metricExp != nil {
		t.Fatalf("expected nil metric exporter, got %T", metricExp)
	}
	if got := resolveTraceExporterKind(cfg); got != "noop" {
		t.Fatalf("resolveTraceExporterKind = %q, want %q", got, "noop")
	}
	if got := resolveMetricExporterKind(cfg); got != "disabled" {
		t.Fatalf("resolveMetricExporterKind = %q, want %q", got, "disabled")
	}
}

func TestBuildExportersExplicitStdout(t *testing.T) {
	cfg := config.TelemetryConfig{Batcher: "stdout"}
	traceExp, metricExp, err := buildExporters(cfg)
	if err != nil {
		t.Fatalf("buildExporters(stdout) returned unexpected error: %v", err)
	}
	if traceExp == nil {
		t.Fatal("expected stdout trace exporter, got nil")
	}
	if metricExp != nil {
		t.Fatalf("expected nil metric exporter for stdout mode, got %T", metricExp)
	}
	if got := resolveTraceExporterKind(cfg); got != "stdout" {
		t.Fatalf("resolveTraceExporterKind = %q, want %q", got, "stdout")
	}
	_ = traceExp.Shutdown(t.Context())
}

func TestInitTelemetryDisabledSetsNoopProvider(t *testing.T) {
	prev := otel.GetTracerProvider()
	t.Cleanup(func() {
		otel.SetTracerProvider(prev)
	})

	if err := initTelemetry(config.TelemetryConfig{Disabled: true}); err != nil {
		t.Fatalf("initTelemetry(disabled) failed: %v", err)
	}
	_, span := StartSpan(t.Context(), "test-noop", trace.WithSpanKind(trace.SpanKindInternal))
	defer span.End()
	if span.SpanContext().IsValid() {
		t.Fatalf("expected invalid span context when telemetry is disabled, got %s", span.SpanContext().TraceID())
	}
}
