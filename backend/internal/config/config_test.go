package config

import (
	"log/slog"
	"net/url"
	"reflect"
	"testing"

	"github.com/caarlos0/env/v11"
)

const (
	envServerHost   = envPrefix + "SERVER_HOST"
	envServerPort   = envPrefix + "SERVER_PORT"
	envLogLevel     = envPrefix + "LOG_LEVEL"
	envOTelEndpoint = envPrefix + "OTEL_ENDPOINT"
)

func TestLoad(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		environ map[string]string
		want    Config
		wantErr bool
	}{
		{
			name:    "環境変数が無いときは既定値を使う",
			environ: map[string]string{},
			want: Config{
				Server: ServerConfig{Host: "", Port: 8080},
				Log:    LogConfig{Level: slog.LevelInfo},
			},
		},
		{
			name: "環境変数の値を読み込む",
			environ: map[string]string{
				envServerHost: "127.0.0.1",
				envServerPort: "3000",
			},
			want: Config{
				Server: ServerConfig{Host: "127.0.0.1", Port: 3000},
				Log:    LogConfig{Level: slog.LevelInfo},
			},
		},
		{
			name:    "ポート番号が数値でないときはエラーを返す",
			environ: map[string]string{envServerPort: "http"},
			wantErr: true,
		},
		{
			name:    "ポート番号が0のときはエラーを返す",
			environ: map[string]string{envServerPort: "0"},
			wantErr: true,
		},
		{
			name:    "ポート番号が65535を超えるときはエラーを返す",
			environ: map[string]string{envServerPort: "65536"},
			wantErr: true,
		},
		{
			name:    "接頭辞の無い環境変数は読まない",
			environ: map[string]string{"SERVER_PORT": "3000"},
			want: Config{
				Server: ServerConfig{Host: "", Port: 8080},
				Log:    LogConfig{Level: slog.LevelInfo},
			},
		},
		{
			name:    "ログレベルを小文字で指定できる",
			environ: map[string]string{envLogLevel: "debug"},
			want: Config{
				Server: ServerConfig{Host: "", Port: 8080},
				Log:    LogConfig{Level: slog.LevelDebug},
			},
		},
		{
			name:    "ログレベルを大文字で指定できる",
			environ: map[string]string{envLogLevel: "WARN"},
			want: Config{
				Server: ServerConfig{Host: "", Port: 8080},
				Log:    LogConfig{Level: slog.LevelWarn},
			},
		},
		{
			name:    "ログレベルにerrorを指定できる",
			environ: map[string]string{envLogLevel: "error"},
			want: Config{
				Server: ServerConfig{Host: "", Port: 8080},
				Log:    LogConfig{Level: slog.LevelError},
			},
		},
		{
			name:    "ログレベルにオフセットを付けたときはエラーを返す",
			environ: map[string]string{envLogLevel: "INFO+2"},
			wantErr: true,
		},
		{
			name:    "未知のログレベルのときはエラーを返す",
			environ: map[string]string{envLogLevel: "verbose"},
			wantErr: true,
		},
		{
			name:    "OTLPの送り先にhttpのURLを指定できる",
			environ: map[string]string{envOTelEndpoint: "http://localhost:4318"},
			want: Config{
				Server: ServerConfig{Host: "", Port: 8080},
				Log:    LogConfig{Level: slog.LevelInfo},
				OTel: OTelConfig{
					Endpoint: &url.URL{Scheme: "http", Host: "localhost:4318"},
				},
			},
		},
		{
			name:    "OTLPの送り先にパスを含むhttpsのURLを指定できる",
			environ: map[string]string{envOTelEndpoint: "https://otel.example.com/otlp"},
			want: Config{
				Server: ServerConfig{Host: "", Port: 8080},
				Log:    LogConfig{Level: slog.LevelInfo},
				OTel: OTelConfig{
					Endpoint: &url.URL{Scheme: "https", Host: "otel.example.com", Path: "/otlp"},
				},
			},
		},
		{
			name:    "OTLPの送り先が空のときは送らない",
			environ: map[string]string{envOTelEndpoint: ""},
			want: Config{
				Server: ServerConfig{Host: "", Port: 8080},
				Log:    LogConfig{Level: slog.LevelInfo},
				OTel:   OTelConfig{Endpoint: nil},
			},
		},
		{
			name:    "OTLPの送り先にスキームが無いときはエラーを返す",
			environ: map[string]string{envOTelEndpoint: "localhost:4318"},
			wantErr: true,
		},
		{
			name:    "OTLPの送り先のスキームがhttpでもhttpsでもないときはエラーを返す",
			environ: map[string]string{envOTelEndpoint: "grpc://localhost:4317"},
			wantErr: true,
		},
		{
			name:    "OTLPの送り先にホストが無いときはエラーを返す",
			environ: map[string]string{envOTelEndpoint: "http:///v1"},
			wantErr: true,
		},
		{
			name:    "OTLPの送り先がURLとして読めないときはエラーを返す",
			environ: map[string]string{envOTelEndpoint: "http://[::1"},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := load(env.Options{Environment: tt.environ})
			if tt.wantErr {
				if err == nil {
					t.Fatalf("エラーを期待したが nil だった: got = %+v", got)
				}

				return
			}

			if err != nil {
				t.Fatalf("予期しないエラー: %v", err)
			}

			if !reflect.DeepEqual(*got, tt.want) {
				t.Errorf("got = %+v, want = %+v", *got, tt.want)
			}
		})
	}
}

func TestServerConfig_Addr(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		cfg  ServerConfig
		want string
	}{
		{name: "ホストが空", cfg: ServerConfig{Host: "", Port: 8080}, want: ":8080"},
		{name: "IPv4", cfg: ServerConfig{Host: "192.0.2.1", Port: 3000}, want: "192.0.2.1:3000"},
		{name: "IPv6", cfg: ServerConfig{Host: "::1", Port: 3000}, want: "[::1]:3000"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tt.cfg.Addr(); got != tt.want {
				t.Errorf("Addr() = %q, want %q", got, tt.want)
			}
		})
	}
}
