// Package server は Lixy の HTTP サーバーのルーティングとエラーの応答を組み立てる。
package server

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/aqyuki/Lixy/backend/internal/logging"
	echootel "github.com/labstack/echo-otel/v5"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
)

// New はルート、エラーハンドラー、ミドルウェアを設定した Echo を返す。
// Echo 自身のログも slog の既定のロガーに出すため、logging.Setup のあとに呼ぶ。
// スパンとメトリクスは OpenTelemetry の既定の TracerProvider と MeterProvider で記録する。
// ミドルウェアの順の理由は backend/docs/ARCHITECTURE.md の「ミドルウェア」に書く。
func New() *echo.Echo {
	e := echo.NewWithConfig(echo.Config{
		Logger:           slog.Default(),
		HTTPErrorHandler: handleError,
	})

	// ルーティングより前にパスを書き換えるため、Use ではなく Pre に登録する。
	// リダイレクトはせず、末尾のスラッシュを除いたパスのハンドラーで応答する。
	e.Pre(middleware.RemoveTrailingSlash())

	// Use のミドルウェアは、先に登録したものほど外側で動く。
	// 最も外側に置き、内側のミドルウェアとエラーハンドラーが出すログにも、このリクエストのスパンの trace_id と span_id を付ける。
	e.Use(echootel.NewMiddlewareWithConfig(echootel.Config{}))
	e.Use(middleware.RequestIDWithConfig(middleware.RequestIDConfig{
		// ログに request_id を出せるよう、ID をリクエストの context にも入れる。
		RequestIDHandler: func(c *echo.Context, id string) {
			req := c.Request()
			c.SetRequest(req.WithContext(logging.WithRequestID(req.Context(), id)))
		},
	}))
	e.Use(middleware.RequestLoggerWithConfig(middleware.RequestLoggerConfig{
		// エラーをここでエラーハンドラーに渡し、ログに出すステータスを実際の応答と揃える。
		// 応答を書いたあとに Echo が改めてエラーハンドラーを呼んでも、handleError は何もしない。
		HandleError:   true,
		LogMethod:     true,
		LogURIPath:    true,
		LogStatus:     true,
		LogLatency:    true,
		LogRemoteIP:   true,
		LogUserAgent:  true,
		LogValuesFunc: logRequest,
	}))
	// アクセスログより内側に置き、パニックをエラーとしてアクセスログとエラーハンドラーに渡す。
	e.Use(middleware.Recover())
	// CSRF より外側に置き、CSRF で拒否した応答にもヘッダーを付ける。
	// X-XSS-Protection は付けない。今のブラウザはこのヘッダーを無視し、使っていた古いブラウザでは XSS フィルター自体が悪用されうる。
	e.Use(middleware.SecureWithConfig(middleware.SecureConfig{
		ContentTypeNosniff: "nosniff",
		XFrameOptions:      "SAMEORIGIN",
	}))
	e.Use(middleware.CSRFWithConfig(middleware.CSRFConfig{
		Skipper: skipCSRF,
		// 既定では Path を付けず、ブラウザは最初に Cookie を受け取ったパスのディレクトリにだけ Cookie を送る。
		// SPA がどのパスへのリクエストでもトークンを使えるよう、/ にする。
		CookiePath:   "/",
		CookieSecure: true,
		// フロントエンドと API は同じオリジンから配信するため、別サイトからのリクエストに Cookie を送らなくてよい。
		CookieSameSite: http.SameSiteStrictMode,
		// HttpOnly は付けない。SPA が Cookie のトークンを読んで X-CSRF-Token ヘッダーに入れるため。
	}))

	// /_/* は運用向けのエンドポイントに予約したパス。
	e.GET("/_/healthz", handleHealthz)

	return e
}

// healthStatus はヘルスチェックの応答の本文。api/health.tsp の HealthStatus に対応する。
type healthStatus struct {
	Status string `json:"status"`
}

// handleHealthz はサーバーが応答できることを返す。DB などの依存先は確かめない。
func handleHealthz(c *echo.Context) error {
	return c.JSON(http.StatusOK, healthStatus{Status: "ok"})
}

// logRequest は 1 つのリクエストのアクセスログを INFO で 1 件出す。
// 4xx や 5xx でも INFO にし、エラーの内容は含めない。5xx のエラーの詳細は handleError が出す。
// クエリには認可コードなどの秘密が入りうるため、クエリを除いたパスだけを出す。
// request_id、trace_id、span_id は、ロガーのハンドラーがリクエストの context から足す。
// 処理時間は単位をキーに含めた latency_ms に、ミリ秒の数値で出す。文字列にしないのは、ログの基盤で数値として集計できるようにするため。
func logRequest(c *echo.Context, v middleware.RequestLoggerValues) error {
	c.Logger().LogAttrs(c.Request().Context(), slog.LevelInfo, "リクエストを処理しました",
		slog.String("method", v.Method),
		slog.String("path", v.URIPath),
		slog.Int("status", v.Status),
		slog.Float64("latency_ms", float64(v.Latency)/float64(time.Millisecond)),
		slog.String("remote_ip", v.RemoteIP),
		slog.String("user_agent", v.UserAgent),
	)

	return nil
}

// skipCSRF は、ルーティングで 404 か 405 になったリクエストの CSRF の検査を飛ばす。
// Echo は Use のミドルウェアをルーティングのあとに動かすため、検査すると 404 や 405 の代わりに 400 や 403 を返してしまう。
// どのハンドラーにも届かないリクエストは状態を変えないので、ルーティングのエラーをそのまま返す。
func skipCSRF(c *echo.Context) bool {
	name := c.RouteInfo().Name

	return name == echo.NotFoundRouteName || name == echo.MethodNotAllowedRouteName
}

// handleError はハンドラーやルーターが返したエラーを、RFC 9457 の Problem Details（application/problem+json）で応答する。
// 本文は api/common.tsp の ProblemDetails に対応し、内部のエラーの文言は含めない。
// 応答は Echo の標準のハンドラーに任せる。標準のハンドラーはログを出さないため、5xx で応答するときだけエラーの詳細をログに残す。
func handleError(c *echo.Context, err error) {
	// 標準のハンドラーは、送信を始めた応答には何も書かない。ログもそれに合わせて残さない。
	if resp, _ := echo.UnwrapResponse(c.Response()); resp != nil && resp.Committed {
		return
	}

	// ステータスを持たないエラーは、標準のハンドラーが 500 で応答する。
	if status := echo.StatusCode(err); status == 0 || status >= http.StatusInternalServerError {
		// アクセスログと突き合わせられるよう、リクエストの context を渡し、request_id と trace_id を出す。
		slog.ErrorContext(c.Request().Context(), "リクエストを処理できませんでした",
			slog.Any("error", err),
		)
	}

	// false を渡し、内部のエラーの文言を応答の detail に含めない。
	echo.ProblemDetailsHTTPErrorHandler(false)(c, err)
}
