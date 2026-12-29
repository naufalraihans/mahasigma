package repository

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"mahasigma/backend/internal/entity"

	"github.com/jackc/pgx/v5"
)

func (r *Payments) PrepareOrder(ctx context.Context, params OrderPrepareParams) (entity.Order, entity.OrderCreateOutcome, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return entity.Order{}, entity.OrderCreateNew, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var email string
	err = tx.QueryRow(ctx, `SELECT email FROM users WHERE id = $1 FOR UPDATE`, params.UserID).Scan(&email)
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.Order{}, entity.OrderCreateNew, ErrOrderUserNotFound
	}
	if err != nil {
		return entity.Order{}, entity.OrderCreateNew, err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE orders
		SET status = 'expired', updated_at = now()
		WHERE user_id = $1 AND status = 'pending'
		  AND payment_expires_at IS NOT NULL AND payment_expires_at <= now()`, params.UserID); err != nil {
		return entity.Order{}, entity.OrderCreateNew, err
	}

	var pkg struct {
		ID     int64
		Price  int
		Status string
	}
	err = tx.QueryRow(ctx, `SELECT id, price, status FROM packages WHERE id = $1`, params.PackageID).
		Scan(&pkg.ID, &pkg.Price, &pkg.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.Order{}, entity.OrderCreateNew, ErrOrderPackageNotFound
	}
	if err != nil {
		return entity.Order{}, entity.OrderCreateNew, err
	}
	if pkg.Status != "active" {
		return entity.Order{}, entity.OrderCreateNew, ErrOrderPackageNotFound
	}
	if pkg.Price <= 0 {
		return entity.Order{}, entity.OrderCreateNew, ErrOrderZeroPrice
	}

	var hasActiveEntitlement bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM entitlements
			WHERE user_id = $1 AND package_id = $2 AND revoked_at IS NULL
			  AND (expires_at IS NULL OR expires_at > now())
		)`, params.UserID, pkg.ID).Scan(&hasActiveEntitlement); err != nil {
		return entity.Order{}, entity.OrderCreateNew, err
	}
	if hasActiveEntitlement {
		return entity.Order{}, entity.OrderCreateNew, ErrOrderAlreadyEntitled
	}

	existing, err := scanOrder(tx.QueryRow(ctx, `
		SELECT `+orderSelectColumns+`
		FROM orders o JOIN packages p ON p.id = o.package_id
		WHERE o.user_id = $1 AND o.package_id = $2 AND o.status = 'pending'
		  AND o.payment_expires_at > now()
		ORDER BY o.created_at DESC, o.id DESC
		LIMIT 1
		FOR UPDATE OF o`, params.UserID, pkg.ID))
	switch {
	case err == nil:
		if existing.PaymentURL != nil && strings.TrimSpace(*existing.PaymentURL) != "" {
			if err := tx.Commit(ctx); err != nil {
				return entity.Order{}, entity.OrderCreateNew, err
			}
			return existing, entity.OrderCreateReusedReady, nil
		}
		if existing.PaymentRequestID != nil && *existing.PaymentRequestID != "" &&
			existing.PaymentRequestBody != nil && *existing.PaymentRequestBody != "" {
			if err := tx.Commit(ctx); err != nil {
				return entity.Order{}, entity.OrderCreateNew, err
			}
			return existing, entity.OrderCreateReusedRetry, nil
		}
		// Legacy pending row without stored DOKU request data: fail it and create a new order.
		if _, err := tx.Exec(ctx, `
			UPDATE orders SET status = 'failed', updated_at = now()
			WHERE id = $1 AND status = 'pending'`, existing.ID); err != nil {
			return entity.Order{}, entity.OrderCreateNew, err
		}
	case errors.Is(err, pgx.ErrNoRows):
	default:
		return entity.Order{}, entity.OrderCreateNew, err
	}

	for attempt := 0; attempt < 8; attempt++ {
		orderCode, err := params.GenerateCode()
		if err != nil {
			return entity.Order{}, entity.OrderCreateNew, err
		}
		requestID, rawBody, err := params.BuildPaymentRequest(orderCode, pkg.Price, email)
		if err != nil {
			return entity.Order{}, entity.OrderCreateNew, err
		}
		var orderID int64
		err = tx.QueryRow(ctx, `
			INSERT INTO orders
				(order_code, user_id, package_id, amount, status, payment_expires_at,
				 payment_request_id, payment_request_body)
			VALUES ($1, $2, $3, $4, 'pending', now() + ($5 * interval '1 hour'), $6, $7)
			ON CONFLICT (order_code) DO NOTHING
			RETURNING id`,
			orderCode, params.UserID, pkg.ID, pkg.Price, params.ExpiryHours, requestID, rawBody).Scan(&orderID)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return entity.Order{}, entity.OrderCreateNew, err
		}
		created, err := scanOrder(tx.QueryRow(ctx, `
			SELECT `+orderSelectColumns+`
			FROM orders o JOIN packages p ON p.id = o.package_id
			WHERE o.id = $1`, orderID))
		if err != nil {
			return entity.Order{}, entity.OrderCreateNew, err
		}
		if err := tx.Commit(ctx); err != nil {
			return entity.Order{}, entity.OrderCreateNew, err
		}
		return created, entity.OrderCreateNew, nil
	}
	return entity.Order{}, entity.OrderCreateNew, fmt.Errorf("could not allocate unique order code")
}

func (r *Payments) CompleteOrderPayment(ctx context.Context, orderID int64, token, paymentURL string, expiresAt time.Time) (entity.Order, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return entity.Order{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `
		UPDATE orders
		SET payment_token = $2, payment_url = $3, payment_expires_at = $4, updated_at = now()
		WHERE id = $1`, orderID, token, paymentURL, expiresAt)
	if err != nil {
		return entity.Order{}, err
	}
	if tag.RowsAffected() == 0 {
		return entity.Order{}, ErrOrderNotFound
	}
	item, err := scanOrder(tx.QueryRow(ctx, `
		SELECT `+orderSelectColumns+`
		FROM orders o JOIN packages p ON p.id = o.package_id
		WHERE o.id = $1`, orderID))
	if err != nil {
		return entity.Order{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return entity.Order{}, err
	}
	return item, nil
}

func (r *Payments) FailOrderPayment(ctx context.Context, orderID int64) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE orders SET status = 'failed', updated_at = now()
		WHERE id = $1 AND status = 'pending'`, orderID)
	return err
}

func (r *Payments) ExpireUserOrders(ctx context.Context, userID int64) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE orders SET status = 'expired', updated_at = now()
		WHERE user_id = $1 AND status = 'pending'
		  AND payment_expires_at IS NOT NULL AND payment_expires_at <= now()`, userID)
	return err
}

func (r *Payments) ExpirePendingOrders(ctx context.Context) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE orders SET status = 'expired', updated_at = now()
		WHERE status = 'pending'
		  AND payment_expires_at IS NOT NULL AND payment_expires_at <= now()`)
	return err
}

func (r *Payments) CountUserOrders(ctx context.Context, userID int64) (int, error) {
	var total int
	err := r.pool.QueryRow(ctx, `SELECT count(*) FROM orders WHERE user_id = $1`, userID).Scan(&total)
	return total, err
}

func (r *Payments) ListUserOrders(ctx context.Context, userID int64, limit, offset int64) ([]entity.Order, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT `+orderSelectColumns+`
		FROM orders o JOIN packages p ON p.id = o.package_id
		WHERE o.user_id = $1
		ORDER BY o.created_at DESC, o.id DESC
		LIMIT $2 OFFSET $3`, userID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]entity.Order, 0)
	for rows.Next() {
		item, err := scanOrder(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *Payments) GetUserOrder(ctx context.Context, userID, orderID int64) (entity.Order, error) {
	item, err := scanOrder(r.pool.QueryRow(ctx, `
		SELECT `+orderSelectColumns+`
		FROM orders o JOIN packages p ON p.id = o.package_id
		WHERE o.id = $1 AND o.user_id = $2`, orderID, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.Order{}, ErrOrderNotFound
	}
	return item, err
}

func (r *Payments) GetOrder(ctx context.Context, orderID int64) (entity.Order, error) {
	item, err := scanOrder(r.pool.QueryRow(ctx, `
		SELECT `+orderSelectColumns+`
		FROM orders o JOIN packages p ON p.id = o.package_id
		WHERE o.id = $1`, orderID))
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.Order{}, ErrOrderNotFound
	}
	return item, err
}

func (r *Payments) OrderStatusCheckThrottled(ctx context.Context, orderID int64) (bool, error) {
	var throttled bool
	err := r.pool.QueryRow(ctx, `
		SELECT last_status_checked_at IS NOT NULL
		   AND last_status_checked_at > now() - interval '60 seconds'
		FROM orders WHERE id = $1`, orderID).Scan(&throttled)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, ErrOrderNotFound
	}
	return throttled, err
}

func (r *Payments) ApplySyncStatus(ctx context.Context, orderID, userID int64, dokuStatus string, amount *big.Rat) (entity.Order, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return entity.Order{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	order, err := scanOrder(tx.QueryRow(ctx, `
		SELECT `+orderSelectColumns+`
		FROM orders o JOIN packages p ON p.id = o.package_id
		WHERE o.id = $1 AND o.user_id = $2
		FOR UPDATE OF o`, orderID, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.Order{}, ErrOrderNotFound
	}
	if err != nil {
		return entity.Order{}, err
	}

	if order.Status == "pending" || order.Status == "expired" {
		amountMatch := amount != nil && amount.Cmp(new(big.Rat).SetInt64(int64(order.Amount))) == 0
		if _, err := applyOrderTransitionTx(ctx, tx, &order, dokuStatus, amountMatch); err != nil {
			return entity.Order{}, err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE orders
			SET last_status_checked_at = now(), updated_at = now()
			WHERE id = $1`, order.ID); err != nil {
			return entity.Order{}, err
		}
	}
	updated, err := scanOrder(tx.QueryRow(ctx, `
		SELECT `+orderSelectColumns+`
		FROM orders o JOIN packages p ON p.id = o.package_id
		WHERE o.id = $1`, order.ID))
	if err != nil {
		return entity.Order{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return entity.Order{}, err
	}
	return updated, nil
}

func (r *Payments) ApplyWebhookStatus(ctx context.Context, orderCode, dokuStatus string, amount *big.Rat) error {
	if amount == nil {
		return nil
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	order, err := scanOrder(tx.QueryRow(ctx, `
		SELECT `+orderSelectColumns+`
		FROM orders o JOIN packages p ON p.id = o.package_id
		WHERE o.order_code = $1
		FOR UPDATE OF o`, orderCode))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	amountMatch := amount.Cmp(new(big.Rat).SetInt64(int64(order.Amount))) == 0
	if _, err := applyOrderTransitionTx(ctx, tx, &order, dokuStatus, amountMatch); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func applyOrderTransitionTx(ctx context.Context, tx pgx.Tx, order *entity.Order, dokuStatus string, amountMatch bool) (bool, error) {
	if !amountMatch {
		return false, nil
	}
	switch strings.ToUpper(strings.TrimSpace(dokuStatus)) {
	case "SUCCESS":
		changed := false
		if order.Status == "pending" || order.Status == "expired" {
			var paidAt time.Time
			if err := tx.QueryRow(ctx, `
				UPDATE orders
				SET status = 'paid', paid_at = COALESCE(paid_at, now()), updated_at = now()
				WHERE id = $1
				RETURNING paid_at`, order.ID).Scan(&paidAt); err != nil {
				return false, err
			}
			order.Status = "paid"
			order.PaidAt = &paidAt
			changed = true
		} else if order.Status != "paid" {
			return false, nil
		}
		if err := insertEntitlementForOrderTx(ctx, tx, order.ID); err != nil {
			return false, err
		}
		return changed, nil
	case "EXPIRED":
		if order.Status != "pending" {
			return false, nil
		}
		tag, err := tx.Exec(ctx, `
			UPDATE orders SET status = 'expired', updated_at = now()
			WHERE id = $1 AND status = 'pending'`, order.ID)
		if err != nil {
			return false, err
		}
		if tag.RowsAffected() == 0 {
			return false, nil
		}
		order.Status = "expired"
		return true, nil
	default:
		return false, nil
	}
}

func (r *Payments) CountAdminOrders(ctx context.Context, filter entity.OrderFilter) (int, error) {
	args, where := adminOrderFilterSQL(filter)
	var total int
	err := r.pool.QueryRow(ctx, `SELECT count(*) FROM orders o `+where, args...).Scan(&total)
	return total, err
}

func (r *Payments) ListAdminOrders(ctx context.Context, filter entity.OrderFilter, limit, offset int64) ([]entity.Order, error) {
	args, where := adminOrderFilterSQL(filter)
	args = append(args, limit, offset)
	rows, err := r.pool.Query(ctx, `
		SELECT `+orderSelectColumns+`
		FROM orders o JOIN packages p ON p.id = o.package_id
		`+where+`
		ORDER BY o.created_at DESC, o.id DESC
		LIMIT $5 OFFSET $6`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]entity.Order, 0)
	for rows.Next() {
		item, err := scanOrder(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func adminOrderFilterSQL(filter entity.OrderFilter) ([]any, string) {
	pattern := ""
	if query := strings.TrimSpace(filter.Query); query != "" {
		escaper := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
		pattern = "%" + escaper.Replace(query) + "%"
	}
	args := []any{filter.Status, filter.UserID, filter.PackageID, pattern}
	where := `WHERE ($1 = '' OR o.status = $1)
		AND ($2::bigint IS NULL OR o.user_id = $2::bigint)
		AND ($3::bigint IS NULL OR o.package_id = $3::bigint)
		AND ($4 = '' OR o.order_code ILIKE $4 ESCAPE '\')`
	return args, where
}
