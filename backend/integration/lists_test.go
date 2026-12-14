package integration

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"todolist/internal/testenv"
)

type listJSON struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	IsInbox   bool   `json:"is_inbox"`
	TodoCount int    `json:"todo_count"`
}

type listsBody struct{ Lists []listJSON }
type listBody struct{ List listJSON }

// newUser registers username and returns a browser logged in as them.
func newUser(t *testing.T, srv *testenv.Server, username string) *testenv.Client {
	t.Helper()
	c := srv.NewClient(t)
	if r := register(t, c, username, goodPassword); r.Status != http.StatusCreated {
		t.Fatalf("register %s: status = %d (%s)", username, r.Status, r.Body)
	}
	return c
}

func allLists(t *testing.T, c *testenv.Client) []listJSON {
	t.Helper()
	r := c.Get("/api/lists")
	if r.Status != http.StatusOK {
		t.Fatalf("GET /api/lists: status = %d (%s)", r.Status, r.Body)
	}
	var b listsBody
	r.JSON(&b)
	return b.Lists
}

func listNames(lists []listJSON) []string {
	var names []string
	for _, l := range lists {
		names = append(names, l.Name)
	}
	return names
}

func createList(t *testing.T, c *testenv.Client, name string) *testenv.Response {
	t.Helper()
	return c.Post("/api/lists", map[string]string{"name": name})
}

func mustCreateList(t *testing.T, c *testenv.Client, name string) listJSON {
	t.Helper()
	r := createList(t, c, name)
	if r.Status != http.StatusCreated {
		t.Fatalf("create list %q: status = %d (%s)", name, r.Status, r.Body)
	}
	var b listBody
	r.JSON(&b)
	return b.List
}

func TestNewUserGetsAnInboxList(t *testing.T) {
	srv := newApp(t)
	alice := newUser(t, srv, "alice")

	lists := allLists(t, alice)

	if len(lists) != 1 || lists[0].Name != "收件箱" || !lists[0].IsInbox || lists[0].TodoCount != 0 {
		t.Fatalf("lists = %+v, want exactly the empty inbox", lists)
	}
}

func TestListEndpointsRequireLogin(t *testing.T) {
	anon := newApp(t).NewClient(t)

	if r := anon.Get("/api/lists"); r.Status != http.StatusUnauthorized {
		t.Errorf("GET /api/lists: status = %d, want 401", r.Status)
	}
	if r := createList(t, anon, "x-list"); r.Status != http.StatusUnauthorized {
		t.Errorf("POST /api/lists: status = %d, want 401", r.Status)
	}
}

func TestUserCanCreateListsAndSeeThemAfterTheInbox(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")

	created := mustCreateList(t, alice, "工作 💼")
	mustCreateList(t, alice, "购物")

	if created.ID == 0 || created.Name != "工作 💼" || created.IsInbox {
		t.Fatalf("created list = %+v", created)
	}
	got := strings.Join(listNames(allLists(t, alice)), ",")
	if got != "收件箱,工作 💼,购物" {
		t.Fatalf("lists = %s, want 收件箱,工作 💼,购物 (inbox first, then creation order)", got)
	}
}

func TestListNameValidation(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")
	cases := []struct {
		name, input string
		ok          bool
	}{
		{"empty", "", false},
		{"only spaces", "   ", false},
		{"50 characters", strings.Repeat("清", 50), true},
		{"51 characters", strings.Repeat("清", 51), false},
		{"control character", "bad\nname", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := createList(t, alice, tc.input)
			if tc.ok && r.Status != http.StatusCreated {
				t.Fatalf("status = %d (%s), want 201", r.Status, r.Body)
			}
			if !tc.ok && (r.Status != http.StatusBadRequest || r.ErrorCode() != "list_name_invalid") {
				t.Fatalf("status = %d code = %q, want 400 list_name_invalid", r.Status, r.ErrorCode())
			}
		})
	}
}

func TestSurroundingSpacesInListNamesAreTrimmed(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")

	if got := mustCreateList(t, alice, "  读书  "); got.Name != "读书" {
		t.Fatalf("name = %q, want 读书", got.Name)
	}
}

func TestListNamesAreUniquePerUserIgnoringCase(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")
	mustCreateList(t, alice, "Work")

	for _, dup := range []string{"Work", "work", "WORK", "收件箱"} {
		r := createList(t, alice, dup)
		if r.Status != http.StatusConflict || r.ErrorCode() != "list_name_taken" {
			t.Errorf("duplicate %q: status = %d code = %q, want 409 list_name_taken", dup, r.Status, r.ErrorCode())
		}
	}
	if n := len(allLists(t, alice)); n != 2 {
		t.Fatalf("%d lists after rejected duplicates, want 2", n)
	}
}

func TestDifferentUsersMayUseTheSameListName(t *testing.T) {
	srv := newApp(t)
	alice, bob := newUser(t, srv, "alice"), newUser(t, srv, "bob")
	mustCreateList(t, alice, "工作")

	if r := createList(t, bob, "工作"); r.Status != http.StatusCreated {
		t.Fatalf("bob creating 工作: status = %d (%s)", r.Status, r.Body)
	}
	if got := strings.Join(listNames(allLists(t, bob)), ","); got != "收件箱,工作" {
		t.Fatalf("bob's lists = %s", got)
	}
}

func TestListWritesWithoutCSRFHeaderAreRejected(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")

	r := alice.PostNoCSRF("/api/lists", map[string]string{"name": "sneaky"})

	if r.Status != http.StatusForbidden || r.ErrorCode() != "csrf_rejected" {
		t.Fatalf("status = %d code = %q", r.Status, r.ErrorCode())
	}
	if n := len(allLists(t, alice)); n != 1 {
		t.Fatalf("a rejected request created a list (%d lists)", n)
	}
}

func renameList(t *testing.T, c *testenv.Client, id int64, name string) *testenv.Response {
	t.Helper()
	return c.Put(fmt.Sprintf("/api/lists/%d", id), map[string]string{"name": name})
}

func TestUserCanRenameAList(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")
	work := mustCreateList(t, alice, "工作")

	r := renameList(t, alice, work.ID, "  项目 🚀 ")

	var got listBody
	r.JSON(&got)
	if r.Status != http.StatusOK || got.List.ID != work.ID || got.List.Name != "项目 🚀" {
		t.Fatalf("status = %d body = %s", r.Status, r.Body)
	}
	if names := strings.Join(listNames(allLists(t, alice)), ","); names != "收件箱,项目 🚀" {
		t.Fatalf("lists = %s", names)
	}
}

func TestRenameRulesMatchCreateRules(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")
	work := mustCreateList(t, alice, "Work")
	mustCreateList(t, alice, "Home")

	if r := renameList(t, alice, work.ID, "home"); r.Status != http.StatusConflict || r.ErrorCode() != "list_name_taken" {
		t.Errorf("rename onto another list's name: status = %d code = %q", r.Status, r.ErrorCode())
	}
	if r := renameList(t, alice, work.ID, "  "); r.Status != http.StatusBadRequest || r.ErrorCode() != "list_name_invalid" {
		t.Errorf("rename to blank: status = %d code = %q", r.Status, r.ErrorCode())
	}
	// Changing only the capitalisation of its own name is fine.
	if r := renameList(t, alice, work.ID, "WORK"); r.Status != http.StatusOK {
		t.Errorf("rename to own name in other case: status = %d (%s)", r.Status, r.Body)
	}
}

func TestInboxCannotBeDeleted(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")
	inbox := allLists(t, alice)[0]

	if r := alice.Delete(fmt.Sprintf("/api/lists/%d?confirm=true", inbox.ID)); r.Status != http.StatusConflict || r.ErrorCode() != "inbox_protected" {
		t.Errorf("delete inbox: status = %d code = %q", r.Status, r.ErrorCode())
	}
	if got := allLists(t, alice); len(got) != 1 || got[0].Name != "收件箱" {
		t.Fatalf("inbox was changed: %+v", got)
	}
}

func TestInboxCanBeRenamedAndStaysTheInbox(t *testing.T) {
	srv := newApp(t)
	alice, bob := newUser(t, srv, "alice"), newUser(t, srv, "bob")
	inbox := allLists(t, alice)[0]
	mustCreateList(t, alice, "Work")
	mustCreateTodo(t, alice, inbox.ID, "keep me")

	r := renameList(t, alice, inbox.ID, "  我的待办 ✨ ")

	if r.Status != http.StatusOK {
		t.Fatalf("rename inbox: status = %d (%s)", r.Status, r.Body)
	}
	got := allLists(t, alice)
	if got[0].ID != inbox.ID || got[0].Name != "我的待办 ✨" || !got[0].IsInbox || got[0].TodoCount != 1 {
		t.Fatalf("lists after renaming the inbox = %+v", got)
	}
	// It is still protected from deletion, and its new name is subject to the usual uniqueness rule.
	if r := alice.Delete(fmt.Sprintf("/api/lists/%d?confirm=true", inbox.ID)); r.Status != http.StatusConflict || r.ErrorCode() != "inbox_protected" {
		t.Errorf("delete renamed inbox: status = %d code = %q", r.Status, r.ErrorCode())
	}
	if r := renameList(t, alice, inbox.ID, "work"); r.Status != http.StatusConflict || r.ErrorCode() != "list_name_taken" {
		t.Errorf("rename inbox onto another list's name: status = %d code = %q", r.Status, r.ErrorCode())
	}
	if r := createList(t, alice, "我的待办 ✨"); r.Status != http.StatusConflict || r.ErrorCode() != "list_name_taken" {
		t.Errorf("create a list named like the renamed inbox: status = %d code = %q", r.Status, r.ErrorCode())
	}
	// The old name is free again, and other users are untouched.
	if r := createList(t, alice, "收件箱"); r.Status != http.StatusCreated {
		t.Errorf("create a list with the old inbox name: status = %d (%s)", r.Status, r.Body)
	}
	if b := allLists(t, bob)[0]; b.Name != "收件箱" || !b.IsInbox {
		t.Errorf("bob's inbox changed: %+v", b)
	}
}

func TestEmptyListIsDeletedImmediately(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")
	work := mustCreateList(t, alice, "工作")

	if r := alice.Delete(fmt.Sprintf("/api/lists/%d", work.ID)); r.Status != http.StatusNoContent {
		t.Fatalf("status = %d (%s), want 204", r.Status, r.Body)
	}

	if got := strings.Join(listNames(allLists(t, alice)), ","); got != "收件箱" {
		t.Fatalf("lists after delete = %s", got)
	}
	if r := alice.Get(fmt.Sprintf("/api/lists/%d", work.ID)); r.Status != http.StatusNotFound {
		t.Fatalf("GET deleted list: status = %d, want 404", r.Status)
	}
}

func TestDeletingANonEmptyListNeedsConfirmationAndTakesItsTodosAlong(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")
	work := mustCreateList(t, alice, "工作")
	home := mustCreateList(t, alice, "家务")
	var doomed []todoJSON
	for _, title := range []string{"a", "b", "c"} {
		doomed = append(doomed, mustCreateTodo(t, alice, work.ID, title))
	}
	kept := mustCreateTodo(t, alice, home.ID, "keep me")

	// Without confirmation: refused, with the number of todos at stake, nothing deleted.
	r := alice.Delete(fmt.Sprintf("/api/lists/%d", work.ID))
	if r.Status != http.StatusConflict || r.ErrorCode() != "list_not_empty" {
		t.Fatalf("status = %d code = %q, want 409 list_not_empty", r.Status, r.ErrorCode())
	}
	if !strings.Contains(string(r.Body), "3") {
		t.Errorf("message should say how many todos are affected: %s", r.Body)
	}
	for _, l := range allLists(t, alice) {
		if l.Name == "工作" && l.TodoCount != 3 {
			t.Errorf("todo_count = %d, want 3", l.TodoCount)
		}
	}
	if n := len(todosIn(t, alice, work.ID)); n != 3 {
		t.Fatalf("unconfirmed delete removed todos (%d left)", n)
	}

	// With confirmation: the list and its todos go; other lists' todos stay.
	if r := alice.Delete(fmt.Sprintf("/api/lists/%d?confirm=true", work.ID)); r.Status != http.StatusNoContent {
		t.Fatalf("confirmed delete: status = %d (%s)", r.Status, r.Body)
	}
	for _, td := range doomed {
		if r := getTodo(alice, td.ID); r.Status != http.StatusNotFound {
			t.Errorf("todo %d survived its list (status %d)", td.ID, r.Status)
		}
	}
	if r := getTodo(alice, kept.ID); r.Status != http.StatusOK {
		t.Errorf("another list's todo was affected (status %d)", r.Status)
	}
	if got := strings.Join(listNames(allLists(t, alice)), ","); got != "收件箱,家务" {
		t.Errorf("lists = %s", got)
	}
}

func TestGetOneList(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")
	work := mustCreateList(t, alice, "工作")

	r := alice.Get(fmt.Sprintf("/api/lists/%d", work.ID))

	var got listBody
	r.JSON(&got)
	if r.Status != http.StatusOK || got.List.Name != "工作" {
		t.Fatalf("status = %d body = %s", r.Status, r.Body)
	}
}

// The data-isolation rule: for every endpoint that takes a list id, another
// user's list must be indistinguishable from a list that does not exist.
func TestOtherUsersListsLookExactlyLikeMissingOnes(t *testing.T) {
	srv := newApp(t)
	alice, bob := newUser(t, srv, "alice"), newUser(t, srv, "bob")
	secret := mustCreateList(t, alice, "alice 的秘密清单")
	aliceInbox := allLists(t, alice)[0]
	mustCreateTodo(t, alice, secret.ID, "private")

	const missingID int64 = 987654
	type call struct {
		name string
		do   func(c *testenv.Client, id int64) *testenv.Response
	}
	calls := []call{
		{"GET", func(c *testenv.Client, id int64) *testenv.Response { return c.Get(fmt.Sprintf("/api/lists/%d", id)) }},
		{"PUT", func(c *testenv.Client, id int64) *testenv.Response { return renameList(t, c, id, "hijacked") }},
		{"DELETE", func(c *testenv.Client, id int64) *testenv.Response { return c.Delete(fmt.Sprintf("/api/lists/%d", id)) }},
		{"DELETE confirmed", func(c *testenv.Client, id int64) *testenv.Response {
			return c.Delete(fmt.Sprintf("/api/lists/%d?confirm=true", id))
		}},
	}
	for _, target := range []listJSON{secret, aliceInbox} { // the inbox must not leak "exists" via inbox_protected
		for _, cl := range calls {
			t.Run(fmt.Sprintf("%s list %d", cl.name, target.ID), func(t *testing.T) {
				foreign := cl.do(bob, target.ID)
				missing := cl.do(bob, missingID)

				if foreign.Status != http.StatusNotFound || foreign.ErrorCode() != "not_found" {
					t.Fatalf("foreign list: status = %d code = %q, want 404 not_found", foreign.Status, foreign.ErrorCode())
				}
				if foreign.Status != missing.Status || string(foreign.Body) != string(missing.Body) {
					t.Fatalf("response differs from a missing list:\nforeign: %d %s\nmissing: %d %s",
						foreign.Status, foreign.Body, missing.Status, missing.Body)
				}
			})
		}
	}

	// Alice's data is untouched by all of that.
	got := allLists(t, alice)
	if names := strings.Join(listNames(got), ","); names != "收件箱,alice 的秘密清单" {
		t.Fatalf("alice's lists changed: %s", names)
	}
	if got[1].TodoCount != 1 {
		t.Fatalf("alice's todo_count = %d, want 1", got[1].TodoCount)
	}
	if n := len(todosIn(t, alice, secret.ID)); n != 1 {
		t.Fatalf("alice's todos were deleted by bob")
	}
}

func TestListingNeverIncludesOtherUsersLists(t *testing.T) {
	srv := newApp(t)
	alice, bob := newUser(t, srv, "alice"), newUser(t, srv, "bob")
	mustCreateList(t, alice, "alice 的清单")

	if got := strings.Join(listNames(allLists(t, bob)), ","); got != "收件箱" {
		t.Fatalf("bob sees %s", got)
	}
}

func TestMalformedListIDsAreSimplyNotFound(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")

	for _, id := range []string{"abc", "0", "-1", "1.5", "99999999999999999999"} {
		if r := alice.Get("/api/lists/" + id); r.Status != http.StatusNotFound || r.ErrorCode() != "not_found" {
			t.Errorf("GET /api/lists/%s: status = %d code = %q", id, r.Status, r.ErrorCode())
		}
	}
}

func TestListWritesByIDWithoutCSRFHeaderAreRejected(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")
	work := mustCreateList(t, alice, "工作")

	// A cross-site form can only send simple requests; these must not change anything.
	r := alice.PostNoCSRF(fmt.Sprintf("/api/lists/%d", work.ID), map[string]string{"name": "x"})
	if r.Status == http.StatusOK || r.Status == http.StatusNoContent {
		t.Fatalf("status = %d", r.Status)
	}
	if names := strings.Join(listNames(allLists(t, alice)), ","); names != "收件箱,工作" {
		t.Fatalf("lists = %s", names)
	}
}
