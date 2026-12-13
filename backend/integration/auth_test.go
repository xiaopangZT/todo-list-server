package integration

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"todolist/internal/testenv"
)

type userBody struct {
	User struct {
		ID       int64
		Username string
	}
}

const goodPassword = "correct-horse-battery"

func newApp(t *testing.T) *testenv.Server {
	t.Helper()
	return testenv.StartApp(t, testenv.NewDatabase(t))
}

func register(t *testing.T, c *testenv.Client, username, password string) *testenv.Response {
	t.Helper()
	return c.Post("/api/auth/register", map[string]string{"username": username, "password": password})
}

func login(t *testing.T, c *testenv.Client, username, password string) *testenv.Response {
	t.Helper()
	return c.Post("/api/auth/login", map[string]string{"username": username, "password": password})
}

func TestRegisterLogsTheNewUserIn(t *testing.T) {
	srv := newApp(t)
	c := srv.NewClient(t)

	resp := register(t, c, "alice", goodPassword)

	if resp.Status != http.StatusCreated {
		t.Fatalf("register status = %d (%s)", resp.Status, resp.Body)
	}
	var got userBody
	resp.JSON(&got)
	if got.User.Username != "alice" || got.User.ID == 0 {
		t.Fatalf("unexpected user in response: %s", resp.Body)
	}

	me := c.Get("/api/auth/me")
	if me.Status != http.StatusOK {
		t.Fatalf("/me right after register: status = %d (%s)", me.Status, me.Body)
	}
	var meBody userBody
	me.JSON(&meBody)
	if meBody.User.Username != "alice" {
		t.Fatalf("/me returned %s", me.Body)
	}
}

func TestProtectedEndpointRejectsAnonymousVisitors(t *testing.T) {
	c := newApp(t).NewClient(t)

	resp := c.Get("/api/auth/me")

	if resp.Status != http.StatusUnauthorized || resp.ErrorCode() != "unauthenticated" {
		t.Fatalf("status = %d, code = %q, want 401 unauthenticated", resp.Status, resp.ErrorCode())
	}
}

func TestLoginWithCorrectPasswordStartsASession(t *testing.T) {
	srv := newApp(t)
	register(t, srv.NewClient(t), "alice", goodPassword)

	c := srv.NewClient(t)
	resp := login(t, c, "alice", goodPassword)

	if resp.Status != http.StatusOK {
		t.Fatalf("login status = %d (%s)", resp.Status, resp.Body)
	}
	if me := c.Get("/api/auth/me"); me.Status != http.StatusOK {
		t.Fatalf("/me after login: status = %d", me.Status)
	}
}

func TestSessionSurvivesPageReloadViaCookie(t *testing.T) {
	srv := newApp(t)
	c := srv.NewClient(t)
	register(t, c, "alice", goodPassword)

	// A reload is a new page load that sends the same cookie.
	reloaded := srv.NewClient(t)
	reloaded.SetCookie("session", c.Cookie("session"))

	if me := reloaded.Get("/api/auth/me"); me.Status != http.StatusOK {
		t.Fatalf("/me with the same cookie: status = %d", me.Status)
	}
}

func TestFailedLoginsAreIndistinguishable(t *testing.T) {
	srv := newApp(t)
	register(t, srv.NewClient(t), "alice", goodPassword)
	c := srv.NewClient(t)

	wrongPassword := login(t, c, "alice", "not-the-password")
	unknownUser := login(t, c, "nobody", "not-the-password")

	for name, r := range map[string]*testenv.Response{"wrong password": wrongPassword, "unknown user": unknownUser} {
		if r.Status != http.StatusUnauthorized || r.ErrorCode() != "invalid_credentials" {
			t.Errorf("%s: status = %d, code = %q", name, r.Status, r.ErrorCode())
		}
	}
	if string(wrongPassword.Body) != string(unknownUser.Body) {
		t.Errorf("bodies differ:\n%s\n%s", wrongPassword.Body, unknownUser.Body)
	}
	if me := c.Get("/api/auth/me"); me.Status != http.StatusUnauthorized {
		t.Fatalf("a failed login must not create a session (status %d)", me.Status)
	}
}

func TestLogoutInvalidatesTheSessionOnTheServer(t *testing.T) {
	srv := newApp(t)
	c := srv.NewClient(t)
	register(t, c, "alice", goodPassword)
	oldCookie := c.Cookie("session")

	if resp := c.Post("/api/auth/logout", nil); resp.Status != http.StatusNoContent {
		t.Fatalf("logout status = %d (%s)", resp.Status, resp.Body)
	}

	if me := c.Get("/api/auth/me"); me.Status != http.StatusUnauthorized {
		t.Fatalf("/me after logout: status = %d", me.Status)
	}
	// An attacker (or an old tab) replaying the pre-logout cookie must fail too.
	replay := srv.NewClient(t)
	replay.SetCookie("session", oldCookie)
	if me := replay.Get("/api/auth/me"); me.Status != http.StatusUnauthorized {
		t.Fatalf("/me with the pre-logout cookie: status = %d", me.Status)
	}
}

func TestStateChangingRequestsWithoutCSRFHeaderAreRejected(t *testing.T) {
	srv := newApp(t)
	c := srv.NewClient(t)
	register(t, c, "alice", goodPassword)

	if r := c.PostNoCSRF("/api/auth/logout", nil); r.Status != http.StatusForbidden || r.ErrorCode() != "csrf_rejected" {
		t.Errorf("logout without header: status = %d, code = %q", r.Status, r.ErrorCode())
	}
	if me := c.Get("/api/auth/me"); me.Status != http.StatusOK {
		t.Errorf("the rejected logout must not have ended the session (status %d)", me.Status)
	}

	other := srv.NewClient(t)
	if r := other.PostNoCSRF("/api/auth/register", map[string]string{"username": "bob", "password": goodPassword}); r.Status != http.StatusForbidden {
		t.Errorf("register without header: status = %d", r.Status)
	}
	if r := other.PostNoCSRF("/api/auth/login", map[string]string{"username": "alice", "password": goodPassword}); r.Status != http.StatusForbidden {
		t.Errorf("login without header: status = %d", r.Status)
	}
	if me := other.Get("/api/auth/me"); me.Status != http.StatusUnauthorized {
		t.Errorf("rejected requests must not have created a session (status %d)", me.Status)
	}
}

func TestUsernameLengthIsThreeToThirtyTwoCharacters(t *testing.T) {
	srv := newApp(t)
	cases := []struct {
		name     string
		username string
		ok       bool
	}{
		{"2 chars", "ab", false},
		{"3 chars", "abc", true},
		{"32 chars", strings.Repeat("a", 32), true},
		{"33 chars", strings.Repeat("a", 33), false},
		{"3 Chinese characters (9 bytes)", "张三丰", true},
		{"32 emoji (128 bytes)", strings.Repeat("😀", 32), true},
		{"33 emoji", strings.Repeat("😀", 33), false},
		{"empty", "", false},
		{"surrounding spaces", " alice ", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := register(t, srv.NewClient(t), tc.username, goodPassword)
			if tc.ok && resp.Status != http.StatusCreated {
				t.Fatalf("status = %d (%s), want 201", resp.Status, resp.Body)
			}
			if !tc.ok && (resp.Status != http.StatusBadRequest || resp.ErrorCode() != "username_invalid") {
				t.Fatalf("status = %d code = %q, want 400 username_invalid", resp.Status, resp.ErrorCode())
			}
		})
	}
}

func TestUsernamesAreUniqueIgnoringCase(t *testing.T) {
	srv := newApp(t)
	register(t, srv.NewClient(t), "Alice", goodPassword)
	c := srv.NewClient(t)

	resp := register(t, c, "aLICE", goodPassword)

	if resp.Status != http.StatusConflict || resp.ErrorCode() != "username_taken" {
		t.Fatalf("status = %d code = %q, want 409 username_taken", resp.Status, resp.ErrorCode())
	}
	if me := c.Get("/api/auth/me"); me.Status != http.StatusUnauthorized {
		t.Fatalf("a rejected registration must not log anyone in (status %d)", me.Status)
	}
}

func TestLoginUsernameIsCaseInsensitive(t *testing.T) {
	srv := newApp(t)
	register(t, srv.NewClient(t), "Alice", goodPassword)

	c := srv.NewClient(t)
	if resp := login(t, c, "ALICE", goodPassword); resp.Status != http.StatusOK {
		t.Fatalf("status = %d (%s)", resp.Status, resp.Body)
	}
}

func TestPasswordPolicy(t *testing.T) {
	srv := newApp(t)
	cases := []struct {
		name, password, wantCode string
		username                 string // optional; defaults to a unique name
	}{
		{"7 chars", "abcdefg", "password_too_short", ""},
		{"8 chars is enough", "x7Qm2wZp", "", ""},
		{"8 Chinese characters", "我的密码是这个吧", "", ""},
		{"empty", "", "password_too_short", ""},
		{"very common password", "password", "password_too_common", ""},
		{"common password, different case", "PassWord123", "password_too_common", ""},
		{"common numeric password", "12345678", "password_too_common", ""},
		{"password equal to username", "policyuser", "password_too_common", "policyuser"},
		{"over the upper limit", strings.Repeat("a1B2", 40), "password_too_long", ""},
	}
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			username := tc.username
			if username == "" {
				username = fmt.Sprintf("policyuser%d", i)
			}
			resp := register(t, srv.NewClient(t), username, tc.password)
			if tc.wantCode == "" {
				if resp.Status != http.StatusCreated {
					t.Fatalf("status = %d (%s), want 201", resp.Status, resp.Body)
				}
				return
			}
			if resp.Status != http.StatusBadRequest || resp.ErrorCode() != tc.wantCode {
				t.Fatalf("status = %d code = %q, want 400 %s", resp.Status, resp.ErrorCode(), tc.wantCode)
			}
		})
	}
}

func TestChineseAndEmojiUsernamesRoundTrip(t *testing.T) {
	srv := newApp(t)
	register(t, srv.NewClient(t), "小明😀", goodPassword)

	c := srv.NewClient(t)
	resp := login(t, c, "小明😀", goodPassword)

	var got userBody
	resp.JSON(&got)
	if resp.Status != http.StatusOK || got.User.Username != "小明😀" {
		t.Fatalf("status = %d body = %s", resp.Status, resp.Body)
	}
}
