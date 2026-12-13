package integration

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"todolist/internal/testenv"
)

type tagJSON struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type tagBody struct{ Tag tagJSON }
type tagsBody struct{ Tags []tagJSON }

func createTag(c *testenv.Client, name string) *testenv.Response {
	return c.Post("/api/tags", map[string]string{"name": name})
}

func mustCreateTag(t *testing.T, c *testenv.Client, name string) tagJSON {
	t.Helper()
	r := createTag(c, name)
	if r.Status != http.StatusCreated {
		t.Fatalf("create tag %q: status = %d (%s)", name, r.Status, r.Body)
	}
	var b tagBody
	r.JSON(&b)
	return b.Tag
}

func allTags(t *testing.T, c *testenv.Client) []tagJSON {
	t.Helper()
	r := c.Get("/api/tags")
	if r.Status != http.StatusOK {
		t.Fatalf("GET /api/tags: status = %d (%s)", r.Status, r.Body)
	}
	var b tagsBody
	r.JSON(&b)
	return b.Tags
}

func tagNames(tags []tagJSON) string {
	var names []string
	for _, tg := range tags {
		names = append(names, tg.Name)
	}
	return strings.Join(names, ",")
}

func renameTag(c *testenv.Client, id int64, name string) *testenv.Response {
	return c.Put(fmt.Sprintf("/api/tags/%d", id), map[string]string{"name": name})
}

func TestUserCanCreateAndListTags(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")

	if got := allTags(t, alice); len(got) != 0 {
		t.Fatalf("a new user has tags: %+v", got)
	}
	created := mustCreateTag(t, alice, "紧急 🔥")
	mustCreateTag(t, alice, "work")

	if created.ID == 0 || created.Name != "紧急 🔥" {
		t.Fatalf("created tag = %+v", created)
	}
	if got := tagNames(allTags(t, alice)); got != "紧急 🔥,work" {
		t.Fatalf("tags = %s, want 紧急 🔥,work (creation order)", got)
	}
}

func TestTagNameValidation(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")
	cases := []struct {
		name, input string
		ok          bool
	}{
		{"empty", "", false},
		{"only spaces", "   ", false},
		{"30 characters", strings.Repeat("签", 30), true},
		{"31 characters", strings.Repeat("签", 31), false},
		{"control character", "bad\tname", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := createTag(alice, tc.input)
			if tc.ok && r.Status != http.StatusCreated {
				t.Fatalf("status = %d (%s), want 201", r.Status, r.Body)
			}
			if !tc.ok && (r.Status != http.StatusBadRequest || r.ErrorCode() != "tag_name_invalid") {
				t.Fatalf("status = %d code = %q, want 400 tag_name_invalid", r.Status, r.ErrorCode())
			}
		})
	}
	if got := mustCreateTag(t, alice, "  trimmed  "); got.Name != "trimmed" {
		t.Errorf("name = %q, want surrounding spaces trimmed", got.Name)
	}
}

func TestTagNamesAreUniquePerUserIgnoringCase(t *testing.T) {
	srv := newApp(t)
	alice, bob := newUser(t, srv, "alice"), newUser(t, srv, "bob")
	mustCreateTag(t, alice, "Urgent")

	for _, dup := range []string{"Urgent", "urgent", "URGENT"} {
		if r := createTag(alice, dup); r.Status != http.StatusConflict || r.ErrorCode() != "tag_name_taken" {
			t.Errorf("duplicate %q: status = %d code = %q, want 409 tag_name_taken", dup, r.Status, r.ErrorCode())
		}
	}
	if n := len(allTags(t, alice)); n != 1 {
		t.Errorf("%d tags after rejected duplicates, want 1", n)
	}
	if r := createTag(bob, "Urgent"); r.Status != http.StatusCreated {
		t.Errorf("another user using the same name: status = %d (%s)", r.Status, r.Body)
	}
}

func TestUserCanRenameATag(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")
	a := mustCreateTag(t, alice, "Old")
	mustCreateTag(t, alice, "Other")

	r := renameTag(alice, a.ID, " 新名字 ")
	var got tagBody
	r.JSON(&got)
	if r.Status != http.StatusOK || got.Tag.ID != a.ID || got.Tag.Name != "新名字" {
		t.Fatalf("status = %d body = %s", r.Status, r.Body)
	}
	if r := renameTag(alice, a.ID, "other"); r.Status != http.StatusConflict || r.ErrorCode() != "tag_name_taken" {
		t.Errorf("rename onto another tag: status = %d code = %q", r.Status, r.ErrorCode())
	}
	if r := renameTag(alice, a.ID, " "); r.Status != http.StatusBadRequest || r.ErrorCode() != "tag_name_invalid" {
		t.Errorf("rename to blank: status = %d code = %q", r.Status, r.ErrorCode())
	}
	if r := renameTag(alice, a.ID, "新名字"); r.Status != http.StatusOK {
		t.Errorf("renaming a tag to its own name: status = %d", r.Status)
	}
	if got := tagNames(allTags(t, alice)); got != "新名字,Other" {
		t.Errorf("tags = %s", got)
	}
}

func TestUserCanDeleteATag(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")
	a := mustCreateTag(t, alice, "gone")
	mustCreateTag(t, alice, "stays")

	if r := alice.Delete(fmt.Sprintf("/api/tags/%d", a.ID)); r.Status != http.StatusNoContent {
		t.Fatalf("status = %d (%s)", r.Status, r.Body)
	}
	if got := tagNames(allTags(t, alice)); got != "stays" {
		t.Fatalf("tags = %s", got)
	}
	if r := alice.Delete(fmt.Sprintf("/api/tags/%d", a.ID)); r.Status != http.StatusNotFound {
		t.Errorf("deleting twice: status = %d, want 404", r.Status)
	}
}

func TestTagEndpointsRequireLoginAndCSRFHeader(t *testing.T) {
	srv := newApp(t)
	alice := newUser(t, srv, "alice")
	tg := mustCreateTag(t, alice, "x")
	anon := srv.NewClient(t)

	if r := anon.Get("/api/tags"); r.Status != http.StatusUnauthorized {
		t.Errorf("anonymous list: status = %d", r.Status)
	}
	if r := createTag(anon, "y"); r.Status != http.StatusUnauthorized {
		t.Errorf("anonymous create: status = %d", r.Status)
	}
	if r := alice.PostNoCSRF("/api/tags", map[string]string{"name": "sneaky"}); r.Status != http.StatusForbidden {
		t.Errorf("create without header: status = %d", r.Status)
	}
	if r := alice.DeleteNoCSRF(fmt.Sprintf("/api/tags/%d", tg.ID)); r.Status != http.StatusForbidden {
		t.Errorf("delete without header: status = %d", r.Status)
	}
	if got := tagNames(allTags(t, alice)); got != "x" {
		t.Errorf("tags = %s, want only x", got)
	}
}

func tagNamesOf(td todoJSON) string { return tagNames(td.Tags) }

func fetchTodo(t *testing.T, c *testenv.Client, id int64) todoJSON {
	t.Helper()
	r := getTodo(c, id)
	if r.Status != http.StatusOK {
		t.Fatalf("GET todo %d: status = %d (%s)", id, r.Status, r.Body)
	}
	var b todoBody
	r.JSON(&b)
	return b.Todo
}

func setTags(t *testing.T, c *testenv.Client, todoID int64, ids ...int64) todoJSON {
	t.Helper()
	if ids == nil {
		ids = []int64{}
	}
	r := patchTodo(c, todoID, map[string]any{"tag_ids": ids})
	if r.Status != http.StatusOK {
		t.Fatalf("set tags: status = %d (%s)", r.Status, r.Body)
	}
	var b todoBody
	r.JSON(&b)
	return b.Todo
}

func TestTodoWithoutTagsHasAnEmptyTagList(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")
	inbox := inboxOf(t, alice)
	td := mustCreateTodo(t, alice, inbox.ID, "x")

	if r := getTodo(alice, td.ID); !strings.Contains(string(r.Body), `"tags":[]`) {
		t.Fatalf("expected an empty tags array, got %s", r.Body)
	}
}

func TestTodoCanBeCreatedWithSeveralTags(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")
	inbox := inboxOf(t, alice)
	urgent, home := mustCreateTag(t, alice, "紧急"), mustCreateTag(t, alice, "家")

	r := createTodo(t, alice, inbox.ID, map[string]any{"title": "x", "tag_ids": []int64{urgent.ID, home.ID}})

	var got todoBody
	r.JSON(&got)
	if r.Status != http.StatusCreated || tagNamesOf(got.Todo) != "紧急,家" {
		t.Fatalf("status = %d body = %s", r.Status, r.Body)
	}
	if tagNamesOf(fetchTodo(t, alice, got.Todo.ID)) != "紧急,家" {
		t.Error("tags did not persist")
	}
	if listed := todosIn(t, alice, inbox.ID); len(listed) != 1 || tagNamesOf(listed[0]) != "紧急,家" {
		t.Errorf("todo listing does not include the tags: %+v", listed)
	}
}

func TestTagsCanBeAddedRemovedAndReplacedOnATodo(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")
	td := mustCreateTodo(t, alice, inboxOf(t, alice).ID, "x")
	a, b, c := mustCreateTag(t, alice, "a"), mustCreateTag(t, alice, "b"), mustCreateTag(t, alice, "c")

	if got := tagNamesOf(setTags(t, alice, td.ID, a.ID, b.ID)); got != "a,b" {
		t.Fatalf("after attaching a,b: %s", got)
	}
	if got := tagNamesOf(setTags(t, alice, td.ID, b.ID, c.ID)); got != "b,c" {
		t.Fatalf("after replacing with b,c: %s", got)
	}
	if got := tagNamesOf(setTags(t, alice, td.ID, c.ID, c.ID, c.ID)); got != "c" {
		t.Fatalf("duplicate ids should collapse: %s", got)
	}

	// Editing something else leaves the tags alone.
	patchTodo(alice, td.ID, map[string]any{"title": "renamed"})
	if got := tagNamesOf(fetchTodo(t, alice, td.ID)); got != "c" {
		t.Fatalf("an edit without tag_ids changed the tags: %s", got)
	}

	if got := setTags(t, alice, td.ID); len(got.Tags) != 0 {
		t.Fatalf("an empty tag_ids should remove every tag: %+v", got.Tags)
	}
	if n := len(allTags(t, alice)); n != 3 {
		t.Errorf("detaching tags deleted them (%d tags left, want 3)", n)
	}
}

func TestOneTagCanLabelManyTodosAcrossLists(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")
	work := mustCreateList(t, alice, "工作")
	tg := mustCreateTag(t, alice, "跨清单")
	one := mustCreateTodo(t, alice, inboxOf(t, alice).ID, "one")
	two := mustCreateTodo(t, alice, work.ID, "two")

	setTags(t, alice, one.ID, tg.ID)
	setTags(t, alice, two.ID, tg.ID)

	for _, id := range []int64{one.ID, two.ID} {
		if got := tagNamesOf(fetchTodo(t, alice, id)); got != "跨清单" {
			t.Errorf("todo %d tags = %s", id, got)
		}
	}
}

func TestDeletingATagRemovesItFromEveryTodoButKeepsTheTodos(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")
	work := mustCreateList(t, alice, "工作")
	doomed, keeper := mustCreateTag(t, alice, "doomed"), mustCreateTag(t, alice, "keeper")
	one := mustCreateTodo(t, alice, inboxOf(t, alice).ID, "one")
	two := mustCreateTodo(t, alice, work.ID, "two")
	setTags(t, alice, one.ID, doomed.ID, keeper.ID)
	setTags(t, alice, two.ID, doomed.ID)

	if r := alice.Delete(fmt.Sprintf("/api/tags/%d", doomed.ID)); r.Status != http.StatusNoContent {
		t.Fatalf("status = %d", r.Status)
	}

	if got := fetchTodo(t, alice, one.ID); got.Title != "one" || tagNamesOf(got) != "keeper" {
		t.Errorf("todo one = %+v", got)
	}
	if got := fetchTodo(t, alice, two.ID); got.Title != "two" || len(got.Tags) != 0 {
		t.Errorf("todo two = %+v", got)
	}
}

func TestRenamingATagShowsUpOnItsTodos(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")
	tg := mustCreateTag(t, alice, "old")
	td := mustCreateTodo(t, alice, inboxOf(t, alice).ID, "x")
	setTags(t, alice, td.ID, tg.ID)

	renameTag(alice, tg.ID, "new")

	if got := tagNamesOf(fetchTodo(t, alice, td.ID)); got != "new" {
		t.Fatalf("tags = %s", got)
	}
}

func TestDeletingATodoKeepsItsTags(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")
	tg := mustCreateTag(t, alice, "reusable")
	td := mustCreateTodo(t, alice, inboxOf(t, alice).ID, "x")
	setTags(t, alice, td.ID, tg.ID)

	alice.Delete(fmt.Sprintf("/api/todos/%d", td.ID))

	if got := tagNames(allTags(t, alice)); got != "reusable" {
		t.Fatalf("tags = %s", got)
	}
}

func TestUnknownTagIsRejectedAndNothingElseChanges(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")
	inbox := inboxOf(t, alice)
	good := mustCreateTag(t, alice, "good")
	td := mustCreateTodo(t, alice, inbox.ID, "原标题")
	setTags(t, alice, td.ID, good.ID)

	r := patchTodo(alice, td.ID, map[string]any{"title": "should not apply", "tag_ids": []int64{good.ID, 987654}})
	if r.Status != http.StatusNotFound || r.ErrorCode() != "not_found" {
		t.Fatalf("status = %d code = %q, want 404 not_found", r.Status, r.ErrorCode())
	}
	if got := fetchTodo(t, alice, td.ID); got.Title != "原标题" || tagNamesOf(got) != "good" {
		t.Fatalf("a rejected edit changed the todo: %+v", got)
	}

	r = createTodo(t, alice, inbox.ID, map[string]any{"title": "new", "tag_ids": []int64{987654}})
	if r.Status != http.StatusNotFound {
		t.Fatalf("create with unknown tag: status = %d", r.Status)
	}
	if n := len(todosIn(t, alice, inbox.ID)); n != 1 {
		t.Fatalf("%d todos in the inbox, want only the original", n)
	}
}

// Data isolation for tags: every endpoint that takes a tag id (directly, or as
// a reference from a todo) must treat another user's tag exactly like a missing one.
func TestOtherUsersTagsLookExactlyLikeMissingOnes(t *testing.T) {
	srv := newApp(t)
	alice, bob := newUser(t, srv, "alice"), newUser(t, srv, "bob")
	secretTag := mustCreateTag(t, alice, "alice 的标签")
	aliceTodo := mustCreateTodo(t, alice, inboxOf(t, alice).ID, "alice 的待办")
	setTags(t, alice, aliceTodo.ID, secretTag.ID)
	bobInbox := inboxOf(t, bob)
	bobTodo := mustCreateTodo(t, bob, bobInbox.ID, "bob 的待办")
	bobTag := mustCreateTag(t, bob, "bob 的标签")

	const missingID int64 = 987654
	tagCalls := map[string]func(id int64) *testenv.Response{
		"rename tag": func(id int64) *testenv.Response { return renameTag(bob, id, "hijacked") },
		"delete tag": func(id int64) *testenv.Response { return bob.Delete(fmt.Sprintf("/api/tags/%d", id)) },
		"attach to own todo": func(id int64) *testenv.Response {
			return patchTodo(bob, bobTodo.ID, map[string]any{"tag_ids": []int64{id}})
		},
		"attach next to own tag": func(id int64) *testenv.Response {
			return patchTodo(bob, bobTodo.ID, map[string]any{"title": "should not apply", "tag_ids": []int64{bobTag.ID, id}})
		},
		"create todo with the tag": func(id int64) *testenv.Response {
			return createTodo(t, bob, bobInbox.ID, map[string]any{"title": "planted", "tag_ids": []int64{id}})
		},
	}
	for name, call := range tagCalls {
		t.Run(name, func(t *testing.T) {
			assertIndistinguishable(t, call(secretTag.ID), call(missingID))
		})
	}

	t.Run("attach a tag to someone else's todo", func(t *testing.T) {
		foreign := patchTodo(bob, aliceTodo.ID, map[string]any{"tag_ids": []int64{bobTag.ID}})
		missing := patchTodo(bob, missingID, map[string]any{"tag_ids": []int64{bobTag.ID}})
		assertIndistinguishable(t, foreign, missing)
	})

	// Nothing of alice's changed, and nothing leaked into bob's data.
	if got := tagNames(allTags(t, alice)); got != "alice 的标签" {
		t.Errorf("alice's tags = %s", got)
	}
	if got := tagNamesOf(fetchTodo(t, alice, aliceTodo.ID)); got != "alice 的标签" {
		t.Errorf("alice's todo tags = %s", got)
	}
	if got := fetchTodo(t, bob, bobTodo.ID); got.Title != "bob 的待办" || len(got.Tags) != 0 {
		t.Errorf("bob's todo = %+v", got)
	}
	if n := len(todosIn(t, bob, bobInbox.ID)); n != 1 {
		t.Errorf("bob's inbox has %d todos, want 1", n)
	}
}

func TestTagListingNeverIncludesOtherUsersTags(t *testing.T) {
	srv := newApp(t)
	alice, bob := newUser(t, srv, "alice"), newUser(t, srv, "bob")
	mustCreateTag(t, alice, "alice's")

	if got := allTags(t, bob); len(got) != 0 {
		t.Fatalf("bob sees %+v", got)
	}
}

func TestUsersCanReuseEachOthersTagNamesIndependently(t *testing.T) {
	srv := newApp(t)
	alice, bob := newUser(t, srv, "alice"), newUser(t, srv, "bob")
	at, bt := mustCreateTag(t, alice, "work"), mustCreateTag(t, bob, "work")
	atd := mustCreateTodo(t, alice, inboxOf(t, alice).ID, "a")
	btd := mustCreateTodo(t, bob, inboxOf(t, bob).ID, "b")
	setTags(t, alice, atd.ID, at.ID)
	setTags(t, bob, btd.ID, bt.ID)

	bob.Delete(fmt.Sprintf("/api/tags/%d", bt.ID))

	if got := tagNamesOf(fetchTodo(t, alice, atd.ID)); got != "work" {
		t.Fatalf("bob deleting his 'work' tag affected alice: %q", got)
	}
}

func TestMalformedTagIDsAreSimplyNotFound(t *testing.T) {
	alice := newUser(t, newApp(t), "alice")

	for _, id := range []string{"abc", "0", "-1", "99999999999999999999"} {
		if r := alice.Delete("/api/tags/" + id); r.Status != http.StatusNotFound || r.ErrorCode() != "not_found" {
			t.Errorf("DELETE /api/tags/%s: status = %d code = %q", id, r.Status, r.ErrorCode())
		}
	}
}
