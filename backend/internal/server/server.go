// Package server は Lixy の HTTP サーバーのルーティングとエラーの応答を組み立てる。
package server

import (
	"log/slog"
	"net/http"

	"github.com/cockroachdb/errors"
	"github.com/labstack/echo/v5"
)

// New はルートとエラーハンドラーを設定した Echo を返す。
// Echo 自身のログも slog の既定のロガーに出すため、logging.Setup のあとに呼ぶ。
func New() *echo.Echo {
	e := echo.NewWithConfig(echo.Config{
		Logger:           slog.Default(),
		HTTPErrorHandler: handleError,
	})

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
	err := c.JSON(http.StatusOK, healthStatus{Status: "ok"})

	return errors.Wrap(err, "ヘルスチェックの応答を書き込めませんでした")
}

// apiError はエラーの応答の本文。api/common.tsp の ApiError に対応する。
type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// errorCodes は応答のステータスコードと ApiError の code の対応。
// ここに無いステータスは 500 の internal_error として応答する。
var errorCodes = map[int]string{
	http.StatusNotFound:            "not_found",
	http.StatusMethodNotAllowed:    "method_not_allowed",
	http.StatusInternalServerError: "internal_error",
}

// handleError はハンドラーやルーターが返したエラーを ApiError の形で応答する。
// err が echo.HTTPStatusCoder を実装していれば、そのステータスを使う。
// 500 で応答するときは、エラーの詳細を応答に含めずログに残す。
func handleError(c *echo.Context, err error) {
	if resp, _ := echo.UnwrapResponse(c.Response()); resp != nil && resp.Committed {
		return
	}

	status := echo.StatusCode(err)

	code, ok := errorCodes[status]
	if !ok {
		status = http.StatusInternalServerError
		code = errorCodes[status]
	}

	ctx := c.Request().Context()
	if status == http.StatusInternalServerError {
		slog.ErrorContext(ctx, "リクエストを処理できませんでした", slog.Any("error", err))
	}

	body := apiError{Code: code, Message: http.StatusText(status)}
	if writeErr := c.JSON(status, body); writeErr != nil {
		slog.ErrorContext(ctx, "エラーの応答を書き込めませんでした", slog.Any("error", writeErr))
	}
}
