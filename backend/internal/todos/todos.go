// Package todos manages todo items. As in package lists, every function takes
// the owning user's id and every query filters on it.
package todos

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	TitleMaxLen = 200
	NotesMaxLen = 2000
)

var (
	// ErrNotFound covers a missing todo and someone else's todo alike.
	ErrNotFound = errors.New("todo not found")
	// ErrListNotFound is the same for a list that is missing or not the user's.
	ErrListNotFound  = errors.New("list not found")
	ErrTitleRequired = errors.New("title required")
	ErrTitleTooLong  = errors.New("title too long")
	ErrNotesTooLong  = errors.New("notes too long")
	// ErrTagNotFound is the same for a tag that is missing or not the user's.
	ErrTagNotFound = errors.New("tag not found")
)

type Todo struct {
	ID        int64      `json:"id"`
	ListID    int64      `json:"list_id"`
	Title     string     `json:"title"`
	Notes     string     `json:"notes"`
	Done      bool       `json:"done"`
	DueAt     *time.Time `json:"due_at"`
	CreatedAt time.Time  `json:"created_at"`
	Tags      []TagRef   `json:"tags"`
}

// TagRef is the part of a tag that is embedded in a todo.
type TagRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type Service struct {
	db  *sql.DB
	now func() time.Time
}

func NewService(db *sql.DB, now func() time.Time) *Service { return &Service{db: db, now: now} }

// NormalizeTitle trims the title and checks it is 1 to 200 characters.
func NormalizeTitle(title string) (string, error) {
	title = strings.TrimSpace(title)
	switch n := utf8.RuneCountInString(title); {
	case n == 0:
		return "", ErrTitleRequired
	case n > TitleMaxLen:
		return "", ErrTitleTooLong
	}
	return title, nil
}

// CheckNotes verifies the notes length (counted in characters, not bytes).
func CheckNotes(notes string) error {
	if utf8.RuneCountInString(notes) > NotesMaxLen {
		return ErrNotesTooLong
	}
	return nil
}

type NewTodo struct {
	Title  string
	Notes  string
	DueAt  *time.Time
	TagIDs []int64
}

const todoColumns = `id, list_id, title, notes, done, due_at, created_at`

type scanner interface{ Scan(dest ...any) error }

func scanTodo(row scanner) (Todo, error) {
	var t Todo
	var due sql.NullTime
	if err := row.Scan(&t.ID, &t.ListID, &t.Title, &t.Notes, &t.Done, &due, &t.CreatedAt); err != nil {
		return Todo{}, err
	}
	if due.Valid {
		d := due.Time.UTC()
		t.DueAt = &d
	}
	t.CreatedAt = t.CreatedAt.UTC()
	t.Tags = []TagRef{}
	return t, nil
}

type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// attachTags fills in Tags for the given todos with one query.
func attachTags(ctx context.Context, q querier, userID int64, todos []Todo) error {
	if len(todos) == 0 {
		return nil
	}
	byID := make(map[int64]*Todo, len(todos))
	args := []any{userID}
	for i := range todos {
		byID[todos[i].ID] = &todos[i]
		args = append(args, todos[i].ID)
	}
	rows, err := q.QueryContext(ctx,
		`SELECT tt.todo_id, g.id, g.name
		   FROM todo_tags tt JOIN tags g ON g.id = tt.tag_id AND g.user_id = tt.user_id
		  WHERE tt.user_id = ? AND tt.todo_id IN (`+placeholders(len(todos))+`)
		  ORDER BY g.id`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var todoID int64
		var ref TagRef
		if err := rows.Scan(&todoID, &ref.ID, &ref.Name); err != nil {
			return err
		}
		byID[todoID].Tags = append(byID[todoID].Tags, ref)
	}
	return rows.Err()
}

func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

// setTags makes tagIDs exactly the todo's tag set. Every tag must belong to the user.
func setTags(ctx context.Context, tx *sql.Tx, userID, todoID int64, tagIDs []int64) error {
	unique := make([]int64, 0, len(tagIDs))
	seen := map[int64]bool{}
	for _, id := range tagIDs {
		if !seen[id] {
			seen[id] = true
			unique = append(unique, id)
		}
	}
	if len(unique) > 0 {
		args := []any{userID}
		for _, id := range unique {
			args = append(args, id)
		}
		var owned int
		if err := tx.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM tags WHERE user_id = ? AND id IN (`+placeholders(len(unique))+`) FOR SHARE`, args...).Scan(&owned); err != nil {
			return err
		}
		if owned != len(unique) {
			return ErrTagNotFound
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM todo_tags WHERE todo_id = ? AND user_id = ?`, todoID, userID); err != nil {
		return err
	}
	for _, id := range unique {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO todo_tags (todo_id, tag_id, user_id) VALUES (?, ?, ?)`, todoID, id, userID); err != nil {
			return err
		}
	}
	return nil
}

// Create adds a todo to one of the user's lists.
func (s *Service) Create(ctx context.Context, userID, listID int64, in NewTodo) (Todo, error) {
	title, err := NormalizeTitle(in.Title)
	if err != nil {
		return Todo{}, err
	}
	if err := CheckNotes(in.Notes); err != nil {
		return Todo{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Todo{}, err
	}
	defer tx.Rollback()
	if err := requireOwnedList(ctx, tx, userID, listID); err != nil {
		return Todo{}, err
	}
	res, err := tx.ExecContext(ctx,
		`INSERT INTO todos (user_id, list_id, title, notes, done, due_at, created_at) VALUES (?, ?, ?, ?, FALSE, ?, ?)`,
		userID, listID, title, in.Notes, utcOrNil(in.DueAt), s.now())
	if err != nil {
		return Todo{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Todo{}, err
	}
	if err := setTags(ctx, tx, userID, id, in.TagIDs); err != nil {
		return Todo{}, err
	}
	t, err := scanTodo(tx.QueryRowContext(ctx,
		`SELECT `+todoColumns+` FROM todos WHERE id = ? AND user_id = ?`, id, userID))
	if err != nil {
		return Todo{}, err
	}
	if err := withTags(ctx, tx, userID, &t); err != nil {
		return Todo{}, err
	}
	return t, tx.Commit()
}

func utcOrNil(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UTC()
}

// requireOwnedList succeeds only if the list exists and belongs to the user,
// and keeps it from being deleted until the transaction ends.
func requireOwnedList(ctx context.Context, tx *sql.Tx, userID, listID int64) error {
	var id int64
	err := tx.QueryRowContext(ctx,
		`SELECT id FROM lists WHERE id = ? AND user_id = ? FOR SHARE`, listID, userID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrListNotFound
	}
	return err
}

func (s *Service) Get(ctx context.Context, userID, id int64) (Todo, error) {
	t, err := scanTodo(s.db.QueryRowContext(ctx,
		`SELECT `+todoColumns+` FROM todos WHERE id = ? AND user_id = ?`, id, userID))
	if errors.Is(err, sql.ErrNoRows) {
		return Todo{}, ErrNotFound
	}
	if err != nil {
		return Todo{}, err
	}
	return t, withTags(ctx, s.db, userID, &t)
}

// withTags loads the tags of a single todo.
func withTags(ctx context.Context, q querier, userID int64, t *Todo) error {
	one := []Todo{*t}
	if err := attachTags(ctx, q, userID, one); err != nil {
		return err
	}
	*t = one[0]
	return nil
}

// ListInList returns the todos of one of the user's lists in creation order.
func (s *Service) ListInList(ctx context.Context, userID, listID int64) ([]Todo, error) {
	var exists int64
	err := s.db.QueryRowContext(ctx, `SELECT id FROM lists WHERE id = ? AND user_id = ?`, listID, userID).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrListNotFound
	}
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+todoColumns+` FROM todos WHERE list_id = ? AND user_id = ? ORDER BY id ASC`, listID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Todo{}
	for rows.Next() {
		t, err := scanTodo(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	return out, attachTags(ctx, s.db, userID, out)
}

// Filter narrows down List. Nil fields do not filter.
type Filter struct {
	ListID *int64
	TagID  *int64
	Done   *bool
}

// List returns the user's todos across all lists that match every filter that
// is set, ordered by due time (earliest first, undated last; ties by id so the
// order is stable). A list or tag that is missing or not the user's is
// reported as ErrListNotFound / ErrTagNotFound, never as an empty result.
func (s *Service) List(ctx context.Context, userID int64, f Filter) ([]Todo, error) {
	query := `SELECT ` + todoColumns + ` FROM todos WHERE user_id = ?`
	args := []any{userID}
	if f.ListID != nil {
		var id int64
		err := s.db.QueryRowContext(ctx, `SELECT id FROM lists WHERE id = ? AND user_id = ?`, *f.ListID, userID).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrListNotFound
		}
		if err != nil {
			return nil, err
		}
		query += ` AND list_id = ?`
		args = append(args, *f.ListID)
	}
	if f.TagID != nil {
		var id int64
		err := s.db.QueryRowContext(ctx, `SELECT id FROM tags WHERE id = ? AND user_id = ?`, *f.TagID, userID).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrTagNotFound
		}
		if err != nil {
			return nil, err
		}
		query += ` AND EXISTS (SELECT 1 FROM todo_tags tt WHERE tt.todo_id = todos.id AND tt.user_id = todos.user_id AND tt.tag_id = ?)`
		args = append(args, *f.TagID)
	}
	if f.Done != nil {
		query += ` AND done = ?`
		args = append(args, *f.Done)
	}
	query += ` ORDER BY due_at IS NULL, due_at ASC, id ASC`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Todo{}
	for rows.Next() {
		t, err := scanTodo(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	return out, attachTags(ctx, s.db, userID, out)
}

// Patch describes a partial update: nil / unset fields are left unchanged.
type Patch struct {
	Title  *string
	Notes  *string
	DueSet bool       // true when due_at was sent at all
	DueAt  *time.Time // nil with DueSet clears the due time
	ListID *int64
	Done   *bool
	TagIDs *[]int64 // nil leaves the tags alone; a pointer to an empty slice removes them all
}

// Update applies the patch atomically: either every change is made or none is.
func (s *Service) Update(ctx context.Context, userID, id int64, p Patch) (Todo, error) {
	var title string
	if p.Title != nil {
		var err error
		if title, err = NormalizeTitle(*p.Title); err != nil {
			return Todo{}, err
		}
	}
	if p.Notes != nil {
		if err := CheckNotes(*p.Notes); err != nil {
			return Todo{}, err
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Todo{}, err
	}
	defer tx.Rollback()

	cur, err := scanTodo(tx.QueryRowContext(ctx,
		`SELECT `+todoColumns+` FROM todos WHERE id = ? AND user_id = ? FOR UPDATE`, id, userID))
	if errors.Is(err, sql.ErrNoRows) {
		return Todo{}, ErrNotFound
	}
	if err != nil {
		return Todo{}, err
	}
	if p.Title != nil {
		cur.Title = title
	}
	if p.Notes != nil {
		cur.Notes = *p.Notes
	}
	if p.DueSet {
		cur.DueAt = p.DueAt
	}
	if p.Done != nil {
		cur.Done = *p.Done
	}
	if p.ListID != nil && *p.ListID != cur.ListID {
		if err := requireOwnedList(ctx, tx, userID, *p.ListID); err != nil {
			return Todo{}, err
		}
		cur.ListID = *p.ListID
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE todos SET title = ?, notes = ?, done = ?, due_at = ?, list_id = ? WHERE id = ? AND user_id = ?`,
		cur.Title, cur.Notes, cur.Done, utcOrNil(cur.DueAt), cur.ListID, id, userID); err != nil {
		return Todo{}, err
	}
	if p.TagIDs != nil {
		if err := setTags(ctx, tx, userID, id, *p.TagIDs); err != nil {
			return Todo{}, err
		}
	}
	if err := withTags(ctx, tx, userID, &cur); err != nil {
		return Todo{}, err
	}
	return cur, tx.Commit()
}

// Delete removes the todo for good.
func (s *Service) Delete(ctx context.Context, userID, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM todos WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrNotFound
	}
	return nil
}
