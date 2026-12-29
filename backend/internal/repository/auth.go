package repository

import (
	"context"
	"errors"
	"time"

	"mahasigma/backend/internal/entity"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrAuthNotFound = errors.New("auth record not found")
	ErrAuthConflict = errors.New("auth record conflict")
)

type Auth struct {
	pool *pgxpool.Pool
}

func NewAuth(pool *pgxpool.Pool) *Auth {
	return &Auth{pool: pool}
}

func (r *Auth) CreateUser(ctx context.Context, email, passwordHash, name, tokenHash string, expiresAt time.Time) (entity.User, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return entity.User{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	user, err := scanUser(tx.QueryRow(ctx, `
		INSERT INTO users (email, password_hash, name, role)
		VALUES ($1, $2, $3, 'user')
		RETURNING id, email, password_hash, name, role::text, is_active, email_verified_at, created_at, updated_at`,
		email, passwordHash, name))
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return entity.User{}, ErrAuthConflict
		}
		return entity.User{}, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO auth_tokens (user_id, type, token_hash, expires_at)
		VALUES ($1, 'email_verification', $2, $3)`, user.ID, tokenHash, expiresAt); err != nil {
		return entity.User{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return entity.User{}, err
	}
	return user, nil
}

func (r *Auth) UserByEmail(ctx context.Context, email string) (entity.User, error) {
	user, err := scanUser(r.pool.QueryRow(ctx, `
		SELECT id, email, password_hash, name, role::text, is_active, email_verified_at, created_at, updated_at
		FROM users WHERE email = $1`, email))
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.User{}, ErrAuthNotFound
	}
	return user, err
}

func (r *Auth) UserByID(ctx context.Context, id int64) (entity.User, error) {
	user, err := scanUser(r.pool.QueryRow(ctx, `
		SELECT id, email, password_hash, name, role::text, is_active, email_verified_at, created_at, updated_at
		FROM users WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.User{}, ErrAuthNotFound
	}
	return user, err
}

func (r *Auth) UpdateProfileName(ctx context.Context, id int64, name string) (entity.User, error) {
	user, err := scanUser(r.pool.QueryRow(ctx, `
		UPDATE users SET name = $2, updated_at = now()
		WHERE id = $1
		RETURNING id, email, password_hash, name, role::text, is_active, email_verified_at, created_at, updated_at`, id, name))
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.User{}, ErrAuthNotFound
	}
	return user, err
}

func (r *Auth) UpdatePassword(ctx context.Context, id int64, passwordHash string) error {
	var updatedID int64
	err := r.pool.QueryRow(ctx, `
		UPDATE users SET password_hash = $2, updated_at = now()
		WHERE id = $1
		RETURNING id`, id, passwordHash).Scan(&updatedID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrAuthNotFound
	}
	return err
}

func (r *Auth) CreateToken(ctx context.Context, userID int64, tokenType, tokenHash string, expiresAt time.Time) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var lockedUserID int64
	err = tx.QueryRow(ctx, "SELECT id FROM users WHERE id = $1 FOR UPDATE", userID).Scan(&lockedUserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrAuthNotFound
	}
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE auth_tokens SET used_at = now()
		WHERE user_id = $1 AND type = $2 AND used_at IS NULL`, userID, tokenType); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO auth_tokens (user_id, type, token_hash, expires_at)
		VALUES ($1, $2, $3, $4)`, userID, tokenType, tokenHash, expiresAt); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *Auth) VerifyEmail(ctx context.Context, tokenHash string) (int64, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var userID int64
	err = tx.QueryRow(ctx, `
		SELECT user_id FROM auth_tokens WHERE token_hash = $1 AND type = 'email_verification'`, tokenHash).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrAuthNotFound
	}
	if err != nil {
		return 0, err
	}
	var lockedUserID int64
	err = tx.QueryRow(ctx, "SELECT id FROM users WHERE id = $1 FOR UPDATE", userID).Scan(&lockedUserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrAuthNotFound
	}
	if err != nil {
		return 0, err
	}
	err = tx.QueryRow(ctx, `
		UPDATE auth_tokens SET used_at = now()
		WHERE token_hash = $1 AND type = 'email_verification'
		  AND used_at IS NULL AND expires_at > now()
		RETURNING user_id`, tokenHash).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrAuthNotFound
	}
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE users SET email_verified_at = COALESCE(email_verified_at, now()), updated_at = now()
		WHERE id = $1`, userID); err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return userID, nil
}

func (r *Auth) ResetPassword(ctx context.Context, tokenHash, passwordHash string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var userID int64
	err = tx.QueryRow(ctx, `
		SELECT user_id FROM auth_tokens WHERE token_hash = $1 AND type = 'password_reset'`, tokenHash).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrAuthNotFound
	}
	if err != nil {
		return err
	}
	var lockedUserID int64
	err = tx.QueryRow(ctx, "SELECT id FROM users WHERE id = $1 FOR UPDATE", userID).Scan(&lockedUserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrAuthNotFound
	}
	if err != nil {
		return err
	}
	err = tx.QueryRow(ctx, `
		UPDATE auth_tokens SET used_at = now()
		WHERE token_hash = $1 AND type = 'password_reset'
		  AND used_at IS NULL AND expires_at > now()
		RETURNING user_id`, tokenHash).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrAuthNotFound
	}
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE users SET password_hash = $2, updated_at = now() WHERE id = $1`, userID, passwordHash); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

type rowScanner interface {
	Scan(...any) error
}

func scanUser(row rowScanner) (entity.User, error) {
	var user entity.User
	err := row.Scan(
		&user.ID,
		&user.Email,
		&user.PasswordHash,
		&user.Name,
		&user.Role,
		&user.IsActive,
		&user.EmailVerifiedAt,
		&user.CreatedAt,
		&user.UpdatedAt,
	)
	return user, err
}
