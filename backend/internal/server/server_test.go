package server

import (
	"encoding/json"
	"mime"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealthz(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/_/healthz", nil)
	New().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	assertJSONContentType(t, rec)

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
		wantCode   string
	}{
		{
			name:       "定義したパスを定義していないメソッドで呼ぶと405を返す",
			method:     http.MethodPost,
			target:     "/_/healthz",
			wantStatus: http.StatusMethodNotAllowed,
			wantCode:   "method_not_allowed",
		},
		{
			name:       "定義していないパスを呼ぶと404を返す",
			method:     http.MethodGet,
			target:     "/_/missing",
			wantStatus: http.StatusNotFound,
			wantCode:   "not_found",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), tt.method, tt.target, nil)
			New().ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}

			assertJSONContentType(t, rec)

			// ApiError の code と message 以外のフィールドが混ざっていないことも確かめるため、map で読む。
			var got map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("本文を JSON として読めない: %v: %q", err, rec.Body.String())
			}

			if len(got) != 2 {
				t.Errorf("本文のフィールドが code と message の2つではない: %v", got)
			}

			if got["code"] != tt.wantCode {
				t.Errorf("code = %v, want %q", got["code"], tt.wantCode)
			}

			if msg, ok := got["message"].(string); !ok || msg == "" {
				t.Errorf("message が空でない文字列ではない: %v", got["message"])
			}
		})
	}
}

func assertJSONContentType(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()

	mediaType, _, err := mime.ParseMediaType(rec.Header().Get("Content-Type"))
	if err != nil {
		t.Fatalf("Content-Type を読めない: %v", err)
	}

	if mediaType != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", mediaType)
	}
}
