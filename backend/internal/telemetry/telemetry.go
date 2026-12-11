// Package telemetry は OpenTelemetry のトレース、メトリクス、ログの送り先を設定する。
package telemetry

import (
	"context"
	"os"
	"strings"

	"github.com/aqyuki/Lixy/backend/internal/config"
	"github.com/cockroachdb/errors"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
)

// serviceName は送るデータの service.name。
const serviceName = "lixy"

// Setup は OpenTelemetry の既定の TracerProvider、MeterProvider、LoggerProvider と伝搬の形式を設定し、
// 送り切れていないデータを送ってからそれらを止める関数を返す。
// 設定は cfg からだけ読み、OTEL_ で始まる環境変数は読まずにプロセスから消す。
//
// cfg.Endpoint が nil のときは何も送らない。それでもログに trace_id と span_id を出せるよう、スパンを作る TracerProvider は設定する。
func Setup(ctx context.Context, cfg config.OTelConfig) (func(context.Context) error, error) {
	if err := unsetOTelEnv(); err != nil {
		return nil, err
	}

	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	// resource.Default は OTEL_RESOURCE_ATTRIBUTES などを読むため使わない。
	res := resource.NewWithAttributes(semconv.SchemaURL, semconv.ServiceName(serviceName))

	if cfg.Endpoint == nil {
		tp := sdktrace.NewTracerProvider(sdktrace.WithResource(res))
		otel.SetTracerProvider(tp)

		return tp.Shutdown, nil
	}

	traceExporter, err := otlptracehttp.New(ctx,
		otlptracehttp.WithEndpointURL(cfg.Endpoint.JoinPath("v1/traces").String()),
	)
	if err != nil {
		return nil, errors.Wrap(err, "トレースの送信を準備できませんでした")
	}

	metricExporter, err := otlpmetrichttp.New(ctx,
		otlpmetrichttp.WithEndpointURL(cfg.Endpoint.JoinPath("v1/metrics").String()),
	)
	if err != nil {
		return nil, errors.Wrap(err, "メトリクスの送信を準備できませんでした")
	}

	logExporter, err := otlploghttp.New(ctx,
		otlploghttp.WithEndpointURL(cfg.Endpoint.JoinPath("v1/logs").String()),
	)
	if err != nil {
		return nil, errors.Wrap(err, "ログの送信を準備できませんでした")
	}

	tp := sdktrace.NewTracerProvider(
		sdktrace.WithResource(res),
		sdktrace.WithBatcher(traceExporter),
	)
	mp := sdkmetric.NewMeterProvider(
		sdkmetric.WithResource(res),
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(metricExporter)),
	)
	lp := sdklog.NewLoggerProvider(
		sdklog.WithResource(res),
		sdklog.WithProcessor(sdklog.NewBatchProcessor(logExporter)),
	)

	otel.SetTracerProvider(tp)
	otel.SetMeterProvider(mp)
	otel.SetLoggerProvider(lp)

	return func(ctx context.Context) error {
		return errors.Join(tp.Shutdown(ctx), mp.Shutdown(ctx), lp.Shutdown(ctx))
	}, nil
}

// unsetOTelEnv は OTEL_ で始まる環境変数をプロセスから消す。
// SDK は OTEL_* を多くの場所で読み、オプションでは上書きしきれない。
// 例えば sdktrace、sdkmetric、sdklog の WithResource は必ず resource.Environment() を混ぜ、
// バッチの設定、スパンの上限、サンプラーも環境変数から読む。新しい版で読む変数が増えることもあるため、消すのが確実である。
func unsetOTelEnv() error {
	for _, kv := range os.Environ() {
		key, _, _ := strings.Cut(kv, "=")
		if !strings.HasPrefix(key, "OTEL_") {
			continue
		}

		if err := os.Unsetenv(key); err != nil {
			return errors.Wrapf(err, "環境変数 %s を消せませんでした", key)
		}
	}

	return nil
}
