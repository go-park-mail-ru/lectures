// Package ctxutil — единственное место, где данные кладутся в context и достаются из него.
package ctxutil

import (
	"context"
	"log/slog"

	"authdemo/internal/models"
)

type (
	userKey      struct{}
	requestIDKey struct{}
	loggerKey    struct{}
)

func WithUser(ctx context.Context, u models.User) context.Context {
	return context.WithValue(ctx, userKey{}, u)
}

// User возвращает текущего пользователя. Кладёт его только middleware.Auth.
func User(ctx context.Context) (models.User, bool) {
	u, ok := ctx.Value(userKey{}).(models.User)
	return u, ok
}

func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, id)
}

func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

func WithLogger(ctx context.Context, l *slog.Logger) context.Context {
	return context.WithValue(ctx, loggerKey{}, l)
}

// Logger возвращает логгер запроса с request_id; вне запроса — slog.Default().
func Logger(ctx context.Context) *slog.Logger {
	if l, ok := ctx.Value(loggerKey{}).(*slog.Logger); ok {
		return l
	}
	return slog.Default()
}
