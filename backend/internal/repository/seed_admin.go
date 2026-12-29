package repository

import (
	"context"

	"mahasigma/backend/internal/entity"

	"github.com/jackc/pgx/v5/pgxpool"
)

type AdminSeed struct {
	pool *pgxpool.Pool
}

func NewAdminSeed(pool *pgxpool.Pool) *AdminSeed {
	return &AdminSeed{pool: pool}
}

func (r *AdminSeed) SeedAdmin(ctx context.Context, email, passwordHash, name string) (entity.User, error) {
	return scanUser(r.pool.QueryRow(ctx, `
		INSERT INTO users (email, password_hash, name, role, is_active, email_verified_at)
		VALUES ($1, $2, $3, 'admin', TRUE, now())
		ON CONFLICT (email) DO UPDATE SET
			password_hash = EXCLUDED.password_hash,
			role = 'admin',
			is_active = TRUE,
			email_verified_at = COALESCE(users.email_verified_at, now()),
			updated_at = now()
		RETURNING id, email, password_hash, name, role::text, is_active, email_verified_at, created_at, updated_at`,
		email, passwordHash, name))
}
