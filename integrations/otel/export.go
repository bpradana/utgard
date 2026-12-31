package otel

import (
	"context"
	"fmt"

	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
)

// NewMeterProvider builds an OTLP periodic exporter owned by the caller.
func NewMeterProvider(ctx context.Context, protocol, endpoint string, insecure bool, headers map[string]string, res *resource.Resource) (*metric.MeterProvider, error) {
	var (
		exp metric.Exporter
		err error
	)

	switch protocol {
	case "", "grpc":
		opts := []otlpmetricgrpc.Option{otlpmetricgrpc.WithEndpoint(endpoint), otlpmetricgrpc.WithHeaders(headers)}
		if insecure {
			opts = append(opts, otlpmetricgrpc.WithInsecure())
		}

		exp, err = otlpmetricgrpc.New(ctx, opts...)
	case "http":
		opts := []otlpmetrichttp.Option{otlpmetrichttp.WithEndpoint(endpoint), otlpmetrichttp.WithHeaders(headers)}
		if insecure {
			opts = append(opts, otlpmetrichttp.WithInsecure())
		}

		exp, err = otlpmetrichttp.New(ctx, opts...)
	default:
		return nil, fmt.Errorf("unsupported OTLP metric protocol %q", protocol)
	}

	if err != nil {
		return nil, err
	}

	return metric.NewMeterProvider(metric.WithReader(metric.NewPeriodicReader(exp)), metric.WithResource(res)), nil
}
