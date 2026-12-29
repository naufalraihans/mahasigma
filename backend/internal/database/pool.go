package database

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// NewPool initializes a lazy pgx pool. It does not require a live database.
func NewPool(ctx context.Context, config *pgxpool.Config) (*pgxpool.Pool, error) {
	return pgxpool.NewWithConfig(ctx, config)
}
