package logging

import (
	"bytes"
	"context"
	"log/slog"
	"testing"

	"github.com/aqyuki/Lixy/backend/internal/logtest"
	"go.opentelemetry.io/otel/attribute"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	"go.opentelemetry.io/otel/trace"
)

func TestNewHandler(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		level    slog.Level
		logLevel slog.Level
		// wantCount は標準出力と OpenTelemetry のそれぞれに出すログの件数。
		wantCount int
	}{
		{
			name:      "設定と同じレベルのログは出す",
			level:     slog.LevelInfo,
			logLevel:  slog.LevelInfo,
			wantCount: 1,
		},
		{
			name:      "設定より高いレベルのログは出す",
			level:     slog.LevelInfo,
			logLevel:  slog.LevelError,
			wantCount: 1,
		},
		{
			name:      "設定より低いレベルのログは出さない",
			level:     slog.LevelInfo,
			logLevel:  slog.LevelDebug,
			wantCount: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var (
				buf       bytes.Buffer
				processor recordingProcessor
			)

			provider := sdklog.NewLoggerProvider(sdklog.WithProcessor(&processor))
			logger := slog.New(newHandler(&buf, provider, tt.level))
			logger.Log(t.Context(), tt.logLevel, "テスト")

			logs := logtest.DecodeJSONLines(t, &buf)
			if len(logs) != tt.wantCount || len(processor.records) != tt.wantCount {
				t.Fatalf(
					"標準出力 = %d 件、OpenTelemetry = %d 件, want それぞれ %d 件",
					len(logs), len(processor.records), tt.wantCount,
				)
			}

			if tt.wantCount == 0 {
				return
			}

			if got := logs[0][slog.LevelKey]; got != tt.logLevel.String() {
				t.Errorf("level = %v, want %q", got, tt.logLevel.String())
			}

			if got := logs[0][slog.MessageKey]; got != "テスト" {
				t.Errorf("msg = %v, want %q", got, "テスト")
			}
		})
	}
}

func TestNewHandlerContextAttrs(t *testing.T) {
	t.Parallel()

	const requestID = "client-request-id"

	spanContext := logtest.SpanContext()

	// 期待する値の空文字は、その属性を出さないことを表す。
	tests := []struct {
		name          string
		ctx           func(ctx context.Context) context.Context
		wantTraceID   string
		wantSpanID    string
		wantRequestID string
	}{
		{
			name: "スパンとリクエストIDがあれば両方を出す",
			ctx: func(ctx context.Context) context.Context {
				return WithRequestID(trace.ContextWithSpanContext(ctx, spanContext), requestID)
			},
			wantTraceID:   logtest.TraceID,
			wantSpanID:    logtest.SpanID,
			wantRequestID: requestID,
		},
		{
			name: "スパンだけがあればトレースの属性だけを出す",
			ctx: func(ctx context.Context) context.Context {
				return trace.ContextWithSpanContext(ctx, spanContext)
			},
			wantTraceID: logtest.TraceID,
			wantSpanID:  logtest.SpanID,
		},
		{
			name: "リクエストIDだけがあればリクエストIDだけを出す",
			ctx: func(ctx context.Context) context.Context {
				return WithRequestID(ctx, requestID)
			},
			wantRequestID: requestID,
		},
		{
			name: "どちらも無ければどれも出さない",
			ctx:  func(ctx context.Context) context.Context { return ctx },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var (
				buf       bytes.Buffer
				processor recordingProcessor
			)

			provider := sdklog.NewLoggerProvider(sdklog.WithProcessor(&processor))
			logger := slog.New(newHandler(&buf, provider, slog.LevelInfo))
			// With で属性を足したロガーでも、ctx の属性を出す。
			logger.With(slog.String("component", "test")).InfoContext(tt.ctx(t.Context()), "テスト")

			logs := logtest.DecodeJSONLines(t, &buf)
			if len(logs) != 1 || len(processor.records) != 1 {
				t.Fatalf(
					"標準出力 = %d 件、OpenTelemetry = %d 件, want それぞれ 1 件",
					len(logs),
					len(processor.records),
				)
			}

			assertJSONString(t, logs[0], "trace_id", tt.wantTraceID)
			assertJSONString(t, logs[0], "span_id", tt.wantSpanID)
			assertJSONString(t, logs[0], "request_id", tt.wantRequestID)

			record := &processor.records[0]
			if got := otelAttr(record, "request_id"); got != tt.wantRequestID {
				t.Errorf("OpenTelemetry のログの request_id = %q, want %q", got, tt.wantRequestID)
			}

			// トレースの文脈は属性ではなく、レコード自身が持つ。
			if got := otelTraceID(record); got != tt.wantTraceID {
				t.Errorf("OpenTelemetry のログのトレース ID = %q, want %q", got, tt.wantTraceID)
			}

			if got := otelAttr(record, "trace_id"); got != "" {
				t.Errorf("OpenTelemetry のログに trace_id の属性がある: %q", got)
			}
		})
	}
}

// recordingProcessor は OpenTelemetry に送られたログのレコードを覚える。
type recordingProcessor struct {
	records []sdklog.Record
}

func (*recordingProcessor) Enabled(context.Context, sdklog.EnabledParameters) bool {
	return true
}

func (p *recordingProcessor) OnEmit(_ context.Context, r *sdklog.Record) error {
	p.records = append(p.records, r.Clone())

	return nil
}

func (*recordingProcessor) Shutdown(context.Context) error {
	return nil
}

func (*recordingProcessor) ForceFlush(context.Context) error {
	return nil
}

// assertJSONString は JSON のログ got の key の値が want であることを確かめる。want が空文字のときは、key が無いことを確かめる。
func assertJSONString(t *testing.T, got map[string]any, key, want string) {
	t.Helper()

	value, ok := got[key]
	if want == "" {
		if ok {
			t.Errorf("%s を出さないことを期待したが出した: %v", key, value)
		}

		return
	}

	if value != want {
		t.Errorf("%s = %v, want %q", key, value, want)
	}
}

// otelAttr は r の属性のうち、キーが key のものの値を返す。無ければ空文字を返す。
func otelAttr(r *sdklog.Record, key string) string {
	var value string

	r.WalkAttributes(func(kv attribute.KeyValue) bool {
		if string(kv.Key) != key {
			return true
		}

		value = kv.Value.AsString()

		return false
	})

	return value
}

// otelTraceID は r のトレース ID を 16 進数で返す。トレース ID が無ければ空文字を返す。
func otelTraceID(r *sdklog.Record) string {
	if id := r.TraceID(); id.IsValid() {
		return id.String()
	}

	return ""
}
