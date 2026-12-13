// Package db opens the MySQL connection pool and applies embedded migrations.
package db

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/pressly/goose/v3"

	"todolist/internal/config"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// DSN builds the connection string: utf8mb4 on the wire, UTC everywhere.
func DSN(c config.Config) string {
	m := mysql.NewConfig()
	m.User = c.DBUser
	m.Passwd = c.DBPassword
	m.Net = "tcp"
	m.Addr = net.JoinHostPort(c.DBHost, c.DBPort)
	m.DBName = c.DBName
	m.Collation = "utf8mb4_0900_ai_ci"
	m.Loc = time.UTC
	m.ParseTime = true
	m.Params = map[string]string{"time_zone": "'+00:00'"}
	return m.FormatDSN()
}

// Open connects to MySQL and migrates it to the latest schema version. Both
// steps are retried until cfg.DBConnectTimeout elapses, so a database that is
// still initialising does not make the application exit.
func Open(ctx context.Context, cfg config.Config, log *slog.Logger) (*sql.DB, error) {
	conn, err := sql.Open("mysql", DSN(cfg))
	if err != nil {
		return nil, fmt.Errorf("open database: %w", sanitize(err, cfg))
	}
	conn.SetConnMaxLifetime(5 * time.Minute)

	deadline := time.Now().Add(cfg.DBConnectTimeout)
	for attempt := 1; ; attempt++ {
		err = prepare(ctx, conn, log)
		if err == nil {
			return conn, nil
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			conn.Close()
			return nil, fmt.Errorf("database not ready after %d attempts: %w", attempt, err)
		}
		log.Warn("database not ready, retrying", "attempt", attempt, "error", err.Error())
		select {
		case <-ctx.Done():
		case <-time.After(cfg.DBConnectInterval):
		}
	}
}

func prepare(ctx context.Context, conn *sql.DB, log *slog.Logger) error {
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := conn.PingContext(pingCtx); err != nil {
		return err
	}
	return migrate(ctx, conn, log)
}

func migrate(ctx context.Context, conn *sql.DB, log *slog.Logger) error {
	provider, err := goose.NewProvider(goose.DialectMySQL, conn, migrationsDir())
	if err != nil {
		return fmt.Errorf("migration provider: %w", err)
	}
	results, err := provider.Up(ctx)
	if err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	for _, r := range results {
		log.Info("migration applied", "version", r.Source.Version, "file", r.Source.Path)
	}
	version, err := provider.GetDBVersion(ctx)
	if err != nil {
		return err
	}
	log.Info("database schema up to date", "version", version)
	return nil
}

// sanitize makes sure a driver error can never carry the DSN (and password).
func sanitize(err error, cfg config.Config) error {
	if cfg.DBPassword != "" && strings.Contains(err.Error(), cfg.DBPassword) {
		return fmt.Errorf("invalid database configuration")
	}
	return err
}

func migrationsDir() fs.FS {
	sub, err := fs.Sub(migrationsFS, "migrations")
	if err != nil {
		panic(err) // the path is a compile-time constant
	}
	return sub
}
