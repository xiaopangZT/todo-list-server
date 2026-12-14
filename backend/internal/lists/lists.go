// Package lists manages todo lists. Every function takes the owning user's id
// and every query filters on it: that is the data-isolation rule.
package lists

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
)

const (
	InboxName  = "收件箱"
	NameMaxLen = 50
)

var (
	// ErrNotFound covers both "no such list" and "somebody else's list": callers
	// must not be able to tell them apart.
	ErrNotFound    = errors.New("list not found")
	ErrNameTaken   = errors.New("list name taken")
	ErrInboxLocked = errors.New("the inbox cannot be deleted")
	ErrNotEmpty    = errors.New("list still has todos")
	ErrNameInvalid = errors.New("list name invalid")
)

type List struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	IsInbox   bool   `json:"is_inbox"`
	TodoCount int    `json:"todo_count"`
}

// NotEmptyError reports how many todos a delete would take with it.
type NotEmptyError struct{ TodoCount int }

func (e *NotEmptyError) Error() string { return ErrNotEmpty.Error() }
func (e *NotEmptyError) Unwrap() error { return ErrNotEmpty }

type Service struct {
	db  *sql.DB
	now func() time.Time
}

func NewService(db *sql.DB, now func() time.Time) *Service { return &Service{db: db, now: now} }

// Tx is the subset of *sql.Tx / *sql.DB the helpers need.
type Tx interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// CreateInbox adds the user's inbox; used inside the registration transaction.
func CreateInbox(ctx context.Context, tx Tx, userID int64, now time.Time) error {
	_, err := tx.ExecContext(ctx,
		`INSERT INTO lists (user_id, name, name_key, is_inbox, created_at) VALUES (?, ?, ?, TRUE, ?)`,
		userID, InboxName, nameKey(InboxName), now)
	return err
}

func nameKey(name string) string { return strings.ToLower(name) }

// NormalizeName trims the name and checks it: 1 to 50 characters, no control characters.
func NormalizeName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if n := utf8.RuneCountInString(name); n < 1 || n > NameMaxLen {
		return "", ErrNameInvalid
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return "", ErrNameInvalid
		}
	}
	return name, nil
}

const selectLists = `
SELECT l.id, l.name, l.is_inbox, COUNT(t.id)
  FROM lists l LEFT JOIN todos t ON t.list_id = l.id AND t.user_id = l.user_id
 WHERE l.user_id = ? `

// List returns all of the user's lists: the inbox first, then in creation order.
func (s *Service) List(ctx context.Context, userID int64) ([]List, error) {
	rows, err := s.db.QueryContext(ctx, selectLists+`GROUP BY l.id ORDER BY l.is_inbox DESC, l.id ASC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []List{}
	for rows.Next() {
		var l List
		if err := rows.Scan(&l.ID, &l.Name, &l.IsInbox, &l.TodoCount); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Service) Get(ctx context.Context, userID, id int64) (List, error) {
	var l List
	err := s.db.QueryRowContext(ctx, selectLists+`AND l.id = ? GROUP BY l.id`, userID, id).
		Scan(&l.ID, &l.Name, &l.IsInbox, &l.TodoCount)
	if errors.Is(err, sql.ErrNoRows) {
		return List{}, ErrNotFound
	}
	return l, err
}

func (s *Service) Create(ctx context.Context, userID int64, name string) (List, error) {
	name, err := NormalizeName(name)
	if err != nil {
		return List{}, err
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO lists (user_id, name, name_key, is_inbox, created_at) VALUES (?, ?, ?, FALSE, ?)`,
		userID, name, nameKey(name), s.now())
	if err != nil {
		return List{}, mapDup(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return List{}, err
	}
	return s.Get(ctx, userID, id)
}

func mapDup(err error) error {
	var me *mysql.MySQLError
	if errors.As(err, &me) && me.Number == 1062 {
		return ErrNameTaken
	}
	return err
}

// owned loads the list's inbox flag inside tx, locking the row. A list that
// does not exist and a list owned by someone else are the same ErrNotFound.
func owned(ctx context.Context, tx *sql.Tx, userID, id int64) (isInbox bool, err error) {
	err = tx.QueryRowContext(ctx,
		`SELECT is_inbox FROM lists WHERE id = ? AND user_id = ? FOR UPDATE`, id, userID).Scan(&isInbox)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	}
	return isInbox, err
}

func (s *Service) Rename(ctx context.Context, userID, id int64, name string) (List, error) {
	name, err := NormalizeName(name)
	if err != nil {
		return List{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return List{}, err
	}
	defer tx.Rollback()
	// The inbox may be renamed like any list; it stays the inbox (is_inbox) and cannot be deleted.
	if _, err := owned(ctx, tx, userID, id); err != nil {
		return List{}, err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE lists SET name = ?, name_key = ? WHERE id = ? AND user_id = ?`,
		name, nameKey(name), id, userID); err != nil {
		return List{}, mapDup(err)
	}
	if err := tx.Commit(); err != nil {
		return List{}, err
	}
	return s.Get(ctx, userID, id)
}

// Delete removes a list and (by cascade) its todos. A list that still holds
// todos is only deleted when confirmed.
func (s *Service) Delete(ctx context.Context, userID, id int64, confirmed bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	isInbox, err := owned(ctx, tx, userID, id)
	if err != nil {
		return err
	}
	if isInbox {
		return ErrInboxLocked
	}
	var todos int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM todos WHERE list_id = ? AND user_id = ?`, id, userID).Scan(&todos); err != nil {
		return err
	}
	if todos > 0 && !confirmed {
		return &NotEmptyError{TodoCount: todos}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM lists WHERE id = ? AND user_id = ?`, id, userID); err != nil {
		return err
	}
	return tx.Commit()
}
