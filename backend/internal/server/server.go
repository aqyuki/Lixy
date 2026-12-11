// Package server は Lixy の HTTP サーバーのルーティングとエラーの応答を組み立てる。
package server

import (
	"log/slog"
	"net/http"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
)

// New はルート、エラーハンドラー、アクセスログを設定した Echo を返す。
// Echo 自身のログも slog の既定のロガーに出すため、logging.Setup のあとに呼ぶ。
func New() *echo.Echo {
	e := echo.NewWithConfig(echo.Config{
		Logger:           slog.Default(),
		HTTPErrorHandler: handleError,
	})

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
func logRequest(c *echo.Context, v middleware.RequestLoggerValues) error {
	c.Logger().LogAttrs(c.Request().Context(), slog.LevelInfo, "リクエストを処理しました",
		slog.String("method", v.Method),
		slog.String("path", v.URIPath),
		slog.Int("status", v.Status),
		slog.Duration("latency", v.Latency),
		slog.String("remote_ip", v.RemoteIP),
		slog.String("user_agent", v.UserAgent),
	)

	return nil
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
		slog.ErrorContext(c.Request().Context(), "リクエストを処理できませんでした", slog.Any("error", err))
	}

	// false を渡し、内部のエラーの文言を応答の detail に含めない。
	echo.ProblemDetailsHTTPErrorHandler(false)(c, err)
}
