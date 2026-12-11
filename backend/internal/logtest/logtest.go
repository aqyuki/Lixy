// Package logtest は、ログの中身を確かめるテストで使う値と関数をまとめる。
package logtest

import (
	"bufio"
	"encoding/json"
	"io"
	"testing"

	"go.opentelemetry.io/otel/trace"
)

// TraceID と SpanID は、SpanContext が返すスパンの ID を 16 進数で表したもの。
const (
	TraceID = "0102030405060708090a0b0c0d0e0f10"
	SpanID  = "0102030405060708"
)

// SpanContext は、ID が TraceID と SpanID の、記録するスパンを返す。
func SpanContext() trace.SpanContext {
	return trace.NewSpanContext(trace.SpanContextConfig{
		TraceID: trace.TraceID{
			0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08,
			0x09, 0x0a, 0x0b, 0x0c, 0x0d, 0x0e, 0x0f, 0x10,
		},
		SpanID:     trace.SpanID{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08},
		TraceFlags: trace.FlagsSampled,
	})
}

// DecodeJSONLines は、JSON で 1 行ずつ書かれたログを読む。
func DecodeJSONLines(t *testing.T, r io.Reader) []map[string]any {
	t.Helper()

	var logs []map[string]any

	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		var log map[string]any
		if err := json.Unmarshal(scanner.Bytes(), &log); err != nil {
			t.Fatalf("ログを JSON として読めない: %v: %q", err, scanner.Text())
		}

		logs = append(logs, log)
	}

	if err := scanner.Err(); err != nil {
		t.Fatalf("ログを読めない: %v", err)
	}

	return logs
}
