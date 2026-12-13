package app

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strconv"

	"todolist/internal/auth"
)

const (
	sessionCookie  = "session"
	csrfHeader     = "X-Requested-With"
	csrfHeaderWant = "XMLHttpRequest"
	maxBodyBytes   = 16 << 10
)

type ctxKey struct{}

// api wraps a route handler with the cross-cutting API rules: state-changing
// requests must carry the custom CSRF header.
func (a *App) api(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
		default:
			if r.Header.Get(csrfHeader) != csrfHeaderWant {
				writeError(w, http.StatusForbidden, "csrf_rejected", "请求被拒绝：缺少必要的请求头")
				return
			}
		}
		h(w, r)
	}
}

// requireUser wraps a handler that needs a logged-in user, and is the single
// place that turns a session cookie into the current user.
func (a *App) requireUser(h func(http.ResponseWriter, *http.Request, auth.User)) http.HandlerFunc {
	return a.api(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(sessionCookie)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "unauthenticated", "请先登录")
			return
		}
		u, err := a.auth.Authenticate(r.Context(), c.Value)
		if err != nil {
			if errors.Is(err, auth.ErrSessionExpired) {
				a.clearSessionCookie(w)
				writeError(w, http.StatusUnauthorized, "session_expired", "登录已过期，请重新登录")
				return
			}
			if errors.Is(err, auth.ErrUnauthenticated) {
				writeError(w, http.StatusUnauthorized, "unauthenticated", "请先登录")
				return
			}
			a.serverError(w, "authenticate", err)
			return
		}
		h(w, r, u)
	})
}

type credentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "请求格式不正确")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (a *App) serverError(w http.ResponseWriter, op string, err error) {
	a.log.Error("request failed", "op", op, "error", err.Error())
	writeError(w, http.StatusInternalServerError, "internal_error", "服务器出错了，请稍后再试")
}

func (a *App) setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   int(auth.AbsoluteTimeout.Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   a.cfg.CookieSecure,
	})
}

func (a *App) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: a.cfg.CookieSecure,
	})
}

func (a *App) register(w http.ResponseWriter, r *http.Request) {
	var in credentials
	if !readJSON(w, r, &in) {
		return
	}
	u, token, err := a.auth.Register(r.Context(), in.Username, in.Password)
	if err != nil {
		var pe *auth.PolicyError
		if errors.As(err, &pe) {
			writeError(w, http.StatusBadRequest, pe.Code, pe.Message)
			return
		}
		if errors.Is(err, auth.ErrUsernameTaken) {
			writeError(w, http.StatusConflict, "username_taken", "这个用户名已被占用，请换一个")
			return
		}
		a.serverError(w, "register", err)
		return
	}
	a.setSessionCookie(w, token)
	writeJSON(w, http.StatusCreated, map[string]any{"user": u})
}

func (a *App) login(w http.ResponseWriter, r *http.Request) {
	var in credentials
	if !readJSON(w, r, &in) {
		return
	}
	u, token, err := a.auth.Login(r.Context(), clientIP(r), in.Username, in.Password)
	if err != nil {
		var locked *auth.LockedError
		if errors.As(err, &locked) {
			w.Header().Set("Retry-After", strconv.Itoa(int(locked.RetryAfter.Seconds())+1))
			writeError(w, http.StatusTooManyRequests, "too_many_attempts", "尝试次数过多，请 15 分钟后再试")
			return
		}
		if errors.Is(err, auth.ErrInvalidCredentials) {
			writeError(w, http.StatusUnauthorized, "invalid_credentials", "用户名或密码错误")
			return
		}
		a.serverError(w, "login", err)
		return
	}
	a.setSessionCookie(w, token)
	writeJSON(w, http.StatusOK, map[string]any{"user": u})
}

// clientIP is the TCP peer address. Proxy headers are deliberately not trusted:
// the app is exposed directly, and a spoofable header would defeat the lockout.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (a *App) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		if err := a.auth.Logout(r.Context(), c.Value); err != nil {
			a.serverError(w, "logout", err)
			return
		}
	}
	a.clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (a *App) me(w http.ResponseWriter, r *http.Request, u auth.User) {
	writeJSON(w, http.StatusOK, map[string]any{"user": u})
}
