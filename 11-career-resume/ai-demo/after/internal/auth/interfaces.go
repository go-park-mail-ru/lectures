package auth

import (
	"context"
	"errors"

	"authdemo/internal/models"
)

//go:generate go tool mockgen -source=interfaces.go -destination=mocks/mocks.go -package=mocks

// Usecase — сценарии регистрации и входа. Вызывается из delivery/http.
type Usecase interface {
	SignUp(ctx context.Context, login, password string) (models.User, models.Session, error)
	LogIn(ctx context.Context, login, password string) (models.User, models.Session, error)
	LogOut(ctx context.Context, sessionID string) error
	UserBySession(ctx context.Context, sessionID string) (models.User, error)
}

// Repo — хранилище пользователей и сессий. Реализация: repo/postgres.
type Repo interface {
	CreateUser(ctx context.Context, login string, passwordHash []byte) (models.User, error)
	UserByLogin(ctx context.Context, login string) (models.User, error)
	UserByID(ctx context.Context, id int64) (models.User, error)

	CreateSession(ctx context.Context, s models.Session) error
	SessionByID(ctx context.Context, id string) (models.Session, error)
	DeleteSession(ctx context.Context, id string) error
}

// Доменные ошибки. delivery/http переводит их в HTTP-статусы.
var (
	ErrInvalidLogin       = errors.New("login must be 3-32 chars: latin letters, digits, underscore")
	ErrInvalidPassword    = errors.New("password must be 8-72 bytes")
	ErrLoginTaken         = errors.New("login already taken")
	ErrInvalidCredentials = errors.New("invalid login or password")
	ErrNoSession          = errors.New("session not found or expired")

	// ErrNotFound возвращает Repo, когда строки нет.
	ErrNotFound = errors.New("not found")
)
