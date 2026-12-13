package integration

import (
	"net/http"
	"testing"
	"time"

	"todolist/internal/testenv"
)

func failLogins(t *testing.T, c *testenv.Client, username string, n int) {
	t.Helper()
	for i := 1; i <= n; i++ {
		if r := login(t, c, username, "wrong-password-"+username); r.Status != http.StatusUnauthorized {
			t.Fatalf("failed login #%d: status = %d (%s), want 401", i, r.Status, r.Body)
		}
	}
}

func assertLocked(t *testing.T, r *testenv.Response) {
	t.Helper()
	if r.Status != http.StatusTooManyRequests || r.ErrorCode() != "too_many_attempts" {
		t.Fatalf("status = %d code = %q (%s), want 429 too_many_attempts", r.Status, r.ErrorCode(), r.Body)
	}
	if r.Header.Get("Retry-After") == "" {
		t.Error("locked response has no Retry-After header")
	}
}

func TestFiveFailedLoginsLockTheAccountForFifteenMinutes(t *testing.T) {
	srv := newApp(t)
	register(t, srv.NewClient(t), "alice", goodPassword)
	c := srv.NewClient(t)

	failLogins(t, c, "alice", 5)

	// Even the correct password is refused while locked.
	assertLocked(t, login(t, c, "alice", goodPassword))

	srv.Clock.Advance(14*time.Minute + 59*time.Second)
	assertLocked(t, login(t, c, "alice", goodPassword))

	srv.Clock.Advance(2 * time.Second) // 15m01s since the lock began
	if r := login(t, c, "alice", goodPassword); r.Status != http.StatusOK {
		t.Fatalf("after the lock expired: status = %d (%s), want 200", r.Status, r.Body)
	}
}

func TestFourFailuresDoNotLockAndSuccessResetsTheCount(t *testing.T) {
	srv := newApp(t)
	register(t, srv.NewClient(t), "alice", goodPassword)
	c := srv.NewClient(t)

	failLogins(t, c, "alice", 4)
	if r := login(t, c, "alice", goodPassword); r.Status != http.StatusOK {
		t.Fatalf("4 failures must not lock: status = %d", r.Status)
	}
	// The success reset the streak, so 4 more failures still do not lock.
	failLogins(t, c, "alice", 4)
	if r := login(t, c, "alice", goodPassword); r.Status != http.StatusOK {
		t.Fatalf("status = %d after reset, want 200", r.Status)
	}
}

func TestLockoutIsPerUsername(t *testing.T) {
	srv := newApp(t)
	register(t, srv.NewClient(t), "alice", goodPassword)
	register(t, srv.NewClient(t), "bob", goodPassword)
	c := srv.NewClient(t)

	failLogins(t, c, "alice", 5)

	if r := login(t, c, "bob", goodPassword); r.Status != http.StatusOK {
		t.Fatalf("bob must not be affected by alice's lockout: status = %d", r.Status)
	}
}

func TestLockoutIsPerClientIP(t *testing.T) {
	srv := newApp(t)
	register(t, srv.NewClient(t), "alice", goodPassword)
	attacker := srv.NewClient(t)
	failLogins(t, attacker, "alice", 5)

	elsewhere := srv.NewClientFromIP(t, "127.0.0.2")
	if r := login(t, elsewhere, "alice", goodPassword); r.Status != http.StatusOK {
		t.Fatalf("a different IP must not be locked out: status = %d (%s)", r.Status, r.Body)
	}
}

func TestLockoutAppliesEquallyToUnknownUsernames(t *testing.T) {
	srv := newApp(t)
	c := srv.NewClient(t)

	failLogins(t, c, "ghost", 5)

	// Same behaviour as for real users, so lockout does not reveal which names exist.
	assertLocked(t, login(t, c, "ghost", goodPassword))
}

func TestLockoutStateIsInMemoryAndClearedByRestart(t *testing.T) {
	db := testenv.NewDatabase(t)
	first := testenv.StartApp(t, db)
	register(t, first.NewClient(t), "alice", goodPassword)
	failLogins(t, first.NewClient(t), "alice", 5)
	assertLocked(t, login(t, first.NewClient(t), "alice", goodPassword))
	first.Stop()

	second := testenv.StartApp(t, db)

	if r := login(t, second.NewClient(t), "alice", goodPassword); r.Status != http.StatusOK {
		t.Fatalf("after restart: status = %d (%s), want 200", r.Status, r.Body)
	}
}
