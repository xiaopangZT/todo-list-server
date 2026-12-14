// Package auth owns users, passwords and server-side sessions.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"

	"todolist/internal/lists"
)

var (
	ErrUsernameTaken      = errors.New("username taken")
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrUnauthenticated    = errors.New("unauthenticated")
	ErrSessionExpired     = errors.New("session expired")
)

// LockedError means too many failed logins; RetryAfter says how long to wait.
type LockedError struct{ RetryAfter time.Duration }

func (e *LockedError) Error() string { return "too many failed login attempts" }

type User struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
}

type Service struct {
	db  *sql.DB
	now func() time.Time
	lim *loginLimiter

	// dummyHash lets Login spend the same time for unknown usernames as for
	// known ones, so response timing does not reveal which usernames exist.
	dummyHash string
}

func NewService(db *sql.DB, now func() time.Time) (*Service, error) {
	dummy, err := HashPassword("dummy-password-for-timing")
	if err != nil {
		return nil, err
	}
	return &Service{db: db, now: now, lim: newLoginLimiter(now), dummyHash: dummy}, nil
}

func usernameKey(username string) string { return strings.ToLower(username) }

func newToken() (token string, hash []byte, err error) {
	raw := make([]byte, 32)
	if _, err = rand.Read(raw); err != nil {
		return "", nil, err
	}
	token = base64.RawURLEncoding.EncodeToString(raw)
	return token, hashToken(token), nil
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// Register creates the user and a session for them. It returns the raw session token.
func (s *Service) Register(ctx context.Context, username, password string) (User, string, error) {
	if err := ValidateUsername(username); err != nil {
		return User{}, "", err
	}
	if err := ValidatePassword(username, password); err != nil {
		return User{}, "", err
	}
	hash, err := HashPassword(password)
	if err != nil {
		return User{}, "", err
	}
	now := s.now()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, "", err
	}
	defer tx.Rollback() // no-op after Commit
	res, err := tx.ExecContext(ctx,
		`INSERT INTO users (username, username_key, password_hash, created_at) VALUES (?, ?, ?, ?)`,
		username, usernameKey(username), hash, now)
	if err != nil {
		var me *mysql.MySQLError
		if errors.As(err, &me) && me.Number == 1062 {
			return User{}, "", ErrUsernameTaken
		}
		return User{}, "", err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return User{}, "", err
	}
	if err := lists.CreateInbox(ctx, tx, id, now); err != nil {
		return User{}, "", err
	}
	token, tokenHash, err := newToken()
	if err != nil {
		return User{}, "", err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO sessions (token_hash, user_id, created_at, last_seen_at) VALUES (?, ?, ?, ?)`,
		tokenHash, id, now, now); err != nil {
		return User{}, "", err
	}
	if err := tx.Commit(); err != nil {
		return User{}, "", err
	}
	return User{ID: id, Username: username}, token, nil
}

// Login verifies the credentials and starts a new session. ip is the client
// address used for lockout bookkeeping.
func (s *Service) Login(ctx context.Context, ip, username, password string) (User, string, error) {
	key := limitKey(ip, usernameKey(username))
	if locked, wait := s.lim.locked(key); locked {
		return User{}, "", &LockedError{RetryAfter: wait}
	}
	u, err := s.checkCredentials(ctx, username, password)
	if err != nil {
		if errors.Is(err, ErrInvalidCredentials) {
			s.lim.recordFailure(key)
		}
		return User{}, "", err
	}
	s.lim.recordSuccess(key)
	token, err := s.createSession(ctx, u.ID)
	if err != nil {
		return User{}, "", err
	}
	return u, token, nil
}

func (s *Service) checkCredentials(ctx context.Context, username, password string) (User, error) {
	var u User
	var hash string
	err := s.db.QueryRowContext(ctx,
		`SELECT id, username, password_hash FROM users WHERE username_key = ?`, usernameKey(username)).
		Scan(&u.ID, &u.Username, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		VerifyPassword(password, s.dummyHash)
		return User{}, ErrInvalidCredentials
	}
	if err != nil {
		return User{}, err
	}
	if !VerifyPassword(password, hash) {
		return User{}, ErrInvalidCredentials
	}
	return u, nil
}

func (s *Service) createSession(ctx context.Context, userID int64) (string, error) {
	token, hash, err := newToken()
	if err != nil {
		return "", err
	}
	now := s.now()
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO sessions (token_hash, user_id, created_at, last_seen_at) VALUES (?, ?, ?, ?)`,
		hash, userID, now, now); err != nil {
		return "", err
	}
	return token, nil
}

// Authenticate resolves a session token to its user, enforcing the idle and
// absolute timeouts on the server, and counts the request as activity.
func (s *Service) Authenticate(ctx context.Context, token string) (User, error) {
	var u User
	var createdAt, lastSeen time.Time
	hash := hashToken(token)
	err := s.db.QueryRowContext(ctx,
		`SELECT u.id, u.username, s.created_at, s.last_seen_at
		   FROM sessions s JOIN users u ON u.id = s.user_id WHERE s.token_hash = ?`, hash).
		Scan(&u.ID, &u.Username, &createdAt, &lastSeen)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrUnauthenticated
	}
	if err != nil {
		return User{}, err
	}
	now := s.now()
	if now.Sub(lastSeen) > IdleTimeout || now.Sub(createdAt) > AbsoluteTimeout {
		if _, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, hash); err != nil {
			return User{}, err
		}
		return User{}, ErrSessionExpired
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE sessions SET last_seen_at = ? WHERE token_hash = ?`, now, hash); err != nil {
		return User{}, err
	}
	return u, nil
}

// Logout destroys the session on the server. Unknown tokens are ignored.
func (s *Service) Logout(ctx context.Context, token string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, hashToken(token))
	return err
}

const (
	IdleTimeout     = 7 * 24 * time.Hour
	AbsoluteTimeout = 30 * 24 * time.Hour
)

var (
	// ErrWrongPassword means the current password was missing or incorrect.
	ErrWrongPassword = errors.New("wrong password")
	ErrUserNotFound  = errors.New("user not found")
)

// ChangePassword sets a new password after checking the current one, and ends
// every session of the user except the one identified by keepToken.
func (s *Service) ChangePassword(ctx context.Context, userID int64, keepToken, current, next string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	username, err := s.verifyCurrentPassword(ctx, tx, userID, current)
	if err != nil {
		return err
	}
	if err := ValidatePassword(username, next); err != nil {
		return err
	}
	hash, err := HashPassword(next)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = ? WHERE id = ?`, hash, userID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM sessions WHERE user_id = ? AND token_hash <> ?`, userID, hashToken(keepToken)); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteAccount removes the user after checking the password. The foreign keys
// cascade to the user's sessions, lists, todos, tags and todo-tag links.
func (s *Service) DeleteAccount(ctx context.Context, userID int64, password string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := s.verifyCurrentPassword(ctx, tx, userID, password); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, userID); err != nil {
		return err
	}
	return tx.Commit()
}

// verifyCurrentPassword locks the user row and checks the password against it;
// it returns the username.
func (s *Service) verifyCurrentPassword(ctx context.Context, tx *sql.Tx, userID int64, password string) (string, error) {
	var username, hash string
	err := tx.QueryRowContext(ctx, `SELECT username, password_hash FROM users WHERE id = ? FOR UPDATE`, userID).
		Scan(&username, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrUnauthenticated
	}
	if err != nil {
		return "", err
	}
	if password == "" || !VerifyPassword(password, hash) {
		return "", ErrWrongPassword
	}
	return username, nil
}

// ResetPassword is the administrator's recovery path: it sets a new password
// for the named user and ends all of their sessions.
func (s *Service) ResetPassword(ctx context.Context, username, next string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var id int64
	var canonical string
	err = tx.QueryRowContext(ctx, `SELECT id, username FROM users WHERE username_key = ? FOR UPDATE`, usernameKey(username)).
		Scan(&id, &canonical)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrUserNotFound
	}
	if err != nil {
		return err
	}
	if err := ValidatePassword(canonical, next); err != nil {
		return err
	}
	hash, err := HashPassword(next)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = ? WHERE id = ?`, hash, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}
