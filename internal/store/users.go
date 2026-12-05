package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

var ErrNotFound = errors.New("not found")

type User struct {
	ID           int64
	Email        string
	PasswordHash string
}

func (s *Store) HasUser(ctx context.Context) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM users`).Scan(&n)
	return n > 0, err
}

// CreateFirstUser adds the admin account, only if there is no account yet.
// It reports false when someone else got there first.
func (s *Store) CreateFirstUser(ctx context.Context, email, passwordHash string) (bool, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO users (email, password_hash) SELECT ?, ? WHERE NOT EXISTS (SELECT 1 FROM users)`,
		email, passwordHash)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

func (s *Store) UserByEmail(ctx context.Context, email string) (User, error) {
	u := User{Email: email}
	err := s.db.QueryRowContext(ctx, `SELECT id, password_hash FROM users WHERE email = ?`, email).
		Scan(&u.ID, &u.PasswordHash)
	if errors.Is(err, sql.ErrNoRows) {
		return u, ErrNotFound
	}
	return u, err
}

func (s *Store) CreateSession(ctx context.Context, tokenHash string, userID int64, expires time.Time) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sessions (token_hash, user_id, expires_at) VALUES (?, ?, ?)`,
		tokenHash, userID, expires.Unix())
	return err
}

// SessionUser returns the user a session belongs to, or ErrNotFound when it
// doesn't exist or has expired.
func (s *Store) SessionUser(ctx context.Context, tokenHash string, now time.Time) (User, error) {
	var u User
	err := s.db.QueryRowContext(ctx,
		`SELECT users.id, users.email FROM sessions JOIN users ON users.id = sessions.user_id
		 WHERE token_hash = ? AND expires_at > ?`, tokenHash, now.Unix()).Scan(&u.ID, &u.Email)
	if errors.Is(err, sql.ErrNoRows) {
		return u, ErrNotFound
	}
	return u, err
}

func (s *Store) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ? OR expires_at <= unixepoch()`, tokenHash)
	return err
}

// SetPassword saves a new password and ends every session but the one in use.
func (s *Store) SetPassword(ctx context.Context, userID int64, passwordHash, keepTokenHash string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = ? WHERE id = ?`, passwordHash, userID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND token_hash != ?`, userID, keepTokenHash); err != nil {
		return err
	}
	return tx.Commit()
}

// ResetPassword gives the account a new password and ends every session. It
// returns the account's email, or ErrNotFound before setup.
func (s *Store) ResetPassword(ctx context.Context, passwordHash string) (string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var email string
	err = tx.QueryRowContext(ctx, `UPDATE users SET password_hash = ? WHERE id = (SELECT min(id) FROM users) RETURNING email`, passwordHash).Scan(&email)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions`); err != nil {
		return "", err
	}
	return email, tx.Commit()
}
