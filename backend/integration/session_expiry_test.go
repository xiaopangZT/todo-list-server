package integration

import (
	"net/http"
	"testing"
	"time"

	"todolist/internal/testenv"
)

const day = 24 * time.Hour

func assertSessionExpired(t *testing.T, r *testenv.Response) {
	t.Helper()
	if r.Status != http.StatusUnauthorized || r.ErrorCode() != "session_expired" {
		t.Fatalf("status = %d code = %q (%s), want 401 session_expired", r.Status, r.ErrorCode(), r.Body)
	}
}

func TestSessionExpiresAfterSevenIdleDays(t *testing.T) {
	srv := newApp(t)
	c := srv.NewClient(t)
	register(t, c, "alice", goodPassword)

	srv.Clock.Advance(7*day - time.Minute)
	if me := c.Get("/api/auth/me"); me.Status != http.StatusOK {
		t.Fatalf("just under 7 idle days: status = %d, want 200", me.Status)
	}

	srv.Clock.Advance(7*day + time.Minute) // idle for just over 7 days since the last request
	assertSessionExpired(t, c.Get("/api/auth/me"))
}

func TestActivityKeepsTheIdleSessionAlive(t *testing.T) {
	srv := newApp(t)
	c := srv.NewClient(t)
	register(t, c, "alice", goodPassword)

	for d := 6; d <= 24; d += 6 { // each gap is under 7 days, so the session never idles out
		srv.Clock.Advance(6 * day)
		if me := c.Get("/api/auth/me"); me.Status != http.StatusOK {
			t.Fatalf("day %d: status = %d, want 200", d, me.Status)
		}
	}
}

func TestSessionExpiresThirtyDaysAfterLoginEvenWhenActive(t *testing.T) {
	srv := newApp(t)
	c := srv.NewClient(t)
	register(t, c, "alice", goodPassword)

	for d := 1; d <= 29; d++ { // active every single day
		srv.Clock.Advance(day)
		if me := c.Get("/api/auth/me"); me.Status != http.StatusOK {
			t.Fatalf("day %d: status = %d, want 200", d, me.Status)
		}
	}

	srv.Clock.Advance(day + time.Minute) // now just over 30 days since login
	assertSessionExpired(t, c.Get("/api/auth/me"))
}

func TestExpiredSessionStaysDeadAndLoginStartsAFreshOne(t *testing.T) {
	srv := newApp(t)
	c := srv.NewClient(t)
	register(t, c, "alice", goodPassword)
	oldCookie := c.Cookie("session")
	srv.Clock.Advance(8 * day)
	assertSessionExpired(t, c.Get("/api/auth/me"))

	// The expired session is gone for good; the user is simply unauthenticated now.
	replay := srv.NewClient(t)
	replay.SetCookie("session", oldCookie)
	if me := replay.Get("/api/auth/me"); me.Status != http.StatusUnauthorized || me.ErrorCode() != "unauthenticated" {
		t.Fatalf("replaying an expired cookie: status = %d code = %q", me.Status, me.ErrorCode())
	}

	if r := login(t, c, "alice", goodPassword); r.Status != http.StatusOK {
		t.Fatalf("login after expiry: status = %d", r.Status)
	}
	if me := c.Get("/api/auth/me"); me.Status != http.StatusOK {
		t.Fatalf("/me after fresh login: status = %d", me.Status)
	}
}

func TestEachLoginHasItsOwnSessionAndLogoutOnlyEndsThatOne(t *testing.T) {
	srv := newApp(t)
	register(t, srv.NewClient(t), "alice", goodPassword)
	laptop, phone := srv.NewClient(t), srv.NewClient(t)
	login(t, laptop, "alice", goodPassword)
	login(t, phone, "alice", goodPassword)

	if laptop.Cookie("session") == phone.Cookie("session") {
		t.Fatal("two logins share one session token")
	}
	laptop.Post("/api/auth/logout", nil)

	if me := phone.Get("/api/auth/me"); me.Status != http.StatusOK {
		t.Fatalf("logging out on the laptop ended the phone session (status %d)", me.Status)
	}
}
