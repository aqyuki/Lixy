// Package main は Lixy のサーバーを起動する。
package main

import (
	"fmt"
	"os"

	"github.com/aqyuki/Lixy/backend/internal/config"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Hello, World! (listen: %s)\n", cfg.Server.Addr())
}
