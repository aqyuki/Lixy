// Package main は Lixy のサーバーを起動する。
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/aqyuki/Lixy/backend/internal/config"
	"github.com/aqyuki/Lixy/backend/internal/logging"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		os.Exit(1)
	}

	logging.Setup(cfg.Log.Level)

	ctx := context.Background()
	slog.InfoContext(ctx, "server started.", slog.String("addr", cfg.Server.Addr()))
}
