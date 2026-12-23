package http_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"authdemo/internal/auth"
	authhttp "authdemo/internal/auth/delivery/http"
	"authdemo/internal/auth/mocks"
	"authdemo/internal/middleware"
	"authdemo/internal/models"
)

func newServer(t *testing.T) (http.Handler, *mocks.MockUsecase) {
	ctrl := gomock.NewController(t)
	uc := mocks.NewMockUsecase(ctrl)
	mux := http.NewServeMux()
	authhttp.NewHandler(uc, false).Register(mux, middleware.Auth(uc, authhttp.SessionCookie))
	return mux, uc
}

func do(h http.Handler, method, path, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

var sess = models.Session{ID: "sid", UserID: 1, ExpiresAt: time.Now().Add(time.Hour)}

func TestSignUp(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		setup      func(uc *mocks.MockUsecase)
		wantStatus int
		wantCookie bool
	}{
		{
			name: "created",
			body: `{"login":"vasya","password":"password1"}`,
			setup: func(uc *mocks.MockUsecase) {
				uc.EXPECT().SignUp(gomock.Any(), "vasya", "password1").
					Return(models.User{ID: 1, Login: "vasya", PasswordHash: []byte("secret-hash")}, sess, nil)
			},
			wantStatus: http.StatusCreated, wantCookie: true,
		},
		{name: "broken json", body: `{"login":`, wantStatus: http.StatusBadRequest},
		{name: "unknown field", body: `{"login":"vasya","password":"password1","admin":true}`, wantStatus: http.StatusBadRequest},
		{name: "two objects", body: `{"login":"a"}{"login":"b"}`, wantStatus: http.StatusBadRequest},
		{name: "body over 1 MiB", body: `{"login":"` + strings.Repeat("a", 1<<20) + `"}`, wantStatus: http.StatusBadRequest},
		{
			name: "invalid password",
			body: `{"login":"vasya","password":"1"}`,
			setup: func(uc *mocks.MockUsecase) {
				uc.EXPECT().SignUp(gomock.Any(), "vasya", "1").Return(models.User{}, models.Session{}, auth.ErrInvalidPassword)
			},
			wantStatus: http.StatusBadRequest,
		},
		{
			name: "login taken",
			body: `{"login":"vasya","password":"password1"}`,
			setup: func(uc *mocks.MockUsecase) {
				uc.EXPECT().SignUp(gomock.Any(), "vasya", "password1").Return(models.User{}, models.Session{}, auth.ErrLoginTaken)
			},
			wantStatus: http.StatusConflict,
		},
		{
			name: "internal error is hidden",
			body: `{"login":"vasya","password":"password1"}`,
			setup: func(uc *mocks.MockUsecase) {
				uc.EXPECT().SignUp(gomock.Any(), "vasya", "password1").
					Return(models.User{}, models.Session{}, errors.New(`pq: relation "users" does not exist`))
			},
			wantStatus: http.StatusInternalServerError,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, uc := newServer(t)
			if tt.setup != nil {
				tt.setup(uc)
			}
			rec := do(h, http.MethodPost, "/api/v1/auth/signup", tt.body)
			if rec.Code != tt.wantStatus {
				t.Fatalf("status %d, want %d, body %s", rec.Code, tt.wantStatus, rec.Body)
			}
			if got := hasSessionCookie(rec); got != tt.wantCookie {
				t.Fatalf("session cookie set = %v, want %v", got, tt.wantCookie)
			}
			body := rec.Body.String()
			if strings.Contains(body, "secret-hash") || strings.Contains(body, "relation") {
				t.Fatalf("response leaks internals: %s", body)
			}
		})
	}
}

func TestSignUpWrongMethod(t *testing.T) {
	h, _ := newServer(t)
	if rec := do(h, http.MethodGet, "/api/v1/auth/signup", ""); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestLogIn(t *testing.T) {
	h, uc := newServer(t)
	uc.EXPECT().LogIn(gomock.Any(), "vasya", "bad").Return(models.User{}, models.Session{}, auth.ErrInvalidCredentials)
	rec := do(h, http.MethodPost, "/api/v1/auth/login", `{"login":"vasya","password":"bad"}`)
	if rec.Code != http.StatusUnauthorized || hasSessionCookie(rec) {
		t.Fatalf("status %d, cookie %v", rec.Code, hasSessionCookie(rec))
	}

	uc.EXPECT().LogIn(gomock.Any(), "vasya", "password1").Return(models.User{ID: 1, Login: "vasya"}, sess, nil)
	rec = do(h, http.MethodPost, "/api/v1/auth/login", `{"login":"vasya","password":"password1"}`)
	if rec.Code != http.StatusOK || !hasSessionCookie(rec) {
		t.Fatalf("status %d, cookie %v", rec.Code, hasSessionCookie(rec))
	}
	c := rec.Result().Cookies()[0]
	if !c.HttpOnly || c.SameSite != http.SameSiteLaxMode {
		t.Fatalf("cookie must be HttpOnly and SameSite=Lax: %+v", c)
	}
}

func TestMe(t *testing.T) {
	h, uc := newServer(t)

	if rec := do(h, http.MethodGet, "/api/v1/auth/me", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("no cookie: status %d", rec.Code)
	}

	cookie := &http.Cookie{Name: authhttp.SessionCookie, Value: "sid"}
	uc.EXPECT().UserBySession(gomock.Any(), "sid").Return(models.User{}, auth.ErrNoSession)
	if rec := do(h, http.MethodGet, "/api/v1/auth/me", "", cookie); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expired: status %d", rec.Code)
	}

	uc.EXPECT().UserBySession(gomock.Any(), "sid").Return(models.User{ID: 1, Login: "vasya"}, nil)
	rec := do(h, http.MethodGet, "/api/v1/auth/me", "", cookie)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"login":"vasya"`) {
		t.Fatalf("status %d body %s", rec.Code, rec.Body)
	}
}

func TestLogOut(t *testing.T) {
	h, uc := newServer(t)
	uc.EXPECT().LogOut(gomock.Any(), "sid").Return(nil)
	rec := do(h, http.MethodPost, "/api/v1/auth/logout", "", &http.Cookie{Name: authhttp.SessionCookie, Value: "sid"})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status %d", rec.Code)
	}
	// без cookie — тоже 204, usecase не вызывается
	if rec := do(h, http.MethodPost, "/api/v1/auth/logout", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("status %d", rec.Code)
	}
}

func hasSessionCookie(rec *httptest.ResponseRecorder) bool {
	for _, c := range rec.Result().Cookies() {
		if c.Name == authhttp.SessionCookie && c.Value != "" {
			return true
		}
	}
	return false
}
