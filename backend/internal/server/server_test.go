package server

import (
	"encoding/json"
	"mime"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cockroachdb/errors"
	"github.com/labstack/echo/v5"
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
