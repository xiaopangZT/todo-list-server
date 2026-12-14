// Package app wires the database and HTTP handlers into a runnable application.
package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"todolist/internal/auth"
	"todolist/internal/config"
	"todolist/internal/db"
	"todolist/internal/lists"
	"todolist/internal/tags"
	"todolist/internal/todos"
	"todolist/internal/web"
)

type App struct {
	cfg   config.Config
	log   *slog.Logger
	db    *sql.DB
	now   func() time.Time
	auth  *auth.Service
	lists *lists.Service
	todos *todos.Service
	tags  *tags.Service
}

// Option customises an App; used by tests to inject a controllable clock.
type Option func(*App)

// WithClock replaces the wall clock used for session expiry and login lockout.
func WithClock(now func() time.Time) Option {
	return func(a *App) { a.now = now }
}

// New connects to the database (retrying until it is ready), applies pending
// migrations, and returns an application ready to serve.
func New(ctx context.Context, cfg config.Config, log *slog.Logger, opts ...Option) (*App, error) {
	log.Info("starting application",
		"db_host", cfg.DBHost, "db_port", cfg.DBPort, "db_name", cfg.DBName, "db_user", cfg.DBUser,
		"cookie_secure", cfg.CookieSecure)
	conn, err := db.Open(ctx, cfg, log)
	if err != nil {
		return nil, err
	}
	a := &App{cfg: cfg, log: log, db: conn, now: time.Now}
	for _, opt := range opts {
		opt(a)
	}
	a.auth, err = auth.NewService(conn, func() time.Time { return a.now() })
	if err != nil {
		conn.Close()
		return nil, err
	}
	a.lists = lists.NewService(conn, func() time.Time { return a.now() })
	a.todos = todos.NewService(conn, func() time.Time { return a.now() })
	a.tags = tags.NewService(conn, func() time.Time { return a.now() })
	return a, nil
}

func (a *App) Close() error { return a.db.Close() }

// Handler returns the HTTP handler for the whole application.
func (a *App) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", a.health) // infrastructure probe (Docker HEALTHCHECK)
	mux.HandleFunc("GET /api/health", a.health)
	mux.HandleFunc("POST /api/auth/register", a.api(a.register))
	mux.HandleFunc("POST /api/auth/login", a.api(a.login))
	mux.HandleFunc("POST /api/auth/logout", a.api(a.logout))
	mux.HandleFunc("GET /api/auth/me", a.requireUser(a.me))
	mux.HandleFunc("DELETE /api/auth/me", a.requireUser(a.deleteAccount))
	mux.HandleFunc("POST /api/auth/password", a.requireUser(a.changePassword))
	mux.HandleFunc("GET /api/lists", a.requireUser(a.listLists))
	mux.HandleFunc("POST /api/lists", a.requireUser(a.createList))
	mux.HandleFunc("GET /api/lists/{id}", a.requireUser(a.getList))
	mux.HandleFunc("PUT /api/lists/{id}", a.requireUser(a.renameList))
	mux.HandleFunc("DELETE /api/lists/{id}", a.requireUser(a.deleteList))
	mux.HandleFunc("GET /api/lists/{id}/todos", a.requireUser(a.listTodosInList))
	mux.HandleFunc("POST /api/lists/{id}/todos", a.requireUser(a.createTodo))
	mux.HandleFunc("GET /api/tags", a.requireUser(a.listTags))
	mux.HandleFunc("POST /api/tags", a.requireUser(a.createTag))
	mux.HandleFunc("PUT /api/tags/{id}", a.requireUser(a.renameTag))
	mux.HandleFunc("DELETE /api/tags/{id}", a.requireUser(a.deleteTag))
	mux.HandleFunc("GET /api/todos", a.requireUser(a.listTodos))
	mux.HandleFunc("GET /api/todos/{id}", a.requireUser(a.getTodo))
	mux.HandleFunc("PATCH /api/todos/{id}", a.requireUser(a.patchTodo))
	mux.HandleFunc("DELETE /api/todos/{id}", a.requireUser(a.deleteTodo))
	// Anything else under /api is an API-level 404, never the frontend page.
	mux.HandleFunc("/api/", apiNotFound)
	mux.HandleFunc("/api", apiNotFound)
	mux.Handle("/", web.Handler())
	return a.accessLog(mux)
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// accessLog logs one line per API request. It records only method, path,
// status and timing: never bodies, query strings, cookies or other headers,
// so passwords and session tokens cannot leak into the logs.
func (a *App) accessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		a.log.Info("request", "method", r.Method, "path", r.URL.Path, "status", rec.status,
			"ms", time.Since(start).Milliseconds())
	})
}

func apiNotFound(w http.ResponseWriter, r *http.Request) {
	writeError(w, http.StatusNotFound, "not_found", "接口不存在")
}

// writeError sends the unified error format: {"error":{"code":...,"message":...}}.
func writeError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]string{"code": code, "message": message},
	})
}

func (a *App) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	w.Header().Set("Content-Type", "application/json")
	if err := a.db.PingContext(ctx); err != nil {
		a.log.Error("health check failed", "error", err.Error())
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "unavailable"})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}
