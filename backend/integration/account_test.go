package integration

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"todolist/internal/app"
	"todolist/internal/testenv"
)

const newPassword = "another-long-passphrase"

func changePassword(c *testenv.Client, current, next string) *testenv.Response {
	return c.Post("/api/auth/password", map[string]string{"current_password": current, "new_password": next})
}

func deleteAccount(c *testenv.Client, password string) *testenv.Response {
	return c.DeleteWithBody("/api/auth/me", map[string]string{"password": password})
}

func assertUnauthenticated(t *testing.T, r *testenv.Response) {
	t.Helper()
	if r.Status != http.StatusUnauthorized || r.ErrorCode() != "unauthenticated" {
		t.Fatalf("status = %d code = %q (%s), want 401 unauthenticated", r.Status, r.ErrorCode(), r.Body)
	}
}

// loggedInTwice (the user also keeps the session that registering opened) returns two browsers logged in as the same, already registered user.
func loggedInTwice(t *testing.T, srv *testenv.Server, username string) (laptop, phone *testenv.Client) {
	t.Helper()
	register(t, srv.NewClient(t), username, goodPassword)
	laptop, phone = srv.NewClient(t), srv.NewClient(t)
	for _, c := range []*testenv.Client{laptop, phone} {
		if r := login(t, c, username, goodPassword); r.Status != http.StatusOK {
			t.Fatalf("login: status = %d", r.Status)
		}
	}
	return laptop, phone
}

func TestChangePasswordSwitchesPasswordsAndEndsOtherSessionsButNotTheCurrentOne(t *testing.T) {
	srv := newApp(t)
	laptop, phone := loggedInTwice(t, srv, "alice")
	bob := newUser(t, srv, "bob")

	r := changePassword(laptop, goodPassword, newPassword)

	if r.Status != http.StatusNoContent {
		t.Fatalf("status = %d (%s), want 204", r.Status, r.Body)
	}
	if me := laptop.Get("/api/auth/me"); me.Status != http.StatusOK {
		t.Fatalf("current session after the change: status = %d, want 200", me.Status)
	}
	assertUnauthenticated(t, phone.Get("/api/auth/me"))
	if me := bob.Get("/api/auth/me"); me.Status != http.StatusOK {
		t.Fatalf("another user's session was affected: status = %d", me.Status)
	}
	fresh := srv.NewClient(t)
	if r := login(t, fresh, "alice", goodPassword); r.Status != http.StatusUnauthorized {
		t.Fatalf("old password still works: status = %d", r.Status)
	}
	if r := login(t, fresh, "alice", newPassword); r.Status != http.StatusOK {
		t.Fatalf("new password does not work: status = %d (%s)", r.Status, r.Body)
	}
}

func TestChangePasswordNeedsTheCurrentPassword(t *testing.T) {
	srv := newApp(t)
	laptop, phone := loggedInTwice(t, srv, "alice")

	attempts := map[string]*testenv.Response{
		"wrong":   changePassword(laptop, "not-my-password", newPassword),
		"missing": laptop.Post("/api/auth/password", map[string]string{"new_password": newPassword}),
		"empty":   changePassword(laptop, "", newPassword),
	}

	for name, r := range attempts {
		if r.Status != http.StatusForbidden || r.ErrorCode() != "current_password_wrong" {
			t.Errorf("%s current password: status = %d code = %q (%s)", name, r.Status, r.ErrorCode(), r.Body)
		}
	}
	if me := phone.Get("/api/auth/me"); me.Status != http.StatusOK {
		t.Fatalf("a rejected change ended another session: status = %d", me.Status)
	}
	if r := login(t, srv.NewClient(t), "alice", goodPassword); r.Status != http.StatusOK {
		t.Fatalf("password changed despite the rejection: status = %d", r.Status)
	}
}

func TestChangePasswordAppliesThePasswordPolicyToTheNewPassword(t *testing.T) {
	srv := newApp(t)
	laptop, phone := loggedInTwice(t, srv, "alice")

	cases := map[string]string{
		"short":    "abc123",
		"common":   "password123",
		"too long": strings.Repeat("x1", 65),
	}
	for name, pw := range cases {
		r := changePassword(laptop, goodPassword, pw)
		if r.Status != http.StatusBadRequest || !strings.HasPrefix(r.ErrorCode(), "password_") {
			t.Errorf("%s: status = %d code = %q (%s), want 400 password_*", name, r.Status, r.ErrorCode(), r.Body)
		}
	}
	if me := phone.Get("/api/auth/me"); me.Status != http.StatusOK {
		t.Fatalf("a rejected change ended another session: status = %d", me.Status)
	}
	if r := login(t, srv.NewClient(t), "alice", goodPassword); r.Status != http.StatusOK {
		t.Fatalf("password changed despite the rejection: status = %d", r.Status)
	}
}

func TestAccountEndpointsRequireLoginAndTheCSRFHeader(t *testing.T) {
	srv := newApp(t)
	alice := newUser(t, srv, "alice")
	anon := srv.NewClient(t)

	assertUnauthenticated(t, changePassword(anon, goodPassword, newPassword))
	assertUnauthenticated(t, deleteAccount(anon, goodPassword))

	noCSRF := alice.PostNoCSRF("/api/auth/password", map[string]string{"current_password": goodPassword, "new_password": newPassword})
	if noCSRF.Status != http.StatusForbidden || noCSRF.ErrorCode() != "csrf_rejected" {
		t.Fatalf("change password without CSRF header: status = %d code = %q", noCSRF.Status, noCSRF.ErrorCode())
	}
	noCSRF = alice.DeleteWithBodyNoCSRF("/api/auth/me", map[string]string{"password": goodPassword})
	if noCSRF.Status != http.StatusForbidden || noCSRF.ErrorCode() != "csrf_rejected" {
		t.Fatalf("delete account without CSRF header: status = %d code = %q", noCSRF.Status, noCSRF.ErrorCode())
	}
	if me := alice.Get("/api/auth/me"); me.Status != http.StatusOK {
		t.Fatalf("account was touched by rejected requests: status = %d", me.Status)
	}
}

// resetPassword runs the admin subcommand `reset-password <username>` with the
// new password on stdin, against the same database as srv.
func resetPassword(t *testing.T, db testenv.Database, username, password string) (string, error) {
	t.Helper()
	var out strings.Builder
	err := app.RunAdmin(t.Context(), db.Config(), []string{"reset-password", username}, strings.NewReader(password+"\n"), &out)
	return out.String(), err
}

func TestAdminResetPasswordSetsANewPasswordAndEndsEverySession(t *testing.T) {
	db := testenv.NewDatabase(t)
	srv := testenv.StartApp(t, db)
	laptop, phone := loggedInTwice(t, srv, "alice")
	bob := newUser(t, srv, "bob")

	if _, err := resetPassword(t, db, "alice", newPassword); err != nil {
		t.Fatalf("reset-password: %v", err)
	}

	assertUnauthenticated(t, laptop.Get("/api/auth/me"))
	assertUnauthenticated(t, phone.Get("/api/auth/me"))
	if me := bob.Get("/api/auth/me"); me.Status != http.StatusOK {
		t.Fatalf("another user's session was affected: status = %d", me.Status)
	}
	fresh := srv.NewClient(t)
	if r := login(t, fresh, "alice", goodPassword); r.Status != http.StatusUnauthorized {
		t.Fatalf("old password still works: status = %d", r.Status)
	}
	if r := login(t, fresh, "ALICE", newPassword); r.Status != http.StatusOK {
		t.Fatalf("new password does not work: status = %d (%s)", r.Status, r.Body)
	}
}

func TestAdminResetPasswordForAnUnknownUserSaysSo(t *testing.T) {
	db := testenv.NewDatabase(t)
	srv := testenv.StartApp(t, db)
	alice := newUser(t, srv, "alice")

	_, err := resetPassword(t, db, "nobody", newPassword)

	if err == nil || !strings.Contains(err.Error(), "nobody") {
		t.Fatalf("err = %v, want an error that names the missing user", err)
	}
	if me := alice.Get("/api/auth/me"); me.Status != http.StatusOK {
		t.Fatalf("an unrelated session was ended: status = %d", me.Status)
	}
}

func TestAdminResetPasswordRejectsBadInput(t *testing.T) {
	db := testenv.NewDatabase(t)
	srv := testenv.StartApp(t, db)
	alice := newUser(t, srv, "alice")

	for name, pw := range map[string]string{"weak": "password123", "short": "abc", "empty": ""} {
		if _, err := resetPassword(t, db, "alice", pw); err == nil {
			t.Errorf("%s password was accepted", name)
		}
	}
	if err := app.RunAdmin(t.Context(), db.Config(), []string{"reset-password"}, strings.NewReader(newPassword+"\n"), &strings.Builder{}); err == nil {
		t.Error("reset-password without a username was accepted")
	}
	if err := app.RunAdmin(t.Context(), db.Config(), []string{"no-such-command"}, strings.NewReader(""), &strings.Builder{}); err == nil {
		t.Error("an unknown subcommand was accepted")
	}
	if me := alice.Get("/api/auth/me"); me.Status != http.StatusOK {
		t.Fatalf("a rejected reset ended the session: status = %d", me.Status)
	}
	if r := login(t, srv.NewClient(t), "alice", goodPassword); r.Status != http.StatusOK {
		t.Fatalf("password changed despite the rejection: status = %d", r.Status)
	}
}

func TestAdminResetPasswordNeverPrintsThePassword(t *testing.T) {
	db := testenv.NewDatabase(t)
	srv := testenv.StartApp(t, db)
	newUser(t, srv, "alice")

	out, err := resetPassword(t, db, "alice", newPassword)

	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, newPassword) {
		t.Fatalf("output echoes the password: %q", out)
	}
}

type ownedRows struct{ sessions, lists, todos, tags, todoTags int }

func countOwned(t *testing.T, db testenv.Database, userID int64) ownedRows {
	t.Helper()
	n := func(table string) int {
		return db.Count(t, fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE user_id = ?", table), userID)
	}
	return ownedRows{n("sessions"), n("lists"), n("todos"), n("tags"), n("todo_tags")}
}

// fillAccount gives the user a second list, tags and todos that carry tags.
func fillAccount(t *testing.T, c *testenv.Client, prefix string) {
	t.Helper()
	work := mustCreateList(t, c, prefix+"-work")
	tag1, tag2 := mustCreateTag(t, c, prefix+"-t1"), mustCreateTag(t, c, prefix+"-t2")
	a := mustCreateTodo(t, c, inboxOf(t, c).ID, prefix+"-a")
	b := mustCreateTodo(t, c, work.ID, prefix+"-b")
	setTags(t, c, a.ID, tag1.ID, tag2.ID)
	setTags(t, c, b.ID, tag2.ID)
}

func userID(t *testing.T, c *testenv.Client) int64 {
	t.Helper()
	var me userBody
	c.Get("/api/auth/me").JSON(&me)
	return me.User.ID
}

func TestDeletingAnAccountNeedsThePassword(t *testing.T) {
	db := testenv.NewDatabase(t)
	srv := testenv.StartApp(t, db)
	alice := newUser(t, srv, "alice")
	fillAccount(t, alice, "alice")
	id := userID(t, alice)
	before := countOwned(t, db, id)

	for name, r := range map[string]*testenv.Response{
		"wrong":   deleteAccount(alice, "not-my-password"),
		"missing": alice.DeleteWithBody("/api/auth/me", map[string]string{}),
		"empty":   deleteAccount(alice, ""),
	} {
		if r.Status != http.StatusForbidden || r.ErrorCode() != "current_password_wrong" {
			t.Errorf("%s password: status = %d code = %q (%s)", name, r.Status, r.ErrorCode(), r.Body)
		}
	}

	if got := countOwned(t, db, id); got != before {
		t.Fatalf("rows changed by rejected deletions: %+v -> %+v", before, got)
	}
	if me := alice.Get("/api/auth/me"); me.Status != http.StatusOK {
		t.Fatalf("session ended by rejected deletions: status = %d", me.Status)
	}
}

func TestDeletingAnAccountRemovesAllOfItsDataAndNothingElse(t *testing.T) {
	db := testenv.NewDatabase(t)
	srv := testenv.StartApp(t, db)
	laptop, phone := loggedInTwice(t, srv, "alice")
	fillAccount(t, laptop, "alice")
	bob, carol := newUser(t, srv, "bob"), newUser(t, srv, "carol")
	fillAccount(t, bob, "bob")
	fillAccount(t, carol, "carol")
	aliceID, bobID, carolID := userID(t, laptop), userID(t, bob), userID(t, carol)
	if got := countOwned(t, db, aliceID); got.sessions != 3 || got.lists != 2 || got.todos != 2 || got.tags != 2 || got.todoTags != 3 {
		t.Fatalf("test setup: alice's rows = %+v", got)
	}
	bobBefore, carolBefore := countOwned(t, db, bobID), countOwned(t, db, carolID)
	bobTodos, carolTags := titlesOf(t, bob, ""), tagNames(allTags(t, carol))

	r := deleteAccount(laptop, goodPassword)

	if r.Status != http.StatusNoContent {
		t.Fatalf("status = %d (%s), want 204", r.Status, r.Body)
	}
	if got := countOwned(t, db, aliceID); got != (ownedRows{}) {
		t.Fatalf("rows left behind for the deleted user: %+v", got)
	}
	if n := db.Count(t, "SELECT COUNT(*) FROM users WHERE id = ?", aliceID); n != 0 {
		t.Fatalf("the user row is still there")
	}
	if got := countOwned(t, db, bobID); got != bobBefore {
		t.Errorf("bob's rows changed: %+v -> %+v", bobBefore, got)
	}
	if got := countOwned(t, db, carolID); got != carolBefore {
		t.Errorf("carol's rows changed: %+v -> %+v", carolBefore, got)
	}
	if got := titlesOf(t, bob, ""); got != bobTodos {
		t.Errorf("bob's todos changed: %q -> %q", bobTodos, got)
	}
	if got := tagNames(allTags(t, carol)); got != carolTags {
		t.Errorf("carol's tags changed: %q -> %q", carolTags, got)
	}
	// Every device of the deleted user is logged out, with the old cookies.
	assertUnauthenticated(t, laptop.Get("/api/auth/me"))
	assertUnauthenticated(t, phone.Get("/api/auth/me"))
	if c := laptop.Cookie("session"); c != "" {
		t.Errorf("session cookie not cleared after deleting the account: %q", c)
	}
}

func TestAfterDeletingAnAccountTheUsernameCanBeRegisteredAgainWithNoOldData(t *testing.T) {
	db := testenv.NewDatabase(t)
	srv := testenv.StartApp(t, db)
	old := newUser(t, srv, "alice")
	fillAccount(t, old, "alice")
	deleteAccount(old, goodPassword)

	if r := login(t, srv.NewClient(t), "alice", goodPassword); r.Status != http.StatusUnauthorized {
		t.Fatalf("login to a deleted account: status = %d, want 401", r.Status)
	}
	again := srv.NewClient(t)
	if r := register(t, again, "alice", newPassword); r.Status != http.StatusCreated {
		t.Fatalf("re-register: status = %d (%s)", r.Status, r.Body)
	}

	if got := titlesOf(t, again, ""); got != "" {
		t.Errorf("the new account sees old todos: %q", got)
	}
	if got := len(allTags(t, again)); got != 0 {
		t.Errorf("the new account sees %d old tags", got)
	}
	if got := listNames(allLists(t, again)); len(got) != 1 {
		t.Errorf("the new account's lists = %v, want only the inbox", got)
	}
}
