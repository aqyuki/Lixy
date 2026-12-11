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
// ミドルウェアの順と設定の理由は backend/docs/ARCHITECTURE.md の「ミドルウェア」に書く。
func New() *echo.Echo {
	e := echo.NewWithConfig(echo.Config{
		Logger:           slog.Default(),
		HTTPErrorHandler: handleError,
	})

	e.Pre(middleware.RemoveTrailingSlash())

	e.Use(echootel.NewMiddlewareWithConfig(echootel.Config{}))
	e.Use(middleware.RequestIDWithConfig(middleware.RequestIDConfig{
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
	e.Use(middleware.Recover())
	e.Use(middleware.SecureWithConfig(middleware.SecureConfig{
		ContentTypeNosniff: "nosniff",
		XFrameOptions:      "SAMEORIGIN",
	}))
	e.Use(middleware.CSRFWithConfig(middleware.CSRFConfig{
		Skipper:        skipCSRF,
		CookiePath:     "/",
		CookieSecure:   true,
		CookieSameSite: http.SameSiteStrictMode,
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
// 出す属性とその理由は backend/docs/ARCHITECTURE.md の「アクセスログ」に書く。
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
		slog.ErrorContext(c.Request().Context(), "リクエストを処理できませんでした",
			slog.Any("error", err),
		)
	}

	echo.ProblemDetailsHTTPErrorHandler(false)(c, err)
}
