package logging

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"testing"
)

func TestNewHandler(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		level     slog.Level
		logLevel  slog.Level
		wantWrite bool
	}{
		{
			name:      "設定と同じレベルのログは書く",
			level:     slog.LevelInfo,
			logLevel:  slog.LevelInfo,
			wantWrite: true,
		},
		{
			name:      "設定より高いレベルのログは書く",
			level:     slog.LevelInfo,
			logLevel:  slog.LevelError,
			wantWrite: true,
		},
		{
			name:      "設定より低いレベルのログは書かない",
			level:     slog.LevelInfo,
			logLevel:  slog.LevelDebug,
			wantWrite: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var buf bytes.Buffer

			logger := slog.New(newHandler(&buf, tt.level))
			logger.Log(t.Context(), tt.logLevel, "テスト")

			if !tt.wantWrite {
				if buf.Len() != 0 {
					t.Fatalf("何も書かれないことを期待したが書かれた: %q", buf.String())
				}

				return
			}

			var got map[string]any
			if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
				t.Fatalf("JSON として読めない: %v: %q", err, buf.String())
			}

			if got[slog.LevelKey] != tt.logLevel.String() {
				t.Errorf("level = %v, want %q", got[slog.LevelKey], tt.logLevel.String())
			}

			if got[slog.MessageKey] != "テスト" {
				t.Errorf("msg = %v, want %q", got[slog.MessageKey], "テスト")
			}
		})
	}
}
