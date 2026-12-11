// Package main は Lixy のサーバーを起動する。
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/aqyuki/Lixy/backend/internal/config"
	"github.com/aqyuki/Lixy/backend/internal/logging"
	"github.com/aqyuki/Lixy/backend/internal/server"
	"github.com/aqyuki/Lixy/backend/internal/telemetry"
	"github.com/cockroachdb/errors"
	"github.com/labstack/echo/v5"
)

const (
	// gracefulTimeout は停止のシグナルを受けてから、処理中のリクエストが終わるのを待つ時間。
	gracefulTimeout = 10 * time.Second
	// telemetryShutdownTimeout は終了する前に、送り切れていない OpenTelemetry のデータを送るのを待つ時間。
	telemetryShutdownTimeout = 5 * time.Second
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		os.Exit(1)
	}

	shutdownTelemetry, err := telemetry.Setup(context.Background(), cfg.OTel)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		os.Exit(1)
	}

	logging.Setup(cfg.Log.Level)

	runErr := run(cfg)
	if runErr != nil {
		slog.Error("サーバーが異常終了しました", slog.Any("error", runErr))
	}

	// 異常終了のログも送れるよう、ログを出し終えてから止める。
	stopTelemetry(shutdownTelemetry)

	if runErr != nil {
		os.Exit(1)
	}
}

// run は SIGINT か SIGTERM を受け取るまでサーバーを動かし、受け取ったら処理中のリクエストを待ってから止める。
func run(cfg *config.Config) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	sc := echo.StartConfig{
		Address:         cfg.Server.Addr(),
		HideBanner:      true,
		HidePort:        true,
		GracefulTimeout: gracefulTimeout,
		ListenerAddrFunc: func(addr net.Addr) {
			slog.InfoContext(ctx, "サーバーを起動しました", slog.String("addr", addr.String()))
		},
	}

	// 停止のシグナルによる正常な停止では、Start は nil を返す。
	if err := sc.Start(ctx, server.New()); err != nil {
		return errors.Wrap(err, "サーバーを動かせませんでした")
	}

	slog.InfoContext(ctx, "サーバーを停止しました")

	return nil
}

// stopTelemetry は送り切れていない OpenTelemetry のデータを送ってから、送信を止める。
func stopTelemetry(shutdown func(context.Context) error) {
	ctx, cancel := context.WithTimeout(context.Background(), telemetryShutdownTimeout)
	defer cancel()

	if err := shutdown(ctx); err != nil {
		slog.ErrorContext(ctx, "OpenTelemetry のデータを送り切れませんでした", slog.Any("error", err))
	}
}
