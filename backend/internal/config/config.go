// Package config は環境変数からアプリケーションの設定を読み込む。
package config

import (
	"log/slog"
	"net"
	"net/url"
	"strconv"

	"github.com/caarlos0/env/v11"
	"github.com/cockroachdb/errors"
)

// envPrefix は Lixy が読む環境変数に共通で付ける接頭辞。
const envPrefix = "LIXY_"

// Config はアプリケーション全体の設定を表す。
type Config struct {
	Server ServerConfig `envPrefix:"SERVER_"`
	Log    LogConfig    `envPrefix:"LOG_"`
	OTel   OTelConfig   `envPrefix:"OTEL_"`
}

// ServerConfig は HTTP サーバーの設定を表す。
type ServerConfig struct {
	// Host はサーバーが待ち受けるホスト。空の場合はすべてのインターフェースで待ち受ける。
	Host string `env:"HOST"`
	// Port はサーバーが待ち受けるポート番号。
	Port int `env:"PORT" envDefault:"8080"`
}

// Addr は net.Listen などに渡せる "host:port" 形式のアドレスを返す。
func (c ServerConfig) Addr() string {
	return net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

// LogConfig はログ出力の設定を表す。
type LogConfig struct {
	// Level は出力するログの最低レベル。debug、info、warn、error のいずれかを大文字小文字を問わず指定する。
	Level slog.Level `env:"LEVEL" envDefault:"info"`
}

// OTelConfig は OpenTelemetry のデータの送り先の設定を表す。
type OTelConfig struct {
	// Endpoint は OTLP/HTTP で受け取るサーバーのベース URL。例えば http://localhost:4318 を指定する。
	// nil の場合は何も送らない。
	Endpoint *url.URL `env:"ENDPOINT"`
}

// Load は環境変数から設定を読み込み、検証した結果を返す。
func Load() (*Config, error) {
	return load(env.Options{})
}

// load は opts に従って設定を読み込む。テストで環境変数を差し替えるために Load から分けている。
func load(opts env.Options) (*Config, error) {
	opts.Prefix = envPrefix

	var cfg Config
	if err := env.ParseWithOptions(&cfg, opts); err != nil {
		return nil, errors.Wrap(err, "環境変数から設定を読み込めませんでした")
	}

	if err := cfg.validate(); err != nil {
		return nil, errors.Wrap(err, "設定が不正です")
	}

	return &cfg, nil
}

func (c Config) validate() error {
	if err := c.Server.validate(); err != nil {
		return err
	}

	if err := c.Log.validate(); err != nil {
		return err
	}

	return c.OTel.validate()
}

func (c ServerConfig) validate() error {
	const minPort, maxPort = 1, 65535
	if c.Port < minPort || c.Port > maxPort {
		return errors.Errorf(
			"%sSERVER_PORT は %d から %d の範囲で指定してください: %d",
			envPrefix, minPort, maxPort, c.Port,
		)
	}

	return nil
}

// validate は slog が定める 4 つのレベル以外を拒否する。
// slog.Level.UnmarshalText は "INFO+2" のようなオフセット付きの値も受け付けるため、ここで弾く。
func (c LogConfig) validate() error {
	switch c.Level {
	case slog.LevelDebug, slog.LevelInfo, slog.LevelWarn, slog.LevelError:
		return nil
	default:
		return errors.Errorf(
			"%sLOG_LEVEL は debug、info、warn、error のいずれかを指定してください: %s",
			envPrefix, c.Level,
		)
	}
}

// validate は、ホストを持つ http か https の URL だけを受け付ける。
// url.Parse は "localhost:4318" のようなスキームの無い値も受け付けるため、ここで弾く。
func (c OTelConfig) validate() error {
	if c.Endpoint == nil {
		return nil
	}

	if (c.Endpoint.Scheme != "http" && c.Endpoint.Scheme != "https") || c.Endpoint.Host == "" {
		return errors.Errorf(
			"%sOTEL_ENDPOINT は http か https の URL で指定してください: %s",
			envPrefix, c.Endpoint,
		)
	}

	return nil
}
