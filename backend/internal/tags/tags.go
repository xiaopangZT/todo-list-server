// Package tags manages a user's private tags. Every function takes the owning
// user's id and every query filters on it.
package tags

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

const NameMaxLen = 30

var (
	// ErrNotFound covers a missing tag and someone else's tag alike.
	ErrNotFound    = errors.New("tag not found")
	ErrNameTaken   = errors.New("tag name taken")
	ErrNameInvalid = errors.New("tag name invalid")
)

type Tag struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type Service struct {
	db  *sql.DB
	now func() time.Time
}

func NewService(db *sql.DB, now func() time.Time) *Service { return &Service{db: db, now: now} }

func nameKey(name string) string { return strings.ToLower(name) }

// NormalizeName trims the name and checks it: 1 to 30 characters, no control characters.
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

func mapDup(err error) error {
	var me *mysql.MySQLError
	if errors.As(err, &me) && me.Number == 1062 {
		return ErrNameTaken
	}
	return err
}

// List returns the user's tags in creation order.
func (s *Service) List(ctx context.Context, userID int64) ([]Tag, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name FROM tags WHERE user_id = ? ORDER BY id ASC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Tag{}
	for rows.Next() {
		var t Tag
		if err := rows.Scan(&t.ID, &t.Name); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Service) Create(ctx context.Context, userID int64, name string) (Tag, error) {
	name, err := NormalizeName(name)
	if err != nil {
		return Tag{}, err
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO tags (user_id, name, name_key, created_at) VALUES (?, ?, ?, ?)`,
		userID, name, nameKey(name), s.now())
	if err != nil {
		return Tag{}, mapDup(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Tag{}, err
	}
	return Tag{ID: id, Name: name}, nil
}

func (s *Service) Rename(ctx context.Context, userID, id int64, name string) (Tag, error) {
	name, err := NormalizeName(name)
	if err != nil {
		return Tag{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Tag{}, err
	}
	defer tx.Rollback()
	var existing int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM tags WHERE id = ? AND user_id = ? FOR UPDATE`, id, userID).Scan(&existing)
	if errors.Is(err, sql.ErrNoRows) {
		return Tag{}, ErrNotFound
	}
	if err != nil {
		return Tag{}, err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE tags SET name = ?, name_key = ? WHERE id = ? AND user_id = ?`, name, nameKey(name), id, userID); err != nil {
		return Tag{}, mapDup(err)
	}
	return Tag{ID: id, Name: name}, tx.Commit()
}

// Delete removes the tag; the database cascade detaches it from every todo
// and leaves the todos themselves alone.
func (s *Service) Delete(ctx context.Context, userID, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM tags WHERE id = ? AND user_id = ?`, id, userID)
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
