package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	RoleStudent    = "student"
	RoleInstructor = "instructor"
	RoleAdmin      = "admin"
)

var (
	ErrUserNotFound        = errors.New("user not found")
	ErrEmailAlreadyExists  = errors.New("email already exists")
	ErrRefreshTokenInvalid = errors.New("refresh token invalid or expired")
)

// User represents a registered campus user.
type User struct {
	ID             string    `json:"id"`
	Email          string    `json:"email"`
	PasswordHash   string    `json:"-"`
	FullName       string    `json:"full_name"`
	Role           string    `json:"role"`
	AvatarInitials string    `json:"avatar_initials"`
	IsActive       bool      `json:"-"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"-"`
}

// Store handles SQLite persistence for users and refresh tokens.
type Store struct {
	db *sql.DB
}

// NewStore creates a new auth Store.
func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

func (s *Store) CreateUser(ctx context.Context, u *User) error {
	isActive := 0
	if u.IsActive {
		isActive = 1
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO users (
			id, email, password_hash, full_name, role, avatar_initials, is_active, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, u.ID, u.Email, u.PasswordHash, u.FullName, u.Role, u.AvatarInitials, isActive,
		u.CreatedAt.UTC().Format(time.RFC3339), u.UpdatedAt.UTC().Format(time.RFC3339))
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return ErrEmailAlreadyExists
		}
		return fmt.Errorf("insert user: %w", err)
	}
	return nil
}

func (s *Store) GetUserByEmail(ctx context.Context, email string) (*User, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, email, password_hash, full_name, role, avatar_initials, is_active, created_at, updated_at
		FROM users
		WHERE LOWER(email) = LOWER(?)
	`, email)
	return scanUser(row)
}

func (s *Store) GetUserByID(ctx context.Context, id string) (*User, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, email, password_hash, full_name, role, avatar_initials, is_active, created_at, updated_at
		FROM users
		WHERE id = ?
	`, id)
	return scanUser(row)
}

func scanUser(row *sql.Row) (*User, error) {
	var u User
	var isActive int
	var createdStr, updatedStr string
	err := row.Scan(
		&u.ID, &u.Email, &u.PasswordHash, &u.FullName, &u.Role,
		&u.AvatarInitials, &isActive, &createdStr, &updatedStr,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scan user: %w", err)
	}
	u.IsActive = isActive == 1
	u.CreatedAt, _ = time.Parse(time.RFC3339, createdStr)
	u.UpdatedAt, _ = time.Parse(time.RFC3339, updatedStr)
	return &u, nil
}

func (s *Store) InsertRefreshToken(ctx context.Context, id, userID, tokenHash string, expiresAt, createdAt time.Time) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO refresh_tokens (id, user_id, token_hash, expires_at, revoked_at, created_at)
		VALUES (?, ?, ?, ?, NULL, ?)
	`, id, userID, tokenHash, expiresAt.UTC().Format(time.RFC3339), createdAt.UTC().Format(time.RFC3339))
	if err != nil {
		return fmt.Errorf("insert refresh token: %w", err)
	}
	return nil
}

// RotateRefreshToken atomically validates and revokes oldHash, inserts newHash, and returns the owning User.
func (s *Store) RotateRefreshToken(ctx context.Context, oldHash, newID, newHash string, newExpiresAt, now time.Time) (*User, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin rotate tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var tokenID, userID, expiresStr string
	var revokedStr sql.NullString
	err = tx.QueryRowContext(ctx, `
		SELECT id, user_id, expires_at, revoked_at
		FROM refresh_tokens
		WHERE token_hash = ?
	`, oldHash).Scan(&tokenID, &userID, &expiresStr, &revokedStr)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrRefreshTokenInvalid
	}
	if err != nil {
		return nil, fmt.Errorf("lookup refresh token: %w", err)
	}

	if revokedStr.Valid && revokedStr.String != "" {
		return nil, ErrRefreshTokenInvalid
	}
	exp, err := time.Parse(time.RFC3339, expiresStr)
	if err != nil || !exp.After(now) {
		return nil, ErrRefreshTokenInvalid
	}

	nowStr := now.UTC().Format(time.RFC3339)
	res, err := tx.ExecContext(ctx, `
		UPDATE refresh_tokens SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL
	`, nowStr, tokenID)
	if err != nil {
		return nil, fmt.Errorf("revoke old refresh token: %w", err)
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		return nil, ErrRefreshTokenInvalid
	}

	var u User
	var isActive int
	var createdStr, updatedStr string
	err = tx.QueryRowContext(ctx, `
		SELECT id, email, password_hash, full_name, role, avatar_initials, is_active, created_at, updated_at
		FROM users
		WHERE id = ?
	`, userID).Scan(
		&u.ID, &u.Email, &u.PasswordHash, &u.FullName, &u.Role,
		&u.AvatarInitials, &isActive, &createdStr, &updatedStr,
	)
	if errors.Is(err, sql.ErrNoRows) || isActive != 1 {
		return nil, ErrRefreshTokenInvalid
	}
	if err != nil {
		return nil, fmt.Errorf("load user during refresh: %w", err)
	}
	u.IsActive = true
	u.CreatedAt, _ = time.Parse(time.RFC3339, createdStr)
	u.UpdatedAt, _ = time.Parse(time.RFC3339, updatedStr)

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO refresh_tokens (id, user_id, token_hash, expires_at, revoked_at, created_at)
		VALUES (?, ?, ?, ?, NULL, ?)
	`, newID, u.ID, newHash, newExpiresAt.UTC().Format(time.RFC3339), nowStr); err != nil {
		return nil, fmt.Errorf("insert rotated refresh token: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit rotate tx: %w", err)
	}
	return &u, nil
}

func (s *Store) RevokeRefreshToken(ctx context.Context, userID, tokenHash string, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE refresh_tokens
		SET revoked_at = ?
		WHERE token_hash = ? AND user_id = ? AND revoked_at IS NULL
	`, now.UTC().Format(time.RFC3339), tokenHash, userID)
	if err != nil {
		return fmt.Errorf("revoke refresh token: %w", err)
	}
	return nil
}
