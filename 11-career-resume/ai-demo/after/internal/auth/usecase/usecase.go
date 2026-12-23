package usecase

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"time"

	"golang.org/x/crypto/bcrypt"

	"authdemo/internal/auth"
	"authdemo/internal/models"
)

const SessionTTL = 24 * time.Hour

var loginRe = regexp.MustCompile(`^[a-zA-Z0-9_]{3,32}$`)

// dummyHash сравниваем, когда пользователя нет: ответ по времени не выдаёт,
// существует ли логин.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("dummy-password"), bcrypt.DefaultCost)

type Usecase struct {
	repo auth.Repo
	now  func() time.Time
}

func New(repo auth.Repo) *Usecase {
	return &Usecase{repo: repo, now: time.Now}
}

func validate(login, password string) error {
	if !loginRe.MatchString(login) {
		return auth.ErrInvalidLogin
	}
	// bcrypt учитывает только первые 72 байта: длиннее — отказ, а не тихая обрезка.
	if len(password) < 8 || len(password) > 72 {
		return auth.ErrInvalidPassword
	}
	return nil
}

func (u *Usecase) SignUp(ctx context.Context, login, password string) (models.User, models.Session, error) {
	if err := validate(login, password); err != nil {
		return models.User{}, models.Session{}, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return models.User{}, models.Session{}, fmt.Errorf("hash password: %w", err)
	}
	user, err := u.repo.CreateUser(ctx, login, hash)
	if err != nil {
		return models.User{}, models.Session{}, err // ErrLoginTaken пробрасываем как есть
	}
	sess, err := u.newSession(ctx, user.ID)
	if err != nil {
		return models.User{}, models.Session{}, err
	}
	return user, sess, nil
}

func (u *Usecase) LogIn(ctx context.Context, login, password string) (models.User, models.Session, error) {
	user, err := u.repo.UserByLogin(ctx, login)
	if errors.Is(err, auth.ErrNotFound) {
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
		return models.User{}, models.Session{}, auth.ErrInvalidCredentials
	}
	if err != nil {
		return models.User{}, models.Session{}, fmt.Errorf("user by login: %w", err)
	}
	if bcrypt.CompareHashAndPassword(user.PasswordHash, []byte(password)) != nil {
		return models.User{}, models.Session{}, auth.ErrInvalidCredentials
	}
	sess, err := u.newSession(ctx, user.ID)
	if err != nil {
		return models.User{}, models.Session{}, err
	}
	return user, sess, nil
}

func (u *Usecase) LogOut(ctx context.Context, sessionID string) error {
	if err := u.repo.DeleteSession(ctx, sessionID); err != nil && !errors.Is(err, auth.ErrNotFound) {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

func (u *Usecase) UserBySession(ctx context.Context, sessionID string) (models.User, error) {
	sess, err := u.repo.SessionByID(ctx, sessionID)
	if errors.Is(err, auth.ErrNotFound) {
		return models.User{}, auth.ErrNoSession
	}
	if err != nil {
		return models.User{}, fmt.Errorf("session by id: %w", err)
	}
	if !u.now().Before(sess.ExpiresAt) {
		return models.User{}, auth.ErrNoSession
	}
	user, err := u.repo.UserByID(ctx, sess.UserID)
	if errors.Is(err, auth.ErrNotFound) {
		return models.User{}, auth.ErrNoSession
	}
	if err != nil {
		return models.User{}, fmt.Errorf("user by id: %w", err)
	}
	return user, nil
}

func (u *Usecase) newSession(ctx context.Context, userID int64) (models.Session, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return models.Session{}, fmt.Errorf("session id: %w", err)
	}
	sess := models.Session{
		ID:        hex.EncodeToString(buf),
		UserID:    userID,
		ExpiresAt: u.now().Add(SessionTTL),
	}
	if err := u.repo.CreateSession(ctx, sess); err != nil {
		return models.Session{}, fmt.Errorf("create session: %w", err)
	}
	return sess, nil
}
