// Package logging はアプリケーション全体で使う log/slog のロガーを初期化する。
package logging

import (
	"context"
	"io"
	"log/slog"
	"os"

	"github.com/cockroachdb/errors"
	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/log"
	"go.opentelemetry.io/otel/trace"
)

// scopeName は OpenTelemetry に送るログの計装スコープの名前。
// アプリケーションのどこで出したログもここを通るため、このパッケージではなくモジュールのパスにする。
const scopeName = "github.com/aqyuki/Lixy/backend"

// Setup は level 以上のログを、JSON で標準出力に書き、OpenTelemetry の既定の LoggerProvider にも送るロガーを、slog の既定のロガーに設定する。
// LoggerProvider を設定する telemetry.Setup のあとに呼ぶ。
//
// OpenTelemetry の SDK のエラーは、標準出力にだけ ERROR で出す。
// SDK の既定では log パッケージを通して slog の既定のロガーに INFO で出るため、送れなかったというエラーを OpenTelemetry に送ろうとして、また送れずにエラーが増え続ける。
func Setup(level slog.Level) {
	slog.SetDefault(slog.New(newHandler(os.Stdout, otel.GetLoggerProvider(), level)))

	sdkErrorLogger := slog.New(NewJSONHandler(os.Stdout, level))

	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
		sdkErrorLogger.Error("OpenTelemetry の SDK でエラーが起きました", slog.Any("error", err))
	}))
}

// NewJSONHandler は level 以上のログを JSON で w に書くハンドラーを返す。
// ctx にスパンがあれば trace_id と span_id を、リクエスト ID があれば request_id を足す。
func NewJSONHandler(w io.Writer, level slog.Level) slog.Handler {
	return contextHandler{
		next:  slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level}),
		level: level,
		attrs: jsonContextAttrs,
	}
}

// WithRequestID は id をリクエスト ID として持つ ctx を返す。この ctx で出したログは、id を request_id に出す。
func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, id)
}

// newHandler は level 以上のログを、JSON で w に書き、provider にも送るハンドラーを返す。
func newHandler(w io.Writer, provider log.LoggerProvider, level slog.Level) slog.Handler {
	return slog.NewMultiHandler(
		NewJSONHandler(w, level),
		contextHandler{
			next:  otelslog.NewHandler(scopeName, otelslog.WithLoggerProvider(provider)),
			level: level,
			// OpenTelemetry のログのレコードはトレースの文脈を自分で持つため、request_id だけを足す。
			attrs: requestIDAttrs,
		},
	)
}

// contextHandler は、attrs が ctx から読んだ属性を足してから、レコードを next に渡す。
// WithGroup のあとは、足す属性もそのグループに入る。
type contextHandler struct {
	next slog.Handler
	// level より低いレベルのログは、next が受け付けても捨てる。otelslog のハンドラーはレベルで絞らないためである。
	level slog.Level
	attrs func(ctx context.Context) []slog.Attr
}

func (h contextHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return level >= h.level && h.next.Enabled(ctx, level)
}

func (h contextHandler) Handle(ctx context.Context, r slog.Record) error {
	r.AddAttrs(h.attrs(ctx)...)

	return errors.Wrap(h.next.Handle(ctx, r), "ログを出せませんでした")
}

func (h contextHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	h.next = h.next.WithAttrs(attrs)

	return h
}

func (h contextHandler) WithGroup(name string) slog.Handler {
	h.next = h.next.WithGroup(name)

	return h
}

// requestIDKey は ctx にリクエスト ID を入れるときのキー。
type requestIDKey struct{}

// jsonContextAttrs は ctx のスパンの trace_id と span_id、リクエスト ID の request_id のうち、ctx にあるものを返す。
func jsonContextAttrs(ctx context.Context) []slog.Attr {
	var attrs []slog.Attr

	if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
		attrs = append(attrs,
			slog.String("trace_id", sc.TraceID().String()),
			slog.String("span_id", sc.SpanID().String()),
		)
	}

	return append(attrs, requestIDAttrs(ctx)...)
}

// requestIDAttrs は ctx にリクエスト ID があれば、それを request_id に入れて返す。
func requestIDAttrs(ctx context.Context) []slog.Attr {
	if id, ok := ctx.Value(requestIDKey{}).(string); ok {
		return []slog.Attr{slog.String("request_id", id)}
	}

	return nil
}
