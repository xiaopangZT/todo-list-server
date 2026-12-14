package integration

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"todolist/internal/testenv"
)

// filterTodos calls GET /api/todos with the given query string.
func filterTodos(c *testenv.Client, query string) *testenv.Response {
	path := "/api/todos"
	if query != "" {
		path += "?" + query
	}
	return c.Get(path)
}

// titlesOf returns the titles of the todos matching the query, in response order.
func titlesOf(t *testing.T, c *testenv.Client, query string) string {
	t.Helper()
	r := filterTodos(c, query)
	if r.Status != http.StatusOK {
		t.Fatalf("GET /api/todos?%s: status = %d (%s)", query, r.Status, r.Body)
	}
	var b todosBody
	r.JSON(&b)
	titles := make([]string, len(b.Todos))
	for i, td := range b.Todos {
		titles[i] = td.Title
	}
	return strings.Join(titles, ",")
}

func mustCreateTodoWith(t *testing.T, c *testenv.Client, listID int64, fields map[string]any) todoJSON {
	t.Helper()
	r := createTodo(t, c, listID, fields)
	if r.Status != http.StatusCreated {
		t.Fatalf("create todo %v: status = %d (%s)", fields, r.Status, r.Body)
	}
	var b todoBody
	r.JSON(&b)
	return b.Todo
}

func markDone(t *testing.T, c *testenv.Client, id int64) {
	t.Helper()
	if r := patchTodo(c, id, map[string]any{"done": true}); r.Status != http.StatusOK {
		t.Fatalf("mark done: status = %d (%s)", r.Status, r.Body)
	}
}

func TestTodoFilterEndpointRequiresLogin(t *testing.T) {
	srv := newApp(t)
	anon := srv.NewClient(t)

	if r := filterTodos(anon, ""); r.Status != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", r.Status)
	}
}

func TestTodosAcrossAllListsAreSortedByDueTimeWithUndatedLast(t *testing.T) {
	srv := newApp(t)
	alice := newUser(t, srv, "alice")
	inbox := inboxOf(t, alice)
	work := mustCreateList(t, alice, "工作")

	// Created in a deliberately scrambled order.
	mustCreateTodo(t, alice, inbox.ID, "undated-1")
	mustCreateTodoWith(t, alice, work.ID, map[string]any{"title": "late", "due_at": "2027-03-01T10:00:00Z"})
	mustCreateTodoWith(t, alice, inbox.ID, map[string]any{"title": "early", "due_at": "2027-01-01T10:00:00Z"})
	mustCreateTodo(t, alice, work.ID, "undated-2")
	mustCreateTodoWith(t, alice, inbox.ID, map[string]any{"title": "middle", "due_at": "2027-02-01T10:00:00Z"})

	got := titlesOf(t, alice, "")

	if want := "early,middle,late,undated-1,undated-2"; got != want {
		t.Fatalf("order = %s, want %s", got, want)
	}
}

func TestDueTimeSortComparesInstantsNotTimeZoneText(t *testing.T) {
	srv := newApp(t)
	alice := newUser(t, srv, "alice")
	inbox := inboxOf(t, alice)
	// 12:00+08:00 is 04:00Z, which is earlier than 10:00Z even though "12" > "10".
	mustCreateTodoWith(t, alice, inbox.ID, map[string]any{"title": "ten-utc", "due_at": "2027-01-01T10:00:00Z"})
	mustCreateTodoWith(t, alice, inbox.ID, map[string]any{"title": "noon-plus8", "due_at": "2027-01-01T12:00:00+08:00"})

	if got, want := titlesOf(t, alice, ""), "noon-plus8,ten-utc"; got != want {
		t.Fatalf("order = %s, want %s", got, want)
	}
}

func TestTodosWithTheSameDueTimeKeepAStableOrder(t *testing.T) {
	srv := newApp(t)
	alice := newUser(t, srv, "alice")
	inbox := inboxOf(t, alice)
	due := "2027-01-01T10:00:00Z"
	for _, title := range []string{"a", "b", "c", "d"} {
		mustCreateTodoWith(t, alice, inbox.ID, map[string]any{"title": title, "due_at": due})
	}

	for i := 0; i < 3; i++ {
		if got, want := titlesOf(t, alice, ""), "a,b,c,d"; got != want {
			t.Fatalf("call %d: order = %s, want %s (creation order)", i, got, want)
		}
	}
}

func TestChangingADueTimeChangesTheOrder(t *testing.T) {
	srv := newApp(t)
	alice := newUser(t, srv, "alice")
	inbox := inboxOf(t, alice)
	first := mustCreateTodoWith(t, alice, inbox.ID, map[string]any{"title": "first", "due_at": "2027-01-01T00:00:00Z"})
	mustCreateTodoWith(t, alice, inbox.ID, map[string]any{"title": "second", "due_at": "2027-02-01T00:00:00Z"})

	patchTodo(alice, first.ID, map[string]any{"due_at": nil})

	if got, want := titlesOf(t, alice, ""), "second,first"; got != want {
		t.Fatalf("order = %s, want %s", got, want)
	}
}

func TestFilterByList(t *testing.T) {
	srv := newApp(t)
	alice := newUser(t, srv, "alice")
	inbox := inboxOf(t, alice)
	work := mustCreateList(t, alice, "工作")
	mustCreateTodo(t, alice, inbox.ID, "in-inbox")
	mustCreateTodo(t, alice, work.ID, "in-work")

	if got := titlesOf(t, alice, fmt.Sprintf("list_id=%d", work.ID)); got != "in-work" {
		t.Fatalf("work = %q", got)
	}
	if got := titlesOf(t, alice, fmt.Sprintf("list_id=%d", inbox.ID)); got != "in-inbox" {
		t.Fatalf("inbox = %q", got)
	}
}

func TestFilterByTag(t *testing.T) {
	srv := newApp(t)
	alice := newUser(t, srv, "alice")
	inbox := inboxOf(t, alice)
	work := mustCreateList(t, alice, "工作")
	urgent, home := mustCreateTag(t, alice, "紧急"), mustCreateTag(t, alice, "家务")
	a := mustCreateTodo(t, alice, inbox.ID, "a-urgent")
	b := mustCreateTodo(t, alice, work.ID, "b-urgent-and-home")
	c := mustCreateTodo(t, alice, work.ID, "c-home")
	mustCreateTodo(t, alice, work.ID, "d-untagged")
	setTags(t, alice, a.ID, urgent.ID)
	setTags(t, alice, b.ID, urgent.ID, home.ID)
	setTags(t, alice, c.ID, home.ID)

	if got, want := titlesOf(t, alice, fmt.Sprintf("tag_id=%d", urgent.ID)), "a-urgent,b-urgent-and-home"; got != want {
		t.Fatalf("urgent = %q, want %q", got, want)
	}
	if got, want := titlesOf(t, alice, fmt.Sprintf("tag_id=%d", home.ID)), "b-urgent-and-home,c-home"; got != want {
		t.Fatalf("home = %q, want %q", got, want)
	}
}

func TestFilterByCompletionState(t *testing.T) {
	srv := newApp(t)
	alice := newUser(t, srv, "alice")
	inbox := inboxOf(t, alice)
	mustCreateTodo(t, alice, inbox.ID, "open")
	done := mustCreateTodo(t, alice, inbox.ID, "done")
	markDone(t, alice, done.ID)

	cases := map[string]string{
		"":           "open,done",
		"done=all":   "open,done",
		"done=false": "open",
		"done=true":  "done",
	}
	for query, want := range cases {
		if got := titlesOf(t, alice, query); got != want {
			t.Errorf("?%s = %q, want %q", query, got, want)
		}
	}
}

func TestFiltersCombine(t *testing.T) {
	srv := newApp(t)
	alice := newUser(t, srv, "alice")
	inbox := inboxOf(t, alice)
	work := mustCreateList(t, alice, "工作")
	urgent := mustCreateTag(t, alice, "紧急")

	mk := func(listID int64, title string, tagged, done bool, due string) {
		fields := map[string]any{"title": title}
		if due != "" {
			fields["due_at"] = due
		}
		td := mustCreateTodoWith(t, alice, listID, fields)
		if tagged {
			setTags(t, alice, td.ID, urgent.ID)
		}
		if done {
			markDone(t, alice, td.ID)
		}
	}
	mk(inbox.ID, "inbox-tagged-open", true, false, "2027-01-02T00:00:00Z")
	mk(inbox.ID, "inbox-tagged-done", true, true, "2027-01-01T00:00:00Z")
	mk(inbox.ID, "inbox-plain-open", false, false, "")
	mk(work.ID, "work-tagged-open-2", true, false, "2027-01-04T00:00:00Z")
	mk(work.ID, "work-tagged-open-1", true, false, "2027-01-03T00:00:00Z")
	mk(work.ID, "work-tagged-done", true, true, "")
	mk(work.ID, "work-plain-done", false, true, "")

	tag := fmt.Sprintf("tag_id=%d", urgent.ID)
	w := fmt.Sprintf("list_id=%d", work.ID)
	in := fmt.Sprintf("list_id=%d", inbox.ID)
	cases := []struct{ query, want string }{
		{w + "&" + tag, "work-tagged-open-1,work-tagged-open-2,work-tagged-done"},
		{w + "&done=false", "work-tagged-open-1,work-tagged-open-2"},
		{w + "&done=true", "work-tagged-done,work-plain-done"},
		{tag + "&done=false", "inbox-tagged-open,work-tagged-open-1,work-tagged-open-2"},
		{tag + "&done=true", "inbox-tagged-done,work-tagged-done"},
		{in + "&" + tag + "&done=false", "inbox-tagged-open"},
		{w + "&" + tag + "&done=true", "work-tagged-done"},
		{in + "&" + tag + "&done=true", "inbox-tagged-done"},
	}
	for _, c := range cases {
		if got := titlesOf(t, alice, c.query); got != c.want {
			t.Errorf("?%s = %q, want %q", c.query, got, c.want)
		}
	}
}

func TestFilterWithNoMatchesReturnsAnEmptyArray(t *testing.T) {
	srv := newApp(t)
	alice := newUser(t, srv, "alice")
	mustCreateTodo(t, alice, inboxOf(t, alice).ID, "open")

	r := filterTodos(alice, "done=true")

	if r.Status != http.StatusOK || !strings.Contains(string(r.Body), `"todos":[]`) {
		t.Fatalf("status = %d body = %s, want 200 with an empty array", r.Status, r.Body)
	}
}

func TestInvalidCompletionFilterIsRejected(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")

	for _, v := range []string{"yes", "1", "TRUE", "", "done"} {
		r := filterTodos(alice, "done="+url.QueryEscape(v))
		if r.Status != http.StatusBadRequest || r.ErrorCode() != "filter_invalid" {
			t.Errorf("done=%q: status = %d code = %q (%s)", v, r.Status, r.ErrorCode(), r.Body)
		}
	}
}

// Data isolation for filters: someone else's list or tag id in a filter must
// get exactly the response a nonexistent id gets, alone or combined with
// valid filters, and must never surface the other user's todos.
func TestOtherUsersListAndTagIDsInFiltersLookExactlyLikeMissingOnes(t *testing.T) {
	srv := newApp(t)
	alice, bob := newUser(t, srv, "alice"), newUser(t, srv, "bob")
	aliceList := mustCreateList(t, alice, "alice 的清单")
	aliceTag := mustCreateTag(t, alice, "alice 的标签")
	secret := mustCreateTodo(t, alice, aliceList.ID, "alice 的秘密")
	setTags(t, alice, secret.ID, aliceTag.ID)
	bobInbox := inboxOf(t, bob)
	mustCreateTodo(t, bob, bobInbox.ID, "bob 的待办")
	bobTag := mustCreateTag(t, bob, "bob 的标签")

	const missingID int64 = 987654
	queries := map[string]func(listID, tagID int64) string{
		"foreign list":          func(id, _ int64) string { return fmt.Sprintf("list_id=%d", id) },
		"foreign tag":           func(_, id int64) string { return fmt.Sprintf("tag_id=%d", id) },
		"foreign list and done": func(id, _ int64) string { return fmt.Sprintf("list_id=%d&done=false", id) },
		"foreign tag and done":  func(_, id int64) string { return fmt.Sprintf("tag_id=%d&done=false", id) },
		"foreign list, own tag": func(id, _ int64) string { return fmt.Sprintf("list_id=%d&tag_id=%d", id, bobTag.ID) },
		"own list, foreign tag": func(_, id int64) string { return fmt.Sprintf("list_id=%d&tag_id=%d", bobInbox.ID, id) },
	}
	for name, query := range queries {
		t.Run(name, func(t *testing.T) {
			foreign := filterTodos(bob, query(aliceList.ID, aliceTag.ID))
			assertIndistinguishable(t, foreign, filterTodos(bob, query(missingID, missingID)))
			if strings.Contains(string(foreign.Body), "秘密") {
				t.Fatalf("response leaks alice's todo: %s", foreign.Body)
			}
		})
	}

	t.Run("unfiltered listing has only bob's todos", func(t *testing.T) {
		if got := titlesOf(t, bob, ""); got != "bob 的待办" {
			t.Fatalf("bob sees %q", got)
		}
	})
	t.Run("alice's own filters still work", func(t *testing.T) {
		if got := titlesOf(t, alice, fmt.Sprintf("list_id=%d&tag_id=%d", aliceList.ID, aliceTag.ID)); got != "alice 的秘密" {
			t.Fatalf("alice sees %q", got)
		}
	})
}

func TestMalformedFilterIDsAreSimplyNotFound(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")

	for _, q := range []string{
		"list_id=abc", "list_id=0", "list_id=-1", "list_id=99999999999999999999", "list_id=",
		"tag_id=abc", "tag_id=0", "tag_id=-1", "tag_id=99999999999999999999", "tag_id=",
	} {
		if r := filterTodos(alice, q); r.Status != http.StatusNotFound || r.ErrorCode() != "not_found" {
			t.Errorf("?%s: status = %d code = %q (%s)", q, r.Status, r.ErrorCode(), r.Body)
		}
	}
}

func TestFilterResultsCarryTagsAndDueTimes(t *testing.T) {
	srv := newApp(t)
	alice := newUser(t, srv, "alice")
	tag := mustCreateTag(t, alice, "紧急")
	td := mustCreateTodoWith(t, alice, inboxOf(t, alice).ID, map[string]any{
		"title": "带标签", "due_at": "2027-01-01T10:00:00Z", "tag_ids": []int64{tag.ID},
	})

	r := filterTodos(alice, "")
	var b todosBody
	r.JSON(&b)

	if len(b.Todos) != 1 || b.Todos[0].ID != td.ID || tagNamesOf(b.Todos[0]) != "紧急" || b.Todos[0].DueAt == nil {
		t.Fatalf("todos = %+v", b.Todos)
	}
	if got := mustTime(t, *b.Todos[0].DueAt); !got.Equal(time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("due_at = %s", *b.Todos[0].DueAt)
	}
}
