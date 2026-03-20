package observability

import (
	"context"
	"fmt"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.21.0"
	"go.opentelemetry.io/otel/trace"
)

// Metrics holds Prometheus metrics for the gateway
type Metrics struct {
	RequestCount      prometheus.Counter
	RequestLatency    prometheus.Histogram
	CacheHits         prometheus.Counter
	CacheMisses       prometheus.Counter
	CircuitBreakerOps prometheus.Counter
	LegacyLatency     prometheus.Histogram
	ThrottleRejected  prometheus.Counter
}

// NewMetrics creates and registers Prometheus metrics
func NewMetrics() *Metrics {
	return &Metrics{
		RequestCount: promauto.NewCounter(prometheus.CounterOpts{
			Name: "janus_gateway_requests_total",
			Help: "Total number of requests processed",
		}),
		RequestLatency: promauto.NewHistogram(prometheus.HistogramOpts{
			Name:    "janus_gateway_request_latency_seconds",
			Help:    "Request latency in seconds",
			Buckets: []float64{.001, .005, .01, .025, .05, .1, .25, .5, 1},
		}),
		CacheHits: promauto.NewCounter(prometheus.CounterOpts{
			Name: "janus_gateway_cache_hits_total",
			Help: "Total number of cache hits",
		}),
		CacheMisses: promauto.NewCounter(prometheus.CounterOpts{
			Name: "janus_gateway_cache_misses_total",
			Help: "Total number of cache misses",
		}),
		CircuitBreakerOps: promauto.NewCounter(prometheus.CounterOpts{
			Name: "janus_gateway_circuit_breaker_ops_total",
			Help: "Total circuit breaker operations",
		}),
		LegacyLatency: promauto.NewHistogram(prometheus.HistogramOpts{
			Name:    "janus_gateway_legacy_latency_seconds",
			Help:    "Legacy system latency in seconds",
			Buckets: []float64{.1, .5, 1, 2, 5, 10},
		}),
		ThrottleRejected: promauto.NewCounter(prometheus.CounterOpts{
			Name: "janus_gateway_throttle_rejected_total",
			Help: "Total throttled/rejected requests",
		}),
	}
}

// InitTracer initializes OpenTelemetry tracing with OTLP HTTP exporter
func InitTracer(serviceName string) (*sdktrace.TracerProvider, error) {
	exporter, err := otlptracehttp.New(context.Background(),
		otlptracehttp.WithEndpoint("localhost:4318"),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create OTLP HTTP exporter: %w", err)
	}

	res, err := resource.New(context.Background(),
		resource.WithAttributes(
			semconv.ServiceName(serviceName),
			semconv.ServiceVersion("1.0.0"),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create resource: %w", err)
	}

	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(res),
	)

	otel.SetTracerProvider(tp)
	return tp, nil
}

// NewSpan starts a new tracing span
func NewSpan(ctx context.Context, tracer trace.Tracer, name string) (context.Context, trace.Span) {
	return tracer.Start(ctx, name)
}
