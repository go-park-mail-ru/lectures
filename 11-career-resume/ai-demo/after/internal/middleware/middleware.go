package middleware

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"authdemo/internal/auth"
	"authdemo/internal/utils/ctxutil"
	"authdemo/internal/utils/httpjson"
)

// RequestLog выдаёт request-id, кладёт логгер запроса в context и пишет access log.
// Должен быть самым внешним: все логи внутри запроса получают request_id.
func RequestLog(base *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id := newRequestID()
			logger := base.With("request_id", id)
			ctx := ctxutil.WithLogger(ctxutil.WithRequestID(r.Context(), id), logger)
			w.Header().Set("X-Request-ID", id)

			sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
			start := time.Now()
			next.ServeHTTP(sw, r.WithContext(ctx))
			logger.Info("access", "method", r.Method, "path", r.URL.Path,
				"status", sw.status, "duration_ms", time.Since(start).Milliseconds())
		})
	}
}

// Auth пропускает запрос, только если cookie сессии валидна, и кладёт пользователя в context.
func Auth(uc auth.Usecase, cookieName string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, err := r.Cookie(cookieName)
			if err != nil {
				httpjson.Error(w, r, http.StatusUnauthorized, "unauthorized")
				return
			}
			user, err := uc.UserBySession(r.Context(), c.Value)
			if errors.Is(err, auth.ErrNoSession) {
				httpjson.Error(w, r, http.StatusUnauthorized, "unauthorized")
				return
			}
			if err != nil {
				ctxutil.Logger(r.Context()).Error("auth", "err", err)
				httpjson.Error(w, r, http.StatusInternalServerError, "internal error")
				return
			}
			next.ServeHTTP(w, r.WithContext(ctxutil.WithUser(r.Context(), user)))
		})
	}
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (s *statusWriter) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func newRequestID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b) // crypto/rand.Read не возвращает ошибку на поддерживаемых ОС
	return hex.EncodeToString(b)
}
