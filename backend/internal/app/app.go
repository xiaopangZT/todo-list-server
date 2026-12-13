// Package app wires the database and HTTP handlers into a runnable application.
package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"todolist/internal/config"
	"todolist/internal/db"
	"todolist/internal/web"
)

type App struct {
	cfg config.Config
	log *slog.Logger
	db  *sql.DB
}

// New connects to the database (retrying until it is ready), applies pending
// migrations, and returns an application ready to serve.
func New(ctx context.Context, cfg config.Config, log *slog.Logger) (*App, error) {
	log.Info("starting application",
		"db_host", cfg.DBHost, "db_port", cfg.DBPort, "db_name", cfg.DBName, "db_user", cfg.DBUser,
		"cookie_secure", cfg.CookieSecure)
	conn, err := db.Open(ctx, cfg, log)
	if err != nil {
		return nil, err
	}
	return &App{cfg: cfg, log: log, db: conn}, nil
}

func (a *App) Close() error { return a.db.Close() }

// Handler returns the HTTP handler for the whole application.
func (a *App) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", a.health) // infrastructure probe (Docker HEALTHCHECK)
	mux.HandleFunc("GET /api/health", a.health)
	// Anything else under /api is an API-level 404, never the frontend page.
	mux.HandleFunc("/api/", apiNotFound)
	mux.HandleFunc("/api", apiNotFound)
	mux.Handle("/", web.Handler())
	return mux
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
