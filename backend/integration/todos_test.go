package integration

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"todolist/internal/testenv"
)

type todoJSON struct {
	ID        int64     `json:"id"`
	ListID    int64     `json:"list_id"`
	Title     string    `json:"title"`
	Notes     string    `json:"notes"`
	Done      bool      `json:"done"`
	DueAt     *string   `json:"due_at"`
	CreatedAt string    `json:"created_at"`
	Tags      []tagJSON `json:"tags"`
}

type todoBody struct{ Todo todoJSON }
type todosBody struct{ Todos []todoJSON }

func inboxOf(t *testing.T, c *testenv.Client) listJSON {
	t.Helper()
	return allLists(t, c)[0]
}

func createTodo(t *testing.T, c *testenv.Client, listID int64, fields map[string]any) *testenv.Response {
	t.Helper()
	return c.Post(fmt.Sprintf("/api/lists/%d/todos", listID), fields)
}

func mustCreateTodo(t *testing.T, c *testenv.Client, listID int64, title string) todoJSON {
	t.Helper()
	r := createTodo(t, c, listID, map[string]any{"title": title})
	if r.Status != http.StatusCreated {
		t.Fatalf("create todo %q: status = %d (%s)", title, r.Status, r.Body)
	}
	var b todoBody
	r.JSON(&b)
	return b.Todo
}

func todosIn(t *testing.T, c *testenv.Client, listID int64) []todoJSON {
	t.Helper()
	r := c.Get(fmt.Sprintf("/api/lists/%d/todos", listID))
	if r.Status != http.StatusOK {
		t.Fatalf("list todos: status = %d (%s)", r.Status, r.Body)
	}
	var b todosBody
	r.JSON(&b)
	return b.Todos
}

func getTodo(c *testenv.Client, id int64) *testenv.Response {
	return c.Get(fmt.Sprintf("/api/todos/%d", id))
}

func patchTodo(c *testenv.Client, id int64, fields map[string]any) *testenv.Response {
	return c.Patch(fmt.Sprintf("/api/todos/%d", id), fields)
}

func mustTime(t *testing.T, s string) time.Time {
	t.Helper()
	ts, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		t.Fatalf("%q is not RFC 3339: %v", s, err)
	}
	return ts
}

func TestUserCanCreateATodoInTheirList(t *testing.T) {
	srv := newApp(t)
	alice := newUser(t, srv, "alice")
	inbox := inboxOf(t, alice)

	r := createTodo(t, alice, inbox.ID, map[string]any{"title": "买牛奶", "notes": "要全脂的"})

	if r.Status != http.StatusCreated {
		t.Fatalf("status = %d (%s)", r.Status, r.Body)
	}
	var got todoBody
	r.JSON(&got)
	td := got.Todo
	if td.ID == 0 || td.ListID != inbox.ID || td.Title != "买牛奶" || td.Notes != "要全脂的" || td.Done || td.DueAt != nil {
		t.Fatalf("created todo = %+v", td)
	}
	if again := getTodo(alice, td.ID); again.Status != http.StatusOK {
		t.Fatalf("GET created todo: status = %d", again.Status)
	}
	if n := allLists(t, alice)[0].TodoCount; n != 1 {
		t.Fatalf("inbox todo_count = %d, want 1", n)
	}
}

func TestCreationTimeIsRecordedBySystem(t *testing.T) {
	srv := newApp(t)
	alice := newUser(t, srv, "alice")
	inbox := inboxOf(t, alice)

	first := mustCreateTodo(t, alice, inbox.ID, "first")
	srv.Clock.Advance(90 * time.Minute)
	second := mustCreateTodo(t, alice, inbox.ID, "second")

	t1, t2 := mustTime(t, first.CreatedAt), mustTime(t, second.CreatedAt)
	if d := t2.Sub(t1); d != 90*time.Minute {
		t.Fatalf("created_at gap = %v, want 90m (system clock)", d)
	}
	if d := t1.Sub(srv.Clock.Now().Add(-90 * time.Minute)); d < -time.Second || d > time.Second {
		t.Fatalf("first created_at %s is not the clock's time", first.CreatedAt)
	}
	if !strings.HasSuffix(first.CreatedAt, "Z") {
		t.Fatalf("created_at %q should be UTC", first.CreatedAt)
	}
}

func TestChineseAndEmojiRoundTripUnchanged(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")
	inbox := inboxOf(t, alice)
	title := "完成报告 ✅ 👨‍👩‍👧‍👦 𠮷"
	notes := "第一行\n第二行：带 emoji 😀 和换行\t制表符"

	created := createTodo(t, alice, inbox.ID, map[string]any{"title": title, "notes": notes})
	var got todoBody
	created.JSON(&got)

	fetched := getTodo(alice, got.Todo.ID)
	var back todoBody
	fetched.JSON(&back)
	if back.Todo.Title != title || back.Todo.Notes != notes {
		t.Fatalf("round trip changed the text:\n got %q / %q\nwant %q / %q", back.Todo.Title, back.Todo.Notes, title, notes)
	}
}

func TestTodoTitleIsRequired(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")
	inbox := inboxOf(t, alice)

	for _, title := range []string{"", "   ", "\t\n"} {
		r := createTodo(t, alice, inbox.ID, map[string]any{"title": title})
		if r.Status != http.StatusBadRequest || r.ErrorCode() != "todo_title_required" {
			t.Errorf("title %q: status = %d code = %q, want 400 todo_title_required", title, r.Status, r.ErrorCode())
		}
	}
	if r := createTodo(t, alice, inbox.ID, map[string]any{"notes": "no title at all"}); r.ErrorCode() != "todo_title_required" {
		t.Errorf("missing title: code = %q", r.ErrorCode())
	}
	if n := len(todosIn(t, alice, inbox.ID)); n != 0 {
		t.Fatalf("%d todos were stored by rejected requests", n)
	}
}

func TestOverlongTitleAndNotesAreRejectedNotTruncated(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")
	inbox := inboxOf(t, alice)

	if r := createTodo(t, alice, inbox.ID, map[string]any{"title": strings.Repeat("字", 200)}); r.Status != http.StatusCreated {
		t.Errorf("200-character title: status = %d (%s)", r.Status, r.Body)
	}
	if r := createTodo(t, alice, inbox.ID, map[string]any{"title": "ok", "notes": strings.Repeat("😀", 2000)}); r.Status != http.StatusCreated {
		t.Errorf("2000-character notes: status = %d (%s)", r.Status, r.Body)
	}
	r := createTodo(t, alice, inbox.ID, map[string]any{"title": strings.Repeat("字", 201)})
	if r.Status != http.StatusBadRequest || r.ErrorCode() != "todo_title_too_long" {
		t.Errorf("201-character title: status = %d code = %q", r.Status, r.ErrorCode())
	}
	r = createTodo(t, alice, inbox.ID, map[string]any{"title": "ok", "notes": strings.Repeat("😀", 2001)})
	if r.Status != http.StatusBadRequest || r.ErrorCode() != "todo_notes_too_long" {
		t.Errorf("2001-character notes: status = %d code = %q", r.Status, r.ErrorCode())
	}
	if n := len(todosIn(t, alice, inbox.ID)); n != 2 {
		t.Fatalf("%d todos stored, want only the 2 valid ones", n)
	}
}

func TestDueTimeIsAcceptedAsRFC3339AndReturnedInUTC(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")
	inbox := inboxOf(t, alice)

	cases := []struct{ name, sent, want string }{
		{"UTC", "2026-12-25T10:30:00Z", "2026-12-25T10:30:00Z"},
		{"positive offset", "2026-12-25T18:00:00+08:00", "2026-12-25T10:00:00Z"},
		{"negative offset crossing midnight", "2026-12-24T22:00:00-05:00", "2026-12-25T03:00:00Z"},
		{"fractional seconds", "2026-12-25T10:00:00.5Z", "2026-12-25T10:00:00.5Z"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := createTodo(t, alice, inbox.ID, map[string]any{"title": tc.name, "due_at": tc.sent})
			var created todoBody
			r.JSON(&created)
			if r.Status != http.StatusCreated {
				t.Fatalf("status = %d (%s)", r.Status, r.Body)
			}
			var back todoBody
			getTodo(alice, created.Todo.ID).JSON(&back)
			if back.Todo.DueAt == nil || *back.Todo.DueAt != tc.want {
				t.Fatalf("due_at = %v, want %s", back.Todo.DueAt, tc.want)
			}
		})
	}
}

func TestInvalidDueTimeIsRejected(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")
	inbox := inboxOf(t, alice)

	for _, bad := range []string{"tomorrow", "2026-12-25", "2026-12-25 10:00:00", "2026-13-40T00:00:00Z", "10000-01-01T00:00:00Z", ""} {
		r := createTodo(t, alice, inbox.ID, map[string]any{"title": "x", "due_at": bad})
		if r.Status != http.StatusBadRequest || r.ErrorCode() != "due_at_invalid" {
			t.Errorf("due_at %q: status = %d code = %q, want 400 due_at_invalid", bad, r.Status, r.ErrorCode())
		}
	}
}

func TestTodosOfAListAreListedInCreationOrder(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")
	inbox := inboxOf(t, alice)
	work := mustCreateList(t, alice, "工作")
	mustCreateTodo(t, alice, inbox.ID, "b")
	mustCreateTodo(t, alice, inbox.ID, "a")
	mustCreateTodo(t, alice, work.ID, "elsewhere")

	var titles []string
	for _, td := range todosIn(t, alice, inbox.ID) {
		titles = append(titles, td.Title)
	}
	if got := strings.Join(titles, ","); got != "b,a" {
		t.Fatalf("inbox todos = %s, want b,a", got)
	}
}

func TestTodoEndpointsRequireLoginAndCSRFHeader(t *testing.T) {
	srv := newApp(t)
	alice := newUser(t, srv, "alice")
	inbox := inboxOf(t, alice)
	td := mustCreateTodo(t, alice, inbox.ID, "x")
	anon := srv.NewClient(t)

	if r := anon.Get(fmt.Sprintf("/api/lists/%d/todos", inbox.ID)); r.Status != http.StatusUnauthorized {
		t.Errorf("anonymous list todos: status = %d", r.Status)
	}
	if r := getTodo(anon, td.ID); r.Status != http.StatusUnauthorized {
		t.Errorf("anonymous get todo: status = %d", r.Status)
	}
	if r := createTodo(t, anon, inbox.ID, map[string]any{"title": "x"}); r.Status != http.StatusUnauthorized {
		t.Errorf("anonymous create: status = %d", r.Status)
	}
	if r := alice.PostNoCSRF(fmt.Sprintf("/api/lists/%d/todos", inbox.ID), map[string]any{"title": "sneaky"}); r.Status != http.StatusForbidden {
		t.Errorf("create without CSRF header: status = %d", r.Status)
	}
	if n := len(todosIn(t, alice, inbox.ID)); n != 1 {
		t.Errorf("%d todos, want 1", n)
	}
}

func TestUserCanEditTitleAndNotes(t *testing.T) {
	srv := newApp(t)
	alice := newUser(t, srv, "alice")
	inbox := inboxOf(t, alice)
	created := createTodo(t, alice, inbox.ID, map[string]any{"title": "旧标题", "notes": "旧备注", "due_at": "2026-12-25T10:00:00Z"})
	var c todoBody
	created.JSON(&c)
	srv.Clock.Advance(time.Hour)

	r := patchTodo(alice, c.Todo.ID, map[string]any{"title": " 新标题 🎉 ", "notes": "新备注"})

	var got todoBody
	r.JSON(&got)
	if r.Status != http.StatusOK || got.Todo.Title != "新标题 🎉" || got.Todo.Notes != "新备注" {
		t.Fatalf("status = %d body = %s", r.Status, r.Body)
	}
	// Fields that were not sent stay as they were.
	if got.Todo.DueAt == nil || *got.Todo.DueAt != "2026-12-25T10:00:00Z" || got.Todo.Done || got.Todo.CreatedAt != c.Todo.CreatedAt || got.Todo.ListID != inbox.ID {
		t.Fatalf("untouched fields changed: %+v (was %+v)", got.Todo, c.Todo)
	}
}

func TestDueTimeCanBeChangedAndCleared(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")
	td := mustCreateTodo(t, alice, inboxOf(t, alice).ID, "x")

	var set todoBody
	patchTodo(alice, td.ID, map[string]any{"due_at": "2026-12-25T18:00:00+08:00"}).JSON(&set)
	if set.Todo.DueAt == nil || *set.Todo.DueAt != "2026-12-25T10:00:00Z" {
		t.Fatalf("after setting: due_at = %v", set.Todo.DueAt)
	}

	var cleared todoBody
	r := patchTodo(alice, td.ID, map[string]any{"due_at": nil})
	r.JSON(&cleared)
	if r.Status != http.StatusOK || cleared.Todo.DueAt != nil {
		t.Fatalf("after clearing: status = %d due_at = %v", r.Status, cleared.Todo.DueAt)
	}
	var back todoBody
	getTodo(alice, td.ID).JSON(&back)
	if back.Todo.DueAt != nil {
		t.Fatalf("cleared due_at came back as %v", *back.Todo.DueAt)
	}
}

func TestTodoCanBeMarkedDoneAndUndone(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")
	td := mustCreateTodo(t, alice, inboxOf(t, alice).ID, "x")

	var done todoBody
	patchTodo(alice, td.ID, map[string]any{"done": true}).JSON(&done)
	if !done.Todo.Done {
		t.Fatalf("not marked done: %+v", done.Todo)
	}
	var back todoBody
	getTodo(alice, td.ID).JSON(&back)
	if !back.Todo.Done {
		t.Fatal("done did not persist")
	}

	var undone todoBody
	patchTodo(alice, td.ID, map[string]any{"done": false}).JSON(&undone)
	if undone.Todo.Done {
		t.Fatalf("not marked undone: %+v", undone.Todo)
	}
}

func TestTodoCanBeMovedToAnotherOwnList(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")
	inbox := inboxOf(t, alice)
	work := mustCreateList(t, alice, "工作")
	td := mustCreateTodo(t, alice, inbox.ID, "x")

	r := patchTodo(alice, td.ID, map[string]any{"list_id": work.ID})

	var got todoBody
	r.JSON(&got)
	if r.Status != http.StatusOK || got.Todo.ListID != work.ID {
		t.Fatalf("status = %d body = %s", r.Status, r.Body)
	}
	if n := len(todosIn(t, alice, inbox.ID)); n != 0 {
		t.Errorf("inbox still has %d todos", n)
	}
	if n := len(todosIn(t, alice, work.ID)); n != 1 {
		t.Errorf("work has %d todos, want 1", n)
	}
	lists := allLists(t, alice)
	if lists[0].TodoCount != 0 || lists[1].TodoCount != 1 {
		t.Errorf("todo counts = %d, %d; want 0, 1", lists[0].TodoCount, lists[1].TodoCount)
	}
}

func TestInvalidEditsAreRejectedAndChangeNothing(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")
	inbox := inboxOf(t, alice)
	td := mustCreateTodo(t, alice, inbox.ID, "原标题")

	cases := []struct {
		name     string
		fields   map[string]any
		wantCode string
	}{
		{"blank title", map[string]any{"title": "  "}, "todo_title_required"},
		{"overlong title", map[string]any{"title": strings.Repeat("字", 201)}, "todo_title_too_long"},
		{"overlong notes", map[string]any{"notes": strings.Repeat("字", 2001)}, "todo_notes_too_long"},
		{"bad due time", map[string]any{"due_at": "soon"}, "due_at_invalid"},
		{"empty due time", map[string]any{"due_at": ""}, "due_at_invalid"},
		{"nonexistent list", map[string]any{"list_id": 987654}, "not_found"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Sent together with a valid change: the whole edit must be refused.
			fields := map[string]any{"notes": "should not be saved"}
			for k, v := range tc.fields {
				fields[k] = v
			}
			r := patchTodo(alice, td.ID, fields)
			if r.ErrorCode() != tc.wantCode || r.Status < 400 {
				t.Fatalf("status = %d code = %q, want error %s", r.Status, r.ErrorCode(), tc.wantCode)
			}
			var back todoBody
			getTodo(alice, td.ID).JSON(&back)
			if back.Todo.Title != "原标题" || back.Todo.Notes != "" || back.Todo.ListID != inbox.ID {
				t.Fatalf("a rejected edit changed the todo: %+v", back.Todo)
			}
		})
	}
}

func TestDeletingATodoIsFinal(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")
	inbox := inboxOf(t, alice)
	td := mustCreateTodo(t, alice, inbox.ID, "x")
	keep := mustCreateTodo(t, alice, inbox.ID, "keep")

	if r := alice.Delete(fmt.Sprintf("/api/todos/%d", td.ID)); r.Status != http.StatusNoContent {
		t.Fatalf("delete status = %d (%s)", r.Status, r.Body)
	}

	if r := getTodo(alice, td.ID); r.Status != http.StatusNotFound {
		t.Errorf("GET after delete: status = %d, want 404", r.Status)
	}
	if r := alice.Delete(fmt.Sprintf("/api/todos/%d", td.ID)); r.Status != http.StatusNotFound {
		t.Errorf("second delete: status = %d, want 404", r.Status)
	}
	if got := todosIn(t, alice, inbox.ID); len(got) != 1 || got[0].ID != keep.ID {
		t.Errorf("remaining todos = %+v", got)
	}
}

func TestEditingAndDeletingWithoutCSRFHeaderIsRejected(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")
	td := mustCreateTodo(t, alice, inboxOf(t, alice).ID, "x")

	if r := alice.PatchNoCSRF(fmt.Sprintf("/api/todos/%d", td.ID), map[string]any{"title": "hacked"}); r.Status != http.StatusForbidden {
		t.Errorf("PATCH without header: status = %d", r.Status)
	}
	if r := alice.DeleteNoCSRF(fmt.Sprintf("/api/todos/%d", td.ID)); r.Status != http.StatusForbidden {
		t.Errorf("DELETE without header: status = %d", r.Status)
	}
	var back todoBody
	getTodo(alice, td.ID).JSON(&back)
	if back.Todo.Title != "x" {
		t.Fatalf("todo changed: %+v", back.Todo)
	}
}

func TestDeletingAListTakesItsTodosAlong(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")
	work := mustCreateList(t, alice, "工作")
	inTrash := mustCreateTodo(t, alice, work.ID, "doomed")
	safe := mustCreateTodo(t, alice, inboxOf(t, alice).ID, "safe")

	if r := alice.Delete(fmt.Sprintf("/api/lists/%d?confirm=true", work.ID)); r.Status != http.StatusNoContent {
		t.Fatalf("status = %d", r.Status)
	}

	if r := getTodo(alice, inTrash.ID); r.Status != http.StatusNotFound {
		t.Errorf("todo of the deleted list: status = %d, want 404", r.Status)
	}
	if r := getTodo(alice, safe.ID); r.Status != http.StatusOK {
		t.Errorf("todo of another list: status = %d, want 200", r.Status)
	}
}

// Data isolation for todos: for every endpoint that takes a todo id or a list
// id, another user's object must be indistinguishable from a missing one.
func TestOtherUsersTodosLookExactlyLikeMissingOnes(t *testing.T) {
	srv := newApp(t)
	alice, bob := newUser(t, srv, "alice"), newUser(t, srv, "bob")
	aliceList := mustCreateList(t, alice, "alice 的清单")
	secret := mustCreateTodo(t, alice, aliceList.ID, "alice 的秘密")
	bobInbox := inboxOf(t, bob)

	const missingID int64 = 987654
	todoCalls := map[string]func(c *testenv.Client, id int64) *testenv.Response{
		"GET todo": func(c *testenv.Client, id int64) *testenv.Response { return getTodo(c, id) },
		"PATCH title": func(c *testenv.Client, id int64) *testenv.Response {
			return patchTodo(c, id, map[string]any{"title": "hijacked"})
		},
		"PATCH done": func(c *testenv.Client, id int64) *testenv.Response {
			return patchTodo(c, id, map[string]any{"done": true})
		},
		"PATCH move to mine": func(c *testenv.Client, id int64) *testenv.Response {
			return patchTodo(c, id, map[string]any{"list_id": bobInbox.ID})
		},
		"PATCH clear due": func(c *testenv.Client, id int64) *testenv.Response {
			return patchTodo(c, id, map[string]any{"due_at": nil})
		},
		"DELETE todo": func(c *testenv.Client, id int64) *testenv.Response { return c.Delete(fmt.Sprintf("/api/todos/%d", id)) },
	}
	for name, call := range todoCalls {
		t.Run(name, func(t *testing.T) {
			foreign, missing := call(bob, secret.ID), call(bob, missingID)
			assertIndistinguishable(t, foreign, missing)
		})
	}

	listCalls := map[string]func(c *testenv.Client, id int64) *testenv.Response{
		"list todos": func(c *testenv.Client, id int64) *testenv.Response {
			return c.Get(fmt.Sprintf("/api/lists/%d/todos", id))
		},
		"create todo in list": func(c *testenv.Client, id int64) *testenv.Response {
			return createTodo(t, c, id, map[string]any{"title": "planted"})
		},
	}
	for name, call := range listCalls {
		t.Run(name, func(t *testing.T) {
			foreign, missing := call(bob, aliceList.ID), call(bob, missingID)
			assertIndistinguishable(t, foreign, missing)
		})
	}

	t.Run("PATCH own todo onto someone else's list", func(t *testing.T) {
		mine := mustCreateTodo(t, bob, bobInbox.ID, "mine")
		foreign := patchTodo(bob, mine.ID, map[string]any{"list_id": aliceList.ID})
		missing := patchTodo(bob, mine.ID, map[string]any{"list_id": missingID})
		assertIndistinguishable(t, foreign, missing)

		var back todoBody
		getTodo(bob, mine.ID).JSON(&back)
		if back.Todo.ListID != bobInbox.ID {
			t.Fatalf("bob's todo ended up in list %d", back.Todo.ListID)
		}
	})

	// After all of that alice's data is exactly as she left it.
	mine := todosIn(t, alice, aliceList.ID)
	if len(mine) != 1 || mine[0].Title != "alice 的秘密" || mine[0].Done || mine[0].ListID != aliceList.ID {
		t.Fatalf("alice's todos were touched: %+v", mine)
	}
	if n := len(todosIn(t, bob, bobInbox.ID)); n != 1 { // only bob's own "mine"
		t.Fatalf("bob's inbox has %d todos, want 1", n)
	}
}

func assertIndistinguishable(t *testing.T, foreign, missing *testenv.Response) {
	t.Helper()
	if foreign.Status != http.StatusNotFound || foreign.ErrorCode() != "not_found" {
		t.Fatalf("foreign object: status = %d code = %q (%s), want 404 not_found", foreign.Status, foreign.ErrorCode(), foreign.Body)
	}
	if foreign.Status != missing.Status || string(foreign.Body) != string(missing.Body) {
		t.Fatalf("response differs from a missing object:\nforeign: %d %s\nmissing: %d %s",
			foreign.Status, foreign.Body, missing.Status, missing.Body)
	}
}

func TestTodoListingNeverIncludesOtherUsersTodos(t *testing.T) {
	srv := newApp(t)
	alice, bob := newUser(t, srv, "alice"), newUser(t, srv, "bob")
	mustCreateTodo(t, alice, inboxOf(t, alice).ID, "alice's")

	if got := todosIn(t, bob, inboxOf(t, bob).ID); len(got) != 0 {
		t.Fatalf("bob sees %+v", got)
	}
}

func TestMalformedTodoIDsAreSimplyNotFound(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")

	for _, id := range []string{"abc", "0", "-1", "1.5", "99999999999999999999"} {
		if r := alice.Get("/api/todos/" + id); r.Status != http.StatusNotFound || r.ErrorCode() != "not_found" {
			t.Errorf("GET /api/todos/%s: status = %d code = %q", id, r.Status, r.ErrorCode())
		}
	}
}
