package repository

import (
	"context"
	"errors"

	"mahasigma/backend/internal/entity"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const adminUsersMutationLockKey int64 = 0x4D5349474D414841

type AdminUsers struct {
	pool *pgxpool.Pool
}

func NewAdminUsers(pool *pgxpool.Pool) *AdminUsers {
	return &AdminUsers{pool: pool}
}

func (r *AdminUsers) Count(ctx context.Context, query string, role *string, isActive *bool) (int, error) {
	var total int
	err := r.pool.QueryRow(ctx, `
		SELECT count(*) FROM users
		WHERE ($1 = '' OR strpos(lower(email), lower($1)) > 0 OR strpos(lower(name), lower($1)) > 0)
		  AND ($2::"Role" IS NULL OR role = $2::"Role")
		  AND ($3::boolean IS NULL OR is_active = $3::boolean)`,
		query, role, isActive).Scan(&total)
	return total, err
}

func (r *AdminUsers) List(ctx context.Context, query string, role *string, isActive *bool, limit, offset int64) ([]entity.User, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, email, password_hash, name, role::text, is_active, email_verified_at, created_at, updated_at
		FROM users
		WHERE ($1 = '' OR strpos(lower(email), lower($1)) > 0 OR strpos(lower(name), lower($1)) > 0)
		  AND ($2::"Role" IS NULL OR role = $2::"Role")
		  AND ($3::boolean IS NULL OR is_active = $3::boolean)
		ORDER BY created_at DESC, id DESC
		LIMIT $4 OFFSET $5`, query, role, isActive, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	users := make([]entity.User, 0)
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, user)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return users, nil
}

func (r *AdminUsers) UserByID(ctx context.Context, id int64) (entity.User, error) {
	user, err := scanUser(r.pool.QueryRow(ctx, `
		SELECT id, email, password_hash, name, role::text, is_active, email_verified_at, created_at, updated_at
		FROM users WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.User{}, ErrAuthNotFound
	}
	return user, err
}

func (*AdminUsers) LockMutations(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", adminUsersMutationLockKey)
	return err
}

func (*AdminUsers) UserByIDTx(ctx context.Context, tx pgx.Tx, id int64) (entity.User, error) {
	user, err := scanUser(tx.QueryRow(ctx, `
		SELECT id, email, password_hash, name, role::text, is_active, email_verified_at, created_at, updated_at
		FROM users WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.User{}, ErrAuthNotFound
	}
	return user, err
}

func (*AdminUsers) CountOtherActiveVerifiedAdmins(ctx context.Context, tx pgx.Tx, userID int64) (int, error) {
	var count int
	err := tx.QueryRow(ctx, `
		SELECT count(*) FROM users
		WHERE id <> $1 AND role = 'admin' AND is_active = TRUE AND email_verified_at IS NOT NULL`, userID).Scan(&count)
	return count, err
}

func (*AdminUsers) Update(ctx context.Context, tx pgx.Tx, id int64, role *string, isActive *bool) (entity.User, error) {
	user, err := scanUser(tx.QueryRow(ctx, `
		UPDATE users
		SET role = COALESCE($2::"Role", role),
		    is_active = COALESCE($3::boolean, is_active),
		    updated_at = now()
		WHERE id = $1
		RETURNING id, email, password_hash, name, role::text, is_active, email_verified_at, created_at, updated_at`, id, role, isActive))
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.User{}, ErrAuthNotFound
	}
	return user, err
}
