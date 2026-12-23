package middleware_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"authdemo/internal/middleware"
	"authdemo/internal/utils/ctxutil"
)

func TestRequestLog(t *testing.T) {
	var buf bytes.Buffer
	base := slog.New(slog.NewJSONHandler(&buf, nil))

	var idInHandler string
	h := middleware.RequestLog(base)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		idInHandler = ctxutil.RequestID(r.Context())
		ctxutil.Logger(r.Context()).Info("inside handler")
		w.WriteHeader(http.StatusTeapot)
	}))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/x", nil))

	headerID := rec.Header().Get("X-Request-ID")
	if headerID == "" || headerID != idInHandler {
		t.Fatalf("request id: header %q, handler %q", headerID, idInHandler)
	}

	// Обе строки лога (из хэндлера и access log) несут один request_id, access log видит статус.
	dec := json.NewDecoder(&buf)
	for _, wantMsg := range []string{"inside handler", "access"} {
		var line map[string]any
		if err := dec.Decode(&line); err != nil {
			t.Fatal(err)
		}
		if line["msg"] != wantMsg || line["request_id"] != headerID {
			t.Fatalf("log line %v", line)
		}
		if wantMsg == "access" && line["status"] != float64(http.StatusTeapot) {
			t.Fatalf("access log status %v", line["status"])
		}
	}
}
