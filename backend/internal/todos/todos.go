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
)

type Todo struct {
	ID        int64      `json:"id"`
	ListID    int64      `json:"list_id"`
	Title     string     `json:"title"`
	Notes     string     `json:"notes"`
	Done      bool       `json:"done"`
	DueAt     *time.Time `json:"due_at"`
	CreatedAt time.Time  `json:"created_at"`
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
	Title string
	Notes string
	DueAt *time.Time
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
	return t, nil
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
	t, err := scanTodo(tx.QueryRowContext(ctx,
		`SELECT `+todoColumns+` FROM todos WHERE id = ? AND user_id = ?`, id, userID))
	if err != nil {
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
	return t, err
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
	return out, rows.Err()
}

// Patch describes a partial update: nil / unset fields are left unchanged.
type Patch struct {
	Title  *string
	Notes  *string
	DueSet bool       // true when due_at was sent at all
	DueAt  *time.Time // nil with DueSet clears the due time
	ListID *int64
	Done   *bool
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
