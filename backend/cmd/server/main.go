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
	"github.com/cockroachdb/errors"
	"github.com/labstack/echo/v5"
)

// gracefulTimeout は停止のシグナルを受けてから、処理中のリクエストが終わるのを待つ時間。
const gracefulTimeout = 10 * time.Second

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		os.Exit(1)
	}

	logging.Setup(cfg.Log.Level)

	if err := run(cfg); err != nil {
		slog.Error("サーバーが異常終了しました", slog.Any("error", err))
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
