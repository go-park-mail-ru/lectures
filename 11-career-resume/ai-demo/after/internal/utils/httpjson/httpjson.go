// Package httpjson — разбор и отправка JSON. Хэндлеры не вызывают json.* напрямую.
package httpjson

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"authdemo/internal/utils/ctxutil"
)

const maxBody = 1 << 20 // 1 MiB

// Decode читает ровно один JSON-объект без лишних полей.
// При ошибке сам отвечает 400 и возвращает false.
func Decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		Error(w, r, http.StatusBadRequest, "invalid json")
		return false
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		Error(w, r, http.StatusBadRequest, "invalid json")
		return false
	}
	return true
}

func Write(w http.ResponseWriter, r *http.Request, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if v == nil {
		return
	}
	if err := json.NewEncoder(w).Encode(v); err != nil {
		ctxutil.Logger(r.Context()).Warn("write response", "err", err)
	}
}

type errorResponse struct {
	Error string `json:"error"`
}

// Error отдаёт клиенту безопасный текст. Внутренние ошибки (pgx, bcrypt) сюда не передавать.
func Error(w http.ResponseWriter, r *http.Request, status int, msg string) {
	Write(w, r, status, errorResponse{Error: msg})
}
