package repository

import (
	"context"
	"errors"

	"mahasigma/backend/internal/entity"

	"github.com/jackc/pgx/v5"
)

const entitlementSelectColumns = `id, user_id, package_id, order_id, granted_at, expires_at, revoked_at`

const entitlementFilterWhere = `
	WHERE ($1::bigint IS NULL OR user_id = $1::bigint)
	  AND ($2::bigint IS NULL OR package_id = $2::bigint)
	  AND (NOT $3::boolean OR (revoked_at IS NULL AND (expires_at IS NULL OR expires_at > now())))`

func (r *Payments) GetEntitlementByOrderID(ctx context.Context, orderID int64) (*entity.Entitlement, error) {
	item, err := scanEntitlement(r.pool.QueryRow(ctx, `
		SELECT `+entitlementSelectColumns+`
		FROM entitlements
		WHERE order_id = $1
		ORDER BY id DESC
		LIMIT 1`, orderID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func (r *Payments) CountEntitlements(ctx context.Context, filter entity.EntitlementFilter) (int, error) {
	var total int
	err := r.pool.QueryRow(ctx, `
		SELECT count(*) FROM entitlements`+entitlementFilterWhere,
		filter.UserID, filter.PackageID, filter.ActiveOnly).Scan(&total)
	return total, err
}

func (r *Payments) ListEntitlements(ctx context.Context, filter entity.EntitlementFilter, limit, offset int64) ([]entity.Entitlement, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT `+entitlementSelectColumns+`
		FROM entitlements`+entitlementFilterWhere+`
		ORDER BY granted_at DESC, id DESC
		LIMIT $4 OFFSET $5`,
		filter.UserID, filter.PackageID, filter.ActiveOnly, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]entity.Entitlement, 0)
	for rows.Next() {
		item, err := scanEntitlement(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *Payments) GrantEntitlement(ctx context.Context, userID, packageID int64) (entity.Entitlement, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return entity.Entitlement{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var lockedUserID int64
	err = tx.QueryRow(ctx, `SELECT id FROM users WHERE id = $1 FOR UPDATE`, userID).Scan(&lockedUserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.Entitlement{}, ErrEntitlementUserNotFound
	}
	if err != nil {
		return entity.Entitlement{}, err
	}

	var durationDays int
	err = tx.QueryRow(ctx, `SELECT duration_days FROM packages WHERE id = $1`, packageID).Scan(&durationDays)
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.Entitlement{}, ErrEntitlementPackageNotFound
	}
	if err != nil {
		return entity.Entitlement{}, err
	}

	var hasActive bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM entitlements
			WHERE user_id = $1 AND package_id = $2 AND revoked_at IS NULL
			  AND (expires_at IS NULL OR expires_at > now())
		)`, userID, packageID).Scan(&hasActive); err != nil {
		return entity.Entitlement{}, err
	}
	if hasActive {
		return entity.Entitlement{}, ErrEntitlementConflict
	}

	item, err := scanEntitlement(tx.QueryRow(ctx, `
		INSERT INTO entitlements (user_id, package_id, order_id, granted_at, expires_at)
		VALUES ($1, $2, NULL, now(),
		        CASE WHEN $3 > 0 THEN now() + ($3 * interval '1 day') ELSE NULL END)
		RETURNING `+entitlementSelectColumns, userID, packageID, durationDays))
	if err != nil {
		return entity.Entitlement{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return entity.Entitlement{}, err
	}
	return item, nil
}

func (r *Payments) RevokeEntitlement(ctx context.Context, id int64) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE entitlements SET revoked_at = COALESCE(revoked_at, now())
		WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrEntitlementNotFound
	}
	return nil
}

func insertEntitlementForOrderTx(ctx context.Context, tx pgx.Tx, orderID int64) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO entitlements (user_id, package_id, order_id, granted_at, expires_at)
		SELECT o.user_id, o.package_id, o.id, now(),
		       CASE WHEN p.duration_days > 0
		            THEN now() + (p.duration_days * interval '1 day')
		            ELSE NULL END
		FROM orders o JOIN packages p ON p.id = o.package_id
		WHERE o.id = $1
		ON CONFLICT (order_id) WHERE order_id IS NOT NULL DO NOTHING`, orderID)
	return err
}

func (r *Payments) listActiveEntitlementsByUser(ctx context.Context, userID int64) ([]entity.Entitlement, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT `+entitlementSelectColumns+`
		FROM entitlements
		WHERE user_id = $1 AND revoked_at IS NULL
		  AND (expires_at IS NULL OR expires_at > now())
		ORDER BY granted_at DESC, id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]entity.Entitlement, 0)
	for rows.Next() {
		item, err := scanEntitlement(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
