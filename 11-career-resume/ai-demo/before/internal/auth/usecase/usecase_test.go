package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.uber.org/mock/gomock"
	"golang.org/x/crypto/bcrypt"

	"authdemo/internal/auth"
	"authdemo/internal/auth/mocks"
	"authdemo/internal/models"
)

var errDB = errors.New("db is down")

func newUC(t *testing.T) (*Usecase, *mocks.MockRepo) {
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockRepo(ctrl)
	uc := New(repo)
	uc.now = func() time.Time { return time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC) }
	return uc, repo
}

func TestSignUpValidation(t *testing.T) {
	tests := []struct {
		name     string
		login    string
		password string
		want     error
	}{
		{"short login", "ab", "password1", auth.ErrInvalidLogin},
		{"long login", "a234567890123456789012345678901234", "password1", auth.ErrInvalidLogin},
		{"cyrillic login", "вася", "password1", auth.ErrInvalidLogin},
		{"short password", "vasya", "1234567", auth.ErrInvalidPassword},
		{"password over 72 bytes", "vasya", string(make([]byte, 73)), auth.ErrInvalidPassword},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc, _ := newUC(t) // repo не должен вызываться: gomock упадёт на неожиданном вызове
			_, _, err := uc.SignUp(context.Background(), tt.login, tt.password)
			if !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
		})
	}
}

func TestSignUpOK(t *testing.T) {
	uc, repo := newUC(t)
	repo.EXPECT().CreateUser(gomock.Any(), "vasya", gomock.Any()).
		DoAndReturn(func(_ context.Context, login string, hash []byte) (models.User, error) {
			if bcrypt.CompareHashAndPassword(hash, []byte("password1")) != nil {
				t.Fatal("password must be stored as bcrypt hash")
			}
			return models.User{ID: 1, Login: login, PasswordHash: hash}, nil
		})
	repo.EXPECT().CreateSession(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, s models.Session) error {
			if s.UserID != 1 || len(s.ID) != 64 {
				t.Fatalf("bad session %+v", s)
			}
			return nil
		})

	user, sess, err := uc.SignUp(context.Background(), "vasya", "password1")
	if err != nil {
		t.Fatal(err)
	}
	if user.ID != 1 || sess.ExpiresAt != uc.now().Add(SessionTTL) {
		t.Fatalf("unexpected result: %+v %+v", user, sess)
	}
}

func TestSignUpLoginTaken(t *testing.T) {
	uc, repo := newUC(t)
	repo.EXPECT().CreateUser(gomock.Any(), "vasya", gomock.Any()).Return(models.User{}, auth.ErrLoginTaken)

	_, _, err := uc.SignUp(context.Background(), "vasya", "password1")
	if !errors.Is(err, auth.ErrLoginTaken) {
		t.Fatalf("got %v", err)
	}
}

func TestLogIn(t *testing.T) {
	hash, _ := bcrypt.GenerateFromPassword([]byte("password1"), bcrypt.MinCost)
	stored := models.User{ID: 7, Login: "vasya", PasswordHash: hash}

	tests := []struct {
		name     string
		password string
		setup    func(r *mocks.MockRepo)
		want     error
	}{
		{
			name: "ok", password: "password1",
			setup: func(r *mocks.MockRepo) {
				r.EXPECT().UserByLogin(gomock.Any(), "vasya").Return(stored, nil)
				r.EXPECT().CreateSession(gomock.Any(), gomock.Any()).Return(nil)
			},
		},
		{
			name: "wrong password", password: "password2",
			setup: func(r *mocks.MockRepo) {
				r.EXPECT().UserByLogin(gomock.Any(), "vasya").Return(stored, nil)
			},
			want: auth.ErrInvalidCredentials,
		},
		{
			name: "no such user gives the same error", password: "password1",
			setup: func(r *mocks.MockRepo) {
				r.EXPECT().UserByLogin(gomock.Any(), "vasya").Return(models.User{}, auth.ErrNotFound)
			},
			want: auth.ErrInvalidCredentials,
		},
		{
			name: "db error", password: "password1",
			setup: func(r *mocks.MockRepo) {
				r.EXPECT().UserByLogin(gomock.Any(), "vasya").Return(models.User{}, errDB)
			},
			want: errDB,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc, repo := newUC(t)
			tt.setup(repo)
			user, _, err := uc.LogIn(context.Background(), "vasya", tt.password)
			if !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
			if tt.want == nil && user.ID != 7 {
				t.Fatalf("got user %+v", user)
			}
		})
	}
}

func TestUserBySession(t *testing.T) {
	tests := []struct {
		name  string
		setup func(uc *Usecase, r *mocks.MockRepo)
		want  error
	}{
		{
			name: "ok",
			setup: func(uc *Usecase, r *mocks.MockRepo) {
				r.EXPECT().SessionByID(gomock.Any(), "sid").
					Return(models.Session{ID: "sid", UserID: 7, ExpiresAt: uc.now().Add(time.Hour)}, nil)
				r.EXPECT().UserByID(gomock.Any(), int64(7)).Return(models.User{ID: 7}, nil)
			},
		},
		{
			name: "expired",
			setup: func(uc *Usecase, r *mocks.MockRepo) {
				r.EXPECT().SessionByID(gomock.Any(), "sid").
					Return(models.Session{ID: "sid", UserID: 7, ExpiresAt: uc.now()}, nil)
			},
			want: auth.ErrNoSession,
		},
		{
			name: "unknown session",
			setup: func(_ *Usecase, r *mocks.MockRepo) {
				r.EXPECT().SessionByID(gomock.Any(), "sid").Return(models.Session{}, auth.ErrNotFound)
			},
			want: auth.ErrNoSession,
		},
		{
			name: "user deleted",
			setup: func(uc *Usecase, r *mocks.MockRepo) {
				r.EXPECT().SessionByID(gomock.Any(), "sid").
					Return(models.Session{ID: "sid", UserID: 7, ExpiresAt: uc.now().Add(time.Hour)}, nil)
				r.EXPECT().UserByID(gomock.Any(), int64(7)).Return(models.User{}, auth.ErrNotFound)
			},
			want: auth.ErrNoSession,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc, repo := newUC(t)
			tt.setup(uc, repo)
			_, err := uc.UserBySession(context.Background(), "sid")
			if !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
		})
	}
}

func TestLogOutIgnoresMissingSession(t *testing.T) {
	uc, repo := newUC(t)
	repo.EXPECT().DeleteSession(gomock.Any(), "sid").Return(auth.ErrNotFound)
	if err := uc.LogOut(context.Background(), "sid"); err != nil {
		t.Fatal(err)
	}
}
