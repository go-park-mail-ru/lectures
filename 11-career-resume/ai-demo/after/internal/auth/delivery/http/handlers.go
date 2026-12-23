package http

import (
	"errors"
	"net/http"
	"time"

	"authdemo/internal/auth"
	"authdemo/internal/models"
	"authdemo/internal/utils/ctxutil"
	"authdemo/internal/utils/httpjson"
)

const SessionCookie = "session_id"

type Handler struct {
	uc           auth.Usecase
	secureCookie bool
}

func NewHandler(uc auth.Usecase, secureCookie bool) *Handler {
	return &Handler{uc: uc, secureCookie: secureCookie}
}

// Register вешает маршруты. requireAuth — middleware.Auth.
func (h *Handler) Register(mux *http.ServeMux, requireAuth func(http.Handler) http.Handler) {
	mux.HandleFunc("POST /api/v1/auth/signup", h.SignUp)
	mux.HandleFunc("POST /api/v1/auth/login", h.LogIn)
	mux.HandleFunc("POST /api/v1/auth/logout", h.LogOut)
	mux.Handle("GET /api/v1/auth/me", requireAuth(http.HandlerFunc(h.Me)))
}

type credentialsRequest struct {
	Login    string `json:"login"`
	Password string `json:"password"`
}

// userResponse — то, что видит клиент. Отдельная структура, чтобы хэш пароля не утёк.
type userResponse struct {
	ID    int64  `json:"id"`
	Login string `json:"login"`
}

func toResponse(u models.User) userResponse {
	return userResponse{ID: u.ID, Login: u.Login}
}

func (h *Handler) SignUp(w http.ResponseWriter, r *http.Request) {
	var req credentialsRequest
	if !httpjson.Decode(w, r, &req) {
		return
	}
	user, sess, err := h.uc.SignUp(r.Context(), req.Login, req.Password)
	switch {
	case errors.Is(err, auth.ErrInvalidLogin), errors.Is(err, auth.ErrInvalidPassword):
		httpjson.Error(w, r, http.StatusBadRequest, err.Error())
		return
	case errors.Is(err, auth.ErrLoginTaken):
		httpjson.Error(w, r, http.StatusConflict, err.Error())
		return
	case err != nil:
		h.internal(w, r, "sign up", err)
		return
	}
	h.setSession(w, sess)
	httpjson.Write(w, r, http.StatusCreated, toResponse(user))
}

func (h *Handler) LogIn(w http.ResponseWriter, r *http.Request) {
	var req credentialsRequest
	if !httpjson.Decode(w, r, &req) {
		return
	}
	user, sess, err := h.uc.LogIn(r.Context(), req.Login, req.Password)
	switch {
	case errors.Is(err, auth.ErrInvalidCredentials):
		httpjson.Error(w, r, http.StatusUnauthorized, err.Error())
		return
	case err != nil:
		h.internal(w, r, "log in", err)
		return
	}
	h.setSession(w, sess)
	httpjson.Write(w, r, http.StatusOK, toResponse(user))
}

// LogOut идемпотентен: без cookie или с протухшей сессией тоже 204.
func (h *Handler) LogOut(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(SessionCookie); err == nil {
		if err := h.uc.LogOut(r.Context(), c.Value); err != nil {
			h.internal(w, r, "log out", err)
			return
		}
	}
	//nolint:gosec // Secure задаётся через COOKIE_SECURE: локально http, на проде true
	http.SetCookie(w, &http.Cookie{
		Name: SessionCookie, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: h.secureCookie, SameSite: http.SameSiteLaxMode,
	})
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	user, ok := ctxutil.User(r.Context())
	if !ok {
		httpjson.Error(w, r, http.StatusUnauthorized, "unauthorized")
		return
	}
	httpjson.Write(w, r, http.StatusOK, toResponse(user))
}

func (h *Handler) setSession(w http.ResponseWriter, s models.Session) {
	//nolint:gosec // Secure задаётся через COOKIE_SECURE: локально http, на проде true
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookie,
		Value:    s.ID,
		Path:     "/",
		Expires:  s.ExpiresAt,
		MaxAge:   int(time.Until(s.ExpiresAt).Seconds()),
		HttpOnly: true,
		Secure:   h.secureCookie,
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *Handler) internal(w http.ResponseWriter, r *http.Request, op string, err error) {
	ctxutil.Logger(r.Context()).Error(op, "err", err)
	httpjson.Error(w, r, http.StatusInternalServerError, "internal error")
}
