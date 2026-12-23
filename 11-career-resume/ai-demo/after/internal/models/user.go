package models

import "time"

// User — пользователь сервиса. PasswordHash никогда не уходит в HTTP-ответ.
type User struct {
	ID           int64
	Login        string
	PasswordHash []byte
	CreatedAt    time.Time
}

// Session — сессия пользователя, хранится в PostgreSQL.
type Session struct {
	ID        string
	UserID    int64
	ExpiresAt time.Time
}
