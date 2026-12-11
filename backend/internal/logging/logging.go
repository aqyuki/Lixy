// Package logging はアプリケーション全体で使う log/slog のロガーを初期化する。
package logging

import (
	"io"
	"log/slog"
	"os"
)

// Setup は level 以上のログを JSON で標準出力に書くロガーを slog の既定のロガーに設定する。
func Setup(level slog.Level) {
	slog.SetDefault(slog.New(newHandler(os.Stdout, level)))
}

// newHandler は level 以上のログを JSON で w に書くハンドラーを返す。
// ハンドラーを組み立てるのはここだけにする。context.Context からリクエスト ID などを読むハンドラーを足すときは、ここで包む。
func newHandler(w io.Writer, level slog.Level) slog.Handler {
	return slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level})
}
