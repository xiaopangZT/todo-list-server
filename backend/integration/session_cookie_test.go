package integration

import (
	"net/http"
	"strings"
	"testing"

	"todolist/internal/testenv"
)

func sessionCookieOf(t *testing.T, r *testenv.Response) *http.Cookie {
	t.Helper()
	for _, c := range (&http.Response{Header: r.Header}).Cookies() {
		if c.Name == "session" {
			return c
		}
	}
	t.Fatalf("response sets no session cookie (headers: %v)", r.Header)
	return nil
}

func TestSessionCookieAttributes(t *testing.T) {
	srv := newApp(t)

	ck := sessionCookieOf(t, register(t, srv.NewClient(t), "alice", goodPassword))

	if !ck.HttpOnly {
		t.Error("session cookie must be HttpOnly")
	}
	if ck.SameSite != http.SameSiteLaxMode && ck.SameSite != http.SameSiteStrictMode {
		t.Errorf("SameSite = %v, want Lax or Strict", ck.SameSite)
	}
	if ck.Secure {
		t.Error("Secure must be off by default (plain HTTP on the LAN)")
	}
	if ck.Path != "/" {
		t.Errorf("Path = %q, want /", ck.Path)
	}
	if len(ck.Value) < 32 {
		t.Errorf("session token is only %d characters long", len(ck.Value))
	}
}

func TestCookieSecureFlagFollowsConfiguration(t *testing.T) {
	db := testenv.NewDatabase(t)
	cfg := db.Config()
	cfg.CookieSecure = true
	srv := testenv.StartAppWithConfig(t, cfg)

	ck := sessionCookieOf(t, register(t, srv.NewClient(t), "alice", goodPassword))

	if !ck.Secure {
		t.Error("with COOKIE_SECURE=true the session cookie must be Secure")
	}
}

func TestLogoutClearsTheCookie(t *testing.T) {
	srv := newApp(t)
	c := srv.NewClient(t)
	register(t, c, "alice", goodPassword)

	ck := sessionCookieOf(t, c.Post("/api/auth/logout", nil))

	if ck.Value != "" || ck.MaxAge >= 0 {
		t.Errorf("logout must expire the cookie, got value=%q max-age=%d", ck.Value, ck.MaxAge)
	}
}

func TestLogsNeverContainPasswordsOrSessionTokens(t *testing.T) {
	srv := newApp(t)
	const secretPassword = "uniquely-secret-pw-81723"
	c := srv.NewClient(t)

	register(t, c, "alice", secretPassword)
	token := c.Cookie("session")
	c.Get("/api/auth/me")
	c.Post("/api/auth/logout", nil)
	login(t, c, "alice", secretPassword)
	token2 := c.Cookie("session")
	login(t, srv.NewClient(t), "alice", "wrong-secret-pw-55421")
	register(t, srv.NewClient(t), "bob", "short") // rejected: the password is in the request body

	logs := srv.Logs.String()
	if !strings.Contains(logs, "/api/auth/login") {
		t.Fatalf("expected request logging so this test is meaningful; logs:\n%s", logs)
	}
	for name, secret := range map[string]string{
		"password": secretPassword, "wrong password": "wrong-secret-pw-55421",
		"session token": token, "second session token": token2,
	} {
		if secret == "" || strings.Contains(logs, secret) {
			t.Errorf("logs contain the %s (or it was empty)", name)
		}
	}
}
