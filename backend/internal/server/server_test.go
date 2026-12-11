package server

import (
	"bufio"
	"bytes"
	"encoding/json"
	"log/slog"
	"mime"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/aqyuki/Lixy/backend/internal/logging"
	"github.com/cockroachdb/errors"
	"github.com/labstack/echo/v5"
	"go.opentelemetry.io/otel/trace"
)

func TestHealthz(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/_/healthz", nil)
	New().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	assertMediaType(t, rec, "application/json")

	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("本文を JSON として読めない: %v: %q", err, rec.Body.String())
	}

	if len(got) != 1 || got["status"] != "ok" {
		t.Errorf("本文 = %v, want map[status:ok]", got)
	}
}

func TestTrailingSlashIsIgnored(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/_/healthz/", nil)
	New().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestRequestID(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		requestID string
	}{
		{
			name:      "リクエストにIDがなければ生成して返す",
			requestID: "",
		},
		{
			name:      "リクエストのIDをそのまま返す",
			requestID: "client-request-id",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rec := httptest.NewRecorder()

			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/_/healthz", nil)
			if tt.requestID != "" {
				req.Header.Set(echo.HeaderXRequestID, tt.requestID)
			}

			New().ServeHTTP(rec, req)

			got := rec.Header().Get(echo.HeaderXRequestID)
			if got == "" {
				t.Fatalf("%s が空", echo.HeaderXRequestID)
			}

			if tt.requestID != "" && got != tt.requestID {
				t.Errorf("%s = %q, want %q", echo.HeaderXRequestID, got, tt.requestID)
			}
		})
	}
}

func TestSecurityHeaders(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		secFetchSite string
		wantStatus   int
	}{
		{
			name:         "ハンドラーの応答に付ける",
			secFetchSite: "same-origin",
			wantStatus:   http.StatusNoContent,
		},
		{
			name:         "CSRFで拒否した応答にも付ける",
			secFetchSite: "cross-site",
			wantStatus:   http.StatusForbidden,
		},
	}

	wantHeaders := map[string]string{
		echo.HeaderXContentTypeOptions: "nosniff",
		echo.HeaderXFrameOptions:       "SAMEORIGIN",
		// 空文字は、ヘッダーを付けないことを表す。
		echo.HeaderXXSSProtection: "",
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			e := New()
			e.POST("/_/update", func(c *echo.Context) error {
				return c.NoContent(http.StatusNoContent)
			})

			rec := httptest.NewRecorder()

			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/_/update", nil)
			req.Header.Set(echo.HeaderSecFetchSite, tt.secFetchSite)

			e.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}

			for key, want := range wantHeaders {
				if got := rec.Header().Get(key); got != want {
					t.Errorf("%s = %q, want %q", key, got, want)
				}
			}
		})
	}
}

func TestPanicHidesDetail(t *testing.T) {
	t.Parallel()

	const panicMessage = "unexpected nil pointer"

	e := New()
	e.GET("/_/panic", func(*echo.Context) error {
		panic(panicMessage)
	})

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/_/panic", nil)
	e.ServeHTTP(rec, req)

	assertProblemDetails(t, rec, http.StatusInternalServerError)

	if strings.Contains(rec.Body.String(), panicMessage) {
		t.Errorf("本文にパニックの値が含まれる: %q", rec.Body.String())
	}
}

func TestCSRF(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		secFetchSite string
		wantStatus   int
	}{
		{
			name:         "別サイトからのPOSTは403を返す",
			secFetchSite: "cross-site",
			wantStatus:   http.StatusForbidden,
		},
		{
			name:         "同じオリジンからのPOSTはハンドラーに届く",
			secFetchSite: "same-origin",
			wantStatus:   http.StatusNoContent,
		},
		{
			name:         "Sec-Fetch-SiteもトークンもないPOSTは400を返す",
			secFetchSite: "",
			wantStatus:   http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			e := New()
			e.POST("/_/update", func(c *echo.Context) error {
				return c.NoContent(http.StatusNoContent)
			})

			rec := httptest.NewRecorder()

			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/_/update", nil)
			if tt.secFetchSite != "" {
				req.Header.Set(echo.HeaderSecFetchSite, tt.secFetchSite)
			}

			e.ServeHTTP(rec, req)

			if tt.wantStatus < http.StatusBadRequest {
				if rec.Code != tt.wantStatus {
					t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
				}

				return
			}

			assertProblemDetails(t, rec, tt.wantStatus)
		})
	}
}

func TestCSRFCookie(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/_/healthz", nil)
	New().ServeHTTP(rec, req)

	var cookie *http.Cookie

	cookies := rec.Result().Cookies()
	for _, c := range cookies {
		if c.Name == "_csrf" {
			cookie = c
		}
	}

	if cookie == nil {
		t.Fatalf("_csrf の Cookie がない: %v", cookies)
	}

	if cookie.Path != "/" {
		t.Errorf("Path = %q, want /", cookie.Path)
	}

	if !cookie.Secure {
		t.Error("Secure が付いていない")
	}

	if cookie.SameSite != http.SameSiteStrictMode {
		t.Errorf("SameSite = %v, want %v", cookie.SameSite, http.SameSiteStrictMode)
	}

	// SPA がトークンを読んで X-CSRF-Token ヘッダーに入れるため、HttpOnly は付けない。
	if cookie.HttpOnly {
		t.Error("HttpOnly が付いている")
	}
}

func TestErrorResponse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		method     string
		target     string
		wantStatus int
		wantAllow  string
	}{
		{
			name:       "定義したパスを定義していないメソッドで呼ぶと405を返す",
			method:     http.MethodPost,
			target:     "/_/healthz",
			wantStatus: http.StatusMethodNotAllowed,
			wantAllow:  "OPTIONS, GET",
		},
		{
			name:       "定義していないパスを呼ぶと404を返す",
			method:     http.MethodGet,
			target:     "/_/missing",
			wantStatus: http.StatusNotFound,
			wantAllow:  "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), tt.method, tt.target, nil)
			New().ServeHTTP(rec, req)

			assertProblemDetails(t, rec, tt.wantStatus)

			if got := rec.Header().Get("Allow"); got != tt.wantAllow {
				t.Errorf("Allow = %q, want %q", got, tt.wantAllow)
			}
		})
	}
}

func TestInternalServerErrorHidesDetail(t *testing.T) {
	t.Parallel()

	const internalMessage = "database connection refused"

	e := New()
	e.GET("/_/fail", func(*echo.Context) error {
		return errors.New(internalMessage)
	})

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/_/fail", nil)
	e.ServeHTTP(rec, req)

	assertProblemDetails(t, rec, http.StatusInternalServerError)

	if strings.Contains(rec.Body.String(), internalMessage) {
		t.Errorf("本文に内部のエラーの文言が含まれる: %q", rec.Body.String())
	}
}

func TestAccessLog(t *testing.T) {
	t.Parallel()

	const (
		accessLogMessage = "リクエストを処理しました"
		userAgent        = "lixy-test"
		traceID          = "0102030405060708090a0b0c0d0e0f10"
	)

	// リクエストの context に入れる、呼び出し元のスパン。
	// OpenTelemetry のミドルウェアは、これを親にしてリクエストのスパンを作る。
	parent := trace.NewSpanContext(trace.SpanContextConfig{
		TraceID: trace.TraceID{
			0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08,
			0x09, 0x0a, 0x0b, 0x0c, 0x0d, 0x0e, 0x0f, 0x10,
		},
		SpanID:     trace.SpanID{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08},
		TraceFlags: trace.FlagsSampled,
	})

	tests := []struct {
		name       string
		path       string
		query      string
		wantStatus int
	}{
		{
			name:       "クエリを除いたパスを出す",
			path:       "/_/healthz",
			query:      "?code=secret",
			wantStatus: http.StatusOK,
		},
		{
			name:       "定義していないパスもINFOで出す",
			path:       "/_/missing",
			query:      "",
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "ハンドラーがエラーを返してもINFOで出す",
			path:       "/_/fail",
			query:      "",
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// テストは並行に動くため、slog の既定のロガーは書き換えずに Echo のロガーだけを差し替える。
			var buf bytes.Buffer

			e := New()
			e.Logger = slog.New(logging.NewJSONHandler(&buf, slog.LevelInfo))
			e.GET("/_/fail", func(*echo.Context) error {
				return errors.New("database connection refused")
			})

			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(
				trace.ContextWithSpanContext(t.Context(), parent),
				http.MethodGet,
				tt.path+tt.query,
				nil,
			)
			req.Header.Set("User-Agent", userAgent)
			e.ServeHTTP(rec, req)

			if strings.Contains(buf.String(), "secret") {
				t.Errorf("ログにクエリの値が含まれる: %q", buf.String())
			}

			records := findLogRecords(t, &buf, accessLogMessage)
			if len(records) != 1 {
				t.Fatalf("アクセスログ = %d 件, want 1 件: %q", len(records), buf.String())
			}

			got := records[0]
			want := map[string]any{
				slog.LevelKey: slog.LevelInfo.String(),
				"method":      http.MethodGet,
				"path":        tt.path,
				"status":      float64(tt.wantStatus),
				"remote_ip":   "192.0.2.1",
				"user_agent":  userAgent,
				// エラーのログと突き合わせられるよう、応答で返した ID と同じ値を出す。
				"request_id": rec.Header().Get(echo.HeaderXRequestID),
				// トレースと突き合わせられるよう、リクエストのスパンのトレースの ID を出す。
				"trace_id": traceID,
			}

			for key, wantValue := range want {
				if got[key] != wantValue {
					t.Errorf("%s = %v, want %v", key, got[key], wantValue)
				}
			}

			if _, ok := got["latency_ms"].(float64); !ok {
				t.Errorf("latency_ms が数値ではない: %v", got["latency_ms"])
			}

			if spanID, _ := got["span_id"].(string); spanID == "" {
				t.Errorf("span_id が空でない文字列ではない: %v", got["span_id"])
			}
		})
	}
}

// findLogRecords は JSON で 1 行ずつ書かれたログから、msg が message のレコードを返す。
func findLogRecords(t *testing.T, buf *bytes.Buffer, message string) []map[string]any {
	t.Helper()

	var records []map[string]any

	scanner := bufio.NewScanner(buf)
	for scanner.Scan() {
		var record map[string]any
		if err := json.Unmarshal(scanner.Bytes(), &record); err != nil {
			t.Fatalf("ログを JSON として読めない: %v: %q", err, scanner.Text())
		}

		if record[slog.MessageKey] == message {
			records = append(records, record)
		}
	}

	if err := scanner.Err(); err != nil {
		t.Fatalf("ログを読めない: %v", err)
	}

	return records
}

// assertProblemDetails は応答が wantStatus の RFC 9457 の Problem Details であることを確かめる。
// title の文言は Echo が決めるため、空でない文字列であることだけを確かめる。
func assertProblemDetails(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int) {
	t.Helper()

	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d", rec.Code, wantStatus)
	}

	assertMediaType(t, rec, "application/problem+json")

	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("本文を JSON として読めない: %v: %q", err, rec.Body.String())
	}

	if got["type"] != "about:blank" {
		t.Errorf("type = %v, want about:blank", got["type"])
	}

	if got["status"] != float64(wantStatus) {
		t.Errorf("status = %v, want %d", got["status"], wantStatus)
	}

	if title, ok := got["title"].(string); !ok || title == "" {
		t.Errorf("title が空でない文字列ではない: %v", got["title"])
	}
}

func assertMediaType(t *testing.T, rec *httptest.ResponseRecorder, want string) {
	t.Helper()

	mediaType, _, err := mime.ParseMediaType(rec.Header().Get("Content-Type"))
	if err != nil {
		t.Fatalf("Content-Type を読めない: %v", err)
	}

	if mediaType != want {
		t.Errorf("Content-Type = %q, want %s", mediaType, want)
	}
}
