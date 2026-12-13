// Package testenv is the project's single automated-test seam: it starts a
// real MySQL 8.4 container and a real application instance, so tests can drive
// the system through HTTP only. Later issues reuse it as-is.
package testenv

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"

	"todolist/internal/app"
	"todolist/internal/config"
)

// MySQLImage must stay in sync with the image pinned in docker-compose.yml.
const MySQLImage = "mysql:8.4.13"

const (
	rootPassword = "test-root-password"
	appUser      = "todo_app"
	appPassword  = "test-app-password-s3cret"
)

var (
	startOnce sync.Once
	startErr  error
	container string
	hostPort  string
)

// Run is meant to be called from TestMain: it runs the tests and then removes
// the MySQL container, if one was started.
func Run(m *testing.M) int {
	code := m.Run()
	shutdown()
	return code
}

func shutdown() {
	if container != "" {
		_ = exec.Command("docker", "rm", "-f", "-v", container).Run()
	}
}

func startMySQL() error {
	startOnce.Do(func() {
		// The readiness poll below hits the port before MySQL answers; keep the driver quiet.
		_ = mysql.SetLogger(log.New(io.Discard, "", 0))
		out, err := exec.Command("docker", "run", "-d", "--rm",
			"-e", "MYSQL_ROOT_PASSWORD="+rootPassword,
			"-p", "127.0.0.1::3306",
			"--tmpfs", "/var/lib/mysql",
			MySQLImage,
			"--character-set-server=utf8mb4",
			"--collation-server=utf8mb4_0900_ai_ci",
			"--default-time-zone=+00:00",
		).CombinedOutput()
		if err != nil {
			startErr = fmt.Errorf("docker run mysql: %v: %s", err, out)
			return
		}
		container = strings.TrimSpace(string(out))

		out, err = exec.Command("docker", "port", container, "3306/tcp").CombinedOutput()
		if err != nil {
			startErr = fmt.Errorf("docker port: %v: %s", err, out)
			return
		}
		// first line looks like "127.0.0.1:49153"
		line := strings.SplitN(strings.TrimSpace(string(out)), "\n", 2)[0]
		hostPort = line[strings.LastIndex(line, ":")+1:]

		db, err := rootDB()
		if err != nil {
			startErr = err
			return
		}
		defer db.Close()
		deadline := time.Now().Add(2 * time.Minute)
		for {
			if err = db.Ping(); err == nil {
				break
			}
			if time.Now().After(deadline) {
				startErr = fmt.Errorf("mysql not ready: %w", err)
				return
			}
			time.Sleep(500 * time.Millisecond)
		}
		_, startErr = db.Exec(fmt.Sprintf("CREATE USER '%s'@'%%' IDENTIFIED BY '%s'", appUser, appPassword))
	})
	return startErr
}

func rootDB() (*sql.DB, error) {
	cfg := mysql.NewConfig()
	cfg.User = "root"
	cfg.Passwd = rootPassword
	cfg.Net = "tcp"
	cfg.Addr = "127.0.0.1:" + hostPort
	return sql.Open("mysql", cfg.FormatDSN())
}

func randName(prefix string) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return prefix + hex.EncodeToString(b)
}

// Database is a fresh, empty database on the shared MySQL container, with the
// restricted application account granted on it (and only on it).
type Database struct {
	Name string
}

// NewDatabase creates a database for one test. It is dropped on cleanup.
func NewDatabase(t *testing.T) Database {
	t.Helper()
	if err := startMySQL(); err != nil {
		t.Fatalf("start mysql: %v", err)
	}
	d := Database{Name: randName("t_")}
	d.Create(t)
	t.Cleanup(func() {
		if db, err := rootDB(); err == nil {
			defer db.Close()
			_, _ = db.Exec("DROP DATABASE IF EXISTS `" + d.Name + "`")
		}
	})
	return d
}

// DeclareOnly returns a Database value for a name that is created later via
// Create; used to test that the app waits for its database.
func DeclareOnly(t *testing.T) Database {
	t.Helper()
	if err := startMySQL(); err != nil {
		t.Fatalf("start mysql: %v", err)
	}
	d := Database{Name: randName("t_")}
	t.Cleanup(func() {
		if db, err := rootDB(); err == nil {
			defer db.Close()
			_, _ = db.Exec("DROP DATABASE IF EXISTS `" + d.Name + "`")
		}
	})
	return d
}

// Create creates the database and grants the app account on it.
func (d Database) Create(t *testing.T) {
	t.Helper()
	db, err := rootDB()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, stmt := range []string{
		"CREATE DATABASE `" + d.Name + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci",
		fmt.Sprintf("GRANT ALL PRIVILEGES ON `%s`.* TO '%s'@'%%'", d.Name, appUser),
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
}

// Config returns the application configuration pointing at this database.
func (d Database) Config() config.Config {
	return config.Config{
		HTTPAddr:          "127.0.0.1:0",
		DBHost:            "127.0.0.1",
		DBPort:            hostPort,
		DBName:            d.Name,
		DBUser:            appUser,
		DBPassword:        appPassword,
		CookieSecure:      false,
		DBConnectTimeout:  time.Minute,
		DBConnectInterval: 200 * time.Millisecond,
	}
}

// Secrets lists values that must never show up in application logs.
func Secrets() []string { return []string{appPassword, rootPassword} }

// LogBuffer is a goroutine-safe buffer capturing application logs.
type LogBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *LogBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *LogBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// Server is a running real application instance.
type Server struct {
	URL    string
	Logs   *LogBuffer
	Client *http.Client
	// Clock is the application's clock: advance it instead of waiting.
	Clock *Clock
	stop  func()
}

// Stop shuts the application down (the database keeps its data).
func (s *Server) Stop() { s.stop() }

// StartApp starts the real application against db and serves it over HTTP.
func StartApp(t *testing.T, db Database) *Server {
	t.Helper()
	srv, err := TryStartApp(db.Config())
	if err != nil {
		t.Fatalf("start app: %v", err)
	}
	t.Cleanup(srv.Stop)
	return srv
}

// TryStartApp starts the application with an explicit config.
func TryStartApp(cfg config.Config) (*Server, error) {
	logs := &LogBuffer{}
	logger := slog.New(slog.NewTextHandler(logs, nil))
	clock := NewClock()
	a, err := app.New(context.Background(), cfg, logger, app.WithClock(clock.Now))
	if err != nil {
		return nil, err
	}
	ts := httptest.NewServer(a.Handler())
	var once sync.Once
	return &Server{
		URL:    ts.URL,
		Logs:   logs,
		Client: ts.Client(),
		Clock:  clock,
		stop: func() {
			once.Do(func() {
				ts.Close()
				_ = a.Close()
			})
		},
	}, nil
}

// StartAppWithConfig is StartApp with an adjusted configuration, e.g.
//
//	cfg := db.Config(); cfg.CookieSecure = true
func StartAppWithConfig(t *testing.T, cfg config.Config) *Server {
	t.Helper()
	srv, err := TryStartApp(cfg)
	if err != nil {
		t.Fatalf("start app: %v", err)
	}
	t.Cleanup(srv.Stop)
	return srv
}

// Exec runs a statement against this database as root. It is a side channel for
// state the HTTP API cannot create or observe yet; prefer HTTP wherever possible.
func (d Database) Exec(t *testing.T, query string, args ...any) {
	t.Helper()
	conn, err := rootDB()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	// USE is per connection, so use one dedicated connection.
	c, err := conn.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err := c.ExecContext(context.Background(), "USE `"+d.Name+"`"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ExecContext(context.Background(), query, args...); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

// Count runs a SELECT COUNT(*)-style query as root (see Exec for caveats).
func (d Database) Count(t *testing.T, query string, args ...any) int {
	t.Helper()
	conn, err := rootDB()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	c, err := conn.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err := c.ExecContext(context.Background(), "USE `"+d.Name+"`"); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := c.QueryRowContext(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}
