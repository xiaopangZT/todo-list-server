package integration

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"todolist/internal/testenv"
)

func get(t *testing.T, s *testenv.Server, path string) (*http.Response, string) {
	t.Helper()
	resp, err := s.Client.Get(s.URL + path)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp, string(body)
}

func TestHealthEndpointReportsOK(t *testing.T) {
	srv := testenv.StartApp(t, testenv.NewDatabase(t))

	resp, body := get(t, srv, "/healthz")

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", resp.StatusCode, body)
	}
	var got struct{ Status string }
	if err := json.Unmarshal([]byte(body), &got); err != nil || got.Status != "ok" {
		t.Fatalf("body = %q, want JSON {\"status\":\"ok\"}", body)
	}
}

func TestRestartOnSameDatabaseIsHealthy(t *testing.T) {
	db := testenv.NewDatabase(t)
	first := testenv.StartApp(t, db)
	first.Stop()

	// Migrations are already applied; a second start must not re-run them.
	second := testenv.StartApp(t, db)

	if resp, body := get(t, second, "/healthz"); resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d after restart (body %q)", resp.StatusCode, body)
	}
}

func TestStartupWaitsForDatabaseToBecomeAvailable(t *testing.T) {
	db := testenv.DeclareOnly(t) // database and grants do not exist yet

	started := make(chan *testenv.Server, 1)
	errs := make(chan error, 1)
	go func() {
		s, err := testenv.TryStartApp(db.Config())
		if err != nil {
			errs <- err
			return
		}
		started <- s
	}()

	select {
	case <-started:
		t.Fatal("app started although its database did not exist")
	case err := <-errs:
		t.Fatalf("app gave up instead of retrying: %v", err)
	case <-time.After(1500 * time.Millisecond):
	}

	db.Create(t)

	select {
	case s := <-started:
		defer s.Stop()
		if resp, body := get(t, s, "/healthz"); resp.StatusCode != http.StatusOK {
			t.Fatalf("status = %d (body %q)", resp.StatusCode, body)
		}
	case err := <-errs:
		t.Fatalf("app failed after database appeared: %v", err)
	case <-time.After(30 * time.Second):
		t.Fatal("app did not start after database appeared")
	}
}

func TestLogsNeverContainConfiguredSecrets(t *testing.T) {
	srv := testenv.StartApp(t, testenv.NewDatabase(t))
	get(t, srv, "/healthz")

	logs := srv.Logs.String()
	if logs == "" {
		t.Fatal("expected the app to log something at startup")
	}
	for _, secret := range testenv.Secrets() {
		if strings.Contains(logs, secret) {
			t.Fatalf("logs contain a secret value:\n%s", logs)
		}
	}
}
